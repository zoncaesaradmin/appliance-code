# Application foundation and reusable approvals plan

> Historical design. See the [standalone Zonapp guide](application-module-authoring.md) for the current application workflow.

- Date: 2026-12-08
- Status: implementation and review complete; verification and completion audit in section 15
- Scope: the application foundation across appliance-code, appliance-ctl, and appliance-release
- Inputs: the 2026-12-08 architecture review and the agreed application independence and reusable approval requirements
- Related: [single operator account ADR](adr/0014-single-operator-account.md), [provider API contract](provider-offering-api.md), [UI route map](ui-route-map.md), and [operator identity boundary plan](operator-identity-and-data-boundary-plan.md)
- Independent follow-up: [review findings and simplifications](application-foundation-independent-review.md)

## 1. Objective and scope

Prepare a maintainable foundation for multiple small customer applications and
multiple providers. Each application must be free to define its own requirements,
data, UI, transaction types, and lifecycle. Integration with platform functions
uses authenticated APIs or explicit module interfaces.

This phase does not implement water-can behavior, schemas, products, ordering,
tracking, schedules, delivery states, or application-specific test cases. Existing
catalog slugs may remain as definitions. No other offering's business behavior
will be invented to demonstrate the foundation. Future zonity-admin approvals
are a design consumer, not authorization to implement their product workflow now.

The deliverable of this document is a sequenced foundation change plan. Approval
of this plan precedes foundation implementation. Existing application behavior
must be inventoried and preserved or explicitly replaced by a documented contract.

## 2. Decisions and terminology

| Concept | Meaning and ownership |
| --- | --- |
| Application/offering definition | A stable platform catalog entry identifying a supported application; not a transaction or provider listing. |
| Operator account | Business organization/scope; owns availability decisions and has no password. |
| Operator staff | Human login with explicit membership in an operator account. |
| Operator availability | Whether an operator makes a catalog definition available in its scope. |
| Provider | Business organization independent of any application or zonity. |
| Provider staff | Human principal with provider-scoped membership and permissions. |
| Provider participation | One relationship per provider and offering definition, with separate approval and enabled state. |
| Application configuration | Application-owned settings; may include products, prices, schedules, or no commercial configuration at all. |
| Coverage | An optional scoped relationship defining where participation applies; not provider identity. |
| Application transaction | Application-owned business record; no universal order or payment requirement. |
| Approval request | A decision workflow about a domain operation; not the domain relationship itself. |
| Business tool | A platform-supported provider utility independent of operator offering availability. |

Use `offering` consistently in existing catalog/UI vocabulary. Module code may
describe an application, but do not create a second application catalog or ID
system for the same definition. Reserve runtime service names for deployments.

Preserve these established behaviors:

- Appliance administrator, operator staff, provider, and customer sessions have
  distinct audiences and authorization. A page or hostname never grants access.
- General appliance-user administration remains available alongside operator staff.
- Bootstrap creates an operator account before its initial staff membership,
  using the same business operations as normal administration. The appliance
  administrator is not implicitly an operator or provider staff member.
- Provider OTP authenticates a principal; profile completion directly creates
  the provider and first administrator membership transactionally, without approval.
- Provider existence, participation approval, provider enablement, coverage,
  and application transactions are independent operations.
- Provider participation requests are auto-approved and enabled by default. A
  manual approval policy can preserve the operator-review path; providers can
  later disable and re-enable approved participation.
- Providers and operators can deactivate coverage. Provider removal of coverage
  does not disable the provider; reactivation after operator deactivation follows
  the domain's request policy rather than silently undoing that decision.
- Multiple providers can participate in the same offering and zonity.
- Business tools are platform-wide and provider-controlled; operator tool UI
  remains outside this phase.
- Preserve host-root entry selection, explicit audience paths on LAN/IP access,
  separate login/PWA metadata, and the administrator console experience.

## 3. Review findings to resolve

These are the original source-review findings. Section 15 records their implemented
dispositions and verification; mock-only tests are not database evidence.

