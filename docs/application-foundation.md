# Application foundation

This contract describes the foundation implementation. The implementation and
cleanup inventory is in [the plan](application-foundation-plan.md); public wire
types are generated from [OpenAPI](openapi/control-plane-v1.yaml).

The follow-on [API product and verification plan](api-product-and-verification-plan.md)
defines the planned contract enforcement, regression suites, coverage evidence,
and cross-repository release gates.

The [platform consolidation plan](application-platform-consolidation-plan.md)
sequences the next composition, account-scope, configuration, UI and lifecycle
cleanup across all three repositories. Full local API verification remains an
explicit target or the release scripts' opt-in `--verify-local` option.

## Ownership

Provider service owns profiles, staff authorization, and business-tool preferences.
Offering service owns a common foundation and a separate existing commerce package.
Application modules integrate through explicit interfaces or authenticated APIs.
They own their own schema, transactions, rules and screens. No product application,
including water-can, is implemented in this foundation change.

```text
customer / provider / operator workspaces
                  |
        authenticated domain APIs
           /                  \
   provider-svc            offering-svc
   profile/staff        foundation <- commerce
   tool preferences    catalog/participation
           ^           authorization/approvals
           |                  |
           +--- provider API --+

shared approval mechanics <- domain-specific request adapters
```

The foundation does not import commerce or expose its SQL tables as integration
contracts. Commerce uses the foundation's authorization/eligibility interfaces.
Sharing the offering runtime/database is a deployment choice, not permission for
application modules to read one another's repositories. A transaction-aware
eligibility adapter is available for same-database admission checks; modules
without SQL can use the regular interface.

## State and approval boundaries

Definitions describe supported application concepts and list their eligible provider
types. Operator availability is saved for each eligible type within an operator
account. Provider participation owns enabled state
and references a distinct approval request. Decisions do not replace provider
preferences. The default approval policy completes provider approval and
enablement atomically; a manual policy can retain the pending/review flow.
Rejection, resubmission, disablement and approval replay preserve request history.

Standard registration creates an external provider. An authenticated provider user
can request to manage a nearby Zonity where they are an active member and
the user's operator account owns the Zonity. The
current policy approves the claim automatically and records it with the new
provider, Zonity link and first provider administrator in one transaction.
Each Zonity can have one active internal provider. The team uses the existing
provider roles, with up to three active administrators. Additional admins are
appointed through Staff and must be active members of the managed Zonity.
Customer join approval retains its own policy.
An operator with provider-management permission can assign an owned Zonity’s
primary administrator by the mobile number of an active Zonity member. The
member signs in through the standard provider OTP flow. For an existing internal
provider, a transfer promotes the new administrator and revokes the outgoing
primary administrator’s access to that provider in one transaction. It preserves
the provider identity, offerings, and other staff memberships.
The provider service supplies the type and managed Zonity to the offering service
through its authenticated access API. Offering admission uses that provider type
and the operator's saved availability for it.

The initial catalog makes Water can service and Common fund available to external
providers and Monthly fee available to internal providers. For Monthly fee, an
internal provider admin can issue a bill to eligible active members of a managed
Zonity. Application identity confirms the Zonity still belongs to the billing
account and supplies its active roster. The provider can review and
exclude recipients before issuing each batch. Issued bills and recorded payments
remain available to their authorized audiences. Payment recording tracks funds
received outside the application.

The approval SDK contains pure, domain-neutral decision validation and replay/
version mechanics. Domains authorize the actor, validate current target state,
and persist the decision, effect, and audit atomically in their own database.
The SDK owns no provider/zonity tables, business permission policy, workflow DSL,
runtime pod, or global approval database. The synthetic non-product consumer test
demonstrates reuse without implementing a future zonity-admin workflow.

Provider status and staff permissions are checked through uncached authoritative
API calls at operation boundaries. Local availability and participation checks share
the admission transaction and row locks. This is not a distributed transaction:
a provider change concurrent with a successful remote check may complete while the
admitted operation finishes. Subsequent checks observe the changed provider state.
Applications needing stronger cross-service revocation guarantees must design that
coordination explicitly; reference rows and UI state never supply that guarantee.

