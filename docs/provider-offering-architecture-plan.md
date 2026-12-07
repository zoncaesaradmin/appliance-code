# Provider and Offering Architecture Plan

- Status: Implementation complete on `main`; real-appliance evaluation is a separate follow-up gate
- Date: 2026-12-04
- Scope: provider domain, offering domain, customer/operator boundaries, channel integration, UI surfaces, storage, deployment, migration, and delivery sequencing
- Related decisions: `docs/adr/0014-single-operator-account.md`, `docs/ui-route-map.md`, `docs/whatsapp-native-onboarding-plan.md`, `docs/service-lifecycle-contract.md`

> Current-contract note: this plan was started before ADR 0014 was accepted.
> Any remaining references below to tenants, tenant membership, tenant routes,
> or preserving tenant data are historical design material and are not an
> implementation contract. The current fresh-install contract is one persisted
> `operator_accounts` row (`default-operator-account`), with human control-plane
> users linked through `operator_account_memberships`; there is no tenant table,
> tenant API, or tenant UI.

> Current provider-channel decision (2026-12-07): providers do not own or
> configure communication channels. Remove provider-specific channel bindings,
> UI, and APIs. Shared channel-integration configuration remains platform-owned
> for audience routing and authentication/delivery workflows.

## 1. Purpose

This document defines the target architecture and the complete change inventory
for the next product boundary:

1. Operators manage the appliance, operator account, users, access policy, GeoData, and
   operator workflows.
2. Providers can be onboarded and operate independently of customers and
   independently of any Zonity coverage.
3. Offerings are customer-facing catalog items owned by providers.
4. Customers discover and use offerings through their Zonity context.
5. WhatsApp and other channels are adapters. They do not own provider,
   offering, customer, or membership state.

The central design decision is to rename the existing `ordering` capability to
`offering-svc` immediately. This is safe because the product is still in
early development: there are no production ordering clients and no real order
workflow data that needs a compatibility period. We will not deploy a separate
pod for every offering type. Ordering, booking, and future offering workflows
will be modules and versioned capabilities behind the offering boundary.

This plan intentionally does not introduce an operator configuration database.
The operator account, roles, and related control-plane state remain in the
existing control-plane identity storage. Provider and offering state are
business-domain state and have their own ownership boundaries.

## 1.1 Implemented first slice

The first implementation slice now provides the deployable boundary needed for
the remaining provider workflows: `provider-svc` owns provider organizations
and provider memberships in its `provider_*` schema, the
`provider-management` capability selects its signed image, and the installer,
upgrade path, readiness checks, chart policies, and release packaging all carry
that capability. The unified `application-core` profile enables the provider
capability for the current product, while `provider-core` remains available as
an independent profile. The shared UI exposes
`provider.zonited.com/provider/login` and `/provider`; later slices can add
provider profile, offering, and coverage workflows without changing the
boundary or API namespace.

## 2. Decisions already agreed

These decisions are inputs to implementation and are not open design choices:

| Area | Decision |
| --- | --- |
| Domain term | Use **provider**. Do not introduce another presentation or API term for this domain. |
| Catalog term | Use **offering** for a provider's customer-facing item. Reserve **service** for a deployable/runtime software service. |
| Provider independence | A provider may exist, be onboarded, manage tools, and publish offerings without any customer, Zonity, or coverage link. |
| Customer relationship | A customer participates through the customer/application domain and is tied to a Zonity membership for the customer experience. |
| Shared geographic object | A Geo microzone is presented to users as a Zonity. GeoData remains the source of truth for geometry and stable zone identity. |
| Coverage | A provider or offering may serve zero, one, or many Zonities. Coverage is an explicit optional relationship. |
| Provider surface | Use `provider.zonited.com` and `/provider/login`. |
| Provider communication | Channel configuration is platform-owned. Providers do not create, bind, or manage separate communication channels. |
| Operator surface | Keep operator authentication, operator-account user management, Geo management, and control workflows in the existing control-plane family unless a later scale decision requires extraction. |
| Provider runtime | Add a provider-domain application service/pod with its own storage ownership. |
| Provider runtime | Add a provider-domain application service/pod named `provider-svc` with its own storage ownership. |
| Offering runtime | Rename the existing ordering service to `offering-svc` now and grow it into the common offering runtime. Do not create one service/pod per offering. |
| Identity separation | Operator accounts, provider users, and customer members are distinct contexts and must not share an accidental role or login audience. |
| Configuration database | Do not add one for this scope. Existing domain data remains persisted in the database owned by the relevant service. |

## 3. Terminology and invariants

### 3.1 Canonical terms

- **Operator**: the organization operating the appliance/platform. The initial
  operator is the appliance operator, not a provider.
- **Operator account**: the persisted organization boundary used for
  operator-managed application context. It is not a provider account and has no
  password of its own.
- **Operator account**: a control-plane employee or administrator identity.
- **Provider**: an independent organization that owns or delivers offerings.
- **Provider user**: a person authorized to act for a provider in the provider
  workspace. This is not a tenant member.
- **Offering**: a customer-facing item published or delivered by a provider.
- **Offering workflow**: the behavior that fulfills an offering, such as
  ordering, booking, scheduling, or fulfillment. It is a module/capability,
  not automatically a separately deployed runtime.
- **Zone**: the technical GeoData microzone.
- **Zonity**: the user-facing logical community represented by a GeoData zone.
- **Customer/member**: an application user who can join one or more Zonities
  and use customer-facing workflows.
