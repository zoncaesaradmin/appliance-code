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
Install-time customer/provider/operator hosts are authoritative, including empty
values that disable an audience root on a shared host. The uncached
`GET /host-metadata.js` bootstrap supplies the same policy to document metadata and
React routing. Only standalone development without configured host policy uses
the `app.`, `provider.` and `operator.` prefixes. Explicit audience paths and the
profile fallback remain available over LAN/IP access. Deployment verification
reads the installed policy and configured origins; it does not hardcode a domain.

This document records browser-visible UI boundaries and the control-plane
authentication calls behind them. UI pages remain in the control-plane UI
image; product APIs remain owned and authorized by the control plane.

For the planned shared work sign-in and distinct Admin Team and Service Provider
workspaces, see the [Zonity Admin Team ADR](adr/0015-zonity-office.md) and
[cutover plan](zonity-office-plan.md). The table records current routes.

| Browser route | UI entry | Authentication | Downstream API | Result |
| --- | --- | --- | --- | --- |
| Customer origin `/` | Application React entry | Restores the customer cookie session; otherwise `/app/login` | Application identity/authentication services | Customer/member workspace at `/app` or customer login |
| Operator origin `/` | Control-plane React entry | Restores the operator bearer session; otherwise `/operator/login` | Control-plane operator authentication | Operator workspace at `/operator` or operator login |
| Provider origin `/` | Provider React entry | Restores the provider cookie session; otherwise `/provider/login` | Provider OTP/authentication services | Provider workspace at `/provider` or provider login |
| `/console/login` outside provider/operator hosts | Control-plane React entry | `POST /api/v1/auth/login` with the local appliance domain | Control-plane session API | Appliance console at `/home` and its management routes |
| `/operator/login` | Operator login entry | `POST /api/v1/operator/auth/login`; requires active staff membership and rejects administrator credentials | Control-plane operator session API | Operator workspace at `/operator` |
| `/operator` | `OperatorHomePage` / `operatorClient.getOverview` | Operator bearer session with `providers.manage` | `GET /api/v1/operator/overview` | Shows account counts and at most five recent pending requests from one bounded read. Retry reloads the overview. The request queue, Providers and catalog links stay available. |
| `/app/login` | Application React entry | `/api/app/v1/auth/otp/*` | Application identity/authentication services | Customer/member workspace at `/app` |
| `/app` | `CustomerHomePage`, `CustomerDashboard` | Customer session | Shared `GET /api/app/v1/onboarding/memberships` and `GET /api/offering/v1/purchases` for the order summary. Once a Zonity is selected, reads `GET /api/offering/v1/advertisements?geo_zone_id=`. Find nearby Zonities uses the same discovery and join calls as Explore. | Shows Find a Zonity after a confirmed empty membership response. Members can switch between their Zonities from the dashboard. Activity and service tiles remain accessible while choosing. An empty advertisement list hides the slot. Failed reads offer a local retry. |
| `/app/offerings` | `ApplicationLandingPage`, `CustomerMenus`, `ActiveOrderSummary` | Customer session | `GET /api/app/v1/onboarding/memberships`, then `GET /api/offering/v1/menus` and the shared `GET /api/offering/v1/purchases` for a selected membership. | Shows the authorized locality, its available services, and a secondary active-order summary for that locality. If the shared first Activity page has no match, follow its cursors until the first match or exhaustion. A confirmed zero active count skips the lookup. A failed continuation offers a local retry. |
| `/app/discover/result` | `ApplicationJoinResult`, reached after a join request | Customer session | Shared membership GET | Shows the join result. The customer can open Offerings or select the header’s membership status icon. A direct visit shows current memberships. |
| `/app/memberships` | `MyZonitiesPage`, reached from Account → My Zonities or the header's membership status icon | Customer session | Shared membership GET. The Join a Zonity action uses `NearbyJoinDialog` with the same discovery and join calls as `/app/offerings`. | Lists zonities and their membership types. Join a Zonity is available with any number of memberships. The picker labels existing memberships and keeps them out of the join choices. The header shows a green check when the customer has active membership. |
| `/app/account` | Profile in the customer Account dropdown | Customer session | Same membership GET | Shows mobile sign-in status, profile completion, and zonity memberships with recorded membership types. The current session contract has no profile name. |
| Customer Account → Sign out | `WorkspaceHeader` / `handleApplicationLogout` | Customer session | `POST /api/app/v1/auth/logout` | Opens customer sign-in. |
| `/app/settings` | Settings in the customer Account dropdown | Customer session | No additional reads | Shows the settings empty state. |
| `/app/notifications` | Notifications bell in the customer header | Customer session | No customer notification feed yet | Shows the customer notifications page. |
| `/app/activity` | `OrderList` / `CustomerFeedback` | Customer session | `GET`, `PATCH /api/offering/v1/purchases` | Shows expandable receipts with a named status and lets customers leave optional feedback on completed orders. Read retry stays in Activity and failed feedback keeps the draft. |
| `/app/offerings` Find a zonity dialog | `NearbyJoinDialog` (`ApplicationWorkspacePage`) | Browser geolocation or an explicit map pin | `POST /api/app/v1/onboarding/nearby`, `POST /api/app/v1/onboarding/join` | Shows nearby Zonities in distance order with Resident preselected. More Zonities uses the optional v1 offset at the same location and radius. Customers can choose Non-resident before requesting access. |
| `/app/discover` | `NearbyDiscoveryPage` | Same two location workflows | `POST /api/app/v1/onboarding/nearby`, `POST /api/app/v1/onboarding/join` | Full-page discovery with the same distance-ordered pages and Resident default. An already-member response keeps the picker open and marks the existing membership. New requests open the join result page. |
| `/geo/login` | Geo-Zone entry | `POST /api/v1/auth/login` with the local appliance domain | Control-plane session, then `/api/v1/geo/*` | Employee Geo workspace at `/geo` |
| `/geo` | Zone Studio editor entry | Existing control-plane bearer session | `/api/v1/geo/*`, authorized by `geo.read`/`geo.write` | Full map on entry. Zones opens the saved-zone picker and coordinate search. Zone details opens on demand or when a boundary is finished, as a desktop side panel or a mobile bottom sheet. |
| `/geo/zones` | Microzone registry | Existing control-plane bearer session | `GET /api/v1/geo/zones/search`, `DELETE /api/v1/geo/zones/{id}` | List and map of saved microzones, with detail and delete. |
| `/geo/snapshots` | Geo snapshots (`src/geo/snapshots.js`) | Existing control-plane bearer session with `geo.read` to list and `geo.write` to create, load, or delete | `GET /api/v1/geo/snapshots`, `POST /api/v1/geo/snapshots/export`, `POST /api/v1/geo/snapshots/{id}/load`, `DELETE /api/v1/geo/snapshots/{id}` | Lists saved snapshots and confirms loading a saved copy or deleting a snapshot with recorded ownership. The list removes a deleted copy after confirmation from storage. The Registry and Editor links open live data. |
| `/operator/users` | `OperatorUsersPage` / `useOperatorUsers` | Existing bearer session with `operators.read` for listing and `operators.create` for creating | `GET`, `POST /api/v1/operators` | Lists users for the authenticated operator account and creates operator members from a username and password. A failed list refresh can be retried after a confirmed create. |
| `/admin/users` | General control-plane user administration | Appliance administrator bearer session | `/api/v1/users` | Creates and lists ordinary control-plane users without operator-account membership |
| `/operator/providers` | `OperatorProviderNetworkPage` | Existing operator bearer session | `GET /api/v1/operator/providers` | Lists provider type, active status and any linked Zonities. |
| `/operator/providers` → Zonity administrators | `OperatorZonityAdministrators` | Operator with `providers.manage` | `GET`, `PUT /api/v1/operator/providers/zonity-administrators` | Search owned Zonities with the returned offsets. Assign or transfer primary administrator access using an active member's mobile number and the reviewed revision. A conflict refreshes the result and requires explicit review of the latest assignment. |
| `/operator/providers/requests` | `OperatorOfferingRequestsPage` / `useOfferingRequests` | Existing operator bearer session | `GET /api/v1/operator/offering-access-requests`, `POST /api/v1/operator/offering-access-requests/{id}` | Paged request summaries open into a review or decision history. Writes send the displayed version and only expose server-authorized decisions. |
| `/operator/offerings` | `OperatorOfferingCatalogPage` / `useOfferingCatalog` | Existing operator bearer session | `GET`, `PUT /api/v1/operator/offerings` | Groups availability by provider type and saves all slug, provider type, and version pairs in one atomic replacement. After a conflict, review the saved values and explicitly keep eligible edits or discard them. |
| `/operator/advertisements` | `OperatorAdvertisementsPage` | Existing operator bearer session with `providers.manage` | `GET`, `POST /api/v1/operator/advertisements`, `PATCH`, `DELETE /api/v1/operator/advertisements/{id}`, `GET`, `PUT .../image`, `GET`, `PUT /api/v1/operator/zonities/{id}/advertisements` | The Ad library opens a focused editor for details and image. Zonity placements searches and pages through owned Zonities and saves each dashboard’s ordered list against its displayed revision. Global deletion requires confirmation and advances affected list revisions. |
| `/provider/login` | Provider workspace React entry | Provider OTP session; explicit `/provider/...` paths also work on a LAN IP | `/api/provider/v1/auth/otp/*`, `GET /api/provider/v1/auth/session` | First-time sign-in opens `/provider/profile`. Returning Service Providers open `/provider` by default, and Admin Team members open `/provider/office`. An explicit Admin Team setup link can go straight to `/provider/office`. |
| `/provider` | `ProviderContextBoundary` and `ProviderHomePage` | Provider session | `GET /api/provider/v1/provider/me`, `GET /api/provider/v1/offering/operator-offerings`, and `GET /api/provider/v1/offering/order-statistics` | The Activity card links to all open orders for the selected business. Service tiles for approved, enabled and unsuspended offerings open the installed mini-app or Activity filtered to that offering. |
| `/provider/dashboard/{slug}` (bookmark alias) | `ProviderActivityBookmark` | Provider session and selected-provider context | Same reads as Provider Activity | Replaces the old statistics address with `/provider/work`, preserving the business and setting the offering filter. |
| `/provider/work` | `ProviderWork`, reached from Activity | Provider session and selected-provider context | Provider offering catalog and `GET`, `PATCH /api/provider/v1/offering/work` | The account menu identifies the selected business. The page starts with order filters when available, shows order status on the collapsed row, and distinguishes an empty queue, failed load and unavailable capability. Authorized staff act in the expanded order, with filters and scope retained on reconciliation. |
| `/provider/menus` | `ProviderMenusPage`, reached from the Menus tab | Admin of the selected provider | Provider catalog and provider menu items | Lists eligible menus for the selected business and links external providers to their coverage workspace. Add, edit, price and publication controls operate on each offering’s menu. |
| `/provider/profile` and `/provider` without a provider profile | `ProviderProfilePage` | Provider session | `GET /api/provider/v1/provider/me`, `POST /api/provider/v1/provider/providers`, `PATCH /api/provider/v1/provider/providers/{id}` for external profile edits. Legacy internal provider registration uses `GET /api/provider/v1/provider/eligible-zonities` and posts the internal provider type and Zonity ID to the provider collection. | First-time users choose a work type here. Service Provider opens the profile form inline and goes to `/provider` after a successful first save. Zonity Admin Team continues at `/provider/office` for resident eligibility and setup. Existing internal provider profiles show the Zonity and offer Become Provider for service-provider registration. |
| `/provider/settings`, `/provider/settings/zonities` (bookmark alias) | `ProviderSettingsPage`, reached from Account → Settings | Admin of the selected external provider | `GET /api/provider/v1/provider/me`, `PATCH /api/provider/v1/provider/providers/{id}/settings` | One form for provider location and serving radius. The shared map or device location supplies the coordinates. Save validates the document and updates the active provider context. For internal providers, a bookmark shows the linked Zonity in Profile. |
| `/provider/zonities` | `ProviderZonitiesPage`, reached from Account → Zonities we serve or Menus | Admin of the selected external provider | Provider catalog, nearby Zonity and offering coverage APIs | External providers see their configured radius and manage offering coverage per Zonity, including existing coverage outside the radius. Feedback appears with the affected Zonity. For internal providers, a bookmark opens Profile. |
| `/provider/work-type` (bookmark alias) | Provider workspace React entry | Provider session | `GET /api/provider/v1/auth/session` | Redirects to Profile or the signed-in user's Admin Team workspace. |
| `/provider/office` | Zonity Admin Team via the shared Provider sign-in | Verified work session with a Zonity Admin Team assignment, or an active Resident member requesting setup | `GET /api/provider/v1/office`, `POST /api/provider/v1/office/setup`, `POST /api/provider/v1/office/members` | Setup shows the eligible Zonity where the signed-in user is a resident. Admins manage team access and staff see the tools for their assigned Zonity. A return link with `zonity_id` selects that Zonity when it matches a current assignment. |
| `/provider/notifications` | Notifications bell in the provider header | Provider session | No provider notification feed yet | Shows the provider notifications page. |
| `/provider/users` | Staff, reached from the provider admin’s Account menu | Admin of the selected provider | `GET`, `POST /api/provider/v1/provider/providers/{providerID}/users` | Shows readable team roles and statuses. Add staff opens the existing account-reference form. Other roles see My roles. |
| `/provider/roles` | My roles in the staff Account menu | Provider audience session | `GET /api/provider/v1/provider/me?provider_id={providerID}` via the shared provider selector | Shows the signed-in user’s role for the selected provider. Each provider is selectable independently. |
| `/provider/offerings`, `/provider/operator-offerings` (bookmark alias) | `ProviderOfferingsPage`, reached from Account → Offerings | Admin of the selected provider | Composed `GET /api/provider/v1/offering/operator-offerings?provider_id={providerID}` (all cursors), `PATCH /api/provider/v1/offering/offering-access/{providerID}/{catalogSlug}`, `POST /api/provider/v1/offering/operator-offerings/{catalogSlug}/request` | One list of available offerings and existing enabled participation. Each card shows access status and authorized participation controls. Dashboard shares the composed record data. |
| `/provider/tools` | `ProviderToolsPage` | Provider audience session | `GET /api/provider/v1/provider/providers/{providerID}/tools`, `PATCH /api/provider/v1/provider/providers/{providerID}/tools/{toolID}`. `GET /api/provider/v1/provider/tools` before profile completion. | Shows all available tools in platform order with their saved status. Provider admins can toggle each tool. |
| `/provider/tools/catalog` | Alias for the Tools tab | Provider audience session | Same tools resource as `/provider/tools` | Opens the unified list for existing bookmarks. |
| `/operator/outreach` | `OutreachPage` | Operator with `outreach.send` | `POST /api/v1/outreach/zonity-onboarding` | Sends one audited, opted-in onboarding request per unique recipient. Reports channel acceptance, eligibility skips, confirmed rejections and unconfirmed responses. Retry submits only confirmed rejections from the current recipient list. |
| `/admin/backup-restore` | `BackupRestorePage` / `ConfigurationBackups` / `BackupOperationCard` | Console bearer session with `system.read` for inventory and `system.operate` for writes | GET and POST `/api/v1/system-backups/configuration`, POST on its `/export`, `/restore-preview`, and `/restore` subpaths. System backup also uses the common configuration export before submitting the recovery set operation. | Show verified configuration backups alongside unavailable IDs and review settings before replacement. Portable file keys remain in the browser. System operations refresh only their status card while running. |

