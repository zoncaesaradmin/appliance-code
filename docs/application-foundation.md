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

The [Zonity Admin Team ADR](adr/0015-zonity-office.md) defines the successor to
Internal provider. Use the [cutover plan](zonity-office-plan.md) for staged
implementation. The ownership and approval behavior below describe the
current foundation.

The [Payments Engine plan](payments-engine-plan.md) describes a future optional
payment capability for Zonapps, beginning with Direct Payments and planning
for connected payment gateways and Platform Billing.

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

Standard registration creates an external provider. New Zonity Admin appointments
use the operator-controlled Admin Team workflow. The legacy internal-provider
lookup resolves an existing profile for its verified resident administrator;
the owning operator can still create legacy assignments during cutover.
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
providers and Bills available to internal providers. An internal provider admin
can create named one-time or recurring bills for a managed Zonity. Application
Identity confirms the Zonity belongs to the billing account and supplies the
active roster when the administrator chooses recipients. Issued bills and
recorded payments remain available to their authorized audiences. Payment
recording tracks funds received outside the application.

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

## Zonity unit directory

Use one directory per residential Zonity. The operator prepares the first
directory when creating the Zonity, or opens it later for an existing
Zonity. Publish it once the unit labels have been reviewed. An active
Zonity Admin can maintain that same directory once the team is appointed.
The owning operator remains available for corrections while the Zonity
has no active Admin. Staff and service providers follow
their existing permissions.

| Layout | Unit prefix | Unit suffix | Unit name |
| --- | --- | --- | --- |
| Apartment, tower | Tower `T12A` | Flat `308` | `T12A-308` |
| Apartment, block | Block `B` | Flat `03A` | `B-03A` |
| Apartment, named building | `Maple` | Flat `G02` | `Maple-G02` |
| Apartment, block with towers | Block A · Tower 2 (`A T2`) | Flat `308` | `A T2-308` |
| Apartment, one unnamed building | `SB` | Flat `001` | `SB-001` |
| Plotted | Plot or house `295` | Portion `001` | `295-001` |
| Plotted with multiple homes | Plot or house `295` | Portion `002` | `295-002` |

The Zonity chooses the terms its residents recognize, such as **Block**,
**Tower**, **Building**, or **Block / tower**. The prefix identifies one
premise within the Zonity. When residents use several parts to identify the
same premise, such as phase, block, tower or wing, publish those parts together
as one prefix. Every prefix is unique in its Zonity. The flat identifier is
the full local flat code within that prefix. Keep letters, floor or door
designations that are part of that code, and leading zeroes. The same flat
identifier can appear under different prefixes. When there is one unnamed
building, assign `SB` (Single Building). Use the existing building name or
block code when there is one. Keep the assigned `SB` prefix if the Zonity
adds another building later.

Store the two codes separately as strings. Use
[`unitlocator`](../sdk/golang/unitlocator/README.md) to validate the pair and
join it with the reserved hyphen. If a local name already contains a hyphen,
preserve the exact name as a visible label and publish a unique compatible
code for that part. The operator and Admin editor shows the complete names
returned by the directory after publication.

### Operator and Admin workflow

1. In the selected Zonity, open **Units** and choose **Apartment** or
   **Plotted**. Choose the numeric suffix template or the local identifier
   format. New numeric suffixes use at least three digits, such as `001`,
   `901` and `1001`.
2. Enter individual prefixes or inclusive prefix ranges. Apply one or more
   suffix ranges to those prefixes. The plotted layout pre-fills `001` to
   `001`, and the repeated-floor helper creates regular floor/door ranges.
3. Generate the preview, review the naturally sorted unit names, and remove
   invalid draft units or prefixes. Extend the draft using additional ranges
   or individual codes. Exclusions remain excluded during regeneration.
4. Publish the reviewed directory against its revision. Explicit retirement
   preserves issued unit IDs and member references. An active Zonity Admin
   can use this same editor for additions and corrections.

### Member workflow

After the existing sign-in and join flow, show **Your unit** for each
eligible membership in **My Zonities** and the customer profile. Give the
member the next step after a successful join when a directory is published.
Existing members can open the same step later without submitting another
join request. Reuse the existing location picker for the separate
membership location step. Base profile completion on the required details
saved for that membership.

Show the selected Zonity and searchable, paginated unit tiles. The member
sees the complete unit name supplied by the API in the picker, confirmation,
and membership summary. For example, `SB-001`, `T12A-308`, and `295-002`
are all unit names. Filter by published unit prefix and choose an active
unit. If a valid suffix is missing, report it using the known prefix and
configured format. The admin reviews the proposed unit through the regular
publish workflow. Reports are deduplicated and resolved when the matching unit
is published.

A saved choice is a self-reported profile detail. Membership approval and
work authorization continue to follow their own records. Sign-in and join
remain available for Zonities that are still preparing a directory.

### Data and API boundaries

GeoData stays authoritative for Zonity ID and operator ownership.
Application Identity owns the directory and links to its
memberships. Give each unit an opaque stable ID. Editing the two codes
renames the same unit and preserves existing membership links. Retire
obsolete units from the picker while preserving their records, and surface
any linked member profiles that need review. Store an optional unit ID on
the membership for that Zonity and allow several members to use the same
unit. Keep member names, phone numbers, and occupancy out of the picker.

The audiences share one directory in Application Identity. Send the Zonity
ID in the `zonity_id` query parameter.

| Caller | API | Scope and purpose |
| --- | --- | --- |
| Operator | `GET`, `PATCH /api/v1/operator/providers/unit-directory` | Read and publish the directory for an owned residential Zonity against the reviewed revision. |
| Zonity Admin | `GET`, `PATCH /api/provider/v1/office/unit-directory` | Require an active Admin assignment for that Zonity and reuse the operator's directory validation and save. |
| Member | `GET`, `PUT`, `POST /api/app/v1/onboarding/units` | Read active unit names and the saved selection, save an active unit ID, or report a missing suffix. |

Directory edits record the actor, Zonity, and revision. The same edit rules
apply to both management surfaces. A stale save leaves newer changes intact,
an Admin in one Zonity cannot edit another, a retired unit cannot be newly
selected, and a rename preserves references for all linked members.

### Unit numbering design

The [Zonity unit numbering plan](zonity-unit-numbering-plan.md) describes the
agreed unified naming convention, inclusive bulk range generation, template
validation, directory review and publication, and member missing-unit
correction workflow and acceptance scenarios.

## Adding an application

Use the [standalone Zonapp authoring guide](application-module-authoring.md).
Keep app operations, data, and UI in the app repository. Consume the smallest
documented platform APIs that serve the app. The signed app catalog selects
each installed workload and its audience routes. Offering definition,
availability and participation remain platform-owned.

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
