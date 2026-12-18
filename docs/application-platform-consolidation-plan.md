# Application platform consolidation plan

> Historical design. See the [standalone Zonapp guide](application-module-authoring.md) for the current application workflow.

- Date: 2026-12-09
- Status: implemented locally; qualification and limits recorded in the execution report
- Scope: appliance-code, appliance-ctl and appliance-release as one product
- Reviewed baseline: code `70ad9bd`, ctl `2e737f9`, release `18f9c93`
- Inputs: the three-repository architecture review and the user's sequencing and development-speed constraints
- Related: [foundation](application-foundation.md), [foundation implementation plan](application-foundation-plan.md), [independent review](application-foundation-independent-review.md), [API product](api-product.md), [UI lifecycle](ui-resource-lifecycle.md), [single-account ADR](adr/0014-single-operator-account.md)

## 1. Intended result and fixed decisions

Prepare the existing product for additional customer/provider applications through
small, explicit integration boundaries. Complete the changes as a coordinated set,
while keeping each intermediate change reviewable and functional. This document
was approved for local implementation. Real release runs require separate explicit authorization.

The following decisions constrain every work item:

1. Both release entrypoints retain `--verify-local` as the opt-in route to
   `make verify-api`. The default build/publish/install path does not run local
   tests, coverage or SQL integration suites and requires no local-test receipt.
   Standalone `make verify-api` remains available. Do not introduce mandatory CI,
   branch protection, new validation flags or an automatic deployment gate here.
   Existing signed-artifact, source identity, installed health and short API smoke
   checks remain part of deployment.
2. Keep provider-svc, offering-svc, identity/auth and the existing control plane.
   Use isolated application packages within the offering runtime initially. A new
   application does not automatically require a pod, database server, profile,
   capability, installer branch or ingress rule.
3. Application identity, provider organization, operator account, participation,
   approval, coverage and application records remain distinct concepts. No
   universal order/payment/coverage model is imposed on applications.
4. Preserve ADR 0014: one operator account per appliance, with multiple human
   staff accounts. Strengthen explicit account resolution and bootstrap reuse;
   do not silently introduce tenant CRUD, multiple organizations or regional
   assignment. Preserve the candidate-list resolver for future routing policy.
5. Appliance administrator/general users, operator staff, provider and customer
   sessions remain distinct. Hostnames select entrypoints; APIs authorize actions.
   Bootstrap administrator credentials must never become operator credentials.
6. Provider profile completion remains direct, with no business-profile approval.
   Participation auto-approves and enables by default; manual-policy review,
   rejection/resubmission, disable/re-enable and history remain supported.
7. Preserve platform business tools independently of operator offerings. Preserve
   approved/enabled offering cards and the deeper operator-offerings catalog.
8. Appliance/console retains its palette. Provider/customer/operator controls use
   scoped brand tokens. Preserve mobile/PWA identity and explicit LAN/IP routes.
9. Preserve the signed, pinned, portable offline bundle and existing supported OS,
   UID/GID, storage, logging, K3s and Helm contracts. No target identity at bundle
   build time, dependency repinning or public runtime dependency.
10. Fresh factory-reset installation is the development data baseline. Add no
    historical application-data migration or compatibility framework. Existing
    supported install, refresh, recovery and rollback paths must still work.

## 2. Review findings and disposition

| Review recommendation | Planned disposition | Work items |
| --- | --- | --- |
| Finish application composition | Explicit compiled composition; validate catalog/backend/UI/API agreement; synthetic consumer only | C03–C05 |
| Keep commerce optional | Independently construct foundation and commerce routes/dependencies; preserve existing commerce behavior | C04 |
| Account scope and bootstrap | One-account model, trusted account resolution, shared provisioning operations and separate audiences | C06–C07 |
| Typed lifecycle configuration and origins | Named inputs, centralized origin resolution and producer/consumer contract tests | C08–C09 |
| API/coverage protection | Extend existing tests and receipts; preserve opt-in `--verify-local`; no pipeline expansion | C01–C02, C15 |
| UI ownership and shared plumbing | Domain modules/mutation effects; shared mechanics with separate audience adapters | C10–C11 |
| Bound collection costs | Measure first, then bounded overview and batch projections where evidence warrants | C12 |
| Reusable approvals/reliable effects | Keep pure SDK; define notification reliability contract and implement durable effects only for an actual required producer | C05, C13 |
| Release/lifecycle simplification | Cohesive extraction, unchanged commands/contracts, stage timing and measured reuse | C14 |
| Documentation and SDK/workspace maintenance | Reconcile current references, validate local SDK consumer consistency, remove superseded paths | C01, C14–C15 |