Application state is not approval state. An application may define work items,
contributions, bookings, or another lifecycle; it need not define an order,
price, payment, product, provider coverage or delivery state. Optional foundation
capabilities are consumed only where its design needs them.

## Planned customer Zonity profile completion

Let signed-in customers complete or update their profile for each Zonity they
belong to. The form should collect their full profile details, including a
location and the residential unit for that Zonity. Reuse the existing location
picker for current location and map selection. Base the completion indicator on
the required details saved for that membership.

Use [`unitlocator`](../sdk/golang/unitlocator/README.md) in the backend to
validate the residential unit's premise and portion codes and format its display
label. Keep both codes as strings so leading zeroes are preserved. For example,
premise `T12A` and portion `008` display as `T12A-008`. Store the
membership's unit association by stable unit ID. Application identity owns the
membership update and checks that the unit belongs to the selected Zonity.

Implementation is deferred.

## Adding a future application

Follow the [module authoring contract](application-module-authoring.md) for compiled
registration, API/UI agreement, scoped resources and durable side-effect boundaries.

1. Agree its requirements, domain permissions, storage ownership and lifecycle.
2. Implement a separate package with its own typed operations, repository and UI.
3. Consume foundation authorization/participation, identity, approvals and delivery
   through the smallest needed interfaces. Do not import their persistence models.
4. Register its descriptor and audience routes explicitly in the composition root
   and UI registry. Catalog definition, implementation and eligibility are separate.
5. Test the module and its boundary contracts, including isolation and failures.

UI modules declare scoped keys and mutation effects alongside their API adapters;
use [the UI resource lifecycle](ui-resource-lifecycle.md) for targeted refresh,
session isolation, draft safety and request-count tests. Complete responses update
the affected card directly; composed resources reconcile once without reloading
the workspace. This browser cache never replaces backend authorization.

Compiled descriptors never download code. A definition-only catalog entry remains
distinguishable from a runnable module. A new application normally uses the existing
offering runtime and signed UI image; it does not require a pod, installer branch,
profile/capability, or ingress rule per application. Deployment extraction requires
a concrete operational reason and a separate cross-repository contract review.

The `application-core` profile resolves the full application dependency chain.
Commerce uses provider management, which requires application identity and
authentication. The profile includes the provider-cookie bridge, offering
runtime, and platform OTP delivery consumer. Event OTP delivery requires a
configured channel. Explicit local-code bootstrap remains available.

## UI and API organization

Audience shells retain separate authentication and product surfaces. Provider
context is resolved once; active provider role is explicit. Focused pages load
only their resources and show distinct loading, empty, failure and read-only states.
The provider’s Offerings page lists available offerings and existing enabled
participation together. Shared menus, switches, feedback and semantic styles
keep their branding and use the actions authorized by each domain. The customer
nearby-discovery entries share a controller for the dialog and full-page layouts.

Scoped clients share transport and generated wire types. Appliance administration
remains available through its existing client/shell; provider features do not import
that broad client. Operator requests use their account-bound bearer API. Provider
and customer APIs use their audience sessions. Hostnames select entrypoints; they
do not grant authority. Explicit paths continue to work over LAN/IP access.

## Operations and verification

Provider/offering initialization completes before readiness succeeds. Required
loggers, bounded internal clients and request correlation are explicit dependencies.
Durable logs redact credentials/bodies. Fixed numeric owners and mode 2755 log
directories are prepared by lifecycle tooling, with 0644 application logs.

Local PostgreSQL integration tests start private socket-only clusters in temporary
directories. They never consume runtime configuration or connect to the real setup.
Tests cover schema constraints, transactions, idempotency, scopes, memberships,
approvals and replay/concurrency. Unit/handler/UI checks and import-boundary tests
complement them; mock-only UI tests are not backend correctness evidence.

Fresh installation after factory reset is the development baseline. This change
does not introduce compatibility aliases or data-upgrade machinery. Enable/disable
operations within a running product still preserve authorized history.