| ID | Finding | Required disposition |
| --- | --- | --- |
| F01 | Provider offering client URLs and handler parsing disagree about an extra `offerings` segment. | One canonical resource contract, handler/client contract tests, no suffix-specific ingress rules. |
| F02 | offering-svc checks a duplicate membership table that provider onboarding does not populate. | Provider service is authoritative; remove duplicate staff/master-data ownership and use an authenticated provider interface. |
| F03 | Approval/enablement state is joined in the UI but omitted from offering discovery/order predicates. | A common eligibility policy enforced server-side by all affected operations. |
| F04 | Offering update/status/coverage mutations use a read-authorized lookup. | Explicit action-specific write authorization, checked against the resource's real provider. |
| F05 | Customer offering ingress uses appliance bearer ForwardAuth while the customer app has a separate session. | Customer APIs authenticate the customer audience/session and check resource eligibility. |
| F06 | Discovery selects catalog_slug but omits it from Scan destinations. | Correct projection/scan contract and PostgreSQL integration coverage. |
| F07 | Order lines are inserted before the parent order despite an immediate foreign key. | Repair existing transaction ordering and atomicity without adding a new application workflow. |
| F08 | Idempotency hashes include generated correlation metadata. | Hash normalized business input; exclude transport/tracing metadata; test retries and conflicting reuse. |
| F09 | Catalog enabled state is global and operator provider listing is unscoped. | Separate definitions from operator-scoped availability; scope provider and approval queries consistently. |
| F10 | ProviderPage mixes profile, staff, catalog, participation, configuration, and tools; fetches all data together and hides some failures as empty results. | Split route pages, scoped data loading, explicit loading/empty/error states, and authoritative participation responses. |
| F11 | Approval review resets enabled=false even when repeating approval of an already-approved request. | Idempotent decisions; approval mechanics cannot overwrite provider preferences on replay. |
| F12 | Request creation validates slug shape but not authoritative catalog availability; enablement lacks a complete eligibility check. | Validate domain existence, scope, operator availability, membership, and lifecycle at the correct operation boundary. |
| F13 | Old provider/channel tables and routes, role aliases, and unreachable member handler branches remain. | Consumer inventory, explicit replacement/removal list, then remove redundant code/config/docs/tests together. |
| F14 | UI menus/switches and branding are implemented ad hoc; scoped utility-class overrides hide inconsistent styling. | Shared semantic components/tokens, existing menu reuse, keyboard/focus/read-only behavior. |
| F15 | UI tests mock the backend and service HTTP handlers have no tests; SQL paths lack integration coverage. | Handler, database, policy, and cross-boundary contract tests as foundation gates. |
| F16 | Provider context selects the first provider and first-provider role implicitly. | Make the active context explicit; role belongs to the selected provider, even if the current UX permits only one. |
| F17 | Generic order/listing fields currently imply commercial, zonity-bound workflows for every application. | Keep legacy commerce behavior isolated; do not make its tables or lifecycle a foundation requirement. |
| F18 | Readiness checks only database connectivity while schema setup runs asynchronously; service flow logging is sparse. | Readiness includes required initialization; consistent request/decision logs with durable service logging and correlation. |

Primary review locations: `services/offering-svc/internal/httpapi/handler.go`,
`services/offering-svc/internal/offering/{catalog.go,store.go,schema.sql}`,
`services/provider-svc/internal/{httpapi/handler.go,provider/offering_access.go}`,
`services/controlplane-ui/src/{client.ts,pages/ProviderPage.tsx}`,
and the offering ingress/ForwardAuth boundary.

## 4. Ownership and dependency direction

| Owner | Authoritative responsibilities | Consumers use |
| --- | --- | --- |
| Authentication/identity | Credentials, sessions, principal, customer/zonity membership | Principal and membership APIs |
| Operator account administration | Operator accounts and employee memberships | Scoped account/membership interfaces |
| provider-svc | Provider profiles, active state, staff memberships/roles, provider tool preferences | Provider authorization/context API |
| offering-svc foundation | Definitions, operator availability, participation, offering access approvals, optional coverage | Catalog, participation, eligibility, and coverage interfaces |
| Application module | Its own configuration, schemas, rules, transaction types, UI, business permissions | Module API and explicit exported interfaces |
| GeoData | Stable zone identity, geometry and zone metadata | Geo APIs |
| Shared approval library | Request/decision mechanics and storage contracts | Registered domain adapters |
| Channel integration | Platform delivery/adapters | Notification/delivery interface |

Move offering participation and its approval adapter from provider-svc into the
offering foundation. Provider service must not depend on offering service for
profile or staff operations. Offering service consumes provider authorization;
the browser is not the authority joining those decisions.

No cross-database reads or foreign keys. No application imports another module's
repository, SQL models, unexported packages, or table names. Opaque IDs are allowed
references, not permissions. Reference caches are not independent authorities:
document refresh/invalidation and stale/failure behavior before using one.

Within one runtime, use small typed interfaces and explicit dependency injection;
an HTTP hop is not required for a local module call. Across runtimes, use bounded,
authenticated APIs with documented errors/timeouts. Consumers receive purpose-built
values, not entire foundation database rows. Do not introduce synchronous dependency
cycles or a generic unrestricted internal database/API gateway.

## 5. Application module contract

Applications own their design. Foundation integration provides identity context,
authorized provider/operator/zonity references where needed, participation checks,
approval mechanics, observability, and navigation registration. It does not mandate
an order, product, payment, price, delivery workflow, or customer-zonity relationship.

Registration is explicit and compiled with the signed product. A small descriptor
identifies the stable slug, module key, supported audiences, implementation status,
and optional scope/configuration requirements. YAML contains metadata, not arbitrary
executable rules, SQL, external plugins, or a workflow programming language.

Catalog registration and executable module registration must agree. Definition-only
entries remain distinguishable from runnable applications and cannot be exposed as
working applications merely because an availability switch is on. No runtime code
download or dynamic plugin acquisition is introduced.

Each module owns its routes, validated DTOs, business service, repository, schema
objects, tests, and customer/provider UI entries. Module-owned SQL objects may live
in the offering database initially with distinct ownership/names; sharing a database
does not authorize table access. Prefer separate package boundaries enforced by
imports and tests. Shared primitives are extracted when there is demonstrated reuse.

Proposed layout (names are implementation targets, not existing directories):

```text
sdk/golang/approval/                   reusable mechanics and contracts
services/offering-svc/internal/
  catalog/                            definitions and operator availability
  participation/                      participation and approval adapter
  coverage/                           optional offering coverage and adapter
  authorization/                      shared eligibility service
  modules/                            future application-owned packages
  commerce/                           isolated existing generic commerce behavior
services/controlplane-ui/src/
  platform/{api,session,components}/
  workspaces/{customer,provider,operator}/
  offerings/registry.ts
  offerings/<module>/                 future module-owned UI/API/types
```

