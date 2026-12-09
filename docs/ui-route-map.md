# Appliance UI route map

Public API documentation assets are served by the existing UI static-file handler:
`/api-contract-v1.json` contains the complete public contract, while
`/api-contracts/v1/*.openapi.json` provides categorized contracts and reusable
`common.openapi.json`. `/api-contracts/v1/bundled/*.openapi.json` contains the
self-contained variants. GET/HEAD serve local files without downstream API calls
or a login requirement. Private service contracts remain outside the public assets.
The primary ingress fallback excludes the `/api` namespace using an exact path
and a slash-qualified prefix. `/api-contracts/...` is a UI asset namespace;
`/api/...` remains reserved for API routing. The development proxy uses the same
API path boundary so public contract files are not forwarded to the control plane.
Workspace hostname helpers recognize the `app.`, `provider.` and `operator.`
prefixes on any DNS suffix; branded hostnames have no special treatment.
Deployment verification takes its hostname from the configured public origin.

This document records browser-visible UI boundaries and the control-plane
authentication calls behind them. UI pages remain in the control-plane UI
image; product APIs remain owned and authorized by the control plane.

| Browser route | UI entry | Authentication | Downstream API | Result |
| --- | --- | --- | --- | --- |
| `https://app.zonited.com/` | Application React entry | Redirects to `/app/login` by host | Application identity/authentication services | Customer/member login at `/app/login` |
| `https://operator.zonited.com/` | Control-plane React entry | Redirects to `/operator/login` by host | Control-plane session and operator APIs | Operator login at `/operator/login` |
| `https://provider.zonited.com/` | Provider React entry | Redirects to `/provider/login` by host | Provider OTP/authentication services | Provider login at `/provider/login` |
| `/console/login` | Control-plane React entry | `POST /api/v1/auth/login` with the local appliance domain | Control-plane session and operator APIs | Operator console at `/home` and its management routes |
| `/app/login` | Application React entry | `/api/app/v1/auth/otp/*` | Application identity/authentication services | Customer/member workspace at `/app` |
| `/app` Explore nearby dialog | `NearbyJoinDialog` (`ApplicationWorkspacePage`) | browser geolocation; map pin + zoom | `POST /api/app/v1/onboarding/nearby`, `POST /api/app/v1/onboarding/join` | Auto-searches near the device, confirms the current location on the map, then allows choosing another pin → **Search from pinned location** |
| `/app/discover` | `NearbyDiscoveryPage` | same two location workflows | `POST /api/app/v1/onboarding/nearby`, join, `POST /api/app/v1/onboarding/zone-requests` | Full-page discovery with current-location and map-pin search |
| `/geo/login` | Geo-Zone entry | `POST /api/v1/auth/login` with the local appliance domain | Control-plane session, then `/api/v1/geo/*` | Employee Geo workspace at `/geo` |
| `/geo` | Zone Studio editor entry | Existing control-plane bearer session | `/api/v1/geo/*`, authorized by `geo.read`/`geo.write` | Map editor, operator-account-owned saved zones, residential/commercial type assignment, and GeoJSON export |
| `/operator/users` | Operator-user administration | Existing operator-administrator bearer session | `/api/v1/operators` | Creates and lists operator users with username/password; each user is linked to the persisted default operator account |
| `/admin/users` | General control-plane user administration | Appliance administrator bearer session | `/api/v1/users` | Creates and lists ordinary control-plane users without operator-account membership |
| `/operator/providers` | Provider administration | Existing operator bearer session | `/api/v1/operator/providers` | Lists and manages providers created through direct profile completion |
| `/operator/providers/requests` | Provider offering access requests | Existing operator bearer session | `/api/v1/operator/offering-access-requests` | Reviews provider requests for operator-enabled offerings |
| `/operator/offerings` | Offering catalog administration | Existing operator bearer session | `/api/v1/operator/offerings` | Enables or disables platform offerings and reviews provider participation |
| `/provider/login` | Provider workspace React entry | Provider OTP session; explicit `/provider/...` paths also work on a LAN IP | `/api/provider/v1/auth/otp/*` followed by provider APIs | Opens the provider workspace at `/provider`; provider management remains provider-scoped and coverage is optional |
| `/provider` | `ProviderContextBoundary` and provider workspace home | Provider session | `GET /api/provider/v1/provider/me` | Resolves context once; after profile completion shows the provider workspace instead of reopening the profile form |
| `/provider/profile` | Provider profile page, reached from the signed-in account menu | Provider session | `GET /api/provider/v1/provider/me`, `POST /api/provider/v1/provider/providers`, `PATCH /api/provider/v1/provider/providers/{id}` | Shows the editable business profile; sign out is beside it in the account menu |
| `/provider/users` | Provider users tab | Provider audience session | `/api/provider/v1/provider/providers/{providerID}/users` | Adds and reviews provider-scoped roles |
| `/provider/offerings` | `EnabledOfferingsPage` | Provider session and selected-provider context | `GET /api/provider/v1/offering/operator-offerings?provider_id={providerID}` (all cursors), `PATCH /api/provider/v1/offering/offering-access/{providerID}/{catalogSlug}` | Shows enabled participation cards, persistent Enable offering + entry and authorized disable menu; shares composed data with catalog |
| `/provider/operator-offerings` | `OfferingCatalogPage` | Provider session and selected-provider context | Same composed catalog GET and participation PATCH; `POST /api/provider/v1/offering/operator-offerings/{catalogSlug}/request` | Default request auto-approves and enables; one catalog reconciliation updates both views; manual-policy deployments retain review states |
| `/provider/tools` | Provider enabled-business-tools tab | Provider audience session | `/api/provider/v1/provider/providers/{providerID}/tools` | Shows only the business tools enabled for the provider; provider admins can disable an enabled tool |
| `/provider/tools/catalog` | Platform business-tool catalog | Provider audience session | `/api/provider/v1/provider/tools`, `/api/provider/v1/provider/providers/{providerID}/tools` | Shows every platform-supported business tool and lets provider admins enable or disable provider-owned tool state |
| `/operator/outreach` | Customer outreach | Operator with `outreach.send` | `POST /api/v1/outreach/zonity-onboarding` | Sends an audited, opted-in onboarding message through channel-integration |
| `/admin/backup-restore` | `BackupRestorePage` / `BackupOperationCard` | Existing console bearer session and backup permissions | POST configuration capture/import, POST system backup/restore; GET `/api/v1/system-backups/{id}` | Download/import keeps its existing confirmations; accepted backup/restore shows operation status, polling that card every three seconds only while running |

