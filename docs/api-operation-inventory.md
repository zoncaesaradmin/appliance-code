# HTTP operation inventory

The **Zon Platform API** contract inventories 182 operations. OpenAPI paths and
stable operation IDs form the machine-readable index; this document explains
ownership, protocol boundaries, current wire behavior and verification scope.
All regular host, GeoData and outreach operations identified in the initial
review now have typed contracts. They are not protocol exemptions.

Authoritative sources are `docs/openapi/source/shared.yaml` and the domain files
under `docs/openapi/source/domains/`. Shared definitions remain small; domain
files can own local components as well as paths. The composed sources are checked
for duplicate paths/components, unresolved references and operation-policy drift.

| Source | Owned contract area |
| --- | --- |
| `source/shared.yaml` | Platform title/version, common schemas, responses and credential schemes |
| `source/domains/appliance.yaml` | Console administration, appliance management, files/video, registry, inference management and workspace bridge |
| `source/domains/operator.yaml` | Operator login and operator-facing offering/provider management |
| `source/domains/provider.yaml` | Provider authentication, profiles, staff, tools and offering participation/configuration |
| `source/domains/customer.yaml` | Customer authentication and onboarding |
| `source/domains/commerce.yaml` | Customer offering discovery and existing generic order operations |
| `source/domains/internal.yaml` | Private application identity and provider-access contracts |
| `source/domains/host.yaml` | Host information, network configuration and private host backup operations |
| `source/domains/geo.yaml` | Geo editor, zone search, snapshots and private identity adapters |
| `source/domains/outreach.yaml` | Public operator outreach and private channel outreach adapters |
| `source/domains/runtime.yaml` | Provider/offering API release identity |

`control-plane-v1.yaml`, `internal-v1.json` and the UI's public contract JSON are
generated outputs. Edit owned sources, then use `node scripts/api-contract.mjs
bundle`; do not edit generated bundles. Public output excludes operations marked
private, including the workspace bridge despite its `/api/v1` spelling. Each
operation records `x-zon` owner, visibility, audiences and permissions, plus
capability, upstream mapping or implementation registration where applicable.

## Owned JSON and download contracts