Do not add empty application packages or a speculative framework during this phase.
Existing generic commerce is repaired and isolated, not expanded into water-can.
Money, idempotency, or notifications are optional dependencies for a module, not
mandatory fields on every foundation entity. Business tools keep a separate catalog
and eligibility policy, even if they reuse visual components or module conventions.

## 6. Reusable approval mechanism

### 6.1 Shared mechanics and domain policy

Implement a focused Go library/module initially, not a dedicated approval pod or
central business database. Reuse request identity, transitions, decision concurrency,
history, deduplication, and audit behavior. Each owning domain registers a typed
adapter defining:

1. Request kind, payload version, and input validation.
2. Authoritative target existence and operator/provider/zonity scope.
3. Who may submit, list, view details, and decide; self-approval policy.
4. Whether approval is required or a documented auto-approval policy applies.
5. What an approved/rejected decision means for the domain operation.
6. Whether cancellation, expiry, resubmission, or later revocation is supported.

Examples of adapters are offering participation, optional coverage, and future
zonity membership. The shared engine does not equate zonity admins with operators
or grant an appliance administrator universal approval authority.

### 6.2 Request model and states

Use opaque request IDs with kind/version, domain owner, target reference,
authoritative scope, requester principal, immutable submitted intent, request
version, timestamps, decision actor/reason, and append-only decision history.
Store only necessary request data; do not copy whole business entities into JSON.
Browser-supplied target/scope values must be resolved and authorized server-side.

Core states are `pending`, `approved`, and `rejected`. Cancellation or expiry are
optional declared policies; do not add a universal `withdrawn` state. Domain active,
inactive, enabled, suspended, and fulfilled states remain outside approval status.
An approved decision does not become rejected because a domain object is disabled.

Resubmission after rejection creates a new attempt linked to the previous one;
preserve the old decision. Define a natural request key per kind to prevent multiple
pending requests for the same intent. Repeating identical submissions/decisions is
idempotent; competing decisions use optimistic version checks or row locking and
return a typed conflict. Do not overwrite provider enablement or replay side effects.

### 6.3 Atomicity and decision effects

The domain owning an operation also owns its approval records. Use the shared
library through a transaction-aware repository contract. Revalidate permission and
current domain preconditions at decision time; reviewer assignments can change.
Persist the decision, domain mutation, and required audit event atomically in that
domain's database. A failed domain mutation cannot leave an approved request that
claims the operation succeeded. Auto-approval goes through the same audited path
with a policy/version and system actor.

For later cross-service or asynchronous effects, commit a durable outbox record
with the decision, use idempotent consumers and retries, and track effect delivery
separately from decision status. Do not claim a cross-database transaction or let
notifications grant access. Add asynchronous infrastructure only when an actual
consumer needs it; local domain changes should remain transactional.

Approval does not replace runtime authorization. Operators disabling availability,
providers disabling participation, and staff losing membership take effect under
their domain policies without rewriting approval history. Disablement blocks new
eligible operations but must preserve authorized history and access needed to
resolve existing work according to the application's own rules.

### 6.4 API and UI reuse

Use consistent request/list/detail/decision DTOs, typed errors, reason fields,
pagination, request versions, and audit metadata. Domain-owned API prefixes remain
the routing boundary; do not create a second generic API exposing arbitrary target
tables or dispatching unregistered request kinds.

The reusable UI includes scoped request queues, status badges, detail/reason views,
and accessible decision controls. Domain presentation supplies meaningful summaries
and valid actions. The server returns authorized actions; the UI is not a permission
check. A single queue must not reveal requests across unauthorized scopes.

Initially reuse components and API conventions in domain-specific queues. If an
actual workspace needs a combined inbox, provide an authorized composition endpoint
with stable pagination and availability semantics. Do not centralize decision
authority or fan out to every future module on every page load.

Existing zonity auto-join behavior, including the no-admin policy, is inventoried
and preserved. Its eventual adapter adoption must retain existing membership rules;
this plan does not implement a new zonity-admin request product or approval UI.

## 7. Foundation workflows and eligibility

### 7.1 Participation

Profile completion -> available operator catalog -> provider request ->
default auto-approval and enablement -> application entry becomes available when
implemented. A manual approval policy may insert an authorized operator decision
before provider enablement without changing the participation boundary.

Keep one participation record per `(provider_id, offering_slug)`, carrying its
operator ownership and current approval reference. Approval attempts are separate
history. Provider preferences are not columns on an approval-request history row.
Define domain suspension/deactivation separately from provider enablement so a
provider cannot undo an operator restriction by toggling its own preference.

### 7.2 Coverage and scope

Applications declare their actual scope needs. Foundation coverage is optional and
does not force every application to be zonity-bound. Validate zonity IDs through
the owner API. Offering coverage requests remain independent of profile and
participation creation; reuse the approval mechanism where review is required.
Do not introduce application-specific coverage, schedules, or fulfillment rules.

### 7.3 Effective eligibility

For operations requiring participation, evaluate operator availability, active
provider, approved/non-suspended participation, provider enablement, and action
permissions. Apply coverage/customer membership only where the application contract
requires it. Application readiness and business constraints belong to its module.

Use the same foundation policy for catalog presentation, configuration, publication,
discovery, and transaction admission, with action-specific rules. Disabling service
must still allow authorized historical reads and appropriate configuration/removal
actions. Recheck admission at write time; discovery results are never an access token.
Document consistency and availability behavior for cross-service checks; fail closed
on unavailable authoritative admission checks rather than trusting stale UI state.