- **Channel**: a stable communication or UI entrypoint with an audience policy,
  such as the customer web app, provider web app, customer WhatsApp, or
  provider WhatsApp.

### 3.2 Non-negotiable invariants

1. A provider must not require a customer or Zonity membership to be created,
   authenticated, or managed.
2. A provider's optional coverage links must not be confused with provider
   identity or provider existence.
3. A customer-facing discovery result must be validated against the customer's
   current Zonity/membership context and the authoritative GeoData record.
4. Provider users must receive provider-scoped authorization. A platform
   channel or audience ID alone must never grant provider authority.
5. Operator accounts must not be used as provider users merely because an
   operator created the provider.
6. Customer members must not be granted provider management rights merely
   because they belong to a Zonity.
7. Channel Integration must translate messages and deliver results; it must
   not become a second provider or offering database.
8. The offering runtime must support multiple offering workflow types without
   a deployment per type.
9. Cross-service references use opaque IDs and authenticated service calls.
   They must not rely on foreign keys across databases.
10. Existing customer, tenant, Geo, and order data must survive upgrades.

## 4. Current baseline

The existing repository already contains most of the supporting pieces, but
the boundaries are not yet aligned with the target model.

### 4.1 Existing runtime pieces

| Existing component | Current responsibility | Current boundary concern |
| --- | --- | --- |
| `controlplane` | Operator authentication, control-plane APIs, tenant/user/role administration, Geo proxy and platform administration | This remains the operator boundary. It must not become the provider business database. |
| `auth-service` / application identity paths | Authentication/session and application identity behavior | Operator, customer, and future provider audiences need explicit separation. |
| `application-identity` | Customer/application users, channel subjects, onboarding, membership and channel interaction state | This remains customer/application state. It may resolve shared principals but must not own provider organizations. |
| GeoData / Geo API | Zone geometry, stable GeoData zone identity, classification, tenant scope, and GeoJSON | This remains the source of truth for zones/Zonities. |
| `ordering` | Provider records, offering records, provider memberships, offering-to-zone links, order records, and ordering API | The schema already contains provider/offering concepts, but the runtime name and API are too narrow for the future offering family. |
| `channel-integration` | WhatsApp adapter, Meta webhook handling, outbound messages, onboarding outreach | Customer and provider channel configurations must be separate and audience-aware. |
| `controlplane-ui` | Shared static UI image with console, application, Geo, and admin entrypoints | It can host the first provider UI entrypoint while the provider backend remains separate. |
| `appliance-control-plane` chart | Deploys control plane and application services, including ordering, identity, channels, Geo, and UI | It needs a new provider deployment/service, storage secrets, network policy, routes, readiness, and bundle metadata. |

### 4.2 Existing ordering schema that must be evolved

The current ordering-owned schema includes these concepts:

- `ordering_providers`
- `ordering_offerings`
- `ordering_provider_memberships`
- `ordering_offering_zones`
- `ordering_orders`
- `ordering_order_lines`
- `ordering_idempotency_keys`

This is useful existing data, not throw-away work. The plan is to migrate it
carefully:

- provider organization and provider-user state moves to the provider service;
- offering catalog and offering coverage state becomes offering-domain state;
- order state remains an offering-workflow module, initially the ordering
  module;
- existing IDs are preserved where possible;
- the service, API namespace, deployment names, configuration keys, logs, and
  documentation are renamed directly;
- table renames are performed with explicit migrations, not by dropping and
  recreating data.

The current API is under `/api/ordering/v1`. Since there are no production
clients, change it directly to the offering-owned namespace as part of the
first activity. Do not add an old-route compatibility façade or a deprecation
period.

## 5. Target domain model

### 5.1 Ownership model

```text
Operator / control plane
  ├─ operator accounts, tenants, roles, sessions, audit
  └─ operator workflows and administration

Customer / application identity
  ├─ customer users and channel subjects
  ├─ Zonity membership and onboarding state
  └─ customer-facing discovery and actions

GeoData
  └─ zone geometry, stable geo_zone_id, classification, tenant scope

Provider service
  ├─ provider organizations
  ├─ provider users and roles
  ├─ provider-owned tools
  └─ provider lifecycle and provider authorization

Offering runtime (`offering-svc`)
  ├─ offering definitions and provider offerings
  ├─ offering capabilities and workflow modules
  ├─ optional Zonity coverage
  ├─ availability/configuration needed by offerings
  └─ ordering, booking, and future workflow state

Channel Integration
  └─ channel adapters, delivery, webhook verification, retries, routing
```

### 5.2 Proposed entities

Names are logical names. The implementation may choose different table names if
the migration mapping is documented and the ownership remains the same.

#### Control-plane database

Keep the existing control-plane ownership for:

- `tenants`
- operator accounts
- operator roles and permissions
- control-plane sessions/tokens
- control-plane audit records
- operator workflow records that are not provider or customer business state

The seeded `default-operator-account` remains part of the existing installation path.
There is no new operator configuration database in this plan.

#### Customer/application identity storage

Keep customer/application ownership for:

- application users/members
- channel subjects and channel identity mappings
- conversation context and onboarding state
- Zonity membership and join requests
- customer consent/opt-in state
- customer-facing access decisions

Customer records may reference `provider_id` or `offering_id` in an event,
order, or membership-related context, but provider master data is not copied
into this store.

#### GeoData database

Keep GeoData ownership for:

- `geo_zone_id`
- geometry, center, name, and classification
- zone tenant scope and access scope
- GeoData audit/history required by the existing product

An offering coverage record stores the opaque `geo_zone_id`; it does not copy
the polygon or create a second zone identity.