| Surface | Owner / registration source | Contract coverage |
| --- | --- | --- |
| Setup, capabilities, appliance identity, TLS CA | `controlplane/internal/httpapi/router.go` | Existing exact paths retained. CA is a download, not JSON. |
| Console login, guest, refresh, logout, password, session | `controlplane/internal/httpapi/auth_handlers.go` | Existing operations retained. Uses console bearer credentials. |
| Operator login | Same auth handler, `OperatorLogin` | Added `POST /api/v1/operator/auth/login`; active account membership and operator-member required, administrator rejected. |
| Console users and operator staff | `operators_handlers.go` | Existing GET/POST `/api/v1/users`, GET/POST `/api/v1/operators`, GET/PATCH `/api/v1/operators/{id}`, POST disable/enable/unlock/password-reset, PUT roles retained. These are appliance administration APIs protected by operators.* permissions. |
| Roles and permissions | `roles_handlers.go` | Added GET/POST `/api/v1/roles`, PUT/DELETE `/api/v1/roles/{id}`, GET `/api/v1/permissions`. Built-in mutation conflicts and unknown-permission validation documented. |
| Signed metadata, profiles, licensing, notifications, DNS | Router and owner handlers | Existing operations retained; added POST `/api/v1/appliance/automations/{automationId}/invoke`. Automation-specific input/output schemas remain owned by the signed automation document. |
| Audit | `audit_handlers.go` | Added GET events, POST exports, GET export status and content. Content is NDJSON; creation is 202 with Location. |
| File storage | `files_handlers.go` | Added GET `/api/v1/files`, GET/POST/DELETE `/api/v1/files/{path}`. `{path}` represents Go's slash-containing `{rest...}`. POST accepts raw bytes and reports 201/200; GET may list a directory or stream bytes, including ranges. |
| Video | `video_library_handlers.go` / router | Existing root, slash-containing path GET/POST/DELETE, playback-session and stream contracts retained. Do not add duplicate `{rest}` paths. |
| Focus content | `focus_content_handlers.go` | Added GET/PUT/DELETE `/api/v1/focus-content`; GET returns 204 if none published. |
| Configuration | `configuration_handlers.go` | Added POST revisions, GET latest, POST revision import; GET/POST archives; GET archive verify/download, POST archive import. Snapshot and encrypted archive models reflect actual source types. |
| Registry management and token exchange | `registry_handlers.go`, `registry_catalog_handlers.go` | Existing grants/repository tags/referrers retained. Added GET `/api/v1/registry/token` with HTTP Basic API-token exchange and OCI token envelope. |
| Inference management | Router / inference handlers | Existing ten management operations retained. Transparent runtime protocols separately classified below. |
| Workspace launch | `webui_handlers.go` | Added POST `/api/v1/webui/launch`; requires interactive session and ready model. |
| Private workspace bridge | Same handler | Added POST `/api/v1/webui/bridge/consume` and `/validate`, private despite `/api/v1` spelling. Capability credentials are carried in the JSON body; gateway network isolation is required. |
| Customer OTP / sessions | `auth-service/cmd/auth-service/http.go`, identity proxy | GET capabilities/session, POST otp/challenges, otp/verify, logout under `/api/app/v1/auth`. Authentication failures use Problem Details. |
| Provider OTP / sessions | Same owner, provider flow | Same five operations under `/api/provider/v1/auth`. Separate cookie, configured Origin, channel and challenge audience. No invented refresh endpoint. |
| Customer onboarding | `application-identity/internal/identity/http.go` | Added POST nearby/join/zone-requests and GET memberships under `/api/app/v1/onboarding`. Joining/creation requires login, discovery links only permit nearby discovery. |
| Private OTP session principal | Auth service's `principal` | Added GET `/internal/v1/auth/principal`; application session bearer or cookies, not console bearer or identity key. |
| Private channel identity | Identity HTTP handler | Added POST `/internal/v1/application-principal/resolve`, `/internal/v1/channel/registrations`, `/internal/v1/channel/interactions`, `/internal/v1/channel/outreach/onboarding`. Existing platform channels are not per-provider configuration. |
| Private customer admission | Identity customer access handler | Existing POST `/internal/v1/customer-access/check` retained. Actual target policy is separate from bodyless ForwardAuth. |
| Provider profiles, staff, tools | `provider-svc/internal/httpapi/handler.go` | Existing provider-prefix operations retained. Public `/api/provider/v1/provider` owns these resources; not `/api/v1/operators`. |
| Private provider access | Same provider handler | Existing GET `/internal/v1/providers/{providerID}` retained; service key required. |
| Operator offering catalog / provider participation / coverage | `offering-svc/internal/httpapi` and metadata module proxy registration | Existing exact public operations retained. Public operator paths map to service `/api/operator/v1`; provider offering prefix maps to offering service. |
| Existing generic commerce/customer offerings and orders | Same offering handler | Existing discovery, order creation and order ownership read contracts retained. No water-can behavior added. |
| Host agent | `hostagent/internal/httpapi/handler.go`, metadata proxy routes | 14 operations: 11 public information/Wi-Fi/AP/mDNS operations and three private system-backup operations. Upstream DTOs and public proxy failures are specified separately. |
| GeoData | `controlplane/internal/geodata/handler.go`, Geo schema and snapshot SDK | Eight operations: six public list/search/delete/editor/snapshot operations and two private identity zone lookups. Geometry, SQL view rows and snapshot manifests are explicit models. |
| Outreach | `channel-integration/internal/outreach/handler.go`, metadata proxy route | Three operations: public operator onboarding and two private outreach adapter routes. Explicit opt-in, channel selection, delivery acceptance and skip semantics are specified. |
| API release identity | Provider/offering HTTP handlers | GET `/api/provider/v1/release` and `/api/offering/v1/release` identify the running API service release through their respective authenticated boundaries. |

### Operator-account limitation discovered

There is no HTTP route for creating/listing operator accounts or selecting an
account while creating staff. `OperatorHandlers.Create` explicitly passes
`storage.DefaultOperatorAccountID` to `CreateOperatorUser`; `List` filters that
same account. Bootstrap creates account/member relations through internal
services. The documented staff APIs must not be presented as an account CRUD API
or a multi-account staff-management API. This is an explicit functional gap for
future multiple-operator administration, not a missing route to invent in OpenAPI.

### Authentication and model qualifications

- Console, public OTP/session/onboarding, private identity, provider and offering
  failures use `application/problem+json` with the shared Problem schema. Stable
  machine codes and request correlation are part of that contract. Host-agent
  upstream failures still use `{error}` JSON; GeoData and outreach upstream
  failures still use plain text. Their contracts name these legacy formats
  explicitly, alongside proxy-generated Problem Details where both can occur.
- JSON OTP/onboarding/private identity handlers use strict decoding with a
  4096-byte body bound. Oversized JSON produces 400 in these handlers, not 413.
  File uploads use their configured limit and return 413.
- Nearby discovery accepts a secret `discovery_token` in the JSON body, or the
  customer cookie. OpenAPI has no body-location security scheme. Its empty
  security alternative represents the body-credential branch, not anonymous
  discovery. No fake header or cookie scheme is introduced.
- OTP verify sets an HttpOnly/Secure audience cookie and returns `{}`. Session
  checks return `{authenticated:true}`; neither response is a provider profile or
  proof of zonity membership. Private principal introspection returns a different
  model from channel discovery principal issuance.
- Auth capabilities accept GET and reject unsupported methods with 405 and
  `Allow: GET`; the public auth boundary tests cover both audiences.
- File/download responses can carry arbitrary stored media types. The listed
  octet-stream is a binary representation, not a claim that all downloads have
  that media type. Automation input/output and audit details are genuinely
  producer-specific JSON, not wildcard substitutes for missing operations.
- File and repository paths that contain slashes use explicit `x-zon-greedy`
  parameter metadata. The matcher does not infer greedy behavior from parameter
  names or exempt arbitrary paths under a regular JSON prefix.
