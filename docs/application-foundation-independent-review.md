# Independent application foundation review

Date: 2026-12-08. Scope: the uncommitted foundation changes across appliance-code,
appliance-ctl and appliance-release, using the agreed fresh-install baseline.
This review traced actual consumers and runtime contracts independently of the
earlier completion ledger. Passing mocked UI or chart-render tests was not treated
as evidence that the deployed request path works.

## Findings and disposition

| Priority | Finding | Disposition and regression evidence |
| --- | --- | --- |
| P1 | Staff clients called deleted `/members` routes while handlers/OpenAPI expose `/users`; client tests repeated the wrong URL. | Canonical `/users` adapter and generated-path constraints; real provider HTTP route tests and corrected client tests. |
| P1 | A delayed 401/refresh could replay user A's mutation with user B's credentials or restore credentials after logout. | One session-generation-guarded refresh implementation for the broad and scoped clients; shared concurrent refresh and cancellation/replay tests. |
| P1 | Customer ForwardAuth depended on a request body that the pinned ingress does not forward. | Authentication remains bodyless. Discovery/order handlers pass their actual decoded target to identity's private customer-access API; history keeps owner-scoped reads. Tests model a bodyless auth GET and admission denial before storage. |
| P1 | Provider-core's default event OTP producer had no delivery consumer in the profile. | Provider management declares the existing channel-integration dependency and provider-core includes it; catalog/pack/profile tests verify the complete composition. Explicit local-code bootstrap remains available. |
| P1 | The sole provider administrator could demote themselves; two administrators could concurrently demote themselves and leave none. | Provider-first transaction locking, last-administrator guard and typed 409; PostgreSQL tests reproduced both failures before the fix and verify atomic rejection/concurrency afterward. |
| P2 | Profile PATCH could deactivate the whole provider, immediately hiding it and denying all staff without a supported recovery operation. | Profile input is limited to business name/description. Lifecycle status remains an authoritative read-only projection; unsupported `active` input returns 400. No new suspension/recovery product was invented. |
| P2 | Valid multi-provider membership led to a permanent “choose a provider” message without a selection control. | Explicit scoped selection and recovery; the backend resolves the selected provider's role. No implicit first-provider choice. |
| P2 | Foundation operator authorization accepted a missing account scope as unrestricted provider access. | Missing operator scope fails closed before directory lookup; a real foundation regression reproduced the prior success. The existing CP membership gate remains required too. |
| P2 | Currency and transport-identifier validation accepted values rejected by SQL constraints, turning malformed input into a service error. | Validation matches the schema; PostgreSQL regressions verify typed invalid input and no committed order/reservation. |
| P3 | OpenAPI principal patterns rejected valid UUID principals and catalog slug patterns differed from module validation. | Wire schemas match the accepted principal IDs and bounded slug semantics; generated types remain checked against the source contract. |

The ingress finding is tied to shipped inputs, not current upstream documentation:
[the pinned K3s manifest](https://raw.githubusercontent.com/k3s-io/k3s/v1.30.4%2Bk3s1/manifests/traefik.yaml)
selects Traefik 2.10.7, whose
[ForwardAuth implementation](https://raw.githubusercontent.com/traefik/traefik/v2.10.7/pkg/middlewares/auth/forward.go)
constructs a bodyless GET. No dependency pin was changed to repair the application.

## Simplifications applied

- Separate provider read authorization from transaction-bound mutation
  authorization. Remove the generic database-reader/write-boolean combination;
  writes acquire the provider lock before membership locks.
- Share guarded credential refresh between the appliance client and operator
  adapters instead of maintaining competing refresh/replay implementations.
- Remove order-store pass-through wrappers, duplicate offering normalization and
  the post-commit order reread. Return the committed snapshot already constructed
  in the transaction; retries/history still read the persisted snapshot.
- Remove NULL/empty-status compatibility fallbacks for the fresh schema, which
  already requires a valid non-null lifecycle status.
- Remove unused ambient actor context; operations receive the authenticated actor
  explicitly. Keep the authenticated operator scope and request correlation.
- Derive operator navigation from the same exact-route metadata as page dispatch;
  remove the duplicate path list and unused navigation flag.

The provider, offering foundation and commerce boundaries remain appropriate.
These fixes use the existing runtimes and fresh schemas. The review does not
introduce application behavior or a migration framework, and it does not execute
runtime hot fixes or destructive installation.

Provider-core now selects the existing channel-integration service, so its install
configuration must supply the existing channel runtime-file input. The default
event delivery mode needs a configured platform delivery channel. Explicit local
OTP mode retains local code delivery; it does not require a WhatsApp send.

## Follow-up opportunity

`ServiceLogDirs` and `ApplicationLogDirs` still form two inventories that lifecycle
callers combine. They currently agree and are covered by the preparation/diagnostic
tests. A later small refactor can use one inventory and named service selection,
avoiding additional positional booleans as services grow. This is a maintainability
opportunity, not a remaining failure of the corrected workflows.

## Verification

Focused tests include real private PostgreSQL transactions with the race detector,
real provider HTTP handlers, identity/private-client authorization and dependency
failure tests, UI deferred-response/session/selection tests, generated contracts,
and supported profile/pack/chart composition. Repository-wide verification is run
after integration using `make verify`; no real build host, publish host, target
appliance, WhatsApp account or runtime configuration is modified by this review.

The final UI suite contains 204 tests across 36 files. Typecheck and generated
OpenAPI consistency checks pass. The real PostgreSQL integration target passes,
including last-administrator concurrency and malformed-input rollback checks.