#### Provider database

The new provider service should own:

- `providers`: provider ID, legal/display name, description, status, lifecycle
  timestamps, and audit metadata
- `provider_users`: provider user ID, external/application principal ID,
  provider ID, status, invitation/activation timestamps
- `provider_user_roles`: provider-scoped role assignments
- `provider_tools`: tools/features enabled for a provider
- direct provider-profile completion state and onboarding audit records
- provider audit records for provider-domain changes

The provider database must not own customer Zonity membership, Geo geometry,
operator roles, or order fulfillment records.

#### Offering database

The offering service should own:

- `offering_definitions`: reusable offering type/capability metadata
- `provider_offerings`: provider-owned published offering instances, name,
  description, price/currency where applicable, status, and version
- `offering_capabilities`: typed capabilities/workflow modules enabled for an
  offering
- `offering_zonity_coverage`: offering ID to `geo_zone_id` links, status, and
  effective timestamps
- `offering_availability`: schedule or availability data, when required
- workflow-specific state, initially ordering tables and idempotency records
- immutable order-line snapshots so historical orders do not change when a
  provider edits an offering

The existing `ordering_offering_zones` concept should be renamed directly to
`offering_zonity_coverage`. No compatibility view is needed because the product
has no production data consumers yet; a normal forward migration is enough.

### 5.3 Relationships

```text
operator account ──belongs to──> tenant
operator account ──administers──> provider lifecycle

provider user ──belongs to──> provider
provider ──owns──> provider offering
provider offering ──optionally serves──> many geo zones / Zonities

customer ──joins──> one or more Zonities
customer ──discovers/uses──> offerings available in the customer's context
customer ──creates──> order or future offering workflow instance

channel ──has audience──> customer | provider | operator
channel ──maps to──> channel subject/principal
```

The provider-to-Zonity relation is optional. The customer-to-Zonity relation is
the customer product requirement. These must not be implemented as one shared
membership table with ambiguous role values.

## 6. Runtime service topology

### 6.1 Initial target topology

```text
                         operator.zonited.com / console
                                  │
                                  ▼
                         control-plane UI/API
                           │       │
                           │       └── operator workflows / audit
                           │
      provider.zonited.com │
       /provider/login     ▼
                  shared UI entrypoint
                           │
                           ▼
                   provider-svc ─── provider DB
                           │
                           ├── authenticated calls to GeoData
                           └── authenticated calls to offering-svc

 customer app / WhatsApp ───────────► application-identity
                                          │
                                          ├── customer DB/state
                                          ├── GeoData discovery
                                          └── offering-svc discovery/actions

 provider/customer WhatsApp ◄──────── channel-integration
                                          │
                                          ├── Meta/provider adapter
                                          ├── customer channel routing
                                          └── provider channel routing

                         offering-svc (evolved ordering)
                                  │
                                  └── offering DB / workflow state
```

### 6.2 Deployment decisions

1. Add `provider-svc` as a separate deployable application and pod.
2. Keep it in the existing application workload namespace initially so the
   first release does not create unnecessary namespace complexity.
3. Keep the first provider UI inside the shared UI image, with an explicit
   `/provider/login` entrypoint. Extracting a separate UI deployment is a
   later scale/release decision, not a prerequisite for domain separation.
4. Rename the current ordering deployment, Service, image/configuration keys,
   chart helpers, service contract, logs, metrics, and documentation to
   `offering-svc` in the first implementation activity.
5. Use distinct Kubernetes Services, service accounts, network policies,
   secrets, database credentials, and readiness probes for provider-svc
   and offering-svc.
6. Do not expose database Services outside the cluster. Public traffic enters
   through the existing authenticated ingress/API boundary.
7. Add rollout/readiness ordering so provider-svc and offering-svc are
   usable before UI flows that depend on them are marked usable. Follow the
   existing live/ready/startup contract.

### 6.3 Why not one combined provider/offering pod?

Provider lifecycle and offering workflows are related but have different
reasons to change:

- provider onboarding and provider user administration can proceed when no
  offering exists;
- offerings can evolve with ordering, booking, availability, and fulfillment
  workflows;
- provider authorization should not be embedded in every future offering
  module;
- provider and offering data need separate backup, migration, and failure
  boundaries;
- a provider API outage should not require the offering catalog runtime to
  restart, and vice versa.

The services should communicate through small authenticated contracts rather
than direct database access.

## 7. API boundary and contract plan

### 7.1 Public namespaces

| Namespace | Audience | Owner | Examples |
| --- | --- | --- | --- |
| `/api/v1/...` | Operator/control plane | Control plane | auth, tenants, operator users, Geo administration, operator workflows |
| `/api/provider/v1/provider/...` | Provider users | `provider-svc` | provider context, provider profiles, users, tools, and offering-access requests |
| `/api/provider/v1/offering/...` | Provider users | `offering-svc` | operator-enabled offering discovery, provider offerings, lifecycle, and coverage |
| `/api/app/v1/...` | Customers/members | Application identity plus offering façade where needed | login, onboarding, memberships, discovery, customer actions |
| `/api/offering/v1/...` | Customer/channel offering workflow | Offering service | offering discovery and workflow endpoints |
| `/internal/v1/...` | Authenticated service-to-service callers | Owning service | principal resolution, channel interactions, provider context, workflow callbacks |

The public API must derive provider, customer, and operator context from the
authenticated principal. A browser or channel caller must not select a
provider, tenant, or user by sending an arbitrary trusted-looking header.

### 7.2 Provider API first slice