The review found useful existing boundaries, not a need to rewrite the platform.
The UI resource cache is already implemented; consolidate its consumers rather
than replace it or add a second event bus. Existing generic commerce is a supported
module, not permission to implement water-can behavior in this work.

## 3. Dependency order and review rules

```text
C01 baseline/ownership + C02 regression scaffolding
  -> C03 composition contracts
  -> C04 backend foundation/commerce isolation
  -> C05 module consistency + synthetic application
  -> C06 account resolution -> C07 provisioning/bootstrap parity
  -> C08 typed lifecycle inputs -> C09 origins and ingress/PWA agreement
  -> C10 UI feature extraction -> C11 domain mutations/auth mechanics
  -> C12 bounded reads -> C13 approval/effect reliability disposition
  -> C14 release/lifecycle extraction and timings
  -> C15 deletion/documentation + C16 integrated review and qualification
```

This is the default serial order. Disjoint characterization tests/documentation
may proceed independently; overlapping route, auth, configuration or composition
changes must be sequential. Recheck dependencies against actual references before
starting each item; the table is not permission to skip call-site discovery.

- Separate structural changes from behavior/API changes, including when both are
  needed for one numbered item. A file move, behavioral fix and optimization are
  distinct review units with their own checks.
- Record affected producers, consumers, auth scopes, data owners and regression
  cases before editing. Use semantic references/rename tools for Go moves when
  available; also search reflection, JSON tags, SQL, templates and generated code.
- Keep one canonical implementation through intermediate stages. Temporary
  adapters, if required for a compiling transition, have an owner/removal item
  and are removed before completion. Do not retain obsolete public aliases merely
  for early-development data compatibility.
- Keep each stage green and record its evidence. A failing check is addressed
  before the next feature stage. A passing isolated suite does not prove a
  producer/consumer contract across repositories.
- Changes needing an additional product decision are recorded explicitly; do not
  invent application business behavior to fill a foundation gap.

## 4. Ordered implementation inventory

### C01 — Establish the baseline and complete dependency inventory

**Owner:** all repositories. **Kind/risk:** assessment and tests / low.

- Inventory existing public/private APIs, module registrations, schemas, routes,
  audience gates, service dependencies, charts, exports, bootstrap and lifecycle
  commands. Include modules outside `go.work` that build with `GOWORK=off`.
- Capture current local verification, API scenario exclusions, package/file
  coverage, representative HTTP/SQL/internal-call counts and release stage timing
  evidence. Keep missing measurements explicitly missing.
- Inventory local SDK copies used by vendored consumers; plan an offline
  consistency check so testing an SDK source also protects the shipped consumer.
  Do not remove vendoring or assume go.work covers every service.
- Record which dated docs/ADRs are authoritative and which are historical.

**Exit:** reviewed change/check matrix; a reproducible baseline; no scope changes
hidden as cleanup. Existing failures have an explicit disposition.

### C02 — Add characterization at the boundaries to be changed

**Depends:** C01. **Owner:** code, ctl, release. **Kind/risk:** tests / medium.

- Cover current foundation/commerce route behavior, default-disabled catalog,
  atomic full-catalog PUT, participation policy and authorization/history rules.
- Cover account creation/member provisioning, ordinary appliance users, last
  administrators, bootstrap reruns and absent optional bootstrap credentials.
- Cover values generation, image reference assignment, origins/TLS, LAN routes,
  same-version refresh and normal lifecycle mode selection before extraction.
- Add audience/tenant-negative cases, stale session responses, cursor/filter
  behavior and domain mutation request budgets where missing.
- Characterize both release commands with/without `--verify-local`: no suite on
  the default path; one intended invocation per command attempt when requested;
  failure stops before remote work and is honestly reported. No real host needed.

**Exit:** tests fail on the representative wrong implementation, not merely on a
mock repeating a path string; existing behaviors in section 7 are represented.

### C03 — Define the compiled application composition contract

**Depends:** C02. **Owner:** offering-svc foundation/runtime and UI registry.
**Kind/risk:** structural contract / high.

- Keep catalog identity, implemented module metadata and runtime availability
  separate. Define the smallest descriptor and construction hooks necessary for
  mounted routes, dependencies, schema initialization and readiness.
- Keep business handlers/repositories inside the application package. Expose
  narrow provider/identity/participation/approval interfaces to applications.
