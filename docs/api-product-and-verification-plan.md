# API product and verification plan

Date: 2026-12-08.
Status: planned; implementation and completion evidence are pending.

This is the follow-on plan for the API-boundary and test/coverage reviews. It
extends the [application foundation](application-foundation.md) and
[E2E testing plan](e2e-testing-plan.md). It records work to be implemented; it is
not a claim that the proposed gates already exist.

Later deployment-policy decision: developer release commands keep full local
verification optional through `--verify-local`. The current
[consolidation plan](application-platform-consolidation-plan.md) and
[coverage policy](../scripts/coverage-policy.md) supersede this plan's original
required release-preflight proposal. Source qualification still uses the full
standalone API gate; installed health/API checks remain on by default.

## Outcome and scope

Treat the HTTP API as a supported product interface consumed independently by
the UI, automation, SDKs, other services, and future applications. UI navigation,
presentation, and component changes must not implicitly change API semantics.
An approved contract, executable conformance tests, authorization tests, real
persistence tests, and retained coverage evidence together define readiness.

Scope spans appliance-code, appliance-ctl, and appliance-release. Most work belongs
in appliance-code. Change sibling repositories only for actual client, artifact,
or verification dependencies. Preserve existing service/database ownership and
prefix routing. No additional gateway, service split, deployment split, generic
application framework, or global approval service is required.

The development baseline remains factory reset followed by fresh installation.
Do not build historical data migrations or legacy route aliases. Establish the
initial API baseline deliberately, then protect its evolution prospectively.
This work adds no water-can logic or other new application behavior. Preserve
current workflows while aligning their contracts and transport behavior.

## Evidence from the current implementation

| ID | Current state or gap | Consequence |
| --- | --- | --- |
| G01 | `docs/openapi/control-plane-v1.yaml` declares OpenAPI 3.1; UI types and some route templates already consume it. | Build on this contract rather than introducing an independent competing schema. |
| G02 | Shared OpenAPI errors declare Problem Details, while provider/offering handlers also return `{error: ...}` JSON and some plain HTTP errors. | Status, media type, machine codes, and client interpretation can drift. |
| G03 | Handlers, public proxy mappings, ingress rules, and client URLs have independently maintained parts. | A correct service test can miss a broken public route or audience boundary. |
| G04 | There is no required operation-to-scenario inventory or comprehensive wire conformance gate. | Documented operations and error branches can lack executable protection. |
| G05 | There is no enforced baseline compatibility comparison. | Required inputs, enums, fields, routes, security, or behavior can change inadvertently. |
| G06 | Provider, offering, identity, auth, and channel Makefiles do not consistently run tests with race detection. | Concurrency coverage depends on the particular command chosen. |
| G07 | Provider, offering, identity, and auth coverage targets rerun tests without producing profiles. Offering documents a toolchain/covdata workaround. | A green coverage stage is not evidence of measured coverage for these services. |
| G08 | `test-foundation-integration` exercises provider/offering against private PostgreSQL with `-race`, separately from root `verify`. | Normal verification can omit production SQL constraints and transaction behavior. |
| G09 | Root `verify` calls module build/lint/test targets, not module `verify`. UI `test` runs only Go tests; `ui-test` and `ui-openapi-check` are in the UI-specific `verify`. | Root verification does not guarantee React tests or generated-contract consistency ran. |
| G10 | The E2E module contains a scenario executable but no `_test.go` scenarios or `test-local` target. Control-plane `test-live` calls that missing target. | Building/testing the client is not execution of the live workflow. |
| G11 | Existing curl/live scenarios and installed client verification focus on older appliance administration APIs. | Bootstrap operator, provider/tools, participation/approvals, and customer admission lack one complete public-path scenario. |
| G12 | Coverage output is fragmented; root verification cleans module profiles afterward. | Coverage trends, gaps, and failed-run evidence are difficult to inspect or compare. |
| G13 | Go coverage for controlplane-ui measures its Go server; it does not measure React code. Chart tests and the E2E driver can report 0% without measuring product handlers. | An aggregate percentage can misrepresent protection. |
| G14 | PostgreSQL helper skips missing tools when called directly; the foundation root target checks tools first. | Required lanes must distinguish absent prerequisites, skipped tests, and executed tests. |
| G15 | Release warning classification can label `manifestValid=true` with empty `entriesFailed` as an ingress warning. | Even a successful verify result can receive a misleading warning; reporting needs positive/negative fixture tests. |