Operator availability is keyed by `(operator_account_id, offering_slug)` independently
of catalog definitions. Provider operations resolve operator ownership from the
persisted provider relationship. Keep the current single-account product constraint;
test isolation with multiple scoped fixtures without enabling unsupported account
creation/region-assignment UI. Account assignment remains an explicit resolver:
one eligible account resolves, zero/multiple ambiguous accounts fail clearly.
Do not silently choose the first/default account once ambiguity is possible.

Future geographic assignment consumes a validated provider location and declared
operator operational areas through an assignment interface. Keep location capture,
provider identity, regional assignment, and zonity coverage distinct; OTP alone
does not determine a service region. This phase does not implement region matching
or override the accepted one-operator-account-per-appliance ADR. Any later expansion
of that product constraint requires its own explicit decision.

## 8. API foundation

- Keep prefix-based routing and established `operator-offerings` terminology.
  Settle exact resource paths before implementation and update every producer and
  consumer together; avoid broad URL renaming solely for aesthetics.
- One catalog query can return definitions plus authorized participation state,
  with filters for enabled/approval status. Pagination/filter semantics are shared.
- One participation resource controls provider enablement; request history and
  operator review use the reusable approval contract. Avoid parallel overlapping
  enable/request APIs with ambiguous ownership.
- Full catalog replacement remains one atomic operator request as agreed; add a
  version/precondition so concurrent edits or a changed catalog cannot silently
  overwrite another user's changes.
- Domain mutations check active principal, audience, membership, real target owner,
  operator scope, and action permission. A nested provider ID must match the actual
  resource owner; read access never implies write access.
- Customer APIs use customer sessions and applicable zonity membership checks.
  Provider cookies and appliance administrator credentials cannot substitute.
- Use audience-neutral principal terminology internally instead of assuming every
  authenticated person is an operator user. Change trusted headers only with all
  ForwardAuth, proxy, ingress, handler, and test consumers updated together.
- Document internal authentication, trusted-header replacement, network exposure,
  request limits/timeouts, correlation propagation, typed error/status mappings,
  and sensitive-data redaction. Keep internal APIs inaccessible to browsers.
- OpenAPI must include provider/customer/internal contracts as applicable, not just
  operator projections. Generate shared wire types and verify client/handler paths.
- Idempotency covers stable business intent, with atomic writes, scoped keys,
  conflict behavior, concurrency checks, and replay-safe effects.

## 9. UI foundation and preservation

Split ProviderPage into focused route pages and load active provider context once
in the shell. Provider role/permissions belong to the resolved provider context.
Fetch only the data displayed, cancel/ignore stale requests, and keep catalog,
participation, and tool failures distinct. Do not render a failed fetch as a genuine
zero count or empty state. Replace substring routing with explicit route definitions.

Preserve the enabled-offerings tab: one card per enabled participation, an always
available `Enable offering +` catalog action for zero/nonzero results, and a
three-dot menu with authorized disable action. The catalog shows saved switch
state; unapproved entries explain the request path and cannot bypass approval.
Card entry navigation is registered by implemented modules, not hardcoded in a
growing provider page. Do not infer one product/configuration from `find()` when
the application supports multiple records.

Keep customer, provider, operator, and appliance shells distinct. Share semantic
brand tokens and reusable cards, switches, menus, forms, queues, and feedback.
Reuse the existing row-action component; replace utility-color override patches
gradually with component styles. Include keyboard operation, visible focus,
read-only/permission states, saving/error feedback, mobile layouts, and reduced
motion. Reuse a common join/discovery controller where the dialog and full-page
customer flows duplicate behavior, while preserving their entry experiences.

The customer application registry can show usable applications for the current
authorized context. A future aggregate activity/orders page may compose module
summaries with deep links; no universal transaction schema or implementation is
required now. Business-tool UI keeps enabled-only and full-catalog views and must
distinguish definitions from implemented functionality.

## 10. Deletion and documentation inventory

Before deletion, record callers, storage readers/writers, chart secrets/env,
network policies, recovery references, docs, tests, and packaging consumers.

Candidates are duplicate offering-owned provider master/membership tables,
obsolete provider-channel event APIs/storage/auth secret plumbing, unreachable
member handler branches, redundant role/path aliases, duplicated request state
implementations, ad hoc UI controls, and stale architecture claims. Shared
communication infrastructure, ordinary appliance users, and supported LAN/PWA
entry paths are not obsolete merely because provider-specific plumbing is removed.

The earlier architecture and onboarding plans contain historical contradictions
about users, channels, migrations, and participation. This document supersedes their
future foundation recommendations; existing behavior is verified against code and
current API contracts. Update ADRs, DESIGN.md, route map, OpenAPI, API docs, examples,
and consumer tests in the implementation slice that changes a contract. Do not mark
the planned target as already implemented.

### 10.1 Required cleanup and code-reorganization work

Cleanup is part of each foundation slice, not an optional final polish pass.
For every item below, record the old locations, final owner, consumers to move,
obsolete paths to delete, and verification evidence. Moving a large file without
changing its dependencies does not satisfy a boundary change.