Proposed provider API operations:

```text
POST   /api/provider/v1/auth/otp/challenges        request provider OTP
POST   /api/provider/v1/auth/otp/verify            establish provider session
GET    /api/provider/v1/auth/session               check provider session
POST   /api/provider/v1/auth/logout                 provider logout
GET    /api/provider/v1/provider/me                 current provider context

GET    /api/provider/v1/provider/providers/{providerID} provider profile
PATCH  /api/provider/v1/provider/providers/{providerID} provider profile update

GET    /api/provider/v1/users                       list provider users
POST   /api/provider/v1/users                       invite/create provider user
PATCH  /api/provider/v1/users/{userID}              change status/role

GET    /api/provider/v1/provider/tools               platform business-tool catalog
GET    /api/provider/v1/provider/providers/{providerID}/tools provider tool state merged with catalog
PATCH  /api/provider/v1/provider/providers/{providerID}/tools/{toolID}
                                                   enable/configure tool

GET    /api/provider/v1/offering/offerings/{providerID} provider catalog
POST   /api/provider/v1/offering/offerings/{providerID} create offering
GET    /api/provider/v1/offering/offerings/{providerID}/{offeringID} read offering
PATCH  /api/provider/v1/offering/offerings/{providerID}/{offeringID} edit offering
POST   /api/provider/v1/offering/offerings/{providerID}/{offeringID}/publish
POST   /api/provider/v1/offering/offerings/{providerID}/{offeringID}/archive

GET    /api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage
PUT    /api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage/{geoZoneID}
DELETE /api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage/{geoZoneID}
```

The initial provider API should be smaller if a screen does not need an
operation yet. The important contract is the ownership and authorization
boundary, not exposing every possible provider feature in the first release.

### 7.3 Offering/customer API plan

The offering runtime should expose offering-oriented operations, while keeping
workflow-specific names below it:

```text
GET  /api/app/v1/offerings?geo_zone_id=...           customer discovery
POST /api/app/v1/orders                              ordering workflow create
GET  /api/app/v1/orders/{orderID}                    customer order lookup

GET  /api/provider/v1/offering/offerings/{providerID} provider catalog
POST /api/provider/v1/offering/offerings/{providerID}/{id}/workflow/... provider workflow actions
```

The exact public route can be finalized with the OpenAPI contract, but the
implementation must use the new offering-oriented names directly. The old
`/api/ordering/v1/...` routes are removed rather than retained as aliases.

### 7.4 Internal contracts

Required service-to-service contracts include:

- resolve an authenticated principal and audience;
- validate provider-user membership and provider role;
- validate customer membership in a Zonity;
- fetch GeoData zone metadata by opaque `geo_zone_id`;
- list offering availability for a customer context;
- create/update offering workflow state;
- register and route channel subjects;
- deliver customer or provider messages;
- emit audit events with correlation and idempotency keys.

Every internal endpoint must have:

- an authenticated service credential or mTLS-equivalent product mechanism;
- an explicit caller/audience contract;
- bounded request size and timeout;
- correlation ID propagation;
- idempotency where retries can create state;
- non-secret structured logs;
- a readiness dependency only when the dependency is required to serve traffic.

## 8. Authentication and authorization

### 8.1 Separate login audiences

| Surface | Route | Principal | Allowed domain |
| --- | --- | --- | --- |
| Operator console | `/console/login` | operator account | tenants, operator users, Geo administration, operator workflows |
| Provider workspace | `/provider/login` | provider user | one or more explicitly assigned providers, platform business tools, offerings, provider workflow records |
| Customer application | `/app/login` | customer/member | customer onboarding, Zonity membership, discovery, customer actions |
| Geo operator entry | `/geo/login` | operator account or explicitly allowed tenant member | tenant-scoped Geo operations already defined by the control plane |

The provider login must not reuse an operator role token with a different UI
route. If the same underlying identity system is reused, the token/session
must carry an explicit audience and provider membership claims/context.

### 8.2 Initial role set

Start with the smallest useful provider roles:

- `provider-admin`: provider profile, provider users, tools, offerings, and
  coverage management;
- `provider-operator`: operational offering actions and workflow handling;
- `provider-viewer`: read-only provider dashboard and catalog access.

Do not create roles for every future offering. Offering-specific permissions
should be capabilities evaluated inside the offering service.

Operator roles remain control-plane roles. Customer/member roles remain
application roles. A person may have accounts in more than one context, but a
request is authorized using the context of the current login/audience.

### 8.3 Provider onboarding workflow

The first provider onboarding path should be:

1. An authorized operator opens the provider-management workspace.
2. The operator creates the provider organization record.
3. The operator creates or invites the initial provider admin user.
4. The provider admin completes provider profile and tool setup.
5. The provider admin creates an offering or receives one provisioned by the
   operator.
6. The provider optionally links an offering to one or more Zonities.
7. The provider can operate without step 6; coverage is not a prerequisite.

All mutating steps must be idempotent or protected by a request idempotency
key, and all steps must generate audit events.

## 9. UI plan

### 9.1 Operator UI

Keep the operator UI in the existing control-plane family, but do not put
provider business workflows under the generic appliance Admin feature list.
Use a dedicated operator workspace/navigation group such as:

- Operators and users
- Tenants
- Geo/Zonities
- Providers
- Operator outreach/workflows
- Audit and system status

The operator UI may call the control-plane API façade, which then calls the
provider service. It must not connect directly to provider databases.

### 9.2 Provider UI

First implementation:

