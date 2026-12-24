import { createHash, randomUUID } from "node:crypto";
import { gzipSync } from "node:zlib";

const base = "/api/v1/geo";
const prefix = "simulated/geo/";
const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/;
const snapshotID = /^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{16}$/;

export function validPosition(point) {
  return Array.isArray(point) && point.length === 2 && Number.isFinite(point[0]) && Number.isFinite(point[1]) &&
    Math.abs(point[0]) <= 180 && Math.abs(point[1]) <= 90;
}

function validRing(ring) {
  return Array.isArray(ring) && ring.length >= 4 && ring.every(validPosition) &&
    ring[0][0] === ring.at(-1)[0] && ring[0][1] === ring.at(-1)[1] &&
    new Set(ring.slice(0, -1).map(point => point.join(","))).size >= 3;
}

function polygonsOf({ type, coordinates } = {}) {
  return type === "Polygon" ? [coordinates] : type === "MultiPolygon" ? coordinates : null;
}

function contains(ring, [x, y]) {
  let inside = false;
  for (let i = 1; i < ring.length; i++) {
    const [x1, y1] = ring[i - 1];
    const [x2, y2] = ring[i];
    if ((y1 > y) !== (y2 > y) && x < (x2 - x1) * (y - y1) / (y2 - y1) + x1) inside = !inside;
  }
  return inside;
}

const radians = degrees => degrees * Math.PI / 180;
const metersPerDegree = 111_195;

function distanceKm([x, y], [longitude, latitude]) {
  return Math.hypot((longitude - x) * Math.cos(radians((y + latitude) / 2)), latitude - y) * metersPerDegree / 1000;
}

function describeGeometry(geometry) {
  const polygons = polygonsOf(geometry ?? undefined);
  if (!Array.isArray(polygons) || !polygons.length ||
      !polygons.every(polygon => Array.isArray(polygon) && polygon.length && polygon.every(validRing))) return;
  const points = polygons.flat(1).flat(1);
  if (points.length > 10_000) return;
  const center = [0, 1].map(axis => {
    const values = points.map(point => point[axis]);
    return (Math.min(...values) + Math.max(...values)) / 2;
  });
  const longitudeScale = Math.cos(radians(center[1])) * metersPerDegree;
  let area = 0;
  let perimeter = 0;
  for (const polygon of polygons) {
    for (const [index, ring] of polygon.entries()) {
      let ringArea = 0;
      const [originX, originY] = ring[0];
      for (let i = 1; i < ring.length; i++) {
        const [x1, y1] = ring[i - 1];
        const [x2, y2] = ring[i];
        ringArea += (x1 - originX) * (y2 - originY) - (x2 - originX) * (y1 - originY);
        perimeter += distanceKm(ring[i - 1], ring[i]) * 1000;
      }
      area += Math.abs(ringArea / 2) * (index ? -1 : 1);
    }
  }
  if (area <= 0) return;
  const point = { type: "Point", coordinates: center };
  return { center: point, centroid: point, representative_point: point, center_longitude: center[0],
    center_latitude: center[1], area_sq_m: Math.round(area * metersPerDegree * longitudeScale), perimeter_m: Math.round(perimeter) };
}