| ID | Current area | Reorganization or removal | Completion evidence |
| --- | --- | --- | --- |
| R01 | offering-svc's mixed catalog, configuration, coverage, authorization, and order code | Split by the owners in section 5; keep existing commercial behavior in a bounded commerce package. Domain services coordinate behavior; repositories own SQL; HTTP handlers own transport. | Foundation packages do not import commerce or require order/product/price fields. Existing commerce operations still pass their tests. |
| R02 | Provider-owned access-request code plus offering-owned catalog code | Move participation and its approval adapter into the offering owner, separating current participation from immutable request/decision history. Remove the old provider implementation after consumers switch. | One writer/authority for participation; no dual routes writing competing records; operator proxy registrations and UI clients address the new owner. |
| R03 | Duplicate provider masters, memberships, aliases, and opaque reference caches in offering storage | Remove duplicate provider authority. Keep only justified local opaque references, with a documented lifecycle and authoritative status check. Normalize provider role names at their owner. | No application SQL reads copied staff roles; provider removal/inactivation cannot be undone by an offering reference upsert. |
| R04 | Large HTTP handler files and string-based path parsing | Separate route registration, resource handlers, input validation, and shared transport/error helpers. Declare resource identifiers explicitly and check parent-child ownership. Remove unreachable member branches and superseded aliases. | Real-handler route tests cover every supported method/path and malformed nesting; unknown routes fail clearly; no suffix-dispatch ingress exceptions. |
| R05 | Broad Store interfaces and mixed transport/persistence models | Use small interfaces defined by consuming domain services; separate API DTOs from storage records and approval adapters. Inject dependencies in the runtime composition root. | Application packages can be tested using public contracts without importing SQL implementations or another owner's internal models. |
| R06 | Duplicated approval state machines, permission checks, dedupe and decision audit logic | Extract the common mechanism once; retain request-kind adapters, scope policy, repositories and domain effects with the owner. Remove the replaced mechanism in the same adoption slice. | Mechanism plus adapter tests demonstrate reuse, atomicity and authorization without a generic table-dispatch API. |
| R07 | ProviderPage, OperatorProvidersPage, and ApplicationWorkspacePage orchestration | Split profile/staff, catalog, enabled participation, approval queues, tools, and discovery into focused pages/controllers. Retain audience-owned shells and extract duplicated discovery behavior. | A route loads only relevant data; provider/zonity context changes cannot show stale results; page failures do not erase unrelated successful data. |
| R08 | The large shared UI client and hand-maintained wire types | Split domain/audience clients using one shared transport for credentials, typed errors, cancellation, and correlation. Generate wire DTOs from authoritative contracts; keep view models local to UI features. | No broad client import brings appliance-only operations into an application module; OpenAPI/client/handler consistency checks pass. |
| R09 | Shared styles.css, utility-color overrides, and ad hoc controls | Move audience/feature styles beside their owners; centralize semantic brand tokens and shared UI components. Reuse the existing menu and consolidate switches, fields, request status and async feedback. Delete replaced selectors/components. | Provider/operator/customer/appliance visual boundaries survive; keyboard/mobile/error/read-only states work; obsolete style overrides are absent. |
| R10 | Hardcoded navigation lists, substring matching, and catalog/module metadata duplicated across code | Use explicit route definitions and a small typed registry with validated metadata. Keep navigation registration separate from eligibility and domain authority. | Duplicate/missing slugs or routes fail validation; definition-only entries cannot advertise an executable application. |
| R11 | Obsolete provider-channel routes, event storage, token secret/env and docs | Trace every caller and remove provider-specific remnants together, including packaging/chart consumers where present. Preserve shared channel/auth delivery interfaces. | No orphan secret/env/mount/policy/route remains; existing OTP and platform communication checks pass. |
| R12 | Schema initialization spread across large SQL files and startup routines | Group schema objects by owner, define deterministic initialization order, and expose successful initialization to readiness. Keep DB transaction control explicit at the domain service boundary. | No duplicate table ownership or cross-database constraint; initialization is repeatable; readiness stays false after schema failure. |
| R13 | Repeated role/status strings, principal assumptions, and default-account fallbacks | Define canonical domain-local states and permissions; keep audience-neutral principal/context contracts and explicit assignment resolution. Remove redundant fallback/alias branches only after caller replacement. | No browser-supplied scope or appliance administrator role becomes implicit application authority; ambiguous assignment fails instead of choosing a first account. |
| R14 | Test suites centered on mocked UI/catalog paths | Organize mechanism/unit, real-handler contract, PostgreSQL integration and boundary tests near the owner. Add shared test builders and deterministic clocks/IDs only where useful; remove stale fixtures for deleted paths. | Actual routes and persistence are exercised; tests distinguish preconditions, conflict, forbidden and dependency failures; no application-specific cases are introduced. |
| R15 | Build/workspace/container contexts and documentation referencing moved code | Audit module lists, go.work participation versus deliberate GOWORK=off builds, local replace/vendor inputs, Makefile test discovery, UI entrypoints, container COPY paths, and signed packaging inputs. Update only proven consumers. | New shared approval code is present in offline builds and verified by root checks; no module is silently skipped; removed files are not required by image assembly. |
| R16 | Repeated startup, internal-client and request-observability plumbing | Reuse existing servicehealth and logging/transport facilities where compatible; give initialization, shutdown, timeouts, trusted headers and redaction clear owners. Avoid a new general-purpose service framework. | Required logger/dependency wiring is validated at construction; code-level flows reach durable service logs; dependency failures and shutdown are bounded. |
| R17 | Historical plans, route maps, examples and naming that disagree with code | Establish the current contract and this target plan as explicit references. Correct or archive superseded claims, remove dead links/examples, and update ADRs where an accepted decision changes. | Developers can identify current behavior versus planned behavior without comparing contradictory documents; runtime and deployment names change only for a concrete reason. |