- add a provider entrypoint to the shared UI image;
- route `provider.zonited.com` to the UI entrypoint;
- expose `/provider/login` and protected `/provider/...` pages;
- use a provider-specific navigation shell;
- show provider identity and active provider context;
- allow provider profile, users, tools, offerings, coverage, and workflow
  operations according to role;
- show coverage as optional state, not as an onboarding blocker.

The UI should not show raw database IDs except where an operator diagnostic
requires them. A provider selects Zonity names/search results; the UI sends
opaque IDs received from authoritative APIs.

Later, if the provider UI needs an independent release cadence, it can become
its own image and deployment without changing the provider API contract.

### 9.3 Customer UI

The customer UI remains `/app` and `/app/login`. It should:

- discover offerings for the customer's current Zonity context;
- make customer actions through the offering API/workflow façade;
- never expose provider-management screens;
- never allow a customer to choose an arbitrary provider context;
- preserve the existing onboarding and membership flows.

### 9.4 UI/API observability

For every new provider route, update `docs/ui-route-map.md` with:

- browser route and method;
- UI handler/function;
- downstream control-plane or provider API path;
- success response/redirect behavior;
- authentication audience;
- correlation behavior and redaction rules.

The UI and backend logs must make it possible to distinguish a browser-to-UI
failure from a UI-to-provider-service failure without logging tokens,
passwords, phone numbers, or secret material.

## 10. Channel and WhatsApp plan

### 10.1 Channel ownership

Channel Integration remains an adapter. It owns:

- Meta webhook verification;
- channel sender configuration;
- provider API calls for delivery;
- retry/idempotency for delivery;
- translation between channel payloads and neutral application actions;
- channel routing by stable `channel_id` and sender identity.

It does not own:

- provider profiles;
- provider users;
- customer Zonity membership;
- offerings;
- orders or workflow business state.

### 10.2 Platform-owned communication channels

Channel-integration may still have platform-configured customer and provider
audiences for shared authentication, webhook, and delivery workflows. Those
channels are deployment/configuration concerns, not provider-owned records.
There is no provider channel-binding table, provider channel UI, or provider
channel API. A provider is identified by its authenticated provider principal
and provider membership, not by a channel ID.

### 10.3 Operator-triggered outreach

Marketing or outreach actions are operator workflows, not provider or customer
business state. The product path should be:

```text
operator UI or authenticated operator API
        ▼
control-plane authorization and audit
        ▼
channel/outreach application contract
        ▼
application identity eligibility/consent check
        ▼
channel integration delivery
        ▼
WhatsApp callback and normal customer/provider flow
```

The current internal onboarding trigger remains useful for service-level
testing, but it should not be the long-term employee-facing contract. Add an
operator-facing workflow/API that:

- requires operator authorization;
- records who initiated the message and why;
- requires target audience and channel to match;
- enforces opt-in/consent and suppression rules;
- supports idempotency and bounded batch size;
- returns accepted/rejected counts without exposing provider secrets;
- provides delivery status and audit correlation.

For the customer onboarding campaign, preserve the current approved template,
Continue action, native location request, GeoData discovery, and join flow.
For provider outreach, use a separate provider audience and template set.

## 11. Storage and migration strategy

### 11.1 Physical PostgreSQL layout

Current deployment places multiple schemas, including ordering-owned schemas,
on the existing PostgreSQL installation/database arrangement. The target
boundary is logical first and physical second:

1. Keep the existing control-plane and customer identity data stable.
2. Introduce a provider database with provider-owned credentials and its current schema.
3. Introduce an offering database, or a separately managed offering schema if
   the first release must share the PostgreSQL server. The database ownership,
   credentials, backup contents, and schema ownership must still be separate.
4. Keep GeoData in its existing GeoData database.
5. Do not create cross-database foreign keys.

The initial appliance may run all logical databases on the same local
PostgreSQL instance for operational simplicity. Separate database ownership is
still valuable because it provides independent credentials, schema ownership,
restore units, and future placement flexibility.

### 11.2 Provider data migration

Migration steps:

1. Create provider-service migrations for provider organizations, provider
   users, provider roles, and tools.
2. Read existing `ordering_providers` and
   `ordering_provider_memberships` using a one-time migration/import path.
3. Preserve provider IDs and existing active/inactive state.
4. Map existing provider memberships to explicit provider users/roles.
5. Validate every imported provider and membership before cutover.
6. Switch provider reads/writes to provider-service.
7. Cut provider reads/writes over directly after import; do not add a legacy
   ordering read path.
8. Retire old provider tables only after backup, rollback, and release evidence.

### 11.3 Offering/order migration

Migration steps:

1. Define the offering-domain model around `provider_offerings` and typed
   workflow/capability records.
2. Import existing `ordering_offerings` and preserve offering IDs.
3. Rename the zone-link concept to offering Zonity coverage in new code;
   preserve `geo_zone_id` values.
4. Keep order and order-line IDs, totals, currency, status, and timestamps.
5. Keep order-line snapshots immutable.
6. Move reads/writes behind `offering-svc` interfaces and the new
   `/api/offering/v1` routes.
7. Remove direct provider-table access from order code.
8. Add a migration marker/version and a rollback procedure before the first
   cutover.

### 11.4 Backup, restore, and upgrade

The release plan must treat provider and offering data as first-class product
data:

- include both databases in appliance backup manifests;
- preserve secret references and restore them through protected lifecycle
  inputs, not Git or command arguments;
