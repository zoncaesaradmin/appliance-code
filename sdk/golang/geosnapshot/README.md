# Geo snapshot SDK

`geosnapshot` is the shared producer/consumer contract for Geo-Zone snapshots.

Consumers provide an S3-compatible `ObjectStore`, then verify and decode one
snapshot with:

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
