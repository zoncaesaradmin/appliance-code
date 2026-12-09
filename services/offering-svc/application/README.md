# Compiled application composition

The executable owns the database pool, retry loop, server shutdown and schema
readiness gate. Components initialize their own storage synchronously, in declared
dependency order. Initialization must be idempotent; components must not start
hidden goroutines or write another owner's tables. HTTP-only constructors assume
their caller owns persistence initialization. Production `composeRuntime` binds
the foundation and commerce schema hooks before serving.

To add an application:

1. Supply its catalog slug and compiled descriptor, including implemented
   audiences, explicit dependencies, and `/api/<audience>/v1/applications/<slug>/`
   route prefixes. Construct handlers from narrow provider, identity and
   participation/approval contracts, without another owner's repository or pool.
2. Add its constructor to the compiled composition. Use the same descriptors for
   the initial foundation module registry and validated runtime mounts. Reject
   missing dependencies, duplicate identities, route collisions, missing hooks,
   unknown catalog slugs and declared audiences without mounted routes before
   serving. A catalog definition or enabled catalog entry never loads code.
3. Implement idempotent schema initialization and readiness for owned storage.
   Authorize the actor, audience, account and record on every operation. Decide
   audit, mutation effects, conflict versions and idempotency from actual operation
   requirements; do not assume orders, prices, payments, coverage or a universal
   lifecycle. Return standard problem responses and bound collection reads.
4. Register only implemented UI audience entries and declared OpenAPI ownership.
   `GOWORK=off go run ./cmd/module-manifest` from the service directory exports the
   production components and catalog slugs for cross-language verification.
5. Test complete mounting, initialization/retry, readiness failure, independent
   storage, account/audience denial, errors, and mutation retry/conflict behavior
   where applicable. The test-only `synthetic-notes` fixture in
   `internal/httpapi/composition_integration_test.go` exercises non-commercial
   mounting and isolated Postgres storage. It binds a notes implementation to the
   existing `common-fund` definition only inside the fixture, wires that registry
   into the real foundation store, and checks operator/provider HTTP catalogs for
   runnable versus definition-only entries. No production application is added.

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

New application implementation packages belong under
`internal/applications/<slug>/`; keep each handler, repository and owned schema
there. Executable boundary guards cover foundation/commerce ownership and exclude
application persistence/transports from the composition runtime. A recursive guard
also checks production Go/SQL files below each application, including nested
packages: imports of sibling application implementations or commerce are rejected,
as are references to known foundation/commerce table identifiers. Own-package,
foundation-contract and owner-client imports remain allowed. Temporary nested
fixtures exercise both permitted and forbidden cases even before any production
application exists. This is a lexical check, not a SQL parser; dynamic SQL and
unknown tables require owner SQL/isolation tests. Keep the known-table inventory
aligned with foundation/commerce schema changes; application-specific tests cover
additional owners and their concrete schemas.

Deployment uses the stable `/api/provider/v1/applications/` and
`/api/customer/v1/applications/` ingress prefixes with their cookie audience
bridges. This path depends on foundation plus provider/identity/auth prerequisites,
not commerce or Geo. Authentication supplies trusted account/actor/channel metadata
and empty roles/scopes; application handlers still authorize domain records. A
catalog entry does not add code, ingress, permissions or a runnable module.