- restore provider data before provider UI/API readiness is declared;
- restore offering catalog before customer discovery is declared;
- make migrations restartable and idempotent;
- test upgrade with existing providers, users, offerings, coverage, and orders;
- test rollback at the release boundary without deleting durable records;
- document what happens when a provider database is newer than the running
  image;
- ensure factory reset semantics explicitly distinguish product data from
  installation/bootstrap data.

## 12. Chart, namespace, and release changes

### 12.1 `appliance-code` deployment changes

The canonical chart must add:

- provider-service Deployment and Service;
- provider-service image, digest, port, resources, security context, and
  service account settings;
- provider database connection Secret reference;
- provider migrations and readiness behavior;
- provider-service NetworkPolicy rules;
- provider ingress/API route definitions;
- offering-svc naming and route configuration;
- provider UI route/origin configuration;
- channel audience configuration for provider channels;
- backup/restore registration for provider and offering stores;
- chart tests for enabled/disabled profiles and missing required secrets.

The provider service must follow the repository's fixed UID/GID, non-root,
read-only-root-filesystem, explicit writable-path, and readiness conventions.

### 12.2 `appliance-release` changes

The release repository will need coordinated updates for:

- signed image/catalog entries for provider-service and any renamed offering
  image;
- chart packaging and release manifest entries;
- image preload/import/tag verification;
- profile capability metadata if provider functionality becomes selectable;
- namespace and rollout readiness sequencing;
- installation and upgrade validation;
- diagnostics and support-bundle collection;
- backup/restore artifact registration;
- offline dependency and bundle completeness checks.

No public internet dependency may be introduced. Provider and offering images,
charts, migrations, and static assets must be pinned and present in the signed
air-gap bundle.

### 12.3 `appliance-ctl` changes

The lifecycle CLI will need contract updates where it owns deployment state:

- database Secret creation/injection for provider and offering stores;
- migration readiness and health checks;
- chart values and image resolution;
- backup/restore ordering;
- diagnostics for provider/offering pods and databases;
- upgrade and rollback checks;
- platform URL output that includes the provider entrypoint when enabled.

The provider workflow itself must not require an operator to use CLI commands.
The CLI provisions the platform; the UI/API owns normal product workflows.

## 13. Configuration and secret model

Configuration is declarative input to the product-owned APIs and services, not
a second hidden business-state path.

### 13.1 Safe configuration

Persist non-secret provider/offering configuration through the owning service
APIs so it is represented in the owning database and audited. Examples:

- provider display profile;
- enabled provider tools;
- offering definitions and versions;
- offering coverage links;
- channel IDs and template names;
- availability rules.

Do not write provider business state directly into Helm values or image-default
files.

### 13.2 Secrets

Keep secrets out of databases unless encrypted storage is explicitly designed.
Use protected Secret references for:

- provider channel credentials;
- customer channel credentials;
- provider service database credentials;
- offering service database credentials;
- internal service authentication.

Secret rotation must not require changing provider or offering IDs. A channel
configuration update must be validated against audience, phone number ID, and
channel ID before activation.

## 14. Observability and audit

Every service must expose:

- `/health/live` for process liveness;
- `/health/ready` for dependency/schema readiness;
- startup status where a chart needs it;
- build/service version and API version;
- request correlation IDs.

Every mutating provider/offering/operator workflow must record:

- actor principal and audience;
- provider ID or operator tenant where applicable;
- object type and object ID;
- action and result;
- correlation/idempotency key;
- timestamp;
- safe reason/metadata without secrets or raw message content.

Metrics should distinguish:

- provider onboarding and login failures;
- offering publication and coverage changes;
- customer discovery and ordering failures;
- provider-channel and customer-channel delivery outcomes;
- offering-route traffic and migration/readiness outcomes;
- database schema-initialization/readiness failures.

## 15. Security requirements

The implementation must include:

1. explicit audience validation for operator, provider, and customer sessions;
2. provider ID derivation from provider membership, not request JSON;
3. authorization on every provider read and write;
4. no direct browser/database access;
5. no direct Meta API calls from UI code;
6. CSRF/origin protection consistent with the existing UI contract;
7. rate limits for login, invitations, outreach, and channel callbacks;
8. idempotency for invitations, provisioning, outreach, orders, and webhook
   processing;
9. opt-in and suppression checks before marketing messages;
10. redaction of passwords, tokens, phone numbers where possible, message
    bodies, and secret references in logs;
11. service-to-service authentication and network-policy least privilege;
12. no provider or offering data leakage across provider contexts;
13. audit records for operator-created providers and provider-admin changes;
14. safe handling of disabled providers, disabled offerings, and revoked users;
15. tests with malformed, cross-provider, cross-tenant, and stale-principal
    requests.

## 16. Implementation phases and gates

### Phase 0: direct ordering-to-offering rename — complete

This is the first implementation activity and must happen before provider
features are added.

- Rename `services/ordering` to `services/offering-svc`.
- Rename Go package/module names, binaries, Containerfile labels, build targets,
  environment variables, log fields, metrics, health output, and service
  identifiers.
- Rename the chart deployment, Service, helpers, values, image/catalog keys,
  NetworkPolicy selectors, and ingress route from ordering to offering.
- Rename `/api/ordering/v1/...` to `/api/offering/v1/...` and update all callers,
  tests, route maps, and documentation in the same change.
- Rename ordering-owned tables and migration identifiers to offering-owned
  names with a forward migration. Preserve any local development data if it is
  present, but do not introduce compatibility aliases.
- Rename `ORDERING_*` configuration to `OFFERING_*`.
- Verify a fresh install and local database schema initialization before starting the
  provider-svc phase.