### Remaining customer and provider workflows

The mobile navigation and provider participation views do not yet constitute an
ordering application. No customer or provider offering module is registered in
the UI. Work and Activity therefore have no module-owned requests to display.
Do not infer ordering capabilities from a catalog definition or participation.

Offering menus and orders are available under the optional commerce capability.
The menu API authorizes the customer and zonity and pages distinct providers.
The legacy configuration-list endpoint continues serving its existing clients.

An actual offering module must own its customer order and activity screens and
its provider work, actions and summaries, with explicit module APIs and
authorization. The shell should compose those module capabilities across all
available offerings and retain the explicitly selected zonity and provider
through their workflows. Each integration must handle zero, one and many items,
loading, failure, stale data and authorization changes. These application
features belong in isolated modules, not the foundation.

Appliance administration remains under `/admin/...` in the console. Only the old
`/admin/providers/...` and `/admin/offerings/...` feature paths redirect into the
operator workspace; general appliance users remain at `/admin/users`. Operator
application routes are distinct from appliance administration.

Explicit `/app`, `/provider`, `/operator` and `/geo` namespaces select their own
audience on any host. Configured audience hosts then select root entrypoints;
the appliance profile supplies the root fallback only when no audience host
matches. Root boot checks only that audience's session, restores an authenticated
workspace, or opens its login path above.