The ledger applies to application foundation dependencies. It does not authorize
an unrelated rewrite of appliance administration, installer internals, third-party
dependency pins, or already-separated systems. Prefer coherent owner-level moves
over formatting-only churn; preserve user changes and keep each slice reviewable.

### 10.2 Dependency and data access rules

- Runtime entrypoints construct services, repositories and adapters. Domain code
  receives dependencies explicitly; no hidden global service locator or registration
  side effects. HTTP code translates requests/responses and calls a domain service.
- Domain policy is evaluated once through its authoritative interface per operation,
  with transaction-time checks where required. UI predicates and cached permission
  labels do not become alternative business-rule implementations.
- A module exports deliberate operations and stable result types. Callers cannot
  obtain its DB handle, repositories or mutable internal state through the interface.
  No generic shared `utils`, `models`, or all-domain Store becomes the new coupling point.
- Owned schema groups initialize deterministically and share transactions only
  through an explicit same-database transaction boundary. Connection strings, table
  names and foreign keys never become a cross-service integration contract.
- Shared libraries remain small and domain-neutral. Application-specific policies
  must not move into the SDK merely to reduce file duplication. Shared code has
  named maintainers/ownership in documentation and explicit build/test discovery.
- Add import/dependency checks for prohibited foundation-to-application and
  cross-module repository access. Keep UI feature modules dependent on their API
  contracts and platform primitives, rather than page files in another workspace.

### 10.3 Removal and cutover discipline

For each ownership move, first document the destination contract and caller graph,
then add meaningful boundary coverage, switch all producers/consumers, and remove
the obsolete implementation/configuration in that slice. Search for old routes,
table references, import paths, secret/env names, aliases, test fixtures and docs.
Any retained reference requires an explicit reason and owner; do not retain a second
implementation as an undocumented compatibility fallback.

Use the fresh-install baseline already agreed for schema ownership changes; no
speculative migration framework is required. Code reorganization must still preserve
normal enable/disable semantics, authorized history, bootstrap behavior and signed
artifact contracts. Do not conflate schema deletion in source with authorization
to erase a running appliance. Real deployments/reset execution remain separate.

### 10.4 Ongoing maintainability gate

Foundation review must include dependency diagrams, the completed R01-R17 ledger,
the deletion inventory, generated-contract checks and the change-to-check matrix.
Record file moves separately from behavior changes where practical. A cleanup item
is complete only when the replacement works and the obsolete readers/writers and
configuration are gone; exceptions must be documented with a concrete rationale.

The foundation must support a synthetic application consumer through exported
contracts without importing commercial data/workflows, editing each audience's
central page, or adding installer logic. This is a structural test of extension
points, not a scaffold for water-can or another real application.

## 11. Deployment and three-repository boundaries

Retain provider-svc and offering-svc deployments, existing database separation,
and shared static UI delivery initially. Approval mechanics and application modules
are code modules, not a pod/container/namespace/database server per workflow.
Keep operator-account administration in its existing boundary for this phase.

Adding a compiled application module should not require installer edits, another
capability/profile, target-specific bundle inputs, or extra ingress suffix rules.
Extract a deployment only for concrete scaling, failure-isolation, dependency,
security, or release requirements. Any future extraction needs explicit APIs,
storage ownership, recovery, and operational evidence before topology changes.

| Repository | Foundation work |
| --- | --- |
| appliance-code | Domain/module boundaries, shared approvals, schema ownership, APIs, UI, auth, chart routes/policies where proven necessary, tests, and canonical documentation. |
| appliance-ctl | Review selected image/config/secret/readiness/recovery contracts. Change only consumers affected by an actual service/database/config contract change. |
| appliance-release | Review signed image/chart/catalog export and validation. Change only affected assembly/validation consumers; no new artifact per application module. |

Walk export -> release-input -> signed bundle -> preload/import/tag -> Helm config
-> authentication/service routing -> observable operation for any affected packaging
or deployment contract. Preserve offline install/operation, digest pins, numeric
UID/GID, non-root/read-only workloads, durable logs, and recovery ownership.

Fresh-install schemas and factory-reset testing are the current product baseline;
do not build speculative compatibility/migration layers for nonexistent production
data. Preserve application history during normal enable/disable operations. Avoid
changing install, reset, refresh, or recovery semantics as a side effect of this work.
Real build/target runs require explicit user direction; no runtime file edits or
remote hot fixes are part of local foundation development.

## 12. Implementation phases and gates

| Phase | Deliverable | Exit gate |
| --- | --- | --- |
| 0. Contract baseline | Final ownership/path/state maps, caller/deletion inventory, scope-specific permissions, preserved workflow list, and R01-R17 destinations/consumers. | Every review finding and cleanup item mapped to a phase and consumer; no application behavior added. |
| 1. Correctness baseline | F01-F08 repairs to existing routes/auth/SQL/idempotency, explicit target ownership checks. | Actual HTTP handlers and PostgreSQL tests cover existing operations, reader/writer separation, retry/conflict behavior, and customer sessions. |
| 2. Approval module | Reusable mechanics, transaction adapter, versioned decision/history contract, offering participation adapter. | Shared mechanism tests plus a non-product test adapter demonstrate reuse; replay/race/failure tests pass. No new zonity-admin workflow. |
| 3. Domain alignment | Participation ownership moved; definitions/operator availability split; coverage and eligibility interfaces; F09/F11/F12/F16/F17. | No duplicate membership authority; correct scope, participation, and runtime eligibility; cross-service failure behavior verified. |
| 4. UI/API organization | Focused pages/clients, composed participation responses, shared controls, exact routing, F10/F14. | Existing provider/catalog/tools and customer/operator entry behavior preserved; accessibility and mobile review complete. |
| 5. Cleanup and operational gate | F13/F15/F18, obsolete consumer removal, docs/contracts, initialization/readiness/logging, complete integration checks. | No stale routes/secrets/readers; edited repos verify; foundation ready for a separately designed application. |