Gate: no product code, chart, API document, or runtime configuration refers to
the old top-level ordering service name, except in a migration note explaining
the rename.

### Phase 1: terminology and contract freeze — complete

- Update ADR 0013 to remove obsolete provider-facing labels and adopt the
  agreed provider URLs/routes.
- Define provider, provider user, offering, coverage, channel audience, and
  workflow terms in one contract document.
- Decide final API schemas and ID formats.
- Define the final offering API contract and confirm that the old ordering
  namespace is intentionally removed.
- Add OpenAPI or equivalent contract tests before implementation.

Gate: terminology, audiences, IDs, and the direct rename contract are reviewed
and cannot be contradicted by new code or UI copy.

### Phase 2: provider service foundation — complete

- Create the provider service skeleton, health/readiness, logging, metrics,
  service authentication, and migrations.
- Create provider database credentials and chart resources.
- Implement provider organizations, provider users, roles, and current-user
  context.
- Add operator-authorized provider creation/invitation APIs.
- Import existing provider records and memberships from ordering data.
- Add unit, API, migration, authorization, and backup tests.

Gate: a provider can be created and a provider admin can log in without any
customer or Zonity existing.

### Phase 3: offering runtime expansion — complete

- Define the offering domain interfaces and workflow module contract.
- Move provider lookups behind provider-svc APIs.
- Migrate provider offerings and coverage links into offering ownership.
- Add offering publication/status/versioning.
- Preserve order data and idempotency behavior.
- Add additional `/api/offering/v1` workflow modules without creating a new
  deployment per offering type.

Gate: an existing order remains readable, a migrated offering remains
discoverable, and a new offering can be published without direct provider DB
access.

### Phase 4: provider UI — complete

- Add `/provider/login` and protected provider routes to the shared UI.
- Add provider dashboard, provider users, tools, offerings, and optional
  coverage pages.
- Add operator provider-management pages in the operator workspace.
- Update `docs/ui-route-map.md` for every browser/API path.
- Add UI/API logs and browser tests.

Gate: a provider user can manage a provider and offering through the UI; an
operator can provision the provider; neither UI can cross provider scope.

### Phase 5: channel separation — complete

- Add explicit channel audience registration and validation.
- Add provider WhatsApp channel configuration with separate credentials and
  templates.
- Route provider inbound messages to provider-svc/offering-svc.
- Keep customer onboarding behavior unchanged and test both audiences.
- Add delivery, webhook, retry, and secret-rotation tests.

Gate: a provider WhatsApp message cannot enter customer onboarding by channel
confusion, and a customer channel cannot obtain provider authority.

### Phase 6: operator workflow and outreach — complete

- Add operator-facing provider lifecycle and outreach APIs/UI.
- Make operator outreach auditable, consent-aware, idempotent, and bounded.
- Keep channel integration as the delivery adapter.
- Add campaign/outreach status views without exposing channel secrets.

Gate: an authorized operator can initiate a valid campaign through the product
UI/API without using a CLI or direct Meta API call.

### Phase 7: hardening and optional extraction — implementation complete; appliance evaluation pending

- Run full upgrade, backup/restore, rollback, and factory-reset tests.
- Measure provider/offering load and failure isolation.
- Extract provider UI into a separate deployment only if independent release,
  scaling, or security requirements justify it.
- Add further offering workflow modules without creating per-offering pods.

Gate: all release repositories pass verification and the full signed offline
installation path contains every new artifact and migration.

## 17. Complete change inventory

### 17.1 `appliance-code`

- [x] Update ADR 0013 terminology and provider URL decisions.
- [x] Add provider-svc source, tests, migrations, and service documentation.
- [x] Add provider principal/audience and provider-scoped authorization.
- [x] Add provider database schema and protected connection configuration.
- [x] Add provider operator onboarding/invitation APIs.
- [x] Add provider user/role/tool APIs.
- [x] Add provider profile and provider tool APIs.
- [x] Rename the ordering service, deployment, image/configuration, package,
      and API namespace to `offering-svc` / `/api/offering/v1` first.
- [x] Refactor offering provider access behind provider-svc contracts.
- [x] Define offering domain interfaces and module registry/capability model.
- [x] Rename offering API paths directly; do not add ordering aliases.
- [x] Migrate offering/provider/coverage tables without data loss.
- [x] Rename `ordering_offering_zones` to `offering_zonity_coverage`.
- [x] Add offering database/schema ownership and credentials.
- [x] Preserve order IDs, line snapshots, totals, statuses, and idempotency.
- [x] Add provider UI entrypoint `/provider/login` and protected routes.
- [x] Add provider/operator UI workflows and update route mapping.
- [x] Keep customer and provider channel audience configuration in the shared
      channel-integration platform configuration.
- [x] Add provider WhatsApp routing, templates, callbacks, and tests.
- [x] Add operator outreach workflow/API/UI.
- [x] Add service health, readiness, logs, metrics, and audit events.
- [x] Add chart Deployments, Services, Secrets, Policies, IngressRoutes, and
      readiness dependencies.
- [ ] Add backup/restore and migration registration.
- [ ] Add unit, contract, integration, UI, chart, security, and upgrade tests.

### 17.2 `appliance-release`

- [x] Add provider-svc and offering-svc artifacts to signed release inputs.
- [x] Add provider/offering chart and image metadata to bundle verification.
- [x] Add preload/import/tag/resolve checks for every new image.
- [x] Add provider/offering database setup and readiness to install rollout.
- [x] Preserve existing data on upgrade and rollback.
- [x] Add backup/restore and diagnostics collection.
- [x] Add offline dependency-seeding coverage where new upstream inputs exist.
- [x] Update release-loop tests and operator documentation.