Inspect the current tree again during implementation; these observations are an
initial inventory, not a frozen assumption about later edits. No fresh coverage
percentages are asserted by this document.

## API product decisions

### Ownership, specification, and release baseline

1. Inventory every supported HTTP operation, including authentication/bootstrap,
   operator administration, Geo, provider profiles/staff/tools, offering foundation,
   existing commerce/customer operations, and private service interfaces. Identify
   protocol surfaces such as MCP, OCI, streaming, health, and third-party proxies
   separately; do not force their native protocols into ordinary JSON conventions.
2. Record each operation's stable `operationId`, owner, public/private exposure,
   method/path, audience, credentials, permissions, account/resource scope,
   capability prerequisites, limits, success/error schemas, and test scenarios.
   Machine-check fields derivable from OpenAPI; avoid a second handwritten route
   catalog. Use a small operation-keyed policy/test manifest only for information
   not naturally expressed in OpenAPI.
3. Organize OpenAPI sources by domain, with explicit private-service contracts.
   Compose a deterministic public bundle and internal bundles from one set of
   owned sources. Keep shared definitions small. Retain the existing generated
   consumer path until all consumers move together. No duplicated edited bundles.
4. Validate all references, unique operation IDs, security declarations, required
   fields, formats, examples, and supported OpenAPI 3.1 semantics. Mark read-only
   fields, optional versus nullable values, and unknown-field behavior explicitly.
5. Publish the approved specification, readable usage/authentication examples, and
   release/contract identity with the product release through the existing artifact
   path. Do not expose private APIs through public ingress or publish private keys,
   credentials, environment-specific URLs, or runtime configuration.

### Wire types and stable semantics

- Keep request/response DTOs explicit and separate from SQL models and UI view
  models. Generate transport types and narrow client/server bindings where useful;
  use compile-time checks and conformance tests for existing manual handlers.
  Do not require replacement of all handlers with generated implementations.
- Extend the current audience-scoped TypeScript adapters and Go SDKs rather than
  making UI code assemble URLs or infer policy. Preserve the shared session-refresh
  and cancellation implementation. Generation owns wire structure; domain modules
  own business validation, authorization, and transactions.
- Standardize owned JSON API failures on Problem Details with stable machine codes,
  bounded validation details, correct status/media type, and request correlation.
  Reuse existing primitives where possible. Never expose SQL, secrets, stack traces,
  or raw dependency bodies. UI logic must not parse human-readable error messages.
  Protocol-specific errors retain their protocol contract.
- Specify method/Allow behavior; 401 versus 403; malformed versus conflicting input;
  not-found disclosure policy; unavailable dependency behavior; request/body limits;
  JSON content types; empty arrays versus null; timestamps/time zones; opaque IDs;
  pagination/filter/sort/default limits; and query validation. Normalize existing
  inconsistencies with matched consumers, not a cosmetic rename of every field.
- Document catalog replacement as one atomic version-aware operation. Document
  approval versions, exact replay, terminal decisions and resubmission history;
  participation enablement remains separate from approval and operator suspension.
- Document idempotency only for operations requiring it: key scope/retention,
  normalized payload identity, identical retry, conflicting reuse, concurrency,
  rollback, and behavior after eligibility changes. Use the existing version
  convention consistently; avoid introducing competing body-version and ETag
  protocols for the same operation.
- Keep workflow semantics in the contract: profile completion needs no approval;
  provider channels remain removed; business tools are platform-supported provider
  preferences; provider participation approval remains offering-owned; authorized
  history remains distinct from admission of new actions.

### Authentication and authority

Specify appliance administrator, ordinary console user, operator staff, provider
staff, customer, and internal-service identities independently. Authentication does
not imply membership or permission. Hostnames select entry experiences and never
grant authority. Preserve supported explicit LAN/IP routes and current deployment
origin rules; this plan does not loosen origin or cookie security.

Every applicable operation must verify authoritative account/resource ownership,
active membership, role/action, and availability. Public callers cannot inject
trusted identity headers. Private endpoints require service credentials and remain
network-isolated. Document public-to-upstream path/header transformations and prove
them through the real boundary. Bodyless ForwardAuth authenticates the request;
the actual decoded customer target is admitted through identity's private API.

### API evolution

Approve an initial baseline only after discrepancies are resolved. Thereafter,
compare against a trusted, versioned local/release contract artifact. Reject missing
baseline evidence in required lanes; do not compare a candidate against itself.
Compare APIs independently from database-upgrade support.