- Define the composition root's ownership of startup ordering, errors, shutdown,
  DB pool lifetime, routes and health. Modules must not start hidden goroutines
  or mutate another domain's persistence.
- Mount new application APIs beneath explicit owner/application prefixes. Select
  the owning service/module by prefix, not endpoint suffix or a growing list of
  per-offering routing exceptions. Preserve existing public paths; compose a
  response through a bounded internal API when another service owns required data.
- Share application identifiers/descriptor validation across composition checks;
  do not make a runtime catalog dynamically load code or infer permissions.
- Preserve customer/provider audience support and existing backend audience
  metadata. Add operator application entry support only for a defined consumer.

**Exit:** agreed small contract and ownership map; duplicate slug, route collision,
unknown catalog entry and invalid dependency failures are explicit.

### C04 — Separate foundation startup and optional commerce composition

**Depends:** C03. **Owner:** offering-svc command, HTTP packages, foundation and
commerce. **Kind/risk:** extraction, then composition behavior / high.

- First extract existing foundation and commerce HTTP registration without
  changing their methods, paths, request bodies, permissions or responses.
- Then remove unconditional commerce construction from foundation-only startup.
  Geo/order dependencies and schemas are initialized only when their module needs
  them; declared dependencies remain fail-closed.
- Keep existing commerce mounted wherever currently supported. Preserve order
  admission, price/currency, idempotency, coverage, history, audit and transaction
  locking. Same-database admission uses the optional transaction adapter; other
  modules consume the narrow non-SQL contract.
- Recheck profile/capability dependency closure, readiness and NetworkPolicy;
  do not assume a constructor move proves the deployed path remains reachable.

**Exit:** foundation starts in a fixture without commerce/Geo dependencies;
commerce has unchanged owner-handler/database scenarios; packaged profiles still
resolve all required services and deny unsupported routes.

### C05 — Validate module agreement with a synthetic consumer

**Depends:** C04. **Owner:** backend/UI/API tooling. **Kind/risk:** integration / medium.

- Add a test-only non-commercial module proving route construction, independent
  storage ownership, scoped API access, readiness and customer/provider UI entries.
  Give it no water-can, price, order, payment or zonity-specific semantics.
- Validate compiled backend/UI registration, catalog slugs and declared OpenAPI
  ownership as an explicit build/test contract; validate only implemented audience
  entries rather than requiring every definition to have a runnable module.
- Extend import/SQL boundary tests to module packages and preserve foundation's
  independence from application repositories. Protect data through owner APIs.
- Add a module-author example and checklist covering keys, mutation effects,
  permissions, audit, schema initialization, errors, tests and release registration.
  Include standard problem responses, bounded pagination, version/conflict handling
  and idempotency for operations that need safe retry, with request/response types
  derived from the documented contract. Do not impose a universal business lifecycle.

**Exit:** the synthetic consumer exercises the complete integration boundary and
is absent from production catalogs/routes. Definitions alone cannot become runnable.

### C06 — Make operator account resolution explicit

**Depends:** C05. **Owner:** control plane, operator APIs, provider assignment.
**Kind/risk:** scoped structural cleanup, then authorization changes / high.

- Centralize trusted account resolution by operation. Operator application actions
  derive account from membership. Appliance provisioning resolves the persisted
  single account explicitly; no arbitrary client-supplied organization ID.
- Replace scattered default-account choices with the appropriate named resolver
  or service input while preserving the single-account ADR and existing API UX.
- Preserve account ID versus human user ID distinctions and separate general-user
  creation. Keep the provider candidate-list resolver deterministic and fail on
  ambiguity; do not introduce regional assignment or multi-account administration.
- Any future multi-operator requirement must revise the ADR and define explicit
  administrator target-account selection and staff authorization before enabling it.

**Exit:** account resolution is visible and testable; zero/ambiguous/disabled
accounts fail safely; forged scope and administrator-as-operator cases are denied.

### C07 — Prove bootstrap and normal provisioning use the same operations

**Depends:** C06. **Owner:** control-plane services/bootstrap, release bootstrap helpers.
**Kind/risk:** lifecycle integration / high.

- Establish/reuse account first, then create the operator login, membership and
  roles through the normal application service, with transaction/audit ownership
  explicit. No password belongs to an operator organization.
- Retain opt-in bootstrap and the configured account name/initial staff identity.
  Missing optional settings must not create surprise users or fail unrelated installs.
- Verify bootstrap reruns, partial failures, disabled/conflicting accounts and
  credentials. Preserve separate admin/operator password environment inputs and
  avoid printing secrets in commands, logs or receipts.