export function geoScenario(account) {
  const seedGeometry = { type: "Polygon", coordinates: [[[77.590, 12.968], [77.599, 12.968], [77.599, 12.976],
    [77.590, 12.976], [77.590, 12.968]]] };
  const seededAt = "2026-01-01T00:00:00Z";
  const zones = new Map();
  const snapshots = new Map();
  const seeded = { id: "6bc54559-a7bd-49cc-aeb5-e2790a8ad931", name: "Cedar Grove", description: "Local onboarding fixture",
    revision: 1, created_at: seededAt, updated_at: seededAt, geometry: seedGeometry, ...describeGeometry(seedGeometry),
    operator_account_id: account, zone_type: "residential", access_scope: "platform_shared" };
  zones.set(seeded.id, seeded);

  function rows() {
    return [...zones.values()].sort((a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id));
  }

  function nearby(position, radius) {
    return rows().map(zone => ({
      id: zone.id, name: zone.name, operator_account_id: zone.operator_account_id, zone_type: zone.zone_type,
      access_scope: zone.access_scope, latitude: zone.center_latitude, longitude: zone.center_longitude,
      distance_km: distanceKm(position, zone.center.coordinates),
      inside_boundary: polygonsOf(zone.geometry).some(([outer, ...holes]) =>
        contains(outer, position) && !holes.some(hole => contains(hole, position))),
    })).filter(row => row.inside_boundary || row.distance_km <= radius)
      .sort((a, b) => Number(b.inside_boundary) - Number(a.inside_boundary) || a.distance_km - b.distance_km);
  }

  function save({ input, text, reply }) {
    const { p_id: id, p_revision: revision, p_geometry: geometry } = input;
    const name = typeof input.p_name === "string" ? input.p_name.trim() : "";
    const description = input.p_description ?? "";
    const zone_type = input.p_zone_type || "residential";
    const access_scope = input.p_access_scope || "platform_shared";
    const previous = id == null ? undefined : zones.get(id);
    if ((id == null) !== (revision == null) || (id != null && (!uuid.test(id) || !previous || revision !== previous.revision))) {
      return text(400, "The zone changed. Reopen it before saving.");
    }
    const metrics = describeGeometry(geometry);
    if (!name || name.length > 160 || typeof description !== "string" || description.length > 2000 || !metrics ||
        !["residential", "commercial"].includes(zone_type) || !["operator", "platform_shared"].includes(access_scope)) {
      return text(400, "A name and valid polygon boundary are required.");
    }
    const updated_at = new Date().toISOString();
    const zoneID = id ?? randomUUID();
    zones.set(zoneID, { id: zoneID, name, description, geometry, ...metrics, revision: (previous?.revision ?? 0) + 1,
      created_at: previous?.created_at ?? updated_at, updated_at, zone_type, access_scope, operator_account_id: account });
    return reply(200, zoneID);
  }

  function exportSnapshot({ reply }) {
    const exportedAt = new Date().toISOString();
    const id = exportedAt.replace(/[-:]/g, "").replace(/\.\d{3}Z$/, "Z") + "-" + randomUUID().replaceAll("-", "").slice(0, 16);
    const exported = JSON.stringify(rows());
    const manifest = { schemaVersion: 1, snapshotId: id, exportedAt, zoneCount: zones.size, operatorAccountId: account,
      contentKey: prefix + id + ".json.gz", manifestKey: prefix + id + ".manifest.json", currentKey: prefix + "current.json",
      contentSha256: createHash("sha256").update(exported).digest("hex"),
      contentBytes: Buffer.byteLength(exported), compressedBytes: gzipSync(exported).length };
    snapshots.set(id, { manifest, exported });
    return reply(201, manifest);
  }

  function snapshotAction({ id, method, text, reply }) {
    if (!snapshotID.test(id)) return text(400, "Invalid snapshot ID.");
    const copy = snapshots.get(id);
    if (!copy) return text(404, "Snapshot not found.");
    if (method === "DELETE") {
      snapshots.delete(id);
      return reply(204);
    }
    const restored = JSON.parse(copy.exported);
    zones.clear();
    for (const zone of restored) zones.set(zone.id, zone);
    return reply(200, { snapshotId: id, zoneCount: zones.size });
  }

  return { zones, nearby, routes: [
    ["GET", base + "/zones", "geo.read", ({ reply }) => reply(200, rows())],
    ["GET", base + "/zones/search", "geo.read", ({ query, reply, text }) => {
      const term = (query.get("q") ?? "").trim().toLowerCase();
      const limit = Number(query.get("limit") ?? 25);
      const offset = Number(query.get("offset") ?? 0);
      if (Buffer.byteLength(term) > 120 || !Number.isInteger(limit) || limit < 1 || limit > 100 ||
          !Number.isSafeInteger(offset) || offset < 0) return text(400, "Invalid search options.");
      const matches = rows().filter(zone => [zone.id, zone.name, zone.description].some(value => value.toLowerCase().includes(term)));
      return reply(200, { zones: matches.slice(offset, offset + limit), total: matches.length, limit, offset });
    }],
    ["POST", base + "/editor/rpc/save_zone", "geo.write", save],
    ["DELETE", base + "/zones/{id}", "geo.write", ({ id, text, reply }) => {
      if (!uuid.test(id)) return text(400, "Invalid zone ID.");
      return zones.delete(id) ? reply(204) : text(404, "Zone not found.");
    }],
    ["GET", base + "/snapshots", "geo.read", ({ reply }) => reply(200, {
      prefix, snapshots: [...snapshots.values()].reverse().map(copy => copy.manifest),
    })],
    ["POST", base + "/snapshots/export", "geo.write", exportSnapshot],
    ["DELETE", base + "/snapshots/{id}", "geo.write", snapshotAction],
    ["POST", base + "/snapshots/{id}/load", "geo.write", snapshotAction],
  ] };
}