Automate structural breaking-change checks: removals/renames, required-input
additions, narrowed validation, altered response types/nullability/media types,
security changes, and status/error changes. Review enum expansion from the
consumer's perspective; additions are not universally harmless. Semantic tests
cover changes schema diff cannot detect, including ordering, ownership, defaults,
idempotency, approvals, and availability. Intentional breaks require a recorded
version decision and coordinated consumers. Do not retain speculative aliases or
introduce parallel versions until a concrete version transition is needed.

## Required verification design

### Shared scenario and contract infrastructure

Use owner-local handler tests with narrow fakes, real PostgreSQL store tests, and
external HTTP workflow tests for different purposes. Share small fixture builders,
client operations, and lifecycle helpers where duplication exists. Do not create
a general test DSL or generate assertions from the implementation under test.

Track operation coverage by `operationId`: successful behavior, relevant rejection
cases, and concrete schema/status/media-type assertions. Missing scenarios fail the
required contract gate; deliberate exclusions name the owner and reason. Test the
gate itself with a deliberately invalid response, an undocumented operation, and
a missing scenario so false-green behavior is detected.

Run OpenAPI request/response validation against actual handlers and public-path
responses. Match gateway-produced and service-produced errors. Unknown methods,
malformed/trailing/oversized JSON, invalid identifiers/query values, pagination,
omitted required fields, unauthorized requests, forbidden scope, stale versions,
and dependency timeout/failure require observable assertions. Validate persisted
effects or their absence for mutations; HTTP 200 alone is not workflow evidence.

### Risk-based workflow scenarios

| Area | Required protection |
| --- | --- |
| Bootstrap and users | Account created before staff; bootstrap and ordinary account creation share invariants; admin credentials rejected at operator login; ordinary console users remain supported; valid operator staff can work in their account. |
| Auth/session boundaries | Wrong audience/cookie/token, forged trusted headers, origin checks, expired credentials, refresh/logout races, cancellation and account switching cannot replay stale mutations or restore stale permissions. |
| Operator catalog | All platform definitions visible; disabled defaults; atomic bulk replacement; unknown/duplicate entries and stale versions rejected; rejected batches leave no partial update. |
| Provider profile/staff | OTP identity is not a completed profile; profile creation assigns the operator deterministically under the single-account rule; no unnecessary profile approval; explicit multi-provider selection; readers cannot write; last-admin and concurrent demotion protections. |
| Offering participation | Operator-enabled catalog versus provider-enabled list; request, approve/reject, version conflict, exact replay, resubmission/history, explicit enable/disable, operator restriction, and stale/dependency-failure behavior. |
| Business tools | Platform catalog independent of operator offering settings; enabled-only list and full catalog; preference persistence, staff permissions, unknown tool and unavailable dependency behavior. |
| Customer/existing commerce | Actual target admission, account/zonity scope, ownership-isolated reads, discovery eligibility, order snapshots/idempotency/rollback/concurrent retry and history after disablement. Exercise existing generic commerce with fixtures, without adding water-can cases. |
| Internal clients | Service credential enforcement, no browser-credential forwarding, timeouts/cancellation, no redirect leaks, bounded bodies, correlation, typed errors, authoritative dependency failures fail closed. |
| Startup/composition | Production schemas initialize before readiness; required logger/config/dependencies; supported profiles select the necessary services; disabled capabilities do not expose their APIs. |
| Routing/entrypoints | Public-to-service prefix mappings, path parameters/query preservation, auth boundaries, host roots, explicit LAN/IP entry paths, provider PWA anonymous launch and audience-specific manifest/icon metadata. |
| Delivery | Local OTP/event fixtures exercise producer-to-consumer serialization and the HTTP delivery adapter; no real recipient or Meta call in automated local tests. Accepted adapter responses must not be reported as confirmed recipient delivery. |

Extend private PostgreSQL integration beyond provider/offering to identity,
authentication, and operator-account persistence where production behavior depends
on PostgreSQL. Use production DDL and isolated data, not SQLite as proof of
PostgreSQL behavior. Required lanes fail on missing tooling or skipped mandatory
tests. Direct developer commands may report a skip, but must never masquerade as
the required lane. Keep test servers and schemas private with bounded cleanup.

### E2E execution and release ownership

