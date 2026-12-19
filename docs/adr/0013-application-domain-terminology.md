# ADR 0013: Application domain terminology

- Status: Accepted
- Date: 2026-12-02
- Scope: application identity, GeoData integration, and future provider workflows

[ADR 0015](0015-zonity-office.md) defines the planned Zonity Admin Team workspace,
its shared Provider entry and the exclusive work type for a verified phone.

## Decision

Use these names consistently:

- **Operator** is the organization operating the platform. Zonited Solutions
  is the initial operator and is not a provider.
- **Tenant** is the technical isolation and policy boundary. `operator_account_id`
  identifies the operator-controlled application context. For now the
  operator and tenant are the same boundary; the technical fallback is
  `default-operator-account`, while the operator's display name is configuration data.
- **Zone** is the technical GeoData concept and always means a small
  microzone in the platform. GeoData owns its boundary, center, stable opaque
  ID, tenant scope, and zone classification.
- **Zonity** is the user-facing logical community represented by a Geo
  microzone in the current application model.
- **Member** is an application user with membership in zero or more zonities.
- **Operator account** is a control-plane employee or administrator identity.
  It is distinct from an application member and is bound to one tenant.
- **Provider** is an independent organization that delivers one or more
  customer-facing offerings.
- **Offering** is a provider's customer-facing catalog item. “Service” stays
  reserved for a deployable/runtime software service.
- **Capability** is application functionality enabled for a tenant or zonity;
  it is not a provider or offering.
- **Channel** is an entrypoint or communication endpoint with a stable
  `channel_id` and an audience policy.

Member and provider are not mutually exclusive user types. The same person
may be a member in one zonity and a representative of a provider in the same
or another zonity, tenant, or operator context. Every provider relationship
is explicit and scoped.

The provider-facing presentation/channel label is **Provider**. The provider
surface uses `provider.zonited.com`, `/provider/login`, and provider-audience
channel IDs such as `provider-web` and `provider-whatsapp-main`. The backend
domain and audience are also `provider`.

GeoData creates the shared `geo_zone_id`. Within the platform, `zone` always
means this small GeoData microzone. The current implementation's
`identity_zones`, `zone_id`, and `/zones` names remain compatibility names for
that identity; new cross-service contracts should use `geo_zone_id`. There is
no separate `geo_microzone_id`, `zone_zone_id`, or application-generated
`zonity_id`. User-facing prose should say `zonity` or the zonity name. The
technical ID normally need not be shown to an end user.

Zone classification is an application classification of the physical Geo
zone. The initial allowed values are `residential` and `commercial`, and the
authoritative value is assigned when an authorized tenant/platform staff
member creates or updates the zone in the Geo workspace. `commercial` is
never inferred from geometry, coordinates, name, or customer behavior; an
omitted value defaults to `residential`. Identity keeps a synchronized
reference value for onboarding and membership responses, but does not own a
second classification decision.

Every physical zone is created within one tenant scope. The Geo API filters
lists, searches, exports, updates, and deletes by that scope. The Geo UI
currently displays the resolved tenant as read-only. Newly created local
operator accounts are bound to `default-operator-account` unless an authorized tenant-management
workflow assigns another configured tenant. The proxy derives the tenant
from the authenticated console operator's durable binding; a browser cannot
choose a tenant by sending a request header.

Zone ownership and reuse are separate. `operator_account_id` identifies the owning
tenant. `access_scope` is either `tenant` (tenant-only) or `platform_shared`
(readable and usable by other tenants while remaining owned by the original
tenant). Zones owned by `default-operator-account` use `platform_shared` by default.

## Console tenancy lifecycle

The intended v1 lifecycle is deliberately one tenant per console operator:

1. A platform administrator creates and configures a tenant record.
2. An employee operator account is created under the administrator's trusted
   tenant context. The operator record stores exactly one `operator_account_id`; the request body
   does not choose it.
3. Password sessions and API tokens resolve the operator record and carry the same
   tenant binding into the authenticated principal.
4. The control-plane proxy removes browser-supplied tenant headers and writes
   the principal's tenant scope before calling tenant-scoped services such as
   GeoData.
5. Tenant records, operator bindings, sessions, and role assignments remain in
   the appliance identity database and therefore travel through the existing
   backup, restore, and migration paths.

The initial appliance seeds `default-operator-account`. The control plane now exposes
tenant creation and tenant-member provisioning to platform administrators at
`/api/v1/tenants` and `/admin/tenants`. Tenant members receive the dedicated
`tenant-member` role and use the existing control-plane login and Geo entry
points; this does not add a second identity database or change the stored
binding and request-propagation contract.

Provider Management is a separate application service named `provider-svc`.
The first slice owns provider organizations and provider memberships, with the
remaining provider profile, offering, coverage, and channel workflows added
behind the same provider boundary.

## Consequences

- Business-domain code and channel audiences use `provider`, never `vendor`.
- Technical uses of “vendor” remain unchanged when they mean dependencies,
  hardware manufacturers, or signed metadata publishers.
- Pre-release Ordering contracts use `provider` and `offering` terminology
  directly; no `merchant` compatibility names are retained. Future breaking
  schema/API changes are released as a new clean-install contract and must
  preserve the Geo microzone identity.
- GeoData's zone record owns `operator_account_id` and `zone_type` alongside the physical
  boundary and derived center. These are not capability or provider data.
  Identity's `identity_zones` row is an onboarding-policy reference and must
  mirror the Geo classification when a member joins.
- New zone creation remains an authorized staff operation. The Geo creation
  form assigns the tenant context and defaults the type to `residential`;
  staff must explicitly choose `commercial` when appropriate. Customer
  location or discovery cannot make that decision.
- Customer and future Provider channels share application contracts; a channel
  ID selects policy but never grants provider authority by itself.