Provider/operator hosts also retain the narrow legacy entry aliases `/console`,
`/console/login`, `/home` and `/login`, with an optional trailing slash. These
select that host's provider/operator audience. Deep paths such as
`/console/admin/system-status`, `/console/manage/files` and `/home/details` remain
in the appliance console, as do explicit `/admin/...` routes. React routing, HTML
document selection and PWA metadata use the same boundary. When signed out on
one of these console deep links on a provider/operator host, the console login
form stays on that path instead of redirecting into the host's legacy login
alias. API authorization remains independent of hostname or UI selection.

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
profile listings remain proxied to provider-svc. The overview proxy performs two
offering-owner reads and one internal `GET /internal/v1/provider-statistics` count
request. That count and `GET /internal/v1/providers/{providerID}?actor_id=...` are
authenticated owner APIs. Selected customer and provider mini-apps use
`/api/customer/v1/applications/{id}/` and `/api/provider/v1/applications/{id}/`
with cookie-only audience bridges and app-owned business authorization.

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
reconcile only their affected resource. The operator overview uses one bounded
projection instead of traversing provider or request lists. Catalog saves and
review decisions invalidate that projection; its provider count can be unavailable
while the offering-owned counts remain visible. Provider staff writes refresh staff
and context; tools use returned preferences without another GET. Console setup,
notifications, focus and operational collections keep independent keys. No blanket
POST interceptor, full-page reload, private PWA API caching or cross-origin push
channel is added.