Repair or replace the broken `test-live` to `test-local` path and expose one
documented local API workflow target. Execute real service handlers/processes with
private PostgreSQL and test configuration; use local protocol fixtures for external
systems. Do not read personal runtime files, infer a runtime DB, or require K3s for
this source-tree lane. Use ephemeral ports, readiness deadlines, protected test
credentials/files, cleanup, and redacted retained diagnostics.

Keep reusable external scenario/client logic in appliance-code. Local runners own
process/bootstrap fixtures; appliance-release owns installed-appliance orchestration
through the supported public URL. Installed checks must exercise actual ingress,
audience isolation, operator catalog/provider/tools/approval/customer routes where
capabilities apply. Read-only checks are the default on retained-data targets;
stateful scenarios require explicit disposable fixtures and appropriate run authority.
Capability-disabled expectations are assertions, not silently skipped failures.

Do not embed large duplicate scenario scripts into release orchestration. Reuse a
versioned client artifact or another existing signed-product delivery mechanism;
trace any new artifact through producer, manifest, signature/digest verification,
consumer, and report. Selection must not depend on fetching private product source
or rebuilding the product from appliance-release.

### Coverage and race policy

- Make test/race/coverage behavior consistent across API modules, including auth,
  identity, provider, offering, and channel integration. Run fresh required suites
  with bounded timeouts; reserve repeated/shuffled race stress for concurrency risks
  and the extended lane. Avoid unnecessary duplicate full runs.
- Produce atomic Go coverage profiles for critical services, including the real
  integration paths. Use `-coverpkg` where cross-package execution must be measured.
  Combine only compatible profiles without double-counting; label suite/module,
  revision, toolchain, exclusions, and executed/skipped test counts.
- Replace the offering coverage workaround with a verified supported toolchain
  lane. A missing coverage tool is a prerequisite failure or explicitly reported
  local limitation; plain test execution cannot satisfy a coverage requirement.
- Retain raw profiles, per-package/function summaries, and browsable reports outside
  module clean paths. Evidence survives verification cleanup and contains no secrets
  or runtime databases. Record a real initial baseline before setting numeric gates.
- Adopt explicit modest floors per critical package and a regression ratchet; assess
  changed-code coverage where meaningful. Keep authorization/transaction/error
  branch scenarios mandatory regardless of percentage. Never hide new product
  packages from the denominator or lower a gate silently to make a build pass.
- Report React/TypeScript coverage separately using the existing UI test runner.
  Go UI-server coverage, chart conformance, and E2E-driver execution are separately
  labeled. Do not interpret the old 23.2% Go UI-server number as React coverage or
  average test drivers/generated/vendor code into product coverage.

### Gates and trustworthy reporting

| Lane | Required checks and role |
| --- | --- |
| Local `make verify` | Existing build/lint/module checks plus explicit React tests, OpenAPI generation/lint/conformance, route/operation checks, and normal local HTTP scenarios. Preserve the no-container/no-K3s local path. |
| Full API gate | Local gate plus private PostgreSQL integration, required race tests, workflow scenarios and real coverage thresholds. Document prerequisites. Use it for source qualification and opt-in developer release preflight; CI enforcement requires a separately configured runner. |
| Installed release gate | Existing bundle/install/bootstrap/health checks plus the reusable capability-aware public API checks. Validate routing/network/profile integration against the packaged runtime. |
| Extended verification | Bounded concurrency stress and parser/cursor/validation fuzzing; optional small browser critical-path lane for login, provider context/catalog actions, and PWA entry behavior. Use it to supplement API evidence. |

The local no-PostgreSQL path is not equivalent to the full API gate. If the full
gate is selected, prerequisites and mandatory scenarios cannot be skipped. Add
contract/race/coverage jobs using existing repository automation conventions; if
there is no CI configuration, add a minimal required-check workflow or document
the concrete internal runner integration. Do not make GitHub execution the only
way to run offline tests.

Machine-readable reports distinguish passed, failed, skipped, unsupported, and
warning states. Require expected HTTP status, response shape and business results;
an unexpected redirect or 2xx response is not sufficient. Fix G15 using evidence of
the actual ingress condition, not the absence of verification failures. Test healthy,
warning-only, malformed, unauthorized and failed results; narrow exceptions must
never hide another failed check. Every check records its source revision and
artifacts so old logs cannot establish success for a newer source tree.

## Repository changes and execution order

The implementation ledger below records delivered changes and the remaining
verification limits. Completion requires executed evidence, beyond source changes.

