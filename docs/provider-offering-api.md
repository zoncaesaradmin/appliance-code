# Provider and Offering API contract

This document is the product-owned contract for the provider workspace. It is
independent of customer tenant state. Provider master data and provider
membership data are owned by `provider-svc`; offering definitions, coverage,
and orders are owned by `offering-svc`.

## Entry points

- Provider UI: `https://provider.zonited.com/provider`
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
`provider_tools`, `provider_channel_bindings`, and `provider_audit_events`.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/provider/v1/me` | Resolve the signed-in provider context. |
| GET/POST | `/api/provider/v1/providers` | List providers or create a provider organization. |
| GET/PATCH | `/api/provider/v1/providers/{providerID}` | Read or change provider metadata. |
| GET/POST | `/api/provider/v1/providers/{providerID}/users` | List or add provider users. `members` remains an accepted compatibility alias. |
| GET/PATCH | `/api/provider/v1/providers/{providerID}/tools/{toolID}` | Read or update provider tool state. |
| GET/POST | `/api/provider/v1/providers/{providerID}/channels` | List or bind provider-audience channels by protected secret reference. |

Provider roles are `provider-admin`, `provider-operator`, and
`provider-viewer`. They are not customer tenant roles. Creating a provider
does not create a provider user implicitly; an appliance administrator
provisions the first provider user through the operator-side provisioning
workflow, after which that user signs in with the provider OTP flow.

## Offering service

`offering-svc` owns offerings, provider references, Zonity coverage, orders,
and idempotency records in a separate logical PostgreSQL database. The local
`offering_provider_refs` table contains only opaque provider IDs and active
status for relational integrity. It is not a provider master-data source.

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/offering/v1/offerings?geo_zone_id=...` | List published offerings available in a geo zone. |
| POST | `/api/offering/v1/orders` | Submit a customer order with `Idempotency-Key`. |
| GET | `/api/offering/v1/orders/{id}` | Read the customer's order. |
| GET/POST | `/api/provider/v1/providers/{providerID}/offerings` | List or create provider offerings. |
| GET/PATCH | `/api/provider/v1/providers/{providerID}/offerings/{offeringID}` | Read or update an offering. |
| POST | `.../{offeringID}/publish`, `/archive`, `/draft` | Change lifecycle status. |
| GET/PUT/DELETE | `.../{offeringID}/coverage/{geoZoneID}` | Manage optional Zonity coverage. |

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