## Extracted console feature ownership

`AdminPage` dispatches to the feature modules under `workspaces/console`;
`AIServicePage` composes inference controllers and cards. The console domain
adapters use the existing bearer transport; provider/customer cookie clients and
operator adapters remain separate. These moves retain the following boundaries:

| Console route | UI owner | Downstream methods and paths | Result |
| --- | --- | --- | --- |
| `/admin/system-status` | `SystemStatusPage` | GET `/version`, `/health/ready`, `/api/v1/appliance/identity` | Independent system identity/readiness display |
| `/admin/licensing` | `LicensingPage` / `useLicensing` | GET `/api/v1/licensing/status`; POST `/api/v1/licensing/base-entitlement/accept`; PUT `/api/v1/licensing/license` | Returned licensing state and targeted setup refresh |
| `/admin/profiles` | `ProfilesPage` / `useApplianceProfiles` | GET `/api/v1/appliance/profiles`; POST `/api/v1/appliance/profiles/{id}/validate`, `/api/v1/appliance/profiles/{id}/activate` | Local validation result; activation refreshes affected platform projections |
| `/admin/metadata-bundle` | `MetadataBundlePage` / `useMetadataBundle` | GET `/api/v1/appliance/metadata-bundle`; POST `/api/v1/appliance/metadata-bundle/validate`, `/install`, `/rollback` | Validation stays local; install/rollback publish saved state and invalidate dependents |
| `/admin/host-services` | `HostServicesPage` | GET `/api/v1/host/info`, `/health`, `/wifi`, `/wifi/scan`, `/wifi-ap`, `/mdns`; PUT `/api/v1/host/wifi/enable`, `/wifi`, `/wifi-ap`, `/mdns` | Host cards and drafts retain their lifecycle; Wi-Fi polls only while connecting |
| `/admin/ai-services` | `useInferenceController`, `useInferenceOperations` and inference cards | GET `/api/v1/inference/status`, `/models`, `/models/catalog`, `/nodes`, `/models/imports/progress`, `/models/load/progress`; POST `/api/v1/inference/models/imports`, `/models/load`, `/models/delete`, `/api/v1/webui/launch` | Independent inventory/operation cards, bounded operation polling and client settings |

