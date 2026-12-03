export const registryMapDefaultCenter = [77.5946, 12.9716];

function validCoordinatePair(value) {
  return Array.isArray(value) && value.length >= 2 && Number.isFinite(Number(value[0])) && Number.isFinite(Number(value[1]));
}

function finiteCoordinate(value) {
  if (value === null || value === undefined || value === "") return null;
  const numeric = Number(value);
  return Number.isFinite(numeric) ? numeric : null;
}

export function zoneCenterCoordinates(zone) {
  const longitude = finiteCoordinate(zone?.center_longitude);
  const latitude = finiteCoordinate(zone?.center_latitude);
  if (longitude !== null && latitude !== null) return [longitude, latitude];
  for (const candidate of [zone?.center, zone?.centroid, zone?.representative_point]) {
    if (candidate?.type === "Point" && validCoordinatePair(candidate.coordinates)) {
      return [Number(candidate.coordinates[0]), Number(candidate.coordinates[1])];
    }
  }
  return null;
}

export function zoneFeatureCollection(zones) {
  const features = [];
  for (const zone of Array.isArray(zones) ? zones : []) {
    if (!zone?.id || !["Polygon", "MultiPolygon"].includes(zone.geometry?.type)) continue;
    const center = zoneCenterCoordinates(zone);
    features.push({
      type: "Feature",
      id: zone.id,
      geometry: zone.geometry,
      properties: {
        zoneID: zone.id,
        name: zone.name || "Unnamed microzone",
        zoneType: zone.zone_type || "residential",
        tenantId: zone.tenant_id || "default-tenant",
        accessScope: zone.access_scope || "tenant",
        centerLongitude: center?.[0] ?? null,
        centerLatitude: center?.[1] ?? null,
      },
    });
  }
  return { type: "FeatureCollection", features };
}

export function featureCollectionBounds(collection) {
  let west = Infinity;
  let south = Infinity;
  let east = -Infinity;
  let north = -Infinity;
  function visit(value) {
    if (validCoordinatePair(value) && typeof value[0] !== "object" && typeof value[1] !== "object") {
      const longitude = Number(value[0]);
      const latitude = Number(value[1]);
      west = Math.min(west, longitude);
      south = Math.min(south, latitude);
      east = Math.max(east, longitude);
      north = Math.max(north, latitude);
      return;
    }
    if (Array.isArray(value)) value.forEach(visit);
  }
  for (const feature of collection?.features || []) visit(feature.geometry?.coordinates);
  return Number.isFinite(west) ? [[west, south], [east, north]] : null;
}

export function formatCenterCoordinates(properties) {
  const latitude = finiteCoordinate(properties?.centerLatitude);
  const longitude = finiteCoordinate(properties?.centerLongitude);
  return latitude !== null && longitude !== null
    ? `${latitude.toFixed(6)}, ${longitude.toFixed(6)}`
    : "Coordinates unavailable";
}