The `/admin/...` paths are compatibility redirects to the corresponding
`/operator/...` paths. `admin` remains an authorization role term where needed,
but is not the canonical operator-console route prefix.

The three public hostnames are entrypoint selectors. Their root requests are
served by the appropriate UI bundle/route and redirect to the canonical login
path above; the browser does not infer the entrypoint from the appliance
profile when one of these hostnames is present.

Application OTP and onboarding calls use the `/api/app/v1/...` namespace. Auth
service principal resolution is an internal service-to-service call at
`/internal/v1/auth/principal` and is not exposed through the public ingress.

The Geo editor is a second static entrypoint in the shared UI image. It does
not add a second operator-account store or SuperTokens deployment. The browser sends the
existing access token to the control-plane Geo proxy; the Geo service must
never trust caller-supplied operator-account headers from an untrusted network.
The proxy resolves the operator account from the authenticated console context.
Newly created local operator accounts use the appliance's single scope;
the initial bootstrap operator is bound to the seeded technical
`default-operator-account`.

The built-in administrator role already includes `geo.read` and `geo.write`,
so the appliance administrator can use `/geo/login` immediately. The
operator-user page provisions accounts with the dedicated `operator-member`
role, which grants the Geo permissions without creating a separate operator
or role database. The Geo login page itself does not create accounts.

The Geo page uses the Zone Studio OpenFreeMap Bright style when no style is
configured, preserving the geographic map used by the original POC. A signed
Geo basemap pack can provide `VITE_MAP_STYLE` with an appliance-owned style and
local tile assets. `VITE_MAP_STYLE=offline` selects the coordinate-grid
fallback for development and tests.

The application discovery map uses that same `VITE_MAP_STYLE` contract. Once
the browser has a current location, the map is centered there immediately and
shows the current-location marker. Users can choose another point and
explicitly search nearby from that location; the UI does not ask them to
search from the current location again while it is already showing that
location.

## Foundation service boundaries

Operator offering catalog and approval routes are proxied to offering-svc; provider
profile listings remain proxied to provider-svc. The internal authenticated provider
lookup is GET /internal/v1/providers/{providerID}?actor_id=... and is never a public
browser route. Prefix routing selects the owner before resource handler dispatch.

Customer GET /api/offering/v1/offerings and POST/GET /api/offering/v1/orders use the
customer-session authentication boundary. They cannot use appliance administrator
or provider credentials. Applicable membership is checked for new admission; history
remains principal/scope-authorized independently of current service enablement.

Scoped UI clients use shared transport and generated API wire types. Each visible
page handles its own loading/error state. Service request logs carry request IDs and
status without tokens, cookies, request bodies or private query data.

## Resource refresh behavior

The [UI lifecycle guide](ui-resource-lifecycle.md) inventories mutation policies and
existing timers. API paths and authentication do not change for targeted refresh.
The resource boundary shares reads by session/domain/selection/filter key; ordinary
navigation reuses fresh data. Mutations update complete returned records or
reconcile only their affected resource. The operator overview independently reads
the existing provider, catalog and pending-request collections; retrying one failed
card does not reload the other two. Provider staff writes explicitly refresh staff
and context; tools use returned preferences without another GET. Console setup,
notifications, focus and operational collections keep independent keys. No blanket
POST interceptor, full-page reload, private PWA API caching or cross-origin push
channel is added.