Short paths in a table cell retain that cell's `/api/v1/host`,
`/api/v1/inference` or `/api/v1/appliance/metadata-bundle` prefix. Exact wire
contracts remain in the categorized OpenAPI sources and generated bundles.

### Offering menu and ordering

| Workspace route | Backend calls | Scope and refresh |
| --- | --- | --- |
| `/app/offerings`, `/app/offerings/{slug}` | `GET /api/offering/v1/menus` | Customer session and selected zonity. Pages distinct provider menus and loads a sole provider’s first item page in the same response. |
| Customer header → Cart | `GET /api/offering/v1/cart` | The signed-in header shares the selected-zonity cart resource and shows its item count. The icon opens `/app/cart`. |
| `/app/offerings/{slug}`, `/app/cart` | `GET`, `PUT /api/offering/v1/cart` | Customer account and zonity. Save absolute quantity with the draft revision. Refresh only the shared cart. |
| `/app/cart` | `POST /api/offering/v1/purchases` | Cart shows the selected zonity and each provider total. Checkout validates current membership and the reviewed quote. The cart card has a direct **Confirm order** action. When a quote changes, refresh the cart and require a new confirmation. Checkout replay uses customer and account ownership. The top Back link returns Water Can customers to the same Zonity and supplier. |
| `/provider/menus` → Zonity price or Customer pricing | `WaterPricing` uses `GET /api/provider/v1/offering/menu-zonity-prices`, `GET /api/provider/v1/offering/menu-zonities` when adding a Zonity, `GET /api/provider/v1/offering/pricing-customers`, and `GET` and `PUT /api/provider/v1/offering/menu-pricing`. | Provider admins see the saved Zonity overrides for the selected Water Can variant and can add, edit, or restore the base price for a Zonity. Adding an override uses a tap list of served Zonities, nearest first when a provider location is set. The picker uses the optional v1 menu-zonities parameter item_id. A recent order identifies the customer and currency for a customer adjustment. A successful save or removal closes the dialog and returns focus to Menus. |
| `/app/payments?context_id=…` | `GET /api/offering/v1/payments/{context_id}`, POST `start` and `report`, GET `qr` | Shared customer payment screen for an app-authorized payable. Opens UPI, displays the reusable provider QR, accepts optional UTR or screenshot and displays receipt status. |
| `/provider/payments` | `/api/provider/v1/offering/payments/…` | Provider Collections and reusable receiving options. Provider scope verified by the offering service; confirms receipts, imports reports and reviews unmatched credits. |
| `/provider/office?payments=1` | `/api/provider/v1/applications/bills/payments/…` → `/internal/v1/zonapps/payments/provider/…` | Shared Collections screen scoped to the selected Zonity and reviewed app grant. |
| Bills → Pay now or Record payment | `POST /api/{audience}/v1/applications/bills/payments/open` → `/internal/v1/zonapps/payments/open` | Bills resolves its own issued bill and exposes an opaque payment context. It synchronizes confirmed or reversed effects on scoped bill reads using `/internal/v1/zonapps/payments/effects`. |
| Water Can → Pay now or Record payment | `POST /api/offering/v1/water-khata/payment-context`, `POST /api/provider/v1/offering/water-khata/payment-context` | The commerce adapter resolves the current authorized Water Can balance and opens the shared payment context. |
| Water Can customer mini-app → My khata | `GET /api/offering/v1/water-khata` | Signed-in customer's monthly monetary statement by supplier and currency, plus physical cans held by supplier, including opening count, deliveries and returns. |
| `/provider/work` → Customer khata | `GET`, `POST`, `PATCH /api/provider/v1/offering/water-khata` | A Water Can order identifies the customer within the selected supplier. Members can change the month or year to load the matching statement. Provider admins record payments and empty can returns in the current month. Can inventory carries forward independently of currency. |
| `/app/activity` | `GET`, `PATCH /api/offering/v1/purchases` | Activity and feedback use customer and account ownership. Customer ForwardAuth admits the feedback request with the configured origin, and the offering service accepts feedback only for a completed order owned by the customer. |
| `/provider/menus`, `/provider/dashboard/{slug}/menu` (existing individual menu link) | `GET`, `POST /api/provider/v1/offering/menu-items`, `POST`, `DELETE /api/provider/v1/offering/menu-products` | Provider admin within the selected provider. The item form saves the item and all variants together. Publication controls update an individual variant. Deleting an item archives its variants together and retains order history. |
| `/provider/dashboard/{slug}/zonities` | `GET /api/provider/v1/offering/menu-zonities?nearby=true`, `GET`, `POST /api/provider/v1/offering/menu-items` | Provider admin within the selected provider. The nearby read resolves the provider settings and uses Geo distance paging. Existing selections remain visible outside the range. Coverage for the selected menu item shares the menu resource with the Menu tab. |
| `/provider/zonities` → Water Can → Delivery schedule | `GET`, `PUT /api/provider/v1/offering/water-schedule` | The Water Can coverage switch controls orders for each provider and Zonity. At first save, repeating windows use the device time zone or the provider override in Settings. The saved plan keeps that zone thereafter. Saving checks the version and coverage. With no active delivery schedule, orders use regular checkout. |
| `/provider/work` → Delivery schedule | `GET`, `PATCH /api/provider/v1/offering/water-delivery-day` and `GET /api/provider/v1/offering/work` with run filters | The date and day view use the device time zone or the provider override. Provider admins can turn a window off or back on for that date. Open orders move to the next available window or wait for a replacement. Customer screens display confirmed instants in the device time zone or a display override saved on the customer device. |
| `/app/activity`, `/app/notifications` | `GET /api/offering/v1/purchases`, `PATCH /api/offering/v1/orders/{orderID}` | Customers see changed Water Can deliveries and can cancel their own affected open orders. Notifications filters Activity to delivery changes. |
| `/provider/work` | `GET`, `PATCH /api/provider/v1/offering/work` | Selected provider. Open orders appear by default, with offering and status filters for history. Provider admins and operators may progress individual orders. Water Can completion starts with each ordered quantity filled in. Providers can confirm those quantities or enter the actual delivery. Both Activity views show the ordered and delivered quantities for any item that changed on a completed order. The resulting charge posts to the customer's khata. |