| Task | Work / principal locations | Acceptance evidence | Depends on |
| --- | --- | --- | --- |
| A01 | Inventory contracts and consumers under `docs/openapi`, services, metadata, ingress and SDKs. | Every supported operation has one owner and a public/private/protocol classification; discrepancies listed. | None |
| A02 | Define shared conventions and domain OpenAPI sources/bundles; update ADR references where needed. | Valid deterministic bundles; complete auth/permissions/examples/error/limits definitions; no competing edited source. | A01 |
| A03 | Align DTOs, common errors and typed clients in owner services/UI/SDKs. | Handler and consumer tests cover each changed wire behavior; no persistence or UI models leaking into the contract. | A02 |
| A04 | Add schema validation, route-mapping/operation inventory checks and generated-output checks. | Deliberate handler/schema/route drift fails; public and private exposure verified. | A02, A03 |
| A05 | Establish baseline artifact and compatibility/semantic-change policy. | Added compatible operation passes; removed/changed contract fails; approved baseline is identifiable and independent. | A04 |
| T01 | Standardize service test/race commands and shared bounded test helpers. | Required service suites run with race detection; missing/skip cases reported honestly. | A01 |
| T02 | Expand real-handler contract and negative authorization matrices near owners. | Each inventoried operation maps to executed scenarios and schema-checked responses; mutation effects asserted. | A03, A04, T01 |
| T03 | Require provider/offering PostgreSQL suites; add identity/auth/operator SQL scenarios. | Production DDL and constraints, concurrency, rollback and authority checks executed on private PostgreSQL. | T01, T02 |
| T04 | Repair E2E execution; extend one external API scenario/client suite. | Local real-process workflows execute; no real target/credentials required; reusable scenario code. | T02, T03 |
| T05 | Add UI transport/component coverage and critical entry/routing checks. | React tests/coverage explicitly run from root; auth/session/provider selection and zero/nonzero catalog cases preserved. | A03, T01 |
| C01 | Restore real service coverage and collect retained profiles/reports. | Every critical module reports actual coverage including integration; incompatible/missing profiles fail. | T01, T03 |
| C02 | Establish measured package baselines, floors, exclusions and ratchet. | Demonstrated uncovered regression fails; generated/tooling exclusions are explicit; React measured separately. | C01, T05 |
| R01 | Wire local/full API lanes into code verification and release preflight/CI. | Root invocation executes intended nested checks once; SQL/conformance/coverage failures stop preflight. | A05, T04, T05, C02 |
| R02 | Reuse packaged/versioned API scenarios in installed verification. | Public ingress and capability/audience workflows pass on an explicitly authorized target run; signed producer/consumer pairing verified. | R01 |
| R03 | Correct release verification warning/status classification and result assertions. | Healthy results have no spurious warning; genuine failures/invalid results cannot become success. | A01 |
| D01 | Consolidate docs and remove superseded/broken targets and fixtures. | README, E2E plan, UI route map, API docs and implementation ledger name working commands and distinguish planned/executed evidence. | All relevant tasks |

appliance-ctl retains signed-input/lifecycle responsibility. Update its SDK/API
consumers, bootstrap/health/diagnostic expectations, schemas and tests only where
the approved contract affects them. appliance-release changes own preflight,
artifact handoff, installed-check orchestration and reporting. Neither repo
reimplements product authorization or business logic.

Before introducing any test generator/validator/coverage/browser dependency, choose
the smallest compatible pinned tool and prove offline resolution in the existing
development/build workflow. A tooling-image change requires the existing LAN and
GHCR publication discipline; any new upstream packaging input requires its paired
seed/offline path and validator/docs updates. All spec generation and checks must
run with public egress disabled once dependencies are provisioned. No install-time
or runtime download is introduced for documentation or verification.

## Completion gate and constraints

- Complete the initial API inventory and every planned task or record an explicit
  scope decision; do not claim completion from coverage percentages alone.
- Every API change updates the specification, consumer types/adapters, mappings,
  authorization behavior and operation scenarios together. Review the complete diff.
- Keep shared helpers small; remove obsolete implementations only after all callers
  switch. Preserve service boundaries and the application module integration rules.
- Run `make verify` in each edited repository and the full API lane once implemented.
  Record actual outputs, prerequisites, failures and exclusions by source revision.