- Login input accepts trimmed/case-insensitive local and blank values; output
  authentication domains remain canonical. Unresolved licensing entitlements may
  be null. Guest validation returns 400, and disabled artifact routes return 404
  because the router does not register them. These are source-confirmed wire
  semantics rather than relaxed schemas introduced to hide failed fixtures.

## Protocol surfaces (deliberate non-REST classifications)

| Exact route / prefix | Owner and authentication | Protocol and reason for separate contract |
| --- | --- | --- |
| `/mcp` | Control plane MCP handler | MCP JSON-RPC transport, tool/resource discovery and session semantics; methodless mux registration is not a wildcard REST operation. |
| `/ai/v1`, `/ai/v1/` including GET `/ai/v1/models` | Control plane AI proxy; inference.use, models also allows inference.models.read | Selected runtime's OpenAI-compatible API, streaming included; strips only `/ai`. Pin/test against supported runtime contract. No generic JSON catch-all. |
| `/inference/{path...}` | Metadata service-proxy route for inference module | Native inference proxy; selected runtime owns subresources, not independent Zon CRUD operations. |
| OCI `/v2/` registry protocol | Artifact server; JWT from documented token service | OCI Distribution/Referrers protocol. Management JSON and token exchange above are separately specified. |
| `/internal/auth/check` | Control-plane ForwardAuth handler; trusted gateway boundary | Bodyless gateway authorization decision using original request headers, not a browser API. Methodless registration does not make all REST methods supported products. |
| GET/HEAD `/internal/v1/provider-auth/check` | Application identity; provider session cookie | Gateway decision returning trusted identity headers; private listener only. |
| GET `/internal/v1/customer-auth/check` | Application identity; customer session plus forwarded method/URI and mutation Origin | Bodyless gateway decision; authoritative discovery/order target validation happens in separate customer-access API. |
| Health `/health/live`, `/health/ready`, control-plane `/health/startup`, `/version`; host-agent `/healthz` | Per-service private listener | Deployment probe/version interfaces; same spelling on different services is not one global public operation. |
| UI `/`, `/operator/*`, `/provider/*`, `/app/*`, static/PWA assets | UI server and entrypoint resolver | HTML/assets/manifests and SPA navigation; not JSON business APIs. |
| Channel adapter GET/POST `/webhook` | Channel integration webhook handler | Meta verification handshake, signature validation, webhook event and delivery-status protocol. This is distinct from the three owned outreach JSON APIs. |

## Required wire scenarios and explicit owner-test exclusions

`docs/openapi/scenarios-v1.json` accounts for every one of the 182 operation IDs:
97 require specified HTTP status receipts and 85 have explicit owner-test
exclusions. The manifest is the authoritative per-operation list, including
required statuses, exclusion reasons and concrete test file/function references.
An exclusion concerns mandatory wire receipts, not whether an operation is
documented or whether its owner suite must run. New operations cannot inherit a
blanket legacy exclusion.

| Owner | Required operation receipts | Owner-test exclusions |
| --- | ---: | ---: |
| controlplane | 44 | 55 |
| offering-svc | 25 | 0 |
| auth-service | 11 | 0 |
| application-identity | 4 | 5 |
| provider-svc | 13 | 0 |
| host-agent | 0 | 14 |
| geo-data-api | 0 | 8 |
| channel-integration | 0 | 3 |
| Total | 97 | 85 |

Legacy owner-test exclusions are explicit remaining verification work. For
example, host/Geo/outreach have full typed contracts but do not yet have mandatory
per-operation wire receipts. Private identity channel operations likewise retain
five exclusions. The 55 control-plane exclusions include individual legacy
operations with named owner tests; they are not a broad exemption for all older
console APIs. Tests referenced by exclusions are checked for existence, which
does not itself prove successful execution or schema conformance.

The broad control-plane HTTP suite emitted **167 actual exchanges covering 45
operations**, all validated against the composed contract. Of those operations,
44 now require receipts in the manifest; `disableOperator` was observed only on
a rejected mutation and remains an owner-test exclusion until a successful
receipt is required and executed. A separate offering transcript validated 49
exchanges covering 24 operations. These are partial diagnostic results, not a
claim that the full 97-operation required gate has executed. Overlapping
operation counts must not be summed as distinct coverage.

The full receipt gate validates every recorded response and requires each
manifest-listed status. Additional captured failures are still checked, even for
an excluded operation. Unknown-route rejections and bad-method cases are handled
explicitly by the checker, rather than treated as successful API coverage.
External service mocks with incomplete product DTOs do not establish conformance
for those DTOs.

Use `node scripts/api-contract.mjs check` for generated-output, baseline, route
and scenario-inventory checks. `node scripts/api-contract.mjs exchanges <file>`
validates a diagnostic transcript; add `--require-scenarios` only with the complete
required receipt set. `make verify-api` owns the full local API workflow and
coverage gate. Final verification records its executed results separately; this
inventory does not substitute for that release evidence.