Offering calls use the existing offering-service ingress and audience bridges. See the [Offering menu plan](offering-menu-plan.md) for domain ownership and the checkout scope.

### Water Can mini-app

When the signed app selection includes Water Can, its customer entry in
Offerings opens `/app/mini-apps/water-can/` with the selected Zonity. The old
`/app/offerings/water-can` route offers the same link after resolving membership.
After the customer adds an item, **View cart** on the ordering page opens the
shared `/app/cart?zone_id=…` checkout with the same Zonity selected. The
customer sees the next eligible delivery on the supplier menu, reviews the
exact window with the total in the cart, and can see the saved window in
**Activity**. A changed window requires a fresh confirmation. Providers use
**Menus** for variants, **Zonities we serve** for delivery settings, and **Work**
for day coordination, deliveries, and customer khata. Older links to
`/provider/mini-apps/water-can/` open the Water Can work queue for the selected
provider. Standalone fixture previews include provider screens for local testing.

### Bills

An internal provider administrator can issue bills for the managed Zonity.
To set up the provider, use the same mobile number to join the Zonity as a
resident in the customer app. Choose **Internal provider** in the provider profile
to look up the active Resident membership. **Request to manage** confirms the matched Zonity and
creates the linked provider profile when eligible.

| Workspace route | Behavior |
| --- | --- |
| `/provider/mini-apps/bills/` | The header shows the verified role and names a sole Zonity. When several Zonities are available, the page offers a Zonity selector. The Admin Team path resolves current assignments using `GET /api/provider/v1/office` and returns to the same Zonity. The Internal Provider path resolves the selected `provider_id` and role using `GET /api/provider/v1/provider/me` and returns to that provider. Administrators create named one-time or recurring bills and choose recipients from the active roster. Authorized provider staff can record payments received outside the appliance. |
| `/app/mini-apps/bills/` | The same mini-app shows issued bills and payment status to the signed-in customer. |

The app owns its scoped `/api/{audience}/v1/applications/bills/bills`
contract, database and billing action rules. The private provider context in
offering-svc validates an app-bound grant and supplies the current role, provider
access and participation. When the app requests recipients, the platform checks
the roster permission and linked Zonity before identity supplies active member IDs
and masked phone suffixes. The app receives no platform keys.

The customer dashboard shows installed customer mini-apps. The Provider
dashboard shows installed provider mini-apps that match enabled offerings for
the selected provider, so Bills appears for eligible internal providers. The
Zonity Admin Team workspace opens Bills for a Zonity assigned to the signed-in
user. `/app/mini-apps/{id}/` or `/provider/mini-apps/{id}/` serves
the owning app's independently built document. It calls its declared
`/api/{audience}/v1/applications/{id}/` routes through the existing session
bridge. An omitted app contributes neither a link nor an ingress route.

The operator makes Bills available for the internal provider type. The
internal provider enables its participation and bills members of its managed
Zonity. Application identity supplies the active member roster. Turning off offering
participation prevents creating or editing schedules. Administrators can delete
an existing schedule to stop future bills. Issued bills and payments remain available.
