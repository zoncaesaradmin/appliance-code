# Offering service composition

The offering executable owns the database pool, retry loop, server shutdown
and schema readiness gate. Its foundation and commerce components initialize
owned storage synchronously in dependency order. Initialization is idempotent.
The public platform routes and capability prerequisites are checked against
OpenAPI with `make api-contract`.

Ship product mini-apps as [standalone Zonapps](../../../docs/application-module-authoring.md).
The offering service continues to own catalog and participation. The signed
Monthly Bills selection enables a dedicated private context listener for
provider access and the active member roster.

Generic commerce remains a supported component. `OFFERING_SVC_COMMERCE_ENABLED`
selects it explicitly in deployment; an unset flag preserves raw-launch behavior.
False omits its routes, stores, Geo/customer dependencies and schema initialization.

Operator overview uses two foundation SELECTs with at most six returned rows and
one provider-owner count call. On a 257-pending-request fixture, scanning the old
queue took three pages, 517 SELECTs, 257 provider lookups and 119,121 response bytes;
overview took two SELECTs, one count call and 2,232 bytes. Detail/history pages keep
the existing 100-row bound and per-page provider enrichment. A broad provider batch
API is deferred because overview no longer performs that enrichment. No persistent
permission cache is introduced. Informational recent requests omit provider names
and actions; mutation/detail endpoints continue to resolve authoritative access.
