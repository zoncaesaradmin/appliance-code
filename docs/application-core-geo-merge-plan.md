# Application Core and Geo merge

Day-one plan. Existing databases can be wiped. There is no upgrade or data-migration path.

## Agreed

- Do not add a profile. Add Geo’s capabilities to `application-core`.
- `application-core` capabilities become `base`, `commerce`, `channel-integrations`, `application-identity`, `application-auth`, `geo-spatial-store`, `geo-data-api`, `geo-basemap`, and `geo-zone-editor`.
- `/` stays the application login (`/app/login`). Employees still open `/geo/login` on the application hostname. Drop `geo.zonited.com`. The application certificate already covers `/geo`.
- One Postgres server, the PostGIS image, holds two databases: `controlplane` and `geodata`.
- Remove the `geo-postgres` server. Keep `geo-data-api` in `ace-app-geo`.
- Keep the host path `/data/zon/controlplane-database`. Remove `/data/zon/geo-postgres`.

## Target database

`platform-postgres` stays one StatefulSet in `ace-infra`. Its image becomes the pinned PostGIS image (`postgis/postgis:16-3.7`, packaged as `registry.local/postgis`). The official image creates only `POSTGRES_DB` on first start, so startup SQL must create the second database on every boot until it exists.

| Database | Owner role | Contents |
| --- | --- | --- |
| `controlplane` | `controlplane` (image superuser) | control plane, `identity_*`, `ordering_*` |
| `geodata` | `geo` (not a superuser) | `public.zones`, schema `api`, PostGIS |

`geo` must not be a superuser. A superuser ignores database permissions and could read `controlplane`. The server bootstrap, running as `controlplane`, creates the `geo` role, creates `geodata` owned by `geo`, and runs `CREATE EXTENSION postgis` and `CREATE EXTENSION pgcrypto` in `geodata`. The Geo migration then runs as `geo`. Move those two `CREATE EXTENSION` statements out of `files/geo-migrations.sql`, because PostGIS is not a trusted extension and `geo` cannot install it.

`geo-data-api` and its migrate init container keep a DSN secret, now aimed at `platform-postgres.ace-infra.svc.cluster.local:5432/geodata`. Generate that password next to the control-plane password and copy the secret into `ace-app-geo`, the same way `controlplane-database-connection` is copied into the app namespaces.

Profiles that do not include the Geo capabilities still run this server, with only the `controlplane` database. They do not get a `geodata` database or a `geo` role.

## Confirm before implementation

These three choices change the patch. The recommendations below are the ones to implement unless you say otherwise.

1. **The image change is global.** `platform-postgres` is the database for every profile, not only `application-core`. Switching it to PostGIS means `core`, storage, and inference also run that image. They will not gain Geo capabilities or the `geodata` database. Recommendation: do this. One database image, one startup path. The Alpine `postgres:16.15-alpine3.24` image leaves the bundle.

2. **The process user changes from 70 to 999.** The Alpine image’s `postgres` user is uid 70, which is what `platform-postgres` and `/data/zon/controlplane-database` use today. The pinned PostGIS image is Debian-based and its `postgres` user is uid 999, which is what `geo-postgres` uses today. Recommendation: run `platform-postgres` as uid/gid 999 and prepare the existing host path as 999. Wipe that directory on the next install. Do not rebuild PostGIS onto Alpine just to keep uid 70.

3. **Remove the `geo-zone` profile.** Leaving it means a second install mode whose `/` still opens `/geo/login`. Recommendation: delete the catalog entry, the UI landing policy, and the install examples. Geo remains the four capabilities on `application-core`. Keep the `geo-stack` pack name for the Geo runtime artifacts (API image, chart, basemap). The PostGIS image itself moves to the foundation pack, because every profile’s database server uses it.

Also fixed by this plan, not separate decisions:

- Raise the server volume from 4Gi to 24Gi on `/data/zon/controlplane-database`. Geo’s volume is 20Gi today and the control-plane volume is 4Gi.
- Raise the server memory to Geo’s current request/limit (256Mi / 1Gi). The control-plane limit of 384Mi is too small for this image.
- A factory reset of `/data/zon/controlplane-database` removes both databases. The separate Geo data-loss flag and `/data/zon/geo-postgres` wipe go away.
- Backup must dump `controlplane` and `geodata`. Today it dumps only `POSTGRES_DB`.

## Changes

### appliance-code