- Preserve existing accounts/data on ordinary application refresh; do not use
  bootstrap as an implicit data repair or administrative password overwrite.

**Exit:** fixture-based bootstrap and normal administration produce the same
organization/member/role relationships and audiences, including failure behavior.

### C08 — Replace positional lifecycle inputs with typed configuration

**Depends:** C07. **Owner:** ctl values preparation, install/upgrade callers,
release-input consumers. **Kind/risk:** structural / high.

- Introduce named image references and a typed values/configuration input for
  runtime selection, origins, TLS, modules and auth delivery. Remove positional
  `registry[n]` interpretation and chains of increasingly named wrappers.
- Convert all callers/tests in one coordinated set. Keep signed wire formats and
  artifact selection unchanged unless a demonstrated contract requirement exists.
- Split pure validation/derivation from rendering and filesystem side effects.
  Preserve image digest validation, capability selection, secrets, ownership and
  final Helm values semantically.

**Exit:** before/after semantic values comparison across supported profiles,
architectures and lifecycle modes; missing/misassigned image references fail before
mutation. No obsolete variadic path remains.

### C09 — Resolve audience origins consistently at install time

**Depends:** C08. **Owner:** ctl, code chart/UI metadata, release config examples/checks.
**Kind/risk:** configuration behavior / high.

- Define one install-time source for customer/provider/operator origins and their
  documented defaults. Remove product-specific hostname assignment from values
  preparation; no hardcoded brand domain in verification assertions.
- Trace config -> ctl values -> ingress/ForwardAuth -> HTML manifest/favicon/theme
  -> SPA landing and auth API -> installed checks. Keep TLS termination and SAN
  responsibilities explicit and keep bundles target-independent.
- Preserve explicit `/app/login`, `/provider/login`, `/operator/login`, console
  paths and profile fallback over LAN/IP. Test custom DNS suffix, explicit ports,
  configured origins, root navigation and host/path precedence.
- Update schemas/examples/validation together; never edit personal runtime YAMLs.

**Exit:** custom-origin and LAN fixtures agree across all consumers; provider PWA
launch is publicly reachable at login and has distinct install identity; protected
APIs still require the right audience independently of hostname.

### C10 — Extract UI features by ownership

**Depends:** C05 and C09. **Owner:** controlplane-ui. **Kind/risk:** structural / medium.

- Extract console host services, status, licensing, profiles and metadata from
  the broad Admin page into focused modules; split AI inventory/operation/client
  settings along actual state ownership. Keep thin route dispatch and exact paths.
- Decompose the broad console client into domain adapters over the existing
  transport. Keep provider/operator/customer imports scoped and use generated
  wire types. Application UI lives with its module, not a global page dispatcher.
- Preserve map/player lifetime, dialogs, focus, keyboard/TV controls, dirty forms,
  account menus, loading/error/empty states, and console versus brand palettes.

**Exit:** existing route and browser journeys remain equivalent; no duplicate
clients, wrapper pass-through layers or new global application state store.

### C11 — Consolidate domain mutations and shared auth request mechanics

**Depends:** C10. **Owner:** UI domain hooks and auth adapters. **Kind/risk:**
structural extraction, then lifecycle corrections / high.

- Move resource keys, complete-response updates, invalidation dependencies and
  mutation error reconciliation into domain hooks. Pages own presentation/drafts.
- Consolidate repeated customer/provider request mechanics while retaining
  separate cookies, error-message policies, endpoints and identity reset semantics.
  Preserve session-generation guarded bearer refresh and no cross-user replay.
- Keep targeted card refresh, shared in-flight reads, bounded cancellation,
  per-operation busy state, saved-versus-refresh-failed messages and versioned draft
  baselines. No HTTP-method-based whole-page invalidation or private PWA caching.
- Add tests for absent scope, logout/login races, navigation during writes, two
  independent completions, same-row duplicate clicks, offline/reconnect and 409.

**Exit:** existing request budgets hold; unrelated modules do not refetch or remount;
no credentials enter keys, broadcasts, logs, persisted queries or offline replay.

### C12 — Bound overview reads and remove measured amplification

**Depends:** C11. **Owner:** operator overview, offering queries, provider projection API.
**Kind/risk:** measured API/performance change / high.

- Measure HTTP/internal calls, SQL queries, rows and payloads for empty, normal and
  larger fixtures. Record pending-page scans and distinct-provider enrichment cost.
- Provide a bounded operator overview projection for exact counts and a small
  recent-work list; preserve paginated detail/history APIs and the atomic complete
  catalog replacement. Never label a page length as a total.