Each phase is independently reviewable. Do not leave old/new authorities writing
the same relationship in parallel. Make ownership transfers atomic at the chosen
fresh-install cutover and update all affected consumers in the same slice. Do not
implement water-can to satisfy a foundation acceptance gate.

Cleanup sequencing: phases 1-3 carry R01-R06, R12-R13 and their route/schema
consumers; phase 4 carries R07-R10. R11 removal belongs with the owning API/chart
slice. R14-R17 apply throughout, with phase 5 auditing completion rather than
postponing all cleanup until the end. Track every ledger item explicitly, including
any evidence-based decision to retain a component.

## 13. Change-to-check matrix

| Area | Required evidence |
| --- | --- |
| Identity/bootstrap | Administrator versus operator/provider/customer isolation; general users retained; account before staff; bootstrap and normal operations share logic. |
| Provider membership | Multiple providers/staff fixtures, provider-specific roles, removed/inactive membership, forged IDs, read-only users denied mutation. |
| Operator scope | Availability/provider/approval isolation with two scoped fixtures; single-operator resolver handles zero/one/ambiguous inputs deterministically. |
| Approvals | Submission validation, request dedupe, decision auth, current permission recheck, concurrent decisions, retry replay, resubmission history, auto-approval audit, atomic rollback. |
| Boundaries | A synthetic test consumer uses exported contracts without foundation table access; tests forbid cross-module repository imports. No application-specific workflow required. |
| Cleanup/reorganization | R01-R17 tracked; removed routes/tables/imports/secrets/env have no unexplained consumers; root verification discovers all shared modules; offline image contexts contain moved code; no parallel authority remains. |
| Eligibility | Disabled catalog/provider/participation/coverage and unavailable dependencies reject appropriate new actions; authorized history remains accessible. |
| API/DB | Client-to-real-handler routes, strict request validation, typed errors, real PostgreSQL constraints/transactions/projection scans, stable idempotency hashes, concurrent edits. |
| UI | Zero/nonzero enabled cards, persistent catalog link, saved switches, menus, approval/read-only states, failures versus empty data, route isolation, mobile and keyboard behavior. |
| Communications | Provider-specific channel plumbing removed without breaking platform OTP, shared delivery, audience routing, or installed PWA login. |
| Operations | Schema initialization readiness, correlation and durable redacted logs, internal API authentication/exposure, service dependency failure semantics. |
| Packaging/recovery | Unchanged signed artifact contract unless explicitly revised; correct preload/config/readiness and database recovery consumers for every actual change. |

Run focused checks and mandatory `make verify` in every edited repository. Existing
mock-only UI tests and catalog tests are insufficient evidence for API/database
behavior. Record any unrelated baseline failure separately; do not expand scope
by changing dependency pins or unrelated deployment capabilities.

## 14. Foundation completion criteria

The foundation is complete when ownership is singular, shared approvals have a
transactionally correct offering adapter and a generic reuse test, application
consumers can integrate through documented contracts without accessing foundation
tables, existing supported workflows pass the matrix, obsolete implementations
are removed, the R01-R17 cleanup/reorganization ledger has evidence or explicit
retention decisions, and operational/release contracts are verified.

The next application then receives its own requirements/design review, schemas,
permissions, UI, and tests. No water-can or other application-specific product
implementation is included in this foundation completion claim.

## 15. Implementation and cleanup audit

The final layout keeps cohesive foundation files in `offering-svc/internal/foundation`
and preserves existing commercial behavior in `internal/commerce`. It deliberately
does not create empty catalog/coverage/authorization packages or a service per
workflow. Future applications consume explicit interfaces or authenticated APIs.
The current contract is [application-foundation.md](application-foundation.md).

### Findings

| Findings | Implemented disposition and evidence |
| --- | --- |
| F01, F04 | Canonical prefix handlers; explicit provider-parent ownership and action-specific writes. Real-handler nesting/authorization tests. |
| F02, F03 | Provider-owned authenticated directory; shared eligibility consumed through foundation interfaces. No copied staff table. PostgreSQL eligibility/admission and inactive-provider tests. |
| F05 | Customer-cookie ForwardAuth through application-identity; actual request-zone membership verified; history remains principal-owned. Audience and membership tests. |
| F06–F08 | Correct projection scanning, parent-before-lines writes, normalized business-input idempotency. Real PostgreSQL retry/conflict/rollback/concurrency tests. |
| F09, F12 | Account-scoped availability and provider/approval lists, persisted provider ownership, versioned atomic catalog replacement, authoritative admission checks. Two-scope fixtures and transaction tests. |
| F10, F14, F16 | Focused workspace pages/clients, selected-provider roles, resource cancellation, shared controls and explicit feedback. UI route, stale-response, keyboard/read-only tests. |
| F11 | Shared pure decision mechanics; identical replay preserves participation preferences; decision/effect/audit commit together. SDK and PostgreSQL replay/rollback tests. |
| F13 | Removed provider-owned participation writer, channel event sink/storage, secret/env consumers, aliases and obsolete role bypasses. Caller search and chart/handler tests. |
| F15, F17 | Separate commerce owner, synthetic non-product module/approval consumer, import/SQL boundary tests, real database and handler suites. No water-can implementation. |
| F18 | Schema-gated readiness, bounded initialization/shutdown/internal calls, correlation and durable redacted logs. Lifecycle, chart and installer ownership tests. |

