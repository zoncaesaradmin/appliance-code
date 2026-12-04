CREATE TABLE IF NOT EXISTS offering_schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now());

CREATE TABLE IF NOT EXISTS offering_providers (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000), active boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now()
);
-- Provider master data is owned by provider-svc. This table is only an opaque
-- reference cache kept in the offering database so offerings and orders can
-- enforce local referential integrity without reading the provider database.
CREATE TABLE IF NOT EXISTS offering_provider_refs (
    provider_id text PRIMARY KEY CHECK (provider_id ~ '^[0-9a-f]{32}$'),
    active boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO offering_provider_refs(provider_id, active)
SELECT id, active FROM offering_providers
ON CONFLICT (provider_id) DO UPDATE SET active = EXCLUDED.active;
CREATE TABLE IF NOT EXISTS offering_offerings (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id), name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 2000), price_minor bigint NOT NULL CHECK (price_minor >= 0), currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'), active boolean NOT NULL DEFAULT true, status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')), version bigint NOT NULL DEFAULT 1, capabilities jsonb NOT NULL DEFAULT '[]'::jsonb, availability jsonb NOT NULL DEFAULT '{}'::jsonb, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE offering_offerings ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'draft';
ALTER TABLE offering_offerings ADD COLUMN IF NOT EXISTS version bigint NOT NULL DEFAULT 1;
ALTER TABLE offering_offerings ADD COLUMN IF NOT EXISTS capabilities jsonb NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE offering_offerings ADD COLUMN IF NOT EXISTS availability jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE offering_offerings ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE offering_offerings DROP CONSTRAINT IF EXISTS offering_offerings_provider_id_fkey;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'offering_offerings_provider_id_fkey') THEN
        ALTER TABLE offering_offerings ADD CONSTRAINT offering_offerings_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES offering_provider_refs(provider_id);
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS offering_provider_memberships (
    provider_id text NOT NULL REFERENCES offering_providers(id) ON DELETE CASCADE, user_id text NOT NULL CHECK (user_id ~ '^[0-9a-f]{32}$'), role text NOT NULL CHECK (role IN ('manager','operator')), active boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (provider_id, user_id)
);
CREATE TABLE IF NOT EXISTS offering_zonity_coverage (
    offering_id text NOT NULL REFERENCES offering_offerings(id) ON DELETE CASCADE, geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'), PRIMARY KEY (offering_id, geo_zone_id)
);
CREATE TABLE IF NOT EXISTS offering_orders (
    id text PRIMARY KEY CHECK (id ~ '^[0-9a-f]{32}$'), user_id text NOT NULL CHECK (user_id ~ '^[0-9a-f]{32}$'), provider_id text NOT NULL REFERENCES offering_provider_refs(provider_id), geo_zone_id text NOT NULL CHECK (geo_zone_id ~ '^[A-Za-z0-9_-]{2,128}$'), channel_id text NOT NULL CHECK (channel_id ~ '^[A-Za-z0-9._:-]{2,128}$'), conversation_id text CHECK (conversation_id IS NULL OR conversation_id ~ '^[A-Za-z0-9._:-]{2,256}$'), correlation_id text NOT NULL CHECK (correlation_id ~ '^[A-Za-z0-9._:-]{2,128}$'), status text NOT NULL CHECK (status IN ('submitted','acknowledged','accepted','declined','fulfilled','cancelled')), currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'), total_minor bigint NOT NULL CHECK (total_minor >= 0), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE offering_orders DROP CONSTRAINT IF EXISTS offering_orders_provider_id_fkey;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'offering_orders_provider_id_fkey') THEN
        ALTER TABLE offering_orders ADD CONSTRAINT offering_orders_provider_id_fkey FOREIGN KEY (provider_id) REFERENCES offering_provider_refs(provider_id);
    END IF;
END $$;
CREATE TABLE IF NOT EXISTS offering_order_lines (
    order_id text NOT NULL REFERENCES offering_orders(id) ON DELETE CASCADE, line_number integer NOT NULL CHECK (line_number > 0), offering_id text NOT NULL REFERENCES offering_offerings(id), offering_name text NOT NULL, unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0), quantity integer NOT NULL CHECK (quantity BETWEEN 1 AND 1000), line_total_minor bigint NOT NULL CHECK (line_total_minor >= 0), PRIMARY KEY (order_id, line_number)
);
CREATE TABLE IF NOT EXISTS offering_idempotency_keys (
    user_id text NOT NULL CHECK (user_id ~ '^[0-9a-f]{32}$'), request_key text NOT NULL CHECK (request_key ~ '^[A-Za-z0-9._:-]{8,128}$'), request_hash bytea NOT NULL, order_id text REFERENCES offering_orders(id), created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY (user_id, request_key)
);
CREATE INDEX IF NOT EXISTS offering_zonity_coverage_geo_zone_idx ON offering_zonity_coverage (geo_zone_id, offering_id);
CREATE INDEX IF NOT EXISTS offering_orders_user_idx ON offering_orders (user_id, created_at DESC);