- `metadata-bundle/base/profiles/catalog.yaml`: add the four Geo capabilities to `application-core`. Delete `geo-zone` if confirmed.
- `metadata-bundle/base/packages/catalog.yaml`: foundation notes that its database image is PostGIS. `geo-stack` keeps the four Geo capabilities and no longer owns the database server.
- `deploy/charts/appliance-control-plane/values.yaml`: `database.postgres.local.image.repository` becomes `registry.local/postgis`. Volume 24Gi. Memory 256Mi / 1Gi. Remove `geo.postgres` server settings. Keep Geo database name `geodata`, user `geo`, and the credentials secret name.
- `templates/postgres.yaml`: image, uid/gid 999, startup reconcile that creates `geodata` and extensions only when Geo is enabled, and a NetworkPolicy ingress from `geo-data-api` in `ace-app-geo`.
- `templates/geo.yaml`: delete the `geo-postgres` Service, StatefulSet, PV, and PVC. Point the DSN and the migrate init container at `platform-postgres`. The init container still needs a client image with `psql`; use the same PostGIS image.
- `files/geo-migrations.sql` and the embedded copy under `services/controlplane/internal/geodata/`: drop the two `CREATE EXTENSION` statements after the server bootstrap owns them. Keep the two files byte-identical.
- `services/controlplane-ui/src/lib/workspace.ts`: delete the `geo-zone` landing policy if the profile is removed. `application-core` already lands on `/app/login`. `/geo` and `/geo/login` stay direct routes.
- Chart tests, workspace tests, and `docs/appliance-profiles-v1.md`, `docs/geo-zone-appliance-plan.md`, `docs/ui-workspace-routing-plan.md`.

### appliance-ctl

- `internal/productconfig/productconfig.go`: write `registry.local/postgis` into `database.postgres.local.image` instead of `registry.local/postgres`. Stop writing a second image under `geo.postgres`. `geo.enabled` stays capability-driven from `geo-spatial-store`.
- `internal/install/source.go`: require the PostGIS image for every install that runs local Postgres, not only for a Geo profile. Delete the separate plain-Postgres reference check once that artifact is gone.
- `internal/hostdirs/hostdirs.go`: database directory owner becomes 999. Remove `GeoPostgresDataDir` and `GeoPostgresDirOwnerUID`.
- `internal/install/install.go` and `internal/upgrade/upgrade.go`: stop preparing `/data/zon/geo-postgres`. Update the snapshot error text; the check already keys off Geo being enabled, not the string `geo-zone`.
- `internal/helm`: copy the `geodata` DSN secret into `ace-app-geo` when Geo is enabled.
- `internal/recoveryset/postgres_kubernetes.go`: accept `registry.local/postgis@sha256:…`, and dump both databases when `geodata` exists.
- `internal/teardown`: one database directory wipe. Remove the Geo directory preserve/wipe split.
- `internal/releasebundle/assemble.go`: classify the PostGIS image as foundation, not `geo-stack`. Replace the `registry.local/postgres@sha256` bundle contract with `registry.local/postgis@sha256`. `geo-stack` still requires the Geo runtime image and chart, and no longer requires its own database image.

### appliance-release

- `deps/postgresql`: remove this seed, or stop calling it from bundle assembly, once nothing consumes the Alpine image.
- `deps/postgis`: unchanged pin. It becomes the only database-server image. Offline seed and online pull stay the shared path.
- `scripts/build-full-bundle.sh`: export one database image, `registry.local/postgis`. `application-core` publish sets include `foundation`, `app-stack`, and `geo-stack`.
- Release-input flags and `validate-release-artifacts.py`: one PostGIS reference. Retire `--postgres-image` / `registry.local/postgres:bundled`.
- `.agents/skills/release/references/config*.yaml` and `docs/offline-build-deps.md`: `application-core` needs `foundation,app-stack,geo-stack`. Remove `geo-zone` profile examples if the profile is removed.

## Unchanged

- Namespaces `ace-system`, `ace-app-core`, `ace-apps`, and `ace-app-geo`.
- Two logins. Application users stay mobile OTP. Geo employees stay local username/password with `geo.read` and `geo.write`.
- `identity_zones` in `controlplane` and `public.zones` in `geodata` stay different tables.
- Geo snapshot object storage, basemap, and the `/api/v1/geo/*` proxy.
- Host path string `/data/zon/controlplane-database`.

## Before the first install of this build

Wipe `/data/zon/controlplane-database` and `/data/zon/geo-postgres` on the target. The old directory was created by the Alpine image as uid 70. The new server will refuse to start if that data directory is still present and owned by the wrong user, and a fresh install already refuses to adopt an existing `PG_VERSION`.

Publish with `foundation,app-stack,geo-stack` and install `appliance_profile: application-core`.