- Where measurements justify it, add a bounded internal provider batch projection
  and avoid repeated catalog checks per row. Authorize batch inputs/results by
  account and actor. Maintain authoritative admission checks on every write.
- Add OpenAPI contracts, owner SQL/handler tests and deterministic query/request
  budgets. Do not introduce a persistent permission cache to hide amplification.

**Exit:** overview work is bounded by its declared projection rather than queue
size; partial failures remain honest and independent; history/cursors/counts and
cross-account denial remain correct. Record measured improvement, not assumptions.

### C13 — Retain approval boundaries and define reliable effects

**Depends:** C05 and C12. **Owner:** approval SDK, actual domain producers and delivery.
**Kind/risk:** contract review; conditional implementation / high.

- Preserve pure decision/version/replay mechanics in the approval SDK. The caller
  owns permissions, persistence, request history, domain effects and audit in its
  transaction. Keep provider default-auto and explicit manual policy tests.
- Inventory actual notification producers and delivery guarantees. Document the
  current single-replica/process-local deduplication boundary; distinguish accepted
  upstream messages from confirmed recipient delivery.
- If an existing required producer needs commit-plus-event reliability, implement
  its transaction-owned outbox and bounded dispatcher with stable event IDs,
  retry/backoff, deduplication, poison-message disposition and redacted observability.
  Test crash before/after send/ACK, restart and duplicate delivery. Add no unused
  outbox service or speculative zonity approval/notification workflow.
- Record an explicit design-only disposition when there is no such producer;
  durable effects are a prerequisite before enabling consequential notifications
  or additional delivery replicas. This conditional work cannot be marked shipped.

**Exit:** each producer has a truthful reliability contract and tests; approval
retries cannot repeat business effects; notification failure cannot lose a decision
or report an unconfirmed delivery as delivered.

### C14 — Extract lifecycle/release helpers and report stage timing

**Depends:** C08–C13. **Owner:** ctl and release. **Kind/risk:** structural first,
then independently measured performance changes / high.

- Extract cohesive units from install/upgrade, values preparation, build assembly
  and shared shell helpers: configuration, artifact resolution, recovery, workload
  application, verification/reporting. Reuse shared logic without merging lifecycle
  policies that have different preconditions and data-loss semantics.
- Preserve existing commands/flags, exit status, safe retry receipts, signed input
  selection, artifact digest/tag pairing, offline/online source policies, capability
  closure and bootstrap options. Reconcile docs with implemented coordinated upgrade.
- Add stage elapsed time and build/cache/reuse reasons to the existing report.
  Use measurements to decide cache improvements; cache identity includes architecture,
  product sources, relevant scripts/configuration, pins and toolchain. Do not skip
  signature verification or change unrelated frozen image digests for speed.
- Preserve install retry of the same verified bundle and the stop-after-installed-
  verification-failure behavior; never repeat a destructive reset to repair a smoke
  assertion. Record recovery state at each failure boundary.
- Explicitly test default versus `--verify-local` again after extraction. No local
  tests/coverage, dependency seeding or new network checks added to default deployment.

**Exit:** fake-runner failure/retry tests and cross-repository artifact tests pass;
timing is attributable; no duplicate online/offline implementation path or hidden
policy change is introduced.

### C15 — Delete replaced code and reconcile all contracts/documentation

**Depends:** C14. **Owner:** all repositories. **Kind/risk:** deletion/docs / medium.

- Remove unused wrappers, old route lists, duplicated request helpers, stale
  default-account lookups, positional config and obsolete refactor adapters only
  after caller/reference and behavior checks show the replacement is complete.
- Update foundation/module author guidance, terminology/ADRs, UI DESIGN/route map,
  public/private API bundles, local SDK/vendor workflow, lifecycle/operator docs,
  config examples and installed checks. Keep one current source per contract.
- Add focused coverage floors for new critical shared code from measured evidence;
  progressively replace high-value legacy API receipt exclusions. Do not lower
  existing floors, silently regenerate compatibility baselines or pretend mocked
  component tests prove SQL, ingress or authorization behavior.
- Ensure tests/docs describe `--verify-local` and standalone verification
  consistently; remove older prose implying full suites always run on deployment.

**Exit:** no dangling references, accidental public/private exposure, stale
generated contracts, silent API removals or unexplained pending work.

### C16 — Independent integrated review and final qualification

**Depends:** C15. **Owner:** reviewer across all three repositories.

