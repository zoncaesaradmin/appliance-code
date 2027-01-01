-- postgis and pgcrypto are installed by platform-postgres as the superuser.
-- This script runs as the non-superuser geo role and cannot create those extensions.
-- A committed ownership record survives a lost PostgreSQL connection. Never
-- expire it automatically: an in-flight object-store mutation may still finish.
CREATE TABLE IF NOT EXISTS public.geo_snapshot_fence (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  owner uuid NOT NULL,
  owner_host text NOT NULL,
  acquired_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.geo_snapshot_sync (
  operator_account_id text PRIMARY KEY,
  source text NOT NULL,
  snapshot_id text NOT NULL,
  content_sha256 text NOT NULL,
  exported_at timestamptz NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.zones (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name text NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 120),
  description text NOT NULL DEFAULT '',
  operator_account_id text NOT NULL DEFAULT 'default-operator-account' CHECK (operator_account_id ~ '^[a-z][a-z0-9.-]{1,62}$'),
  zone_type text NOT NULL DEFAULT 'residential' CHECK (zone_type IN ('residential', 'commercial')),
  access_scope text NOT NULL DEFAULT 'operator' CHECK (access_scope IN ('operator', 'platform_shared')),
  boundary geometry(MultiPolygon, 4326) NOT NULL CHECK (NOT ST_IsEmpty(boundary) AND ST_IsValid(boundary)),
  center geometry(Point, 4326) NOT NULL,
  center_latitude double precision NOT NULL,
  center_longitude double precision NOT NULL,
  revision integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS zones_boundary_gix ON public.zones USING gist(boundary);
CREATE INDEX IF NOT EXISTS zones_geography_gix ON public.zones USING gist((boundary::geography));
CREATE INDEX IF NOT EXISTS zones_operator_account_idx ON public.zones (operator_account_id, name, id);
CREATE SCHEMA IF NOT EXISTS api;
CREATE OR REPLACE FUNCTION api.enrich_zone_derived_fields()
RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
  NEW.center := ST_Centroid(NEW.boundary);
  NEW.center_latitude := ST_Y(NEW.center);
  NEW.center_longitude := ST_X(NEW.center);
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS zones_enrich_derived_fields ON public.zones;
CREATE TRIGGER zones_enrich_derived_fields
BEFORE INSERT OR UPDATE OF boundary ON public.zones
FOR EACH ROW EXECUTE FUNCTION api.enrich_zone_derived_fields();
CREATE OR REPLACE VIEW api.zones AS
SELECT id, name, description, revision, created_at, updated_at,
  ST_AsGeoJSON(boundary)::json AS geometry,
  ST_AsGeoJSON(center)::json AS centroid,
  ST_AsGeoJSON(ST_PointOnSurface(boundary))::json AS representative_point,
  ST_Area(boundary::geography) AS area_sq_m,
  ST_Perimeter(boundary::geography) AS perimeter_m,
  ST_AsGeoJSON(center)::json AS center,
  center_latitude,
  center_longitude,
  operator_account_id,
  zone_type,
  access_scope
FROM public.zones;
CREATE OR REPLACE FUNCTION api.save_zone(p_name text, p_description text, p_geometry jsonb, p_id uuid DEFAULT NULL, p_revision integer DEFAULT NULL, p_operator_account_id text DEFAULT 'default-operator-account', p_zone_type text DEFAULT 'residential', p_access_scope text DEFAULT NULL)
RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE shape geometry; result uuid;
BEGIN
  IF p_operator_account_id IS NULL OR p_operator_account_id !~ '^[a-z][a-z0-9.-]{1,62}$' THEN RAISE EXCEPTION 'Invalid operator account ID'; END IF;
  IF p_zone_type NOT IN ('residential', 'commercial') THEN RAISE EXCEPTION 'Invalid zone type'; END IF;
  IF p_access_scope IS NULL OR p_access_scope = '' THEN p_access_scope := CASE WHEN p_operator_account_id = 'default-operator-account' THEN 'platform_shared' ELSE 'operator' END; END IF;
  IF p_access_scope NOT IN ('operator', 'platform_shared') THEN RAISE EXCEPTION 'Invalid access scope'; END IF;
  IF p_access_scope = 'platform_shared' AND p_operator_account_id <> 'default-operator-account' THEN RAISE EXCEPTION 'Platform-shared zones require the default operator account'; END IF;
  IF p_geometry->>'type' NOT IN ('Polygon', 'MultiPolygon') THEN RAISE EXCEPTION 'Boundary must be a Polygon or MultiPolygon'; END IF;
  shape := ST_Multi(ST_SetSRID(ST_GeomFromGeoJSON(p_geometry),4326));
  IF ST_NDims(shape) <> 2 OR ST_IsEmpty(shape) OR NOT ST_IsValid(shape) OR ST_NPoints(shape) > 10000 THEN RAISE EXCEPTION 'Invalid boundary: %', ST_IsValidReason(shape); END IF;
  IF ST_XMin(shape) < -180 OR ST_XMax(shape) > 180 OR ST_YMin(shape) < -90 OR ST_YMax(shape) > 90 THEN RAISE EXCEPTION 'Coordinates are out of range'; END IF;
  IF p_id IS NULL THEN
    INSERT INTO public.zones(name, description, operator_account_id, zone_type, access_scope, boundary) VALUES(p_name, coalesce(p_description,''), p_operator_account_id, p_zone_type, p_access_scope, shape) RETURNING id INTO result;
  ELSE
    UPDATE public.zones SET name=p_name, description=coalesce(p_description,''), zone_type=p_zone_type, access_scope=p_access_scope, boundary=shape, revision=revision+1, updated_at=now() WHERE id=p_id AND operator_account_id=p_operator_account_id AND revision=p_revision RETURNING id INTO result;
    IF result IS NULL THEN RAISE EXCEPTION 'Zone not found or revision conflict'; END IF;
  END IF;
  RETURN result;
END $$;
CREATE OR REPLACE FUNCTION api.export_zones(p_operator_account_id text DEFAULT 'default-operator-account') RETURNS jsonb LANGUAGE sql STABLE AS $$
  SELECT jsonb_build_object('type','FeatureCollection','features',COALESCE(jsonb_agg(jsonb_build_object('type','Feature','id',z.id,'geometry',ST_AsGeoJSON(z.boundary)::jsonb,'properties',jsonb_build_object('name',z.name,'description',z.description,'operator_account_id',z.operator_account_id,'zone_type',z.zone_type,'access_scope',z.access_scope,'revision',z.revision,'center',ST_AsGeoJSON(z.center)::jsonb,'center_latitude',z.center_latitude,'center_longitude',z.center_longitude,'area_sq_m',ST_Area(z.boundary::geography),'perimeter_m',ST_Perimeter(z.boundary::geography)) ) ORDER BY z.name,z.id),'[]'::jsonb)) FROM public.zones z WHERE z.operator_account_id = p_operator_account_id OR z.access_scope = 'platform_shared';
$$;
CREATE OR REPLACE FUNCTION api.import_zones(p_zones jsonb)
RETURNS integer LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
DECLARE item jsonb; shape geometry; imported integer := 0;
BEGIN
  IF p_zones IS NULL OR jsonb_typeof(p_zones) <> 'array' THEN
    RAISE EXCEPTION 'Zone snapshot must be an array of at most 10000 zones';
  END IF;
  IF jsonb_array_length(p_zones) > 10000 THEN
    RAISE EXCEPTION 'Zone snapshot must be an array of at most 10000 zones';
  END IF;
  -- Exports may contain platform-shared zones. Never delete those records
  -- during an operator-account restore, and treat an empty snapshot as a safe
  -- no-op.
  IF jsonb_array_length(p_zones) > 0 THEN
    DELETE FROM public.zones
    WHERE access_scope <> 'platform_shared'
      AND operator_account_id IN (SELECT DISTINCT coalesce(value->>'operator_account_id', 'default-operator-account') FROM jsonb_array_elements(p_zones));
  END IF;
  FOR item IN SELECT value FROM jsonb_array_elements(p_zones) LOOP
    IF item->>'id' IS NULL OR trim(item->>'name') = '' THEN
      RAISE EXCEPTION 'Zone snapshot contains a missing ID or name';
    END IF;
    IF item->'geometry'->>'type' NOT IN ('Polygon', 'MultiPolygon') THEN
      RAISE EXCEPTION 'Zone snapshot contains an unsupported geometry';
    END IF;
    shape := ST_Multi(ST_SetSRID(ST_GeomFromGeoJSON(item->'geometry'),4326));
    IF ST_NDims(shape) <> 2 OR ST_IsEmpty(shape) OR NOT ST_IsValid(shape) OR ST_NPoints(shape) > 10000 THEN
      RAISE EXCEPTION 'Invalid boundary in zone snapshot: %', ST_IsValidReason(shape);
    END IF;
    IF ST_XMin(shape) < -180 OR ST_XMax(shape) > 180 OR ST_YMin(shape) < -90 OR ST_YMax(shape) > 90 THEN
      RAISE EXCEPTION 'Zone snapshot coordinates are out of range';
    END IF;
    IF coalesce(item->>'operator_account_id', 'default-operator-account') !~ '^[a-z][a-z0-9.-]{1,62}$' THEN RAISE EXCEPTION 'Invalid operator account ID in zone snapshot'; END IF;
    IF coalesce(item->>'zone_type', 'residential') NOT IN ('residential', 'commercial') THEN RAISE EXCEPTION 'Invalid zone type in zone snapshot'; END IF;
    IF coalesce(item->>'access_scope', CASE WHEN coalesce(item->>'operator_account_id', 'default-operator-account') = 'default-operator-account' THEN 'platform_shared' ELSE 'operator' END) NOT IN ('operator', 'platform_shared') THEN RAISE EXCEPTION 'Invalid access scope in zone snapshot'; END IF;
    INSERT INTO public.zones(id, name, description, operator_account_id, zone_type, access_scope, boundary, revision)
      VALUES ((item->>'id')::uuid, trim(item->>'name'), coalesce(item->>'description',''), coalesce(item->>'operator_account_id', 'default-operator-account'), coalesce(item->>'zone_type', 'residential'), coalesce(item->>'access_scope', CASE WHEN coalesce(item->>'operator_account_id', 'default-operator-account') = 'default-operator-account' THEN 'platform_shared' ELSE 'operator' END), shape, greatest(coalesce((item->>'revision')::integer,1),1))
      ON CONFLICT (id) DO UPDATE SET
        name = EXCLUDED.name,
        description = EXCLUDED.description,
        zone_type = EXCLUDED.zone_type,
        access_scope = EXCLUDED.access_scope,
        boundary = EXCLUDED.boundary,
        revision = EXCLUDED.revision,
        updated_at = now()
      WHERE public.zones.operator_account_id = EXCLUDED.operator_account_id;
    IF NOT FOUND THEN
      RAISE EXCEPTION 'Zone snapshot attempts to change ownership of an existing zone';
    END IF;
    imported := imported + 1;
  END LOOP;
  RETURN imported;
END $$;
GRANT USAGE ON SCHEMA api TO geo;
GRANT SELECT ON api.zones, public.zones TO geo;
GRANT DELETE ON public.zones TO geo;
GRANT EXECUTE ON FUNCTION api.save_zone(text,text,jsonb,uuid,integer,text,text,text), api.export_zones(text), api.import_zones(jsonb) TO geo;
