# Appliance UI route map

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
| `/provider` | Provider workspace | Provider-management capability and authenticated principal | `/api/provider/v1/provider/me`, `/api/provider/v1/provider/tools`, `/api/provider/v1/offering/operator-offerings`, `/api/provider/v1/provider/offering-access/{providerID}`, `/api/provider/v1/provider/providers`, `/api/provider/v1/provider/providers/{providerID}/members` | Loads provider-svc APIs through the `/provider/` prefix and offering-svc APIs through the `/offering/` prefix |
| `/provider/users` | Provider users tab | Provider audience session | `/api/provider/v1/provider/providers/{providerID}/users` | Adds and reviews provider-scoped roles |
| `/provider/offerings` | Provider enabled-offerings tab | Provider audience session | `/api/provider/v1/provider/offering-access/{providerID}`, `/api/provider/v1/provider/offering-access/{providerID}/{catalogSlug}`, `/api/provider/v1/offering/offerings/{providerID}` | Shows one card for each provider-enabled, operator-approved service; the card menu can disable it and the enable action opens the full operator catalog |
| `/provider/operator-offerings` | Operator offering catalog | Provider audience session | `/api/provider/v1/offering/operator-offerings`, `/api/provider/v1/provider/offering-access/{providerID}`, `/api/provider/v1/provider/offering-access/{providerID}/{catalogSlug}`, `/api/provider/v1/provider/operator-offerings/{catalogSlug}/request` | Shows every operator-enabled service; approved services have a provider enable/disable switch, while other services remain off until a provider administrator requests and receives approval |
| `/provider/tools` | Provider enabled-business-tools tab | Provider audience session | `/api/provider/v1/provider/providers/{providerID}/tools` | Shows only the business tools enabled for the provider; provider admins can disable an enabled tool |
| `/provider/tools/catalog` | Platform business-tool catalog | Provider audience session | `/api/provider/v1/provider/tools`, `/api/provider/v1/provider/providers/{providerID}/tools` | Shows every platform-supported business tool and lets provider admins enable or disable provider-owned tool state |
| `/operator/outreach` | Customer outreach | Operator with `outreach.send` | `POST /api/v1/outreach/zonity-onboarding` | Sends an audited, opted-in onboarding message through channel-integration |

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
