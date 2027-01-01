# Provider and offering API contract

The complete wire contract is [OpenAPI](openapi/control-plane-v1.yaml).
The [foundation architecture](application-foundation.md) describes code ownership.
This is a fresh-install contract; superseded provider offering-access paths and
provider-specific channel event APIs are removed.

## Wire boundary policy

The named provider, catalog, participation, configuration, coverage, and order
resource projections are intentional API resources. They may be returned directly
when their fields and JSON behavior match OpenAPI; do not create redundant mirrors
of every resource. Changes to these projections are API changes and require the
same contract review and conformance checks as handler changes. Never serialize
database rows, SQL driver values, persistence bookkeeping, or arbitrary database
maps. Configuration and availability objects are allowed only in the specific
extension fields documented by the contract.

HTTP request DTOs define accepted fields separately from store commands. Trusted
actor, account, and provider scope comes from authentication or the authorized
path, never body fields. Mutations retain domain authorization and transaction
ownership in their service modules.

Operations that decode a JSON body require `Content-Type: application/json`.
Valid media parameters such as `charset=utf-8` are accepted. A missing, malformed,
or unsupported media type returns a 415 `unsupported_media_type` Problem before
body decoding. JSON suffix types such as `application/problem+json` and vendor
media types are not request aliases. With supported media, invalid JSON remains
a 400 validation error. Operations with no decoded body do not require this header.

Owner HTTP contract tests run the real handler and production stores against
isolated PostgreSQL. `API_CONTRACT_TRACE_FILE` enables NDJSON exchanges through
`sdk/golang/testdb.TraceHTTP`; headers are arrays, credentials are omitted, and
fixture secrets are redacted. Traces include actual successful responses and
negative responses. Operator owner traces use actual upstream paths; validators
resolve these through the declared public-to-upstream mapping. External deployed
HTTP traces remain owned by `e2etests/apiverify`, which tests a separate boundary.

## Authentication and entrypoints

The public host root selects its audience login. Explicit /provider/login,
/operator/login, and /app/login remain usable on LAN/IP entrypoints. Appliance
administration uses /console/login.

| Caller | Credential | Required authorization |
| --- | --- | --- |
| Provider | __Host-provider_session OTP cookie | Provider audience, active provider, provider-specific staff membership and action permission |
| Customer | __Host-app_session OTP cookie | Customer audience and application-specific resource/membership eligibility |
| Operator staff | Operator bearer session | Active operator-account membership and operation permission |
| Service-to-provider lookup | Target-generated internal credential | Private network/API boundary, never a browser-supplied provider role |

Trusted identity headers come from authentication middleware or the control-plane
proxy, which replace incoming scope headers. IDs in URLs do not grant permission.
Appliance administrator credentials do not substitute for operator membership or
provider/customer login. Console proxies require active persisted operator membership
before stamping operator authority, independently of appliance administrator scope.

## Provider ownership and APIs

provider-svc owns provider profiles, staff memberships, platform tool definitions,
provider tool preferences, and provider audit records. It owns no offering catalog,
participation requests, offering approvals, or provider-specific channels.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | /api/provider/v1/provider/me?provider_id=... | Resolve memberships and explicit selected provider/role. A sole provider is selected automatically; ambiguous context has no implicit role. |
| GET/POST | /api/provider/v1/provider/providers | List authorized providers or complete the provider profile and initial administrator membership atomically. No approval queue. |
| GET/PATCH | /api/provider/v1/provider/providers/{providerID} | Read or change the authorized provider profile. |
| GET/PATCH | /api/provider/v1/provider/providers/{providerID}/settings | Read the provider's settings document or update it as a provider admin. Provider profiles and `/me` include the document. `zonities.search` stores the service location and discovery range together. |
| GET/POST | /api/provider/v1/provider/providers/{providerID}/users | Read or add provider staff; no members compatibility alias. |
| GET | /api/provider/v1/provider/tools | Read platform business-tool definitions. |
| GET | /api/provider/v1/provider/providers/{providerID}/tools | Read tool definitions combined with saved provider preferences. |
| PATCH | /api/provider/v1/provider/providers/{providerID}/tools/{toolID} | Save enabled/configured state; administrators only. |
| GET | /internal/v1/providers/{providerID}?actor_id=... | Authoritative provider status/operator ownership and, when an actor is supplied, active staff role. Requires internal service authentication. |
| GET | /api/v1/operator/providers | List providers belonging to the authenticated operator account. |