- Review the complete combined diff against C01, not just each successful patch.
  Re-walk ownership, authorization, concurrency, data lifecycle, failure handling,
  source identity and installation contracts. Check tests exercise the real path.
- Run `make verify` in each edited repository and the explicit full local
  `make verify-api` gate for the integrated change set. Retain source-current
  evidence, coverage, scenario receipts and the completion ledger.
- Trace export -> release-input -> signed bundle -> zonctl preload/import/tag ->
  values/secrets -> Helm/NetworkPolicy/ingress -> APIs/UI -> observable result.
- Prepare exact local-node/EC2 qualification commands and expected outcomes. Run
  real build/publish/target operations only when specifically authorized for that
  execution. Until then, label real-environment qualification unrun, not passed.
- Qualification covers fresh factory reset, ordinary application refresh with
  retained data, supported upgrade/recovery behavior and interrupted retry paths;
  use disposable fixtures or an explicitly authorized target for destructive cases.

**Exit:** every row has evidence or an explicitly accepted conditional disposition;
all required local gates pass; no known cross-repository mismatch remains. State
separately whether code is ready for commit, real-target qualification or release.

## 5. Producer/consumer change matrix

| Contract | Producer -> consumers checked together | Primary items |
| --- | --- | --- |
| Module identity/implementation | Catalog + composition -> API metadata, UI entries, readiness | C03–C05 |
| Foundation access | Provider/identity APIs -> application adapters, writes, history | C04–C06 |
| Account/member provisioning | Control-plane services -> console APIs, bootstrap helpers, sessions | C06–C07 |
| Install inputs | Config/schema -> ctl named inputs -> values/chart/runtime -> verification | C08–C09 |
| UI lifecycle | Domain mutation result -> keys/projections -> mounted cards/navigation/session | C10–C12 |
| Overview/batch APIs | Owner queries -> OpenAPI/types -> scoped client -> overview/detail tests | C12 |
| Approval/delivery | Domain transaction -> decision/audit/event -> dispatcher/consumer -> observed status | C13 |
| Signed artifacts | Export -> release-input -> bundle -> preload/tag -> values -> workloads | C14–C16 |
| Verification option | Both release CLI parsers -> forwarding -> make verify-api -> exit/report | C02, C14–C16 |

API or wire changes are designed before implementation and update both sides in
the same review unit. Preserve published behavior unless an intentional change is
named with replacement, client updates and tests. Fresh data does not remove the
need to keep supported runtime commands and existing client workflows coherent.

## 6. Verification discipline and performance limits

- Use characterization/unit checks while editing, owner-handler/private PostgreSQL
  tests for authorization/transactions, generated/exchange checks for APIs, and
  browser journeys for navigation, palette, focus, forms, map/player and PWA.
- Each edited repo runs its required `make verify`. Run the explicit full API gate
  at the contract/scoping and final integration boundaries; do not confuse unit-only
  or mocked checks with integration evidence. Keep the source stable during
  fingerprinted coverage runs and retain actual results rather than old receipts.
- During implementation these are deliberate developer checks, not added automatic
  deployment stages. Default release command timing must remain comparable on the
  same source, target, dependency/cache state and install mode. Report stage timings
  and separate build, transfer, startup and verification costs before optimizing.
- Test read/query budgets and payload bounds as well as correctness. Preserve
  complete small catalog PUT semantics even while bounding overview/history work.
- No testing uses personal runtime DB credentials or sends real WhatsApp messages.
  Destructive real qualification requires the user-authorized target and mode.

## 7. Mandatory regression journeys

| Journey | Required invariant |
| --- | --- |
| Fresh install, optional bootstrap on/off | Correct account-before-member order; ordinary administrator remains separate; no surprise accounts or credential leaks |
| Console/operator login and user administration | Correct audience; general users remain supported; one-account staff provisioning has trusted scope |
| Provider OTP and profile save | Direct completion, no approval form, menu-based profile; no repeated completion prompt |
| Provider staff and account selection | Correct scoped role, last-admin protection, no old drafts/roles/data across provider/session changes |
| Offerings and tools | Operator catalog defaults disabled; enable/save works; provider request auto-enables; manual policy and disable/re-enable remain valid; tools independent |
| Future module synthetic fixture | Module owns data/routes; no required order/price/coverage; definition-only entries remain non-runnable |
| Customer join/discovery/history | Membership and decoded target authorized; geolocation/map stable; history access independent of new admission eligibility |
| Multi-client conflict/error/offline | Versions and drafts retained; no stale write overwrite, secret cache, automatic mutation replay or global refresh |
| Console operational workflows | Files/videos/focus, DNS, registry, tokens, notifications, licensing/profiles/metadata, Wi-Fi, AI and backup retain existing behavior |
| Origins/mobile/PWA | Custom host roots and LAN paths resolve correctly; audience manifests/icons/launch and palette stay distinct |
| Refresh/upgrade/retry/recovery | Existing data preserved in normal refresh, explicit discard remains destructive, interrupted work converges and verification failures never trigger a reset |
| Packaging/offline/security | Pinned artifacts, portable bundles, architecture/profile matrix, network policies, fixed owners and readable durable redacted logs |
| Release verification option | Both commands default to no local suite; explicit --verify-local runs the existing suite and fails before remote work on error |