- Exercise local/offline operation, signed-artifact and capability compositions
  affected by the change. No unrelated image pins or lifecycle/storage redesign.
- Source-tree tests use only private fixtures. Personal configs stay untouched.
  Any real build/publish/install/reset/verification run still requires the user's
  explicit authorization for that run in the current turn.

## Implementation ledger — 2026-12-08

| Tasks | Delivered implementation |
| --- | --- |
| A01–A02 | 182 explicit owned operations in `docs/openapi/source/domains`, shared conventions, deterministic combined/public/private bundles and the operation inventory. Native MCP/OCI/streaming and probe boundaries remain explicit. |
| A03 | Shared Problem Details helper and safe codes/correlation for provider, offering, auth and identity JSON boundaries; transport request types separated from persistence inputs; typed UI error adapters and generated API types updated together. Legacy host/channel wire formats remain documented accurately. |
| A04–A05 | Local-reference/schema/example validation, generated-output consistency, bidirectional route checks including registered upstream handlers, visibility-filtered bundles, tool regression tests, and an independently versioned initial semantic baseline. Credential definitions and literal schema values participate in compatibility checks. |
| T01, T03 | Shared bounded fresh race-test policy; retained integration coverage uses private PostgreSQL and real DDL for provider/offering, identity, auth and bootstrap/account/staff relations. Session tests found and fixed cross-audience cookie substitution at persisted session resolution and revocation. |
| T02 | An exact operation-to-scenario inventory prevents new APIs from silently bypassing tests. 97 operations require successful wire receipts, with explicit rejected-authority/status receipts for critical workflows. 85 existing operations retain named owner-test exclusions from mandatory wire receipts; these are a visible coverage backlog, not a claim of complete per-operation conformance. |
| T04 | Working `test-local`/`test-api-workflows` execute external HTTP workflows against production service processes. One bounded, redirect-rejecting client provides sanitized exchange recording and installed GET-only checks. Removed the uninvoked historical executable and its stale CLI flags. |
| T05, C01–C02 | Root verification explicitly executes React tests and V8 coverage. Ten critical Go/SDK modules retain real profiles and package reports; reviewed initial floors/ratchets, source fingerprints including vendor inputs, React source inventory, and negative tooling tests prevent missing/stale evidence from passing. |
| R01 | `make verify-api` is the explicit local/CI gate, separate from deployment. Release commands run it only with `--verify-local`; normal deployment requires no local test receipt. Source/ref, signed-artifact and installed health/API checks remain enabled. No GitHub branch-protection configuration is claimed. |
| R02 | Release reuses the product-owned read-only client, validates the served signed-UI contract digest, runtime revision, installed profile/capabilities, protected audiences and operator catalog/provider reads. Stateful provider/customer mutations remain in the isolated local lane. No real target verification was authorized in this implementation turn. |
| R03 | Release preserves remote exit codes, centralizes structured warning classification, asserts exact client statuses/shapes, and retains failed evidence until all checks finish. Tests include warning-only success and an independent failure. |
| D01 | README, current API/E2E policy, operation inventory and release integration documentation describe working commands, evidence and explicit limits. |

The deliberately staged T02 backlog is enumerated, with owner and named tests, in
`docs/openapi/scenarios-v1.json`. Existing owner suites continue to run; schema
checks apply to every recorded exchange even for an operation with an exclusion.
Adding an operation requires an explicit scenario decision, while the required
receipts for existing foundation workflows cannot disappear unnoticed. This
initial gate does not establish exhaustive branch coverage of all appliance APIs.

Retained local verification evidence lives under `.run/verification`; the full
gate writes a run status, raw exchanges, conformance results and coverage index.
Its content fingerprints cover this uncommitted source tree, so a later source
change requires new evidence. Installed ingress/Traefik checks require a separately
authorized release run. No schema migration, install/reset/storage behavior,
image pin, capability composition, or appliance-ctl implementation changed.

## References

- [Existing API contract](openapi/control-plane-v1.yaml)
- [API behavior notes](provider-offering-api.md)
- [Foundation plan](application-foundation-plan.md) and
  [independent review](application-foundation-independent-review.md)
- [E2E testing plan](e2e-testing-plan.md)
- [Security and operations defaults](adr/0010-v1-security-and-operations-defaults.md)
- [OpenAPI 3.1 specification](https://spec.openapis.org/oas/v3.1.0)
- [RFC 9457: Problem Details](https://www.rfc-editor.org/rfc/rfc9457.html)
