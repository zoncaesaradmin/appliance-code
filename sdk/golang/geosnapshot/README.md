# Geo snapshot SDK

`geosnapshot` is the shared producer/consumer contract for Geo-Zone snapshots.

Consumers provide an `ObjectStore`. That store may be S3-compatible or the
local `DirStore`. S3 keeps objects under a prefix such as `geo/zones`. Local
disk uses an empty prefix, so each snapshot ID is a directory under the store
root:

```
/data/zon/geo/snapshots/current.json
/data/zon/geo/snapshots/<snapshot-id>/manifest.json
/data/zon/geo/snapshots/<snapshot-id>/zones.geojson.gz
```

Verify and decode one snapshot with:

```go
snapshot, err := geosnapshot.Read(ctx, objectStore, "geo/zones")
if err != nil {
	return err
}
result, err := geosnapshot.Load(ctx, geosnapshot.PostgresLoader{DB: db}, snapshot)
if err != nil {
	return err
}
_ = result
```

Use `ReadByID(ctx, store, prefix, id)` to verify a specific saved copy without
following `current.json`. `WriteForAccount` records the exporting account in
the manifest. Account-scoped callers check ownership before applying a
replacement, including when the snapshot is empty.

`Read` follows `current.json`, verifies the manifest and SHA-256 digest, limits
the decompressed payload, and parses stable zone IDs plus GeoJSON geometry.
Each exported feature carries its persisted `center` GeoJSON Point together
with `center_latitude` and `center_longitude`. Older schema-v1 snapshots that
predate enrichment remain readable; when any center field is present, all
three must be present and consistent. The center is derived data, so imports
recompute it from the authoritative boundary rather than trusting snapshot
coordinates.

`PostgresLoader` calls the canonical `api.import_zones(jsonb)` function, which
reconciles represented operator-owned zones atomically. Platform-shared zones
visible in an operator export are preserved and never deleted as a side effect
of restoring that operator account's snapshot.