Define provider settings and their field rules in the `ProviderSettings` schema
in Zon API. Import the reviewed public contract into appliance-code.
Each top-level object is a section in the Settings menu. The form supports switches,
text and numeric inputs, fixed choices, and nested groups. Use schema titles and
defaults for the form. Run `npm ci --prefix scripts/api-contract`, then `node scripts/api-contract.mjs bundle` and regenerate
the frontend OpenAPI types after changing the schema. Bundling generates the same
request schema for the embedded Go validator and the browser's standalone validator.
Each form submits its edited section. The API merges the submitted sections into
the provider's latest settings document, returns the full document, and checks
provider membership and administrator authority before writing.

Provider roles are provider-admin, provider-operator, and provider-viewer.
Staff changes must retain at least one active provider administrator. A conflicting
last-administrator demotion returns 409; mutations serialize within that provider.
Profile edits change business name and description. Provider lifecycle status is
read-only through this API; offering/coverage preferences are separate operations.
Business tools are platform-owned and do not depend on operator offering
availability. A provider may have no participation or coverage.

## Offering foundation APIs

offering-svc owns definition metadata, operator-specific availability, provider
participation, approval request history, and their audit records. Provider staff
authorization is resolved through provider-svc, never a copied membership table.

| Method | Path | Behavior |
| --- | --- | --- |
| GET | /api/provider/v1/offering/operator-offerings?provider_id=... | Read catalog definitions with authoritative current participation/actions; scope is resolved from the persisted provider. Availability does not imply approval or executable application implementation. |
| GET | /api/provider/v1/offering/offering-access/{providerID} | Read authorized approval attempts, including history and a current-attempt marker. |
| POST | /api/provider/v1/offering/operator-offerings/{catalogSlug}/request | Request participation using provider_id and optional reason in JSON; provider administrator only. |
| PATCH | /api/provider/v1/offering/offering-access/{providerID}/{catalogSlug} | Save explicit enabled state with JSON enabled; approval remains independent. |
| GET | /api/v1/operator/offering-access-requests?status=pending | Read the scoped request queue, optionally filtered by decision status. |
| POST | /api/v1/operator/offering-access-requests/{id} | Decide using status, version, and optional reason; actor/scope come from authentication. |
| GET | /api/v1/operator/offerings | Read all platform definitions with this operator's availability/version. |
| PUT | /api/v1/operator/offerings | Replace the complete availability catalog atomically, supplying each row's slug, enabled and version. |
| GET | /api/offering/v1/advertisements?geo_zone_id=... | Read the selected Zonity's dashboard advertisements for a member of that Zonity. |
| GET | /api/v1/operator/advertisements | Read the operator advertisement library, seeding the platform starter ads once. |
| PUT | /api/v1/operator/zonities/{zonityID}/advertisements | Replace the ordered advertisement list for one owned Zonity. An empty list is a saved choice. |

The catalog is embedded at
services/offering-svc/internal/foundation/catalog.yaml. Definitions are distinct
from operator availability and the installed application selection. A definition
without an implementation is not advertised as a runnable application.

One participation exists per provider/definition. Its current approval request is
a separate record. By default, a provider request is approved and enabled in the
same transaction, so one provider action completes both steps. Deployments may set
the approval policy to `manual`; in that mode requests remain pending and an
operator decision is required before the provider can enable participation.
Rejected resubmission creates a new request linked to the preceding attempt,
preserving decision history. Identical submissions or decision retries are
idempotent. Conflicting/stale decisions return 409; repeated approval cannot reset
provider enablement. Audit, decision and enablement writes share a transaction.

