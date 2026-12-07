# Provider and Offering API contract

This document is the product-owned contract for the provider workspace. It is
independent of customer/application state. Provider master data and provider
membership data are owned by `provider-svc`; offering definitions, coverage,
and orders are owned by `offering-svc`.

## Entry points

- Provider UI: `https://provider.zonited.com/` (canonical login landing)
- Provider login: `https://provider.zonited.com/provider/login`
- Provider API: `/api/provider/v1/...`
- Customer offering API: `/api/offering/v1/...`
- Operator outreach API: `POST /api/v1/outreach/zonity-onboarding`

The provider host and `/api/provider/v1` route use a provider-only OTP session
cookie (`__Host-provider_session`) and receive the trusted
`X-Appliance-Auth-Audience: provider` header from the provider ForwardAuth
middleware. Provider services reject provider mutations without that audience.
Appliance operator bearer sessions are not accepted by this route, and browser
clients cannot set the trusted header themselves.

## Provider service

`provider-svc` owns `provider_providers`, `provider_memberships`,
`provider_applications`, `provider_tools`, `provider_channel_bindings`, and
`provider_offering_access_requests`, and `provider_audit_events`.
The platform business-tool catalog is embedded in
`services/provider-svc/internal/provider/tools.yaml`; it is common across
operators. Provider-specific enabled/configured state remains in
`provider_tools`.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/provider/v1/me` | Resolve the signed-in provider context. |
| GET/POST | `/api/provider/v1/onboarding/application` | Read or submit the authenticated principal's provider application. |
| GET/POST | `/api/provider/v1/providers` | List providers or create a provider organization. |
| GET/PATCH | `/api/provider/v1/providers/{providerID}` | Read or change provider metadata. |
| GET/POST | `/api/provider/v1/providers/{providerID}/users` | List or add provider users. `members` remains an accepted compatibility alias. |
| GET | `/api/provider/v1/tools` | List the platform business tools visible to provider users. |
| GET | `/api/provider/v1/offering-access/{providerID}` | List this provider's offering-access requests and approvals. |
| GET | `/api/provider/v1/offering-access/{providerID}` | List this provider's offering-access decisions. |
| GET | `/api/provider/v1/providers/{providerID}/tools` | List every platform business tool with that provider's enabled/configured state. |
| PATCH | `/api/provider/v1/providers/{providerID}/tools/{toolID}` | Enable, disable, or configure one supported provider tool. Unknown tool IDs are rejected. |
| GET/POST | `/api/provider/v1/providers/{providerID}/channels` | List or bind provider-audience channels by protected secret reference. |

Operator-only provider routes are served through the control-plane proxy:

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/v1/operator/providers` | List approved providers. |
| GET | `/api/v1/operator/provider-applications` | List provider applications. |
| POST | `/api/v1/operator/provider-applications/{id}` | Approve, reject, or request more information. Approval creates the provider and initial membership transactionally. |
| GET | `/api/v1/operator/offering-access-requests?status=pending` | List offering-access requests for the signed-in operator account, optionally filtered by status. |
| POST | `/api/v1/operator/offering-access-requests/{id}` | Approve or reject one provider request. |

Provider roles are `provider-admin`, `provider-operator`, and
`provider-viewer`. They are not customer/application roles. Provider-domain OTP
creates an authenticated applicant principal, but does not create provider
authorization. An operator approves the provider application and the service
creates the initial `provider-admin` membership for that verified principal.
Only then can the principal use provider-scoped data APIs.

Business tools are platform capabilities rather than operator offerings. The
platform catalog is visible to authenticated provider users and is not gated
by an operator's offering state. A provider administrator controls the
provider's enabled/configured state; provider operators and viewers can see
the resulting state. Tool state does not grant provider membership or
authority by itself.

Operator provider-management APIs are exposed through the appliance API under
`/api/v1/operator/...` and use the normal operator session. They must not reuse
provider-domain cookies or accept provider IDs as authorization. The canonical
operator browser routes are `/operator/providers`,
`/operator/providers/requests`, and `/operator/offerings`; `/admin/...` is only
a compatibility redirect.

## Offering service

`offering-svc` owns offerings, provider references, Zonity coverage, orders,
the platform offering catalog, and idempotency records in a separate logical PostgreSQL database. The local
`offering_provider_refs` table contains only opaque provider IDs and active
status for relational integrity. It is not a provider master-data source.
The catalog definition is owned by the service at
`services/offering-svc/internal/offering/catalog.yaml`; the database stores
the operator-controlled enabled state separately from appliance packaging
capabilities.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/offering/v1/offerings?geo_zone_id=...` | List published offerings available in a geo zone. |
| POST | `/api/offering/v1/orders` | Submit a customer order with `Idempotency-Key`. |
| GET | `/api/offering/v1/orders/{id}` | Read the customer's order. |
| GET | `/api/provider/v1/providers/{providerID}/offerings` | List provider offerings. The provider UI shows only offerings whose catalog access is approved and still operator-enabled. |
| POST | `/api/provider/v1/providers/{providerID}/offerings` | Create a provider offering for an approved, operator-enabled catalog service. |
| GET/PATCH | `/api/provider/v1/providers/{providerID}/offerings/{offeringID}` | Read or update an offering. |
| POST | `.../{offeringID}/publish`, `/archive`, `/draft` | Change lifecycle status. |
| GET/PUT/DELETE | `.../{offeringID}/coverage/{geoZoneID}` | Manage optional Zonity coverage. |
| GET | `/api/provider/v1/operator-offerings` | List all operator-enabled catalog offerings for discovery; this is not provider approval. Provider-specific access decisions are under `/offering-access/{providerID}`. |
| POST | `/api/provider/v1/operator-offerings/{catalogSlug}/request` | Request provider access to one operator-enabled catalog offering. The provider ID is supplied in the request body; provider admins only. |
| GET | `/api/v1/operator/offerings` | List the complete platform offering catalog, including `water-can`, `common-fund`, and `monthly-fee`. |
| PUT | `/api/v1/operator/offerings` | Atomically replace enabled/disabled state for the complete catalog with `{ "offerings": [{ "slug": "common-fund", "enabled": false }, { "slug": "monthly-fee", "enabled": false }, { "slug": "water-can", "enabled": true }] }`. |

All catalog entries start disabled. The operator UI stages row-level changes and
saves them in one request. A disabled catalog entry cannot be used to create or
publish a provider offering and is excluded from customer discovery and order
validation. Disabling it does not delete provider offerings or coverage.

An offering can exist before it is linked to any Zonity. Coverage controls
where customers can discover it; it does not define the provider's existence.

## Operator outreach

The operator console calls the control-plane outreach endpoint. The
control-plane service proxy supplies the private service token to
`channel-integration`; an employee never calls the internal route directly.
The request requires an international phone number and an explicit opt-in
confirmation. The channel integration service performs identity eligibility,
idempotency, template delivery, and structured delivery logging. Provider
channels are never used for customer outreach.

## Storage and recovery

The chart creates separate logical databases and connection Secrets for
`controlplane`, `geodata`, `provider`, and `offering` on the appliance-owned
PostgreSQL instance. Provider and offering databases are included in the
logical recovery archive when present and are restored independently during
recovery. Existing secrets are preserved across upgrade and Helm reruns.