### 17.3 `appliance-ctl`

- [x] Add lifecycle handling for provider/offering secrets and DBs.
- [x] Add chart values, image digest, and migration readiness handling.
- [x] Add upgrade/rollback and restore ordering.
- [x] Add diagnostics and health output for provider/offering services.
- [x] Add provider endpoint information to post-install output where enabled.
- [x] Keep CLI limited to installation/lifecycle; do not make CLI the normal
      provider workflow interface.

### 17.4 Documentation and operations

- [x] Update UI route map.
- [x] Update service lifecycle contract.
- [x] Add provider/offering API contract documentation.
- [ ] Add provider onboarding runbook.
- [ ] Add migration/rollback/backup-restore runbook.
- [ ] Add support-diagnostics fields and privacy/redaction guidance.
- [ ] Add product terminology review to release checklist.

## 18. Test matrix

### Domain and authorization

- provider creation with no customers and no Zonities;
- provider admin login and role enforcement;
- provider user cannot read another provider;
- customer cannot call provider APIs;
- operator can create/suspend provider according to role;
- disabled provider and disabled user behavior;
- provider with zero coverage remains usable;
- provider with many coverage links is scoped correctly;
- customer sees only offerings valid for the customer's Zonity context.

### Data and migration

- import every existing provider and membership;
- preserve provider/offering/order IDs;
- preserve order totals and line snapshots;
- rerun migrations safely;
- restart during migration;
- backup and restore each logical database;
- upgrade from the current ordering schema;
- rollback after provider service deployment;
- factory reset does not unexpectedly delete retained product data.

### API and UI

- operator provider creation flow;
- provider login at `/provider/login`;
- provider catalog create/edit/publish/archive;
- optional coverage add/remove;
- customer discovery and order flow through the offering boundary;
- new offering routes after the direct rename;
- invalid audience/token/tenant/provider combinations;
- UI logs correlate browser, control plane, provider service, and offering
  service requests.

### Platform communication

- customer WhatsApp onboarding remains unchanged;
- shared provider messaging uses a platform-configured provider audience;
- channel collision fails closed;
- inbound webhook is idempotent;
- proactive outreach requires consent and operator authorization;
- retries do not duplicate business actions;
- provider/customer secrets are not interchangeable;
- delivery status is auditable without exposing message secrets.

### Release and appliance

- fresh offline install;
- rerun after interrupted install;
- upgrade with existing data;
- rollback;
- restore to a new appliance;
- unsupported/missing image or chart fails closed;
- all pods use required non-root and storage security settings;
- readiness sequencing waits for provider/offering schema readiness;
- public egress denied during runtime and tests.

## 19. Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| Existing local ordering data is split incorrectly | Preserve IDs, import first, validate counts/checksums, and use an explicit forward migration. No production compatibility layer is needed. |
| Provider domain becomes coupled to customer membership | Keep provider DB and provider authorization separate; add tests for providers with zero Zonity coverage. |
| “Ordering” remains the hidden product boundary | Make the direct service/API/chart rename the first activity, before adding provider features. |
| Too many deployments are created | One provider service and one common offering runtime; no pod per offering. |
| UI bypasses API ownership | All provider UI calls go through authenticated provider/control-plane APIs; update route map for every call. |
| Channel misroutes a provider message | Stable audience-specific channel IDs, startup collision checks, and explicit principal/audience validation. |
| Operator outreach becomes an un-audited backdoor | Add operator authorization, consent checks, idempotency, rate limits, and audit before exposing campaigns. |
| Database separation increases operational work | Keep one PostgreSQL instance initially while using separate logical databases/credentials, backup units, and current schemas. |
| Release bundle misses a new artifact | Update appliance-code, appliance-release, and appliance-ctl contracts together and run the full offline verification path. |

## 20. Definition of done

This architecture change is complete only when all of the following are true:

- provider terminology is consistent in code, API, UI, logs, and docs;
- `provider.zonited.com` and `/provider/login` are defined and tested;
- a provider can be created and used without any customer or Zonity;
- provider users and roles are separate from operator accounts and customers;
- provider data is owned by provider-svc and not hidden in customer state;
- offering data and workflow state are owned by the common offering runtime;
- ordering remains a supported workflow module under `offering-svc`, not the
  top-level domain;
- provider-to-Zonity coverage is optional and explicit;
- customer discovery and actions remain tied to customer membership context;
- customer and provider channels are isolated by audience and credentials;
- operator outreach is a product-owned, audited UI/API workflow;
- existing providers, offerings, and orders survive migration and upgrade;
- backup, restore, rollback, and factory reset behavior is documented/tested;
- all new images, charts, migrations, and assets are in the signed offline
  bundle;
- `make verify` passes in every edited repository;
- the end-to-end offline install and upgrade path passes with no known
  producer/consumer contract mismatch.

## 21. Decisions to confirm immediately before implementation

The major architectural direction is settled. Before writing code, record
these implementation-level choices in the API/ADR update:

1. final provider-svc module/package name;
2. physical PostgreSQL database names and Secret names after the direct
   ordering-to-offering rename;
3. provider role names and invitation lifecycle;
4. platform channel IDs, WhatsApp number ownership, and template names;
5. operator approval is required only for provider access to an offering in v1;
6. exact offering API resource names under `/api/offering/v1`;
7. whether provider UI remains shared for the first release or has a separate
   build target from the beginning.

These choices must not change the core invariants in this document.