Catalog/request list responses include optional `next_cursor`; queries accept
`limit` (1–100, default 50), `cursor`, and relevant `status`/`enabled` filters.
Operator catalog queries support availability (`enabled`), not approval status.
Catalog `enabled` filters operator availability; request `enabled` filters provider
participation. Provider catalogs can also filter their current approval status.
Cursors are scoped
to their resource, account/provider and filters. They never grant authorization.
Operator full replacement must include the whole catalog, including all pages.
Responses return `authorized_actions`; UI controls consume these values while each
mutation independently rechecks current permission and domain preconditions.

Unknown/disabled definitions cannot be requested. Provider enablement checks current
membership, ownership, approval, availability and restrictions. Operator availability
and provider disablement preserve history and configuration. Historic reads remain
subject to their original principal and scope, rather than current service admission.

## Existing commerce APIs

The isolated commerce package retains existing generic configuration/order behavior;
it is not a required schema or workflow for future applications. No water-can
application is implemented by these APIs.

| Method | Path | Behavior |
| --- | --- | --- |
| GET/POST | /api/provider/v1/offering/offerings/{providerID} | Read/create authorized provider configurations. Creation requires eligible participation. |
| GET/PATCH | /api/provider/v1/offering/offerings/{providerID}/{offeringID} | Read/update the actual owner's configuration; parent IDs must match. |
| POST | /api/provider/v1/offering/offerings/{providerID}/{offeringID}/publish, /archive, /draft | Change lifecycle with explicit write authorization. |
| GET | /api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage | Read existing optional coverage. |
| PUT/DELETE | /api/provider/v1/offering/offerings/{providerID}/{offeringID}/coverage/{geoZoneID} | Manage the existing configuration's coverage; explicit write authorization. |
| GET | /api/v1/operator/offering-coverage/{offeringID} | Read scoped coverage and authorized actions. |
| PUT/DELETE | /api/v1/operator/offering-coverage/{offeringID}/{geoZoneID} | Remove/reapply the operator restriction independently of the provider's active preference. |
| GET | /api/offering/v1/offerings?geo_zone_id=... | Discover configurations for eligible customer context. |
| POST | /api/offering/v1/orders | Submit an existing generic order with Idempotency-Key. |
| GET | /api/offering/v1/orders/{orderID} | Read the authenticated customer's historical record. |

New admission applies the same authoritative eligibility rules used by discovery.
Coverage activation validates the authoritative Geo owner over an authenticated
API. Provider deactivation retains its record; an operator restriction cannot be
undone by provider activation. Removing a restriction preserves the provider's
own preference. An installation without Geo can run the offering foundation;
coverage activation fails closed until its optional Geo dependency is configured.
Customer session and applicable membership are enforced at the customer API boundary.
ForwardAuth authenticates the session without reading a body. After decoding the
actual target, the offering service calls identity's private
`POST /internal/v1/customer-access/check` with the authenticated user/account and
the target geo zone. This checks active membership and authoritative zone visibility.
The API requires the existing identity service credential and has no public ingress.
It is used for new discovery/order admission; historical order reads remain owner-scoped.
The idempotency hash contains normalized business input; channel/conversation/trace
metadata cannot turn an identical retry into a conflicting order. Parent/line/key
writes are atomic; failed writes reserve neither an order nor an idempotency key.

## Routing, failure behavior, and delivery

Ingress routes by /api/provider/v1/provider/ and /api/provider/v1/offering/ prefixes.
Operator proxy routes resolve the owning service from metadata; offering approvals
are forwarded to offering-svc. Customer offering traffic uses the customer session
boundary. Internal provider lookups are not publicly routed.

Authorization denials return 403, missing resources 404, invalid input 400, state or
version conflicts 409, and unavailable authoritative dependencies 503 (or the proxy's
502). The browser never substitutes an empty list for an unavailable resource.

Platform channel integration retains OTP and shared communication delivery.
Providers do not configure individual channels; inbound provider events are not
persisted in a separate provider event database.

Provider/offering logical databases remain separately backed up and restored.
The provider and offering images remain signed bundle inputs, not an image per
application. Runtime logs use /data/zon/logs/{service}/application.log with fixed
service ownership and operator-readable files.