## 8. Completion ledger and execution handoff

Local implementation follows the baseline commits above; changes remain
uncommitted until reviewed. Independent structural extractions proceeded in
disjoint files after characterization. Consumer integration followed the stable
composition, account and typed-origin contracts. No real host was used.

| Item | Implementation and evidence boundary |
| --- | --- |
| C01 | Baseline root verification passed. Full API lane exposed the stale manual-policy HTTP fixture, corrected in C02. Local SDK guard checks 18 vendored package copies; stale geosnapshot and servicehealth copies were aligned offline. |
| C02 | Both manual and default-auto approval HTTP journeys use real owner services. Account scope, optional local verification, config forwarding, retry/reporting and UI mutations have characterization tests. |
| C03 | Compiled components own descriptors, routes, dependencies, initialization and readiness; runtime rejects missing, duplicate, cyclic and overlapping ownership. |
| C04 | Foundation construction/routes/schema are separate from optional commerce. Helm explicitly selects commerce composition from capability; existing commerce routes and transaction tests remain. |
| C05 | Synthetic noncommercial module exercises persistence, scopes and lifecycle. Shared customer/provider application prefixes use cookie bridges independently of commerce/Geo; handlers retain business authorization. Build checks compare backend/catalog/UI/API ownership. No production offering application was introduced. |
| C06 | Trusted active-account resolver replaces default choices in provisioning/listing; no browser-header fallback. General appliance user creation remains. |
| C07 | Account-first transactional bootstrap and normal operator creation remain canonical. Tests retain administrator/member separation, multi-staff links, rerun refusal and failures; release bootstrap uses the normal operator API. |
| C08 | Named values/image/origin configuration replaces positional preparation wrappers in lifecycle callers and tests. Signed image projection and values derivation are pure helpers. |
| C09 | One ctl resolver drives full origins, ingress hosts and direct TLS SANs. Release forwards optional audience origins. UI server, PWA metadata and React consume install-time hosts; explicit LAN paths remain. |
| C10 | Console administration features and inference controllers/cards are extracted. Canonical domain adapters replace the broad client implementation; its interface remains the composition point. |
| C11 | Cookie mechanics are shared with audience-specific endpoints, errors and resets. Domain mutation hooks own cache effects; direct responses and targeted invalidation preserve drafts and inactive resources. |
| C12 | One dashboard read replaces three collections. At 257 pending requests, the owner fixture measures 2 SELECTs plus 1 provider-count call instead of 517 SELECTs plus 257 provider lookups. At most five request rows are returned. No permission cache or speculative batch API was added. |
| C13 | Pure approval SDK and owner transactions remain. Outbox requirements and OTP delivery limitations are documented in the author guide; no current approval notification producer warrants an unused implementation. |
| C14 | Pure ctl values/image helpers and cohesive release artifact/report/timing helpers are extracted. Source policies, reset/retain decisions and safe retry remain. Reports expose elapsed time and reuse reasons. |
| C15 | Positional wrappers and copied UI implementations are removed. Generated contracts, author guidance, UI lifecycle, origins and lifecycle docs are updated. Critical new coverage is measured by the integrated gate; existing floors must not be reduced. |
| C16 | Independent reviewers examine the combined diff. Final mandatory local gates and review findings are recorded in the execution report. Real environment qualification remains unrun. |

New APIs are additive: public `GET /api/v1/operator/overview` proxies to the
offering owner; private `GET /internal/v1/provider-statistics` supplies the bounded
provider count using existing internal authentication. Public bundles exclude the
private operation. Required wire receipts cover successful and denied calls,
without new legacy exclusions. The [reviewed v1 declaration corrections](api-contract-corrections-2026-12-09.md)
update only the documented commerce prerequisites and the existing automatic
reviewer identity; other compatibility baseline entries remain unchanged.