### Reorganization ledger

| Item | Final owner, cutover/removal and evidence |
| --- | --- |
| R01 | Old `internal/offering` removed. Foundation owns catalog/participation; commerce owns existing listings/coverage/orders. Import and SQL-boundary tests. |
| R02 | Provider access-request code/table removed; offering foundation is sole writer. Metadata proxy, provider clients and OpenAPI target the offering prefix. |
| R03 | Provider directory resolves active memberships and ownership; commerce retains opaque IDs only, with no copied active/staff state. Inactive-provider/two-scope tests. |
| R04 | Resource-focused HTTP files and consumer interfaces; malformed parent paths rejected. Real-handler tests cover supported routes and deleted aliases. |
| R05 | Foundation `AccessPolicy`, optional transaction eligibility and provider-directory interfaces; HTTP consumer-specific stores. Explicit composition roots. |
| R06 | `sdk/golang/approval` owns pure version/replay/transition mechanics. Domain adapters own natural keys, permission, immutable attempts and atomic audit/effects. No generic table-dispatch API. |
| R07 | Provider profile/staff/catalog/enabled/tools and operator provider/catalog/request pages; shared customer nearby controller. Route isolation and stale-response tests. |
| R08 | Audience/domain clients share transport and generated OpenAPI DTOs. Removed replaced broad-client facade methods. Type-generation and client contract checks. |
| R09 | Semantic workspace controls/feedback and owner-local styles preserve audience branding. Keyboard, read-only and error-state tests; obsolete utility overrides removed. |
| R10 | Exact route resolution and compiled module registries with synthetic tests; definition-only metadata cannot advertise an implemented application. |
| R11 | Removed provider-channel route/storage/forwarder/env/secret/policy. Shared WhatsApp OTP delivery and platform channel configuration retained and tested. |
| R12 | Schema groups initialize foundation then commerce; provider schema remains separate. Successful schema setup plus DB ping required for readiness. |
| R13 | Canonical provider roles, explicit active context and strict audience/member checks. Administrator scope never substitutes for operator membership. Bootstrap creates the business account before staff using normal operations. |
| R14 | Owner-local SDK/handler/policy/PostgreSQL/boundary/UI tests; private socket-only `sdk/golang/testdb` harness. Root integration target fails if local PostgreSQL tools are missing. |
| R15 | Root discovery includes new SDK modules; offline service vendors include shared code. Supported-profile artifact/preload/auth/readiness/log consumers audited across code/ctl/release. No image pins or bundle formats changed. |
| R16 | Existing servicehealth SDK owns lifecycle/logging/correlation; bounded provider API consumes its request ID. Required dependencies validated. Installer prepares fixed-owner 2755 log paths; diagnostics inspect them read-only. |
| R17 | Current architecture/API/route/identity docs and DESIGN updated; contradictory old onboarding/architecture plans replaced by explicit references. No compatibility aliases or migration machinery. |

### Retention decisions

- Existing generic commerce remains isolated to preserve already-supported APIs.
  It is not the required data model for a future application. Optional coverage and
  future zonity-admin approval products must receive their own domain design;
  this phase does not invent a universal geographic approval workflow.
- Approval storage and transaction control stay with the domain. A shared SQL
  repository, distributed transaction layer or global approval service would add
  coupling without an actual consumer and is deliberately absent.
- Authentication wire header names retain the shared trusted-header
  contract. Domain code uses actor/principal terminology; browser headers are replaced
  at authentication boundaries. A sweeping unrelated header rename is unnecessary.
- Installer log preparation uses existing lifecycle paths, including application
  refresh. This is required for read-only non-root workloads; it adds no data upgrade
  or legacy-schema conversion path. No running appliance data was changed.

### Verification record

Local verification on 2026-12-08:

- `make verify` in appliance-code: build, lint, module/race/UI tests, packaging
  contracts, local curl checks, coverage and static Helm render/lint.
- `make verify` in appliance-ctl: native/Linux builds and vet, unit/race tests,
  schemas/fixtures and dependency-drift checks.
- `make verify` in appliance-release: shell/help/config and artifact-contract checks.
- `make test-foundation-integration`: private local PostgreSQL suites with the
  race detector for provider, foundation, existing commerce and HTTP/adapters.
- UI: 177 tests across 34 files, typecheck, production build and generated-contract
  checks. Definition-only/synthetic fixtures introduce no product application.
- Offline temporary vendoring comparison and `git diff --check` across repositories.

The standalone PostgreSQL helper has no standalone coverage target requiring
`covdata`; its behavior is exercised by the real integration suites. The pure
approval mechanism has 100% statement coverage. Existing Vite chunk-size advice
remains a build warning and is not a failed gate.

All checks use local temporary resources. Real build/publish/install/reset execution
and runtime configuration/data changes are outside this implementation audit.
