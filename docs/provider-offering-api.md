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
`provider_tools`, `provider_offering_access_requests`,
and `provider_audit_events`.
The platform business-tool catalog is embedded in
`services/provider-svc/internal/provider/tools.yaml`; it is common across
operators. Provider-specific enabled/configured state remains in
`provider_tools`.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/provider/v1/provider/me` | Resolve the signed-in provider context. All provider-svc APIs use the `/provider/` prefix. |
| GET/POST | `/api/provider/v1/provider/providers` | List providers or create the authenticated principal's provider profile and initial `provider-admin` membership. Profile creation is direct; no operator approval is required. |
| GET/PATCH | `/api/provider/v1/provider/providers/{providerID}` | Read or change provider metadata. |
| GET/POST | `/api/provider/v1/provider/providers/{providerID}/users` | List or add provider users. `members` remains an accepted compatibility alias. |
| GET | `/api/provider/v1/provider/tools` | List the platform business tools visible to provider users. |
| GET | `/api/provider/v1/provider/offering-access/{providerID}` | List this provider's offering-access requests, approval decisions, and provider-enabled state. |
| PATCH | `/api/provider/v1/provider/offering-access/{providerID}/{catalogSlug}` | Enable or disable one operator-approved offering for this provider. Provider admins only; approval status is not changed. |
| GET | `/api/provider/v1/provider/providers/{providerID}/tools` | List every platform business tool with that provider's enabled/configured state. |
| PATCH | `/api/provider/v1/provider/providers/{providerID}/tools/{toolID}` | Enable, disable, or configure one supported provider tool. Unknown tool IDs are rejected. |
Operator-only provider routes are served through the control-plane proxy:

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/v1/operator/providers` | List active providers. |
| GET | `/api/v1/operator/offering-access-requests?status=pending` | List offering-access requests for the signed-in operator account, optionally filtered by status. |
| POST | `/api/v1/operator/offering-access-requests/{id}` | Approve or reject one provider request. |

Provider roles are `provider-admin`, `provider-operator`, and
`provider-viewer`. They are not customer/application roles. Provider-domain OTP
creates an authenticated provider principal. When that principal completes the
profile, the service creates the provider under the trusted operator account and
creates the initial `provider-admin` membership transactionally. There is no
provider-profile approval queue. Operator approval begins only when the provider
requests access to a specific enabled offering.

Offering access has two independent states: `status` is the operator's approval
decision, while `enabled` is the provider's current choice to use that approved
service. A request is always disabled while pending or rejected. Operator
approval leaves the request disabled initially; a provider administrator must
enable it explicitly and can later disable or re-enable it without creating a
new approval request.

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
| GET | `/api/provider/v1/offering/offerings/{providerID}` | List provider offerings. The provider UI shows only offerings whose catalog access is approved and still operator-enabled. All offering-svc provider APIs use the `/offering/` prefix. |
| POST | `/api/provider/v1/offering/offerings/{providerID}` | Create a provider offering for an approved, operator-enabled catalog service. |
| GET/PATCH | `/api/provider/v1/offering/offerings/{providerID}/{offeringID}` | Read or update an offering. |
| POST | `/api/provider/v1/offering/offerings/{providerID}/{offeringID}/publish`, `/archive`, `/draft` | Change lifecycle status. |
| GET/PUT/DELETE | `/api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage/{geoZoneID}` | Manage optional Zonity coverage. |
| GET | `/api/provider/v1/offering/operator-offerings` | List all operator-enabled catalog offerings for discovery; this is not provider approval. Provider-specific access decisions are under the provider-svc `/provider/offering-access/{providerID}` API. |
| POST | `/api/provider/v1/provider/operator-offerings/{catalogSlug}/request` | Request provider access to one operator-enabled catalog offering. The provider ID is supplied in the request body; provider admins only. |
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
idempotency, template delivery, and structured delivery logging. Channel
configuration is platform-owned; providers do not create or bind their own
channels.

## Storage and recovery

The chart creates separate logical databases and connection Secrets for
`controlplane`, `geodata`, `provider`, and `offering` on the appliance-owned
PostgreSQL instance. Provider and offering databases are included in the
logical recovery archive when present and are restored independently during
recovery. Existing secrets are preserved across upgrade and Helm reruns.