Export and signed release-input schemas are unchanged. Selected digest-pinned
images follow existing bundle selection/preload/import/tag paths into named
values, then Helm/config/NetworkPolicy/ingress. Application composition and
install-time origins change their intended consumers. No artifact pin, UID/GID,
PVC ownership, offline source policy or data-loss lifecycle policy is changed.

Run all three repository verification targets and the explicit full local API
lane on a stable source tree. Keep source-current receipts and independent
findings in `.run/application-platform-consolidation.md`. Local chart, HTTP and
PostgreSQL fixtures are not evidence of a real installation or browser latency.

When real qualification is explicitly requested, use the normal three-config
release command for retained-data refresh, or append the existing
`--clean-reinstall-discard-data` for a disposable fresh baseline. Append
`--verify-local` only when the full local suite is desired. Use the local-node or
EC2 configuration paths; never hardcode deployment DNS in assertions.

### Real-target qualification commands (not executed by this work)

Run from `appliance-release` after committing the aligned sources. These fresh
qualification commands explicitly discard application data:

```sh
bash .agents/skills/release/scripts/run-release-loop.sh \
  --config "$HOME/155-devhost.yaml" \
  --build-publish-config "$HOME/155-build-publish.yaml" \
  --install-config "$HOME/155-install.yaml" \
  --clean-reinstall-discard-data

bash .agents/skills/release/scripts/run-release-loop.sh \
  --config "$HOME/ec2-devhost.yaml" \
  --build-publish-config "$HOME/ec2-build-publish.yaml" \
  --install-config "$HOME/ec2-install.yaml" \
  --clean-reinstall-discard-data
```

For retained-data qualification, use `run-release-from-devhost.sh` with the same
three corresponding configuration paths and no discard flag. Expect existing
operator/provider accounts, offering availability and application history to
remain. For a fresh install, expect the configured optional bootstrap account
and staff relationships, all catalog offerings initially disabled, and public
audience login roots with protected APIs. Both entrypoints keep local suites off
by default; append `--verify-local` only when explicitly desired. Release reports
must show artifact, installed health and API verification success. These commands
are a handoff, not evidence of an installation performed during this review.

Independent review identified and addressed producer/consumer gaps before final
qualification: audience ingress targets now name the UI service namespace;
installed smoke accepts the forwarded origin flags and reads runtime host policy;
explicit empty host settings disable prefix inference; service-worker caching
excludes dynamic host policy and retires its prior cache; explicit audience paths
preserve PWA metadata; the generic module namespace has a real deployment/auth
path. Direct Cloudflare verification maps external HTTPS ports to the target's
HTTP listener without rewriting configured business origins. Each has a focused
regression test. No real-host installation result is implied.

### Additional independent pre-commit review

The second review walks C01–C16 across the combined three-repository diff,
including these regression cases:

- Browser-canonical HTTPS ports, explicit IP/LAN audience origins, and
  case-insensitive origin schemes must agree from ctl through installed probes.
  Transport origins remain distinct from the policy that selects a root login.
- An application-only refresh must retain the supported lifecycle behavior and
  propagate audience origins and certificate SANs together. Named verified image
  inputs remain one shared type rather than duplicate positional projections.
- Operator root entry uses operator session checks. Explicit console content
  paths retain console authentication and metadata, while the documented legacy
  root/login aliases retain audience routing.
- Late cookie-session responses cannot resurrect an abandoned session or undo a
  newer sign-in. Cookie-changing operations are ordered independently per
  audience; mutations are never automatically replayed.
- Typed console mutations use the shared failure policy: expire only a current
  unauthorized scope, and reconcile affected resources after ambiguous failures
  without discarding drafts or refreshing unrelated sections.
- Module agreement validates every mounted audience prefix, transitive
  capability prerequisites, and the service owner of ordinary and proxied
  operations. Raw Go examples cannot count as executable route registrations.
  Recursive ownership fixtures cover future nested application packages.
- The synthetic HTTP fixture uses the real foundation registry and catalog
  projection, distinguishing runnable implementation from operator enablement,
  and rejects cross-audience credentials in both directions.
- Failed build-host timing evidence reaches the release report without creating
  a reusable success receipt. Reporter failures preserve the original failure;
  retry and optional local-verification fixtures exercise the actual runners.

The author guide also inventories current event producers and their delivery
limits. Outreach logs describe submission, without claiming recipient delivery.
No new business application, background worker, compatibility migration, image
pin, or default deployment test suite is required for these corrections. Final
source-current verification receipts belong in the execution report.
