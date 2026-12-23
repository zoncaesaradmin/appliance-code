# DESIGN.md - Zonited application entry

## Context

Console feature and transport implementations live under `workspaces/console`;
`AdminPage`, `AIServicePage` and the broad client compose these owners. Operator
overview uses one bounded projection; domain hooks invalidate only its affected
cards. Install-time audience hosts reach both document/PWA metadata and React
routing through the same uncached `host-metadata.js` bootstrap. Explicit LAN
routes and the console versus application palette boundaries remain unchanged.

- Artifact type: onboarding/auth flow and installable local PWA shell
- Positioning: trusted, local, quietly distinctive
- Audience: Zonited application users | Primary action: sign in and choose a service or explore nearby zonities
- Adjectives: local, calm, human, precise
- Aesthetic essence: neighbourhood signal, warm paper, quiet confidence
- Mode: light | Density: balanced

## Provider entry

- Artifact type: provider-facing onboarding/auth flow
- Positioning: capable, trusted, operational, and distinct from both the customer app and appliance console
- Primary action: request and verify a provider phone OTP
- Adjectives: capable, connected, grounded, accountable
- Aesthetic essence: dusk operations / local service network / deliberate access
- Signature move: a dedicated dusk workshop-and-delivery landscape with quiet negative space for the OTP panel
- Provider login uses its own artwork, scoped CSS, copy, and OTP client. It does not accept appliance usernames or passwords.
- Constraints: React/Vite, keep operator authentication separate from application identity; discovery map tiles are an onboarding-only online enhancement and the signed-in shell remains usable without them

The planned [Zonity Admin Team](../../docs/adr/0015-zonity-office.md) reuses the
Provider OTP entry. The signed-in work shell will show the registered work
type, selected Zonity or business, and role. An Admin appointment starts
with a request. Authorized inviters assign Staff roles. The existing Provider
routes below describe the current implementation.

## Operator entry

- Artifact type: authenticated service-network operations workspace
- Positioning: application-facing and task-oriented; distinct from both the customer/provider surfaces and the appliance administrator console
- Primary action: resolve provider access and keep the offering catalog ready for service
- Adjectives: grounded, decisive, local, accountable
- Aesthetic essence: warm operations desk / provider network ledger / quiet urgency
- Signature move: a compact burgundy pending count and one queue action sit above the recent requests, with service-network shortcuts and supporting counts nearby
- The operator shell is used by local operator-member sessions. It must not show appliance readiness, DNS, build, profile, or capability details; those remain in the administrator shell.
- The bootstrap/system administrator keeps the existing appliance console and can reach operator administration from that context. Operator-member navigation exposes only application workflows needed for provider and offering operations.
- The operator landing page is state-based: offering-access requests needing review, active providers, and enabled offerings are the first-order signals. Provider profile completion is self-service; offering access and coverage remain separate workflows. Network-load failures stay inline and recoverable with a retry action.
- The provider Tools tab opens the list of supported business tools with their saved status. Provider admins can enable or disable each tool. Business tools remain independent of operator offerings.
- Account → Offerings opens one list of offerings for the selected provider. Cards show the saved provider setting and current platform access. The default policy approves and enables in one action. A manual policy retains operator review.
- Authenticated provider users can review the read-only platform tool catalog before profile completion; completing the profile directly creates the provider-admin membership, while offering access and provider-owned state remain separate decisions.

## Provider foundation routes and contracts

The provider workspace keeps the existing Burgundy/Sage/Warm Cream tokens and
offline system font stack. Its operational direction is a compact service index:
profile, staff, enabled offerings and tools each have their own route. This is a
foundation reorganization; no application-specific products, prices, coverage,
orders or executable module entries are inferred from catalog definitions.

`ProviderShell` owns one session resource scope and `ProviderContextBoundary`.
Context uses `GET /api/provider/v1/provider/me`; same-scope refresh keeps children
mounted. Complete profile edit responses update context directly; profile creation
and staff changes reconcile context explicitly. A provider selection change clears
dependent drafts, while ordinary same-provider refresh preserves them.
The client also supports `?provider_id=...`. Resolve `selected_provider_id` against
the returned memberships, or use the sole provider when selection is absent.
Never select the first of multiple providers or apply its role to another provider.
Ambiguous or invalid context stops page loading with an explicit choose-provider /
incomplete-context message. The initial experience has no organization selector.
Provider administrators may write only in an active provider context; all other
roles see explicit read-only guidance. Server authorization remains authoritative.

| Exact browser route | Page and reads after context resolution | Writes |
| --- | --- | --- |
| `/provider` | Dashboard; provider context and the same composed catalog read as enabled offerings | None |
| `/provider/work` | Work; relies on resolved provider context | None |
| `/provider/profile` | Profile uses provider context. Internal setup queries `GET /api/provider/v1/provider/eligible-zonities` to find Zonities through the signed-in mobile identity. A sole eligible Zonity is shown for confirmation. The join link appears only when there is no active membership. | POST `/api/provider/v1/provider/providers` for external registration or an internal claim, PATCH `/api/provider/v1/provider/providers/{id}` for external profile edits. |
| `/provider/users` | Staff; GET `/api/provider/v1/provider/providers/{id}/users` | POST to the same users resource |
| `/provider/offerings`, `/provider/operator-offerings` (bookmark alias) | Available offerings and enabled participation from the composed `GET /api/provider/v1/offering/operator-offerings?provider_id={id}` (all cursors) | `PATCH /api/provider/v1/offering/offering-access/{id}/{slug}` with `{enabled}`, `POST /api/provider/v1/offering/operator-offerings/{slug}/request` with `{provider_id}` |
| `/provider/tools` and `/provider/tools/catalog` | Unified list in platform order; GET `/api/provider/v1/provider/providers/{id}/tools`, or GET `/api/provider/v1/provider/tools` before profile completion | PATCH `/api/provider/v1/provider/providers/{id}/tools/{tool}` |

Unknown paths render a not-found state instead of substring-matching another page.
Profile, staff and tool routes never fetch offering data; offering routes never
fetch staff, tools or legacy commercial configuration. Each resource has its own
loading, error, retry and successful-empty states. Aborted or superseded reads and
late mutations cannot replace the current route's data. Catalog entries include
current participation and authorized actions; no browser-side join with request
history is used. Mutations reload the composed snapshot before offering controls
become available again. Failed reads never imply disabled/unapproved participation.

Operator `/operator/providers`, `/operator/providers/requests` and
`/operator/offerings` dispatch to separate provider-network, approval-queue and
catalog pages. Each loads only its own resource, aborts superseded reads and
distinguishes loading/failure from successful-empty results. The overview uses a
single bounded server projection of request, provider and offering data.
Operator navigation uses exact paths, so the provider-network tab is not also
active on the offering-request route. Approval controls render only the returned
`approve`/`reject` actions, retain an optional reviewer reason after errors, and show
request/audit details and reusable status badges. The queue uses opaque next/previous
cursors; complete catalog editing and overview counts consume all cursors so an
atomic replacement cannot silently omit unseen entries. Intermediate-page failures
fail the complete resource rather than displaying a partial list as complete.

Access requests and the catalog reuse the workspace heading, status, fields,
switches and feedback. Request rows lead with provider, offering and status. A
keyboard-operable disclosure opens the reason, authorized decision controls and
audit details. Decision feedback follows the affected row. Catalog groups keep
saved availability visible alongside pending edits, and conflict recovery asks
staff to keep eligible edits on the current version or discard the draft.
Narrow operator navigation wraps so the active section stays visible.

The Providers screen uses the same page heading, compact rows and status badges.
The network shows provider type, active status and linked Zonities from the
provider summary. Zonity administrator search opens on demand. First-time
assignment opens inline. Transfer opens a dialog that names the selected Zonity
and explains whose access will end. Membership errors preserve the typed
number. A changed revision requires an explicit review before another write.
Opening either form focuses the number field, and cancel or successful save
returns focus to the row action.

Overview uses the shared heading, compact rows, link and resource feedback
patterns. Pending work comes first. The provider and offering names in the
preview wrap on phone widths. One queue link leads to the review screen, and
the Providers and Products & services shortcuts remain available during a failed
read. Counts follow the shortcuts on phones. Retry reloads the overview and a
failed refresh labels retained data as the last successful result.

Operator users uses the shared heading, compact rows and status badges. The
Team list leads with the login username and adds a distinct display name when
present. The add form opens on demand for sessions with creation permission
and focuses the username. A rejected create keeps the masked form open.
Confirmation clears the credentials and returns focus to the add control.
If refreshing the list fails after a confirmed creation, the new row remains
in a previously loaded list and retry fetches the list again.

Customer outreach uses the shared operator heading, form fields, feedback,
list rows and status badges. Channel selection sits in an optional disclosure
and consent is tied to the current recipient list.
Results show channel acceptance and eligibility skips alongside confirmed
rejections and unconfirmed responses. Retry keeps earlier outcomes visible and
targets only requests rejected before channel submission.

## Resource freshness and palette boundaries

Use the shared session-owned resource hooks and domain keys described in
[UI resource lifecycle](../../docs/ui-resource-lifecycle.md). Refresh only the
affected resource/card. Preserve successful content, dirty inputs, focus, map and
player state during background reads. Show a quiet updating indicator or a targeted
retry warning; a failed read after a successful write must still say the write was
saved. Versioned editors retain the version paired with their draft baseline.

Provider, customer and operator roots use Burgundy/Sage/Warm Cream/Espresso tokens,
including shared form controls and account pages. Brand overrides are scoped to
those roots. Appliance administration keeps its existing blue/slate console palette;
shared refresh components inherit their surrounding audience's colors. No runtime
fonts, assets, APIs or styling depend on a public network.

The join dialog on Explore and My Zonities and the `/app/discover` page use
`workspaces/customer/useNearbyDiscovery.ts`. Presentation stays with each entry:
list-first current-location search, explicitly opened map, pin selection followed
by an explicit search, boundary-match labels and auto/manual approval messages.
The full page retains its discovery token, optional cached-location fallback,
session check and sign-in return path; the dialog refreshes landing memberships
after joining. The controller ignores superseded geolocation/search/join results,
prevents duplicate joins and treats failed searches as errors rather than no zones.
Storage failures do not prevent discovery.

**Account → My Zonities** and the header membership icon open the same page.
Put **Join a Zonity** in the header above the membership list, including when
it is empty. Show each zonity and its recorded membership type in one row. Use
the shared labels for Resident and Non-resident, and extend them as new types
are introduced. Keep discovery available from the collection itself.

The provider Products & services page uses one compact, full-width card per item.
The name and brief description lead the row, with operator notes included in
the description. The platform access indicator sits immediately to the left of
the provider control at the right edge. The green active indicator keeps an accessible text label, with
visible text on touch layouts. Pending review, declined access, suspension and
operator unavailability have short visible labels. The status reflects access
and provider enablement. The provider switch reflects the saved configuration;
the same switch requests access or changes enablement according to `authorized_actions`. Disabled
operator availability can still leave a provider's enabled participation visible
so the provider can turn it off if authorized. The provider Products & services page
links to an installed app when its catalog entry is runnable and returns the
`open` action. Both dashboards list signed apps for their audience.

The workspace bootstrap supplies mini-app navigation from the signed chart
selection. A customer offering whose slug matches a selected app uses that
app's customer screen with the selected Zonity. Other offerings use shared
commerce. App pages load through normal browser navigation to their own
workloads.

Provider/operator shell and responsive styles live in their owner `shell.css`
files and are imported by their respective shells. `styles.css` no longer contains
provider/operator workspace blocks or utility-color overrides. Shared semantic
surfaces, fields, switches and status badges use `platform/components/workspace.css`;
provider-specific layout remains in `workspaces/provider/provider.css`. They use existing workspace tokens,
a one-rem spacing base, 12px resource radius, compact 1.125rem resource headings,
visible focus, 44px controls and responsive wrapping. New controls have no animation,
so reduced-motion users receive the same state changes. Appliance/customer styles,
branding and host-root login selection retain their current owners.

Provider profile/tools and offering participation clients live under
`src/workspaces/provider/api`; operator catalog/review calls live under
`src/workspaces/operator/api`. All use `platform/api/transport.ts` for JSON, errors,
timeouts, cancellation and request correlation. Provider calls include only their
cookie audience; the separate bearer-session adapter preserves operator/appliance
refresh behavior. Provider pages do not import the appliance client. Moved facade
methods and unused provider commerce facade methods/types have been removed.

The provider landing route is a workspace home after profile completion. The
editable profile is a separate `/provider/profile` route exposed from the
signed-in account menu, alongside sign out. Before a profile exists, `/provider`
continues to show the one-time completion form so the first provider can finish
onboarding without an extra redirect.

Approval DTOs require request reason, current/suspended state, authorized actions and `version`; operator decisions POST
`/api/v1/operator/offering-access-requests/{id}` with
`{status, reason?, version: request.version}`. Catalog GET returns per-entry versions;
the atomic PUT `/api/v1/operator/offerings` preserves each known row version.
Catalog and approval versions are required by the generated contract. Wire DTOs
and mutation bodies alias `openapi-types.ts` rather than duplicating schemas. The
authoritative schema/generated file is maintained by the integrating backend work;
this UI slice does not edit backend contracts or generated schemas.

Foundation audit: source and DOM tests cover scoped reads, exact routes, stale
responses, independent failures, saved state, read-only controls and keyboard menus.
Existing offline typography and brand choices are preserved deliberately. Browser
visual review remains part of integration; DOM tests do not certify visual contrast.

| Foundation cleanup | Old owner / removed behavior | Final owner and verification |
| --- | --- | --- |
| R07 | Mixed `ProviderPage`/`OperatorProvidersPage` prefetch and duplicate discovery controllers in `ApplicationWorkspacePage` | Focused workspace pages, shell provider context and one customer discovery hook; route-isolation, failure, map/join and stale-result tests |
| R08 | Provider/operator API methods and provider wire schemas in `client.ts`; unused provider commerce facade | Audience/domain clients over `platform/api/transport` plus bearer adapter; generated schema/operation aliases and path/credential/version tests |
| R09 | Provider-local details menu and utility-colored switch; duplicated async state handling | Owner-local provider/operator shell styles with utility-color patches deleted; shared fields/surfaces/switch/status/decision controls, keyboard-tested menu and async feedback/hooks |
| R10 | Provider/operator substring routing and no compiled offering entry boundary | Exact route definitions, empty validated compiled registry and synthetic audience consumer tests; unregistered routes cannot become landing pages |
| R14 / R17 | Provider tests mocked an all-purpose facade and documented mixed route behavior | Scoped client/page/controller tests and this route/API mapping; backend real-handler/database verification remains integration-owned |

## Workspace spacing and typography

### Shared workspace foundations

The customer direction is a calm, locality-first service directory. The
provider direction is a compact work queue with explicit business context.
Use the same visual language for controls and feedback. The operator shell
keeps its desktop-oriented navigation and denser decision surfaces. Keep
appliance administrator colors scoped to that console.

| Role | Existing token or convention |
| --- | --- |
| Canvas, surface, text | `--workspace-bg`, `--workspace-surface`, `--workspace-ink` over Warm Cream, white, and Espresso |
| Action and quiet surface | `--workspace-primary` in Burgundy, `--workspace-secondary` in Pale Sage, and `--workspace-focus` in Deep Sage |
| Status | `--state-success`, `--state-warning`, `--state-error`, `--state-info`; use readable labels as well as color |
| Type | Offline workspace font stack. 1rem body, 0.875rem caption, 1.125rem section and card titles, and fluid 1.625–2.25rem page titles |
| Spacing | Shared 20–56px page gutters, 16px mobile and 24px desktop page gaps, and 12px section gaps |
| Content widths | `--workspace-width-content` at 46rem for customer and provider pages, `--workspace-width-wide` at 62rem for operator pages, and `--workspace-width-form` at 40rem |
| Shape and elevation | `--workspace-radius` for records, a larger radius for dialog surfaces. Use borders for ordinary lists and reserve elevation for shells and overlays that need separation |
| Targets and icons | `--workspace-touch-min` for 44px controls, `--workspace-icon-size` for 20px glyphs drawn on the shared 24-unit `Icon` grid |
| Responsive layout | Customer and provider primary navigation sits at the bottom below 48rem and under the header at 48rem and up. Operator primary navigation stays at the top and wraps. Test reflow at 320 CSS px |

Use a full-row link for navigation, native disclosure for an order's details,
and buttons for writes. Keep one prominent write in an action group. Use
`ResourceState` for a read and `ActionFeedback` for a write. Distinguish
successful empty, unavailable, and failed reads. Show visible focus and retain
stable action names during refresh. Add a component state to the dev showcase
when its example helps other workflows use the correct variant.

Ghost actions in the application workspaces use a transparent surface,
burgundy text, a warm hover surface and a Deep Sage focus ring. Customer and
provider OTP forms and operator sign-in use the shared primary and secondary
button styles through `.workspace-auth`, with a 44px minimum, the workspace
radius and a flat surface. Appliance sign-in keeps its console form styling.

Workspace text buttons use the same 44px minimum and 12px radius, with 8px
block padding and 16px inline padding. Use `workspace-actions` for an 8px gap
between related actions and allow the group to wrap at narrow widths. Let a
quantity stepper wrap as one unit with its count, and keep dialog footer
actions stacked with the shared gap.

Use `workspace-icon-control` for icon-only workspace buttons and links. It
centers a 20px glyph within a square 44px target. Keep `Icon` decorative and
give the control an accessible action or destination name. Add context when
the action repeats, as in “Add one Wash and fold” or “Actions for Wash and
fold.” Use the same name for the pointer tooltip. Keep the count in the Cart
link’s name and its visual badge hidden from assistive technology. Leave
visible text on actions that need it to communicate their purpose. Configured
map zoom uses MapLibre’s buttons with the workspace sizing and focus tokens.

Use `workspace-field` and `workspace-input` for labeled inputs, native
selects, and textareas. Single-line controls share a 44px minimum, 12px
radius, and 8px by 12px padding. Textareas keep their row count and resize
vertically. Use `workspace-choice` for checkboxes and their clickable labels.
Native checkboxes and radio buttons share a 20px mark. Choice rows and
switches have a 44px minimum target. Leave room for labels to wrap and keep
the native select and checkbox behavior. Give each switch a stable name for
the setting or entity and expose its state through `aria-checked`. Show a Deep Sage keyboard focus
ring, distinguish read-only and disabled states, and pair invalid borders
with accessible error text. Use `--workspace-control-border` on text fields,
selects and textareas so their edges have at least 3:1 contrast with the
surrounding surface. Check focus rings at 3:1 and normal-size field, hint and
error text at 4.5:1. Keep the lighter border token for separators and cards.

Use `workspace-resource` for bordered cards with 16px padding and a 12px
radius. Use `workspace-row` for compact records and disclosure summaries
with 12px block padding and 16px inline padding. Card headings use 18px,
record names use 16px, and supporting text and badges use 14px. Separate
record metadata from the title by 4px. `StatusBadge` pairs sentence-case
labels with semantic tones. Neutral covers inactive, disabled, and zero
coverage, while pending and failed states retain their distinct tones.
Use `workspace-table` for tabular records with explicit column and row
headers, subtle row dividers, and wrapping cells at 320px. Keep provider
and operator action collections as lists when each record is handled on
its own.

Use `ResourceState` with the current resource snapshot. It renders a polite
loading or updating message, an error with a local Retry action, and optional
confirmed-empty copy. The owning screen supplies empty copy only when its
collection is empty and there are no more pages. Keep the read error and Retry
button together visually, with the button separate from the alert text. While
Retry is pending, retain the button and its keyboard focus and prevent another
request from the same action. Keep passive progress quiet for secondary reads
such as the active-order summary. Keep the polite status region mounted and
update its text for loading, confirmed empty, and recovery. Use the same
resource status for these messages so they arrive through one live region.

Use `ActionFeedback` for pending writes, confirmed success, and errors. Keep a
confirmed success visible when the follow-up refresh fails. Offer a read retry
for the affected resource while keeping valid data and drafts in view. Use
`FeedbackMessage` for existing flows that need their own focus target or wording.
The shared messages use semantic text colors, 14px progress copy, calm neutral
empty surfaces, and a bordered recovery panel with the shared secondary button.

The dev showcase exercises these patterns in its Read recovery and Write
recovery sections with synthetic state at phone and desktop widths.

See the [UX guide](../../docs/frontend-ux.md) for journey briefs and the
[browser workflow](verification/README.md) for review.

- Use the `--workspace-space-*` scale in `workspace.css`. It is based on
  quarter-rem steps. Pair a label and its supporting text with
  `--workspace-space-1`, separate related rows or actions with
  `--workspace-space-2`, and use `--workspace-space-4` to
  `--workspace-space-6` between sections. Let a layout's `gap` own the
  spacing between groups so child margins do not stack.
- Use `workspace-main` to set page width and safe-area gutters across the three
  shells. Use `workspace-page` for the page stack and `workspace-section` for
  a related group of records or controls. The operator top bar and page share
  a content edge on desktop. Use `WorkspacePageHeading` when the title has
  context, instructions or actions. Keep related form content under the form
  width token. Reserve bordered surfaces for records and groups of related
  content.
- When a tab or account-menu item names a collection, open its records directly.
  Show available and enabled records in the same list when they share the same
  controls. Put status and actions on each record. Keep a short empty state.
  On a main tab, its navigation label can supply the visible title and the
  page heading can be screen-reader-only. Show a visible heading on pages
  reached from the account menu, using the menu label as the title.
- Selecting a customer or provider main tab opens its main view at the top of
  the page. Selecting it again clears unsaved page edits and filters. Keep
  workspace-level selections and shared resource caches available across visits.
- Use `--workspace-type-page-title` and `--workspace-type-section-title` for
  page and section headings, and `--workspace-type-dialog` for dialog titles.
  Keep page-wide heading defaults at low specificity so card and dialog titles
  can use their own roles without depending on stylesheet import order.
- Use `WorkspaceDialog` for modal choices and confirmations. Its native modal
  keeps background controls out of the tab sequence. It uses the shared dialog
  title and radius, 44px close and action targets, a scrollable body, and
  stacked footer actions with 8px gaps and the primary action first. Use the
  compact width for a short confirmation and the wide variant for maps. The
  customer Zonity picker uses the full mobile viewport.
- Put the shared skip link first in each workspace shell. Focus the main
  landmark after route changes and preserve browser scroll restoration.
  Leave space above the mobile bottom navigation when keyboard focus scrolls.
- When a successful retry removes its focused button, return focus to the
  owning heading. When an inline editor closes, restore focus to its opener
  or the owning section. Keep the next Tab stop meaningful after a cart
  item is added or removed.
- Give sign-in fields visible labels, link inline errors to their fields, and
  focus the current field when moving between the mobile number and code steps.
- Use a deliberate initial focus target. Put focus on Cancel for deletion and
  on the number field for administrator transfer. Escape, Close, Cancel and
  a click on the backdrop can dismiss a cancelable dialog. Keep it open during
  a pending write and show failures beside the retained inputs or confirmation.
  Return focus to the opener on dismissal. If a successful write removes the
  opener, focus a surviving control or the section that owned it.
- Use `WorkspaceHeader` and `WorkspaceNavigation` for customer, provider, and
  operator chrome. The operator uses the compact dark header variant and a
  wrapping top bar. Reuse `--workspace-nav-*`, 14px labels, 44px minimum
  controls, and the shared focus ring. Current links use a Sage fill and a
  Burgundy underline. Icon-only shortcuts use an inset active marker and
  accessible names. Truncate long account names visually while keeping their
  full accessible names.
- Use real links for destinations, including account links and in-page tabs.
  Mark exact destinations with `aria-current="page"` and an owning tab on a
  detail route with `aria-current="location"`. Keep one current destination
  within each navigation group. The provider's offering Menu and Zonities
  views both belong under Menus. Continue to gate menu entries by the existing
  workspace permissions.
- Keep page widgets within their own stacking contexts. Use the shared layers
  for bottom navigation and header popovers. Native dialogs use the browser’s
  top layer.
  Anchor the Account disclosure below the header and keep its options
  scrollable inside the viewport safe area. Tab moves through ordinary links
  and buttons. Escape closes the disclosure and restores focus to its trigger.
  Verify the first and last options with pointer and keyboard input, including
  over adjacent navigation and in short viewports.

## Aesthetic direction

- Direction: editorial service index rather than an appliance dashboard
- Defining trait: a quiet service index with a single strong “explore nearby” action
- Signature move: numbered service cards that turn the landing page into a simple local directory

## Typography and color

- Display/body: existing bundled system stack for offline operation; avoid fetching fonts at runtime
- Base: 16px with compact 1.25 headings and 1.6 body line-height
- Palette: Burgundy `#7F1D3D`, Fresh Sage `#83AD8B`, Warm Cream `#FFF9F1`, Espresso `#3B2C2C`, White `#FFFFFF`, Warm Sand `#EAD9C6`, Pale Sage `#E7F0E5`, Deep Sage `#496D50`, Soft Amber `#E6AC49`, with semantic error `#B42318`
- Distribution: 65–75% Cream / White surfaces, 15–20% Burgundy identity, 5–10% Sage, with small functional accents
- Provider and operator workspaces use these same brand tokens for surfaces, controls, borders, and focus states; generic blue utility colors are not part of their visual language.
- Brand rule: **Zonited** is the platform; **zonity** is an individual geo-mapped community. Use `microzone` in UI copy when describing the community concept.

## Layout and components

- Login uses a Neighborhood Canvas split: the bundled zonity-zone illustration
  owns the left pane with the service ring centered in that visible art, and
  the warm-cream OTP panel owns the right pane (no overlay, no story/wordmark).
  On narrow screens the artwork becomes a short header above the form, still
  cropping so the ring stays centered. Service-ring and icon colors must match
  brand burgundy `#7F1D3D`.
- Login artwork is a release asset, not a network dependency. It must remain
  available from the offline static-shell cache and must not load from
  `zonited.com` or another public origin. Prefer a product-grade digital
  composition over the marketing-site neighborhood painting, with no story
  card or wordmark overlay so the artwork stays fully visible.
- The application shell has customer-only destinations. Its Explore page
  shows a nearby-discovery action and resolves the current zonity from the
  authorized memberships. Activity shares the tab bar and Account is in the header.
- Customer Profile uses a Burgundy header for the profile completion meter,
  with separate, quiet panels for personal details and zonity memberships.
  Count mobile sign-in, profile name, and joining a zonity as three equal
  milestones. The current customer API exposes session validity and
  memberships. Mark the name unavailable until profile data is exposed and
  omit the percentage when membership status cannot be confirmed.
- Activity uses a compact empty state while requests and updates are unavailable.
  Profile and Activity use the workspace navigation to reach Explore.
- Inputs retain visible labels, focus rings, keyboard operation, and inline errors.
- Mobile OTP entry separates country selection from the local number; India (+91) is the default and the local number is digit-only with country-specific length validation.
- Authentication actions use full-width, vertically separated primary and secondary buttons so the code step has a clear next action and a calm recovery path.
- Motion is limited to opacity/transform and respects reduced-motion preferences.
- Nearby discovery lives in the post-login Explore dialog (and `/app/discover`):
  requesting nearby zonities asks for browser location access and searches from
  the current coordinates before rendering a map. Show the compact nearby list
  first; load the map only after the user chooses another location or when the
  empty state offers that fallback. The map uses the signed appliance basemap
  supplied through `VITE_MAP_STYLE`, or the Zone Studio OpenFreeMap Bright style
  when no override is configured. When the fallback map opens, show the current
  location marker, keep a visible pin fixed at the map center while the user
  moves the map underneath it, and label the action **Search this location**.
  Nearby results say “This location is inside this zonity” when the search
  point is within the boundary. The wording applies to GPS and map pins.
  Keep the desktop map compact enough that the action buttons remain visible
  without unnecessary scrolling. Do not add a second competing search entry on
  the landing page; keep “Find a zonity” as the single opener. The nearby
  dialog keeps only **Choose another location** as the alternate action after
  a successful current-location search. Preselect **Resident** for each new
  zonity choice and let customers change it to **Non-resident** before sending
  the request. After a join request, return to the
  Explore and show the outcome there. Select the newly joined zonity
  once it appears in the membership list. Keep **Find a zonity** in Settings
  for customers who want to join another zonity later.
- The Geo microzone registry is a compact data tool, not a landing page. It
  uses one full-width bordered ledger surface: title and refresh in the header,
  one name/ID search row, a tenant-scoped table (name, type, tenant context,
  center latitude/longitude, stable ID, area in square feet, updated),
  and 20-row pagination with small arrow controls in the table footer. Rows
  open the detail dialog; descriptions and revision metadata stay out of the
  scan path. The registry stylesheet is isolated from the map editor so global
  `main` and `section` layout rules cannot turn the page into horizontal cards.
  Each row has a checkbox so several zones can be selected, with one common
  Actions menu beside search. Destructive deletion is addressed by stable zone
  ID, requires explicit confirmation, and refreshes the current page after
  success.
  A sibling **Map** tab lazy-loads the complete live collection, fits all
  Polygon/MultiPolygon boundaries into one MapLibre view, and reveals only the
  zone name plus `latitude, longitude` center coordinates on boundary click.
  Snapshot create, refresh, and the snapshot list live on `/geo/snapshots`.
  The page uses the same ledger surface
  as the registry and shows when each copy was taken, its zone count, size,
  and snapshot ID. The newest row is marked current. When S3 is not
  configured, snapshots are stored on the appliance disk.
- The Geo editor starts with an unobstructed map. **Zones** opens a drawer
  with saved-zone search, coordinate entry, and **Current location**.
  **Snapshots** and **Full registry** open their pages from the top toolbar.
  **New zone** starts drawing on the map. The drawing controls show progress,
  Undo, and Finish boundary. Finishing opens **Zone details** in a right-side
  panel on desktop and a bottom sheet with a persistent Save action on mobile.
  Closing either panel keeps the current map and draft. Write controls use
  the session’s existing Geo permission.
- The Geo editor must make persistence intent explicit. A new draft uses
  **Save microzone** and inserts a new stable ID; a loaded record uses
  **Update microzone**. If a user clears a loaded boundary and draws a
  different feature, saving must warn that the existing record will be
  replaced and direct the user to **New zone** for a separate record.
- The Geo editor opens centered on Bengaluru (`12.9716, 77.5946`) when no
  current location, saved zone, or operator-entered coordinate has taken
  precedence.
- The Geo editor assigns physical zone classification at creation/update:
  Residential is the default, Commercial is an explicit employee choice, and
  the operator tenant is displayed read-only from the console authorization
  context. Tenant IDs are never typed into the form.

## PWA and security

- Manifest starts at `/app` and service worker caches only the static shell.
- Workspace navigations try the network first. A failed fetch uses the cached
  connection page, whose same-origin script distinguishes a browser-reported
  offline state and lets the user retry the requested page.
- `/api/`, `/version`, and health endpoints are never cached.
- Application login never calls the operator `/api/v1/auth/login` contract. It
  uses the separate application identity service's local/test mobile OTP
  contract; it must never fall back to appliance operator credentials.
- `/app` is the customer-oriented application entrypoint. Future
  customer, provider, and microzone-administration entrypoints select an application
  audience/channel, but a route is not a permission grant. Their APIs must
  enforce the resolved user, tenant, role, offering, and microzone scope server-side.
- The current PWA knows only application-session validity. It must not present
  a placeholder identity as proof of customer, provider, or administrator
  authority until the generic application-principal contract is implemented.

## Provider and customer mobile workflows

Status: the signed-in navigation, provider enabled-offering dashboard, and
customer zonity selection are implemented. Work and Activity show an
unavailable state pending module data. The development prototype uses sample
data for provider selection, request review, fulfillment and tracking. The
production registry is empty. Live provider discovery and module-backed
summaries, Work and Activity remain open.

### Navigation and visual direction

Provider work should feel focused and accountable. Customer use should feel
local, familiar and calm. Both use the current Zonited typography and palette.
Keep the first viewport for a decision or task. Use quiet surfaces, compact
headers, descriptive titles, and Burgundy for the main action. Use readable
text with status colors. Provider rows can be denser than customer offering tiles.
Products & services and Tools use the same compact row layout. Tool rows show the name,
saved status, and provider toggle. The Tools tab label supplies the page context.

Use the same header structure in both workspaces. The logo links home and the
notification bell sits beside the Account dropdown. Profile, Settings and
Sign out belong in the dropdown. The provider's dropdown displays the selected
business name, or the signed-in role followed by the Zonity name for a Zonity
Admin Team profile. The name is visually truncated when space is limited, with
the full label available to assistive technology.

Use labeled navigation for stable destinations. Place it at the bottom on
narrow screens and directly below the header on wider screens. Keep the active
tab visible through ordinary detail views. Use a page title and Back in detail
views, including browser and device Back. Return to the previous list with its
filters and scroll position. A focused review flow may temporarily replace
the bar with a reachable primary action. Use sheets for short choices like
switching zonity or choosing a slot. Use full screens for details and review.
Use in-page links for related offering settings. Keep item editing in **Menu**
and coverage in **Zonities**, with the active destination marked on the link.
Provider Settings uses one form with location first and serving radius second.
Use the shared location map or device location to select a point, then display
the coordinates as read-only values.
Allow for the PWA safe area and soft keyboard, use at least 44 × 44 CSS px tap
targets, and support visible focus, keyboard and screen reader navigation,
enlarged text and reduced motion. Keep the same destinations on wider screens.
See [Apple's tab bar guidance](https://developer.apple.com/design/human-interface-guidelines/tab-bars)
for stable destinations and predictable back stacks.

```text
PROVIDER                                  CUSTOMER
Dashboard             Ganesh Services     Explore                   Lakeview ▾
Needs attention                           In progress
  3 requests to review           ›          Water cans · Delivery today    ›

Products & services                       Available here
  Water cans                     ›          Water cans                     ›
  2 to review · 6 scheduled                 Order drinking water
  Laundry                        ›          Laundry                        ›
  1 to review · 4 pickups                   Schedule a pickup

Dashboard      Work      Tools                  Explore       Activity
```

### Provider

| Destination | Job |
| --- | --- |
| Dashboard | Spot actionable work, see a card per enabled offering, and open the offering directly. |
| Work | Review a mixed list across offerings. Default to Needs attention. Filter by offering and switch to In progress or History. Open any item directly. |
| Menus | Provider admins see each eligible offering’s menu and can add or edit its items and variants on the page. |
| Account → Products & services | Provider admins see available and enabled items in one list. Each card shows the access status and the provider's authorized controls. |
| Account → Staff | Provider admins see team roles and status. Add staff opens the current account-reference form. |
| Account → My roles | Staff use the provider selector to see their own role for each provider they work with. |
| Tools | See supported business tools and manage their status for the active provider account. |

1. After OTP and provider context resolution, show Dashboard. An incomplete
   profile has one completion action. With several providers, show the
   selected business explicitly and prompt for a choice when the context
   cannot resolve one. Keep profile and sign-out in the provider account menu.
   Show Staff and Products & services to admins of the selected provider. Show My roles
   to staff. Use familiar role labels and hide internal IDs in team rows.
   Keep counts, roles and work scoped to the selected provider.
2. Use one card per enabled offering and link its name to the statistics page.
   The card shows the name, availability and a short summary from its module.
   An order-based module may show received today, pending and completed. The
   detail page can add total and monthly volume, status breakdown and reporting
   time zone. Modules can supply their own card metrics and detail layout.
   Put work requiring attention first with stable ordering within
   each group. The aggregate attention row opens Work, filtered to actionable
   items across this provider's offerings. A real zero appears only after a
   successful read. Use an unavailable state with retry when a summary fails.
3. From Dashboard, a card opens the selected offering's operational view
   directly for authorized staff. Put its actionable list first. From a list, one tap opens
   the item, showing the request, fulfillment details and allowed actions.
   A water delivery might call for confirming a request. Laundry might call
   for confirming a pickup. Put offering configuration behind a labeled
   settings action with role-appropriate access. Common work should be
   reachable from home in two taps.
4. After an action, show the resulting status and refresh the affected row,
   summary and queue. A conflict should reload the current state and state
   who or what changed when the API supplies that information. Preserve
   inputs on failure and guard against repeated submissions.
5. Keep participation management in Products & services. Distinguish available to
   request, pending approval, approved but off, enabled, suspended and
   unavailable from the operator. Respect auto-approval and manual review as
   configured. A catalog entry with no working module may appear in
   management with an explanation. A pause or withdrawal removes the path
   for new orders. Any handling of existing work must follow the module's
   rules and current server permissions. Viewers see only authorized reads.

### Customer

| Destination | Job |
| --- | --- |
| Explore | See the selected zonity, resume an active request, and open a product or service in one tap. |
| Activity | Follow current and completed items across offerings without remembering which one created them. |
| Account dropdown | Open Profile or Settings, manage zonity membership, and sign out. |

1. Show Explore after sign-in. Customers with one active zonity go straight
   to the offerings there. With several, show the current zonity and let the
   customer switch it. Keep a previously selected zonity only while access
   remains valid. With no membership, show Find a zonity and the status of
   any pending join request. A valid prior request should remain accessible
   through Activity wherever the API authorizes it.
2. Start with a stable offering order and simple labeled cards. The location
   context and an active item, when present, appear above the catalog. A
   single active item opens directly. With several active items, offer a
   shortcut to Activity. Each offering card opens its provider list inside
   the same PWA and session. Show offerings that can serve the selected
   zonity and explain temporary unavailability. Keep catalog-only definitions
   out of the customer launcher.
3. List every provider enabled to serve the selected offering in the current
   zonity. Show the full set, with pagination for longer lists. The platform
   supplies the ranking and stable ordering across pages. Customers can
   choose any provider accepting requests. Show providers that serve the
   zonity but are temporarily unavailable with a clear status. Keep the
   service area and current address visible when the address affects whether
   a provider can take the request. A provider row shows its name and the
   availability, price or estimate, and next slot when the offering supplies
   those facts. Offer a clear empty state with a way back to Explore.
   Favorites and other customer preferences can influence ranking in a later
   phase while the full provider list remains accessible.
4. Tapping a provider opens the offering form directly, with the provider
   selected and visible through review. Back returns to the same list and
   scroll position. Use a predictable pattern across offerings: choose an
   offering and provider, enter what's needed, review and submit, then track
   progress. Combine input and
   review for simple transactions when all material details fit on one
   screen. Use a separate review step if the choice or commitment warrants
   one. For water, the example is quantity, delivery address, time and total.
   For laundry, the example is pickup address, slot and price or estimate.
   Show the responsible provider and terms clearly before commitment. The
   offering's own rules decide which fields, amounts and choices apply.
5. Confirm submission only after the server confirms it. Show the request
   reference, current status, expected next step and a link to its Activity
   detail. Returning customers can follow the item from Explore or Activity.
   A future repeat action can reuse prior choices after rechecking the
   price and availability. Switching zonity must ask before discarding or
   reusing an open draft with a different destination.

### Shared rules and prototype acceptance

- Start the provider dashboard with Work when reporting is available, followed
  by the grouped Services tiles. The account menu identifies the selected
  provider. Keep detailed volume and status counts on the reporting screen.
  Use compact rows for order volume and status on the detail screen. Group
  submitted, acknowledged, and accepted orders under an expandable Pending
  count. Link a count once its matching provider-scoped order list is available
  and align the lifecycle with customer Activity. Display zeros after a
  successful read confirms empty history. Use a separate state when reporting
  is unavailable.
- The shell owns navigation, context presentation, status and feedback
  patterns. The offering registry provides entry points. Each module owns
  its work states, order form, pricing, availability, fulfillment and
  permissions. The provider catalog, operator availability, provider
  participation, real module availability and customer zonity eligibility
  answer distinct questions. There is no implicit universal checkout or
  universal order lifecycle.
- Validate the proposed Work and Activity lists with fixtures first. A later
  production change needs a bounded, authorized summary for each eligible
  module with a label, status, timestamp and detail link. A single offering
  failure should leave other cards usable. Agree on the data source before
  displaying live counts or combining work across modules.
- Design loading, empty, partial failure, unavailable, permission denied,
  and reconnect states. Keep prior visible results during refresh where safe.
  On an uncertain submission, look up its result before inviting a retry.
  The offline experience provides connection recovery. Order and fulfillment
  actions require a confirmed connection and server result.
- Prototype one full paired flow with sample data: customer orders water,
  provider finds and acts on it, customer tracks the result. Then exercise a
  laundry pickup fixture to see whether the same navigation works with
  different inputs and states. Include several water providers in ranked
  order, with one temporarily unavailable. Verify that a customer can see
  the full list, pick a provider below the first result, and review that
  same provider before submitting. Check that a customer can return to Explore
  from the bottom bar, a provider can work across several offerings, and
  browser Back restores the correct context. Review at narrow mobile widths,
  with larger text, an open keyboard, and a slow connection. Keep imagery
  optional to task completion and load only the module that was opened.
- Keep the operator's browser workflow out of this redesign. Defer voice or
  free-text requests, favorites, usage-based offering ordering, and carts
  spanning offerings. Agree on the first pilot offering before coding a
  prototype. Use fixed ranked fixtures in the prototype and define the
  platform ranking rules before connecting production data.

## Changelog

- 2026-12-09: Implemented the first mobile workflow slice. Provider Dashboard
  uses the enabled-offering data and provider context. Staff moved to the
  account menu. Both workspaces now use the labeled bottom bar with native
  links, active states, safe-area padding and visible focus. Customers can
  explicitly choose any eligible zonity and review the complete membership
  list in Account. Live work, activity and the ranked provider directory need
  offering module data.

- 2026-12-09: Added a proposal for the signed-in provider and customer mobile
  workflows. The proposal is pending review and describes future behavior.

- 2026-12-09: Added scoped shared resources, targeted mutation reconciliation,
  preserved background card content/drafts and independent dashboard recovery.
  Bounded resume/job scheduling and auth generations protect freshness without
  whole-route reloads. Extended brand control scoping to the customer workspace
  while retaining appliance console colors.

- 2026-12-08: Split provider context/profile, staff, enabled offerings, offering
  catalog and tools into focused routes; introduced audience/domain clients over
  one transport, versioned operator review/catalog contracts and semantic controls.
  Split operator route loading, consolidated nearby discovery and added the empty
  compiled offering module registry with synthetic consumer coverage. Moved audience
  styles out of the global stylesheet, removed utility-color patches, shared semantic
  controls, added request reasons/details and adopted composed catalog/actions/cursors.

- 2026-12-07: Aligned provider and operator workspace components with the shared
  Burgundy, Sage, Warm Cream, and Espresso palette. Scoped workspace tokens now
  replace generic blue controls and slate/white surfaces without changing the
  appliance administrator or customer surfaces.

- 2026-12-07: Split provider offering discovery from approved provider service
- 2026-12-07: Removed provider-profile approval; OTP users complete their profile directly and use one offering-enable action under the default auto-approval policy
  access. The main provider offerings tab now shows only approved services that
  remain enabled by the operator; `/provider/operator-offerings` lists the
  operator catalog and enables a provider offering with one action under the
  default auto-approval policy.

- 2026-12-07: Added a platform-owned business-tool catalog for providers.
  Provider users now see supported business tools separately from operator
  offerings, with provider-admin enable/disable state stored in the provider
  database.
- 2026-12-07: Removed provider-specific channel setup from the provider
  workspace. Channel configuration remains platform-owned and is no longer a
  provider tab or provider API workflow.

- 2026-12-05: Simplified the provider sign-in heading to a centered
  “Provider Sign-In” title matching the customer sign-in scale, and removed the
  redundant workspace eyebrow.

- 2026-12-04: Added a dedicated operator workspace for local operator-member
  sessions. Operator users now land on a warm application-facing service desk
  with provider-request, provider-network, and offering-catalog signals instead
  of appliance readiness and installation details. The bootstrap administrator
  retains the appliance console, and operator-member permissions cover provider
  and offering operations without granting appliance administration.
- 2026-12-05: Made the public entrypoints host-aware. The application,
  provider, and operator host roots now select `/app/login`, `/provider/login`,
  and `/operator/login` respectively, while the profile-based root fallback and
  legacy path routes remain available for appliance-local access.
- 2026-12-05: Made explicit provider paths authoritative as well as the public
  provider host. `/provider/login` now selects provider OTP on a LAN IP, and
  provider API ingress follows the explicit `/api/provider/...` path instead
  of requiring the public provider hostname.
- 2026-12-05: Reworked the operator landing surface into a route-owned service
  network desk. Operator pages no longer fall back to the appliance
  Home/Manage/Admin shell; the landing page now uses service-network copy, a
  single open-work brief, task-led shortcuts, and a recoverable load-error
  state.

- 2026-12-04: Added provider-specific install metadata for `provider.zonited.com`:
  separate app name, manifest, theme metadata, and a single replaceable
  provider square icon so installed provider and customer PWAs are visually
  distinct. The provider manifest owns the provider host origin, including the
  `/provider` landing route. The same icon is used by the browser/touch metadata
  and provider sign-in page, while runtime title selection keeps the provider
  name after the React shell mounts.

- 2026-12-04: Reworked the provider login canvas label to use the approved
  Burgundy and Warm Cream brand pairing, keeping the provider network identity
  readable over bright and dark artwork crops.

- 2026-12-04: Simplified provider navigation to service areas only by removing
  the operator-style Providers and Users tabs, and hid the navigation scrollbar
  so the shell stays clean while remaining horizontally scrollable on mobile.

- 2026-12-04: Simplified the authenticated provider landing page to a single
  provider context: removed the incorrect logo, organization selector, and
  duplicate title/tab frame while keeping the scoped provider tabs for the
  next workflow pass.
- 2026-12-04: Matched provider login geometry to the customer PWA: shared
  desktop split proportions, centered mark and form, responsive 16:9 artwork,
  mobile spacing, and content-sized OTP actions while retaining provider-only
  artwork, palette, and authentication copy.
- 2026-12-04: Added a separate provider OTP entrypoint and provider-only
  session boundary; provider pages no longer use appliance operator credentials.
- 2026-12-04: Added a dedicated provider login composition with a bundled
  workshop-and-delivery landscape, operational dusk palette, separate layout
  styles, and explicit no-admin-password guidance. The artwork is now a
  complete 1280×720 landscape matching the customer login contract, with
  Indian service streets and a mini goods truck; the provider OTP action has
  no explanatory block beneath it.
- 2026-12-04: Reworked customer outreach into a digits-only batch sender with
  comma/newline input, opt-in confirmation for the full batch, sequential
  delivery, and per-number results.
- 2026-11-23: Added the application-context login, protected PWA shell, and offline static-shell metadata.
- 2026-11-23: Applied the Zonited brand palette and supplied logo assets to the application login and PWA shell.
- 2026-11-23: Removed the operator credential fallback from application login; mobile identity is the only application-login contract.
- 2026-11-24: Reworked the signed-in application shell into a service index, removed operator-console escape links, and switched the shell mark to the supplied Zonited logo.
- 2026-11-24: Refined mobile OTP entry with a country selector, digit-only local-number input, and separated action buttons.
- 2026-11-24: Simplified the application login visual system by removing the decorative circle, using the square Zonited mark, compacting country-code selection, removing redundant phone guidance, and centering the primary action.
- 2026-11-24: Replaced the login story footer slogans with a single Zonited Solutions attribution.
- 2026-11-25: Included public brand assets in the production image and refined the login logo scale and vertical alignment.
- 2026-11-25: Added the application logo to the offline shell so the sign-in identity remains visible in the PWA cache.
- 2026-11-25: Made the application home membership-aware, showing compact active zonity access and a location-based join dialog before service tabs become available.
- 2026-11-25: Added coordinate-aware nearby results, an onboarding map with OpenStreetMap attribution, searched-location confirmation, and a choose-another-location flow.
- 2026-11-26: Replaced the full-height split login with the Neighborhood Canvas,
  using a login-specific bundled illustration, floating authentication panel,
  and responsive artwork header while preserving the OTP controls.
- 2026-11-27: Replaced the login hero with a digital zonity-map artwork so the
  app entry stays distinct from the zonited.com marketing neighborhood painting.
- 2026-11-27: Switched the login canvas to layered product-preview artwork,
  lightened the story plate, and removed the long support sentence under the
  benefit headline.
- 2026-11-27: Moved the login canvas to the full-bleed zonity-zone artwork while
  keeping the light story plate.
- 2026-11-27: Anchored the story plate to the bottom-left and cropped the canvas
  so the zonity service ring stays clear above it.
- 2026-11-27: Removed the login story card and placed only the transparent
  Zonited wordmark on the canvas.
- 2026-11-27: Removed the temporary wordmark overlay and refreshed the zonity
  canvas so the service ring uses brand burgundy instead of a lighter rose.
- 2026-11-27: Updated the login neighborhood canvas to the mixed apartment /
  shop / godown / house composition without radiating service lines, with
  restrained burgundy accents only on the ring and a few building edges.
- 2026-11-27: Widened the desktop OTP panel, centered the service-ring crop on
  desktop and mobile, and reinstalled the arrow-free neighborhood artwork.
- 2026-11-27: Tightened mobile login spacing above the form while keeping a
  tall enough artwork header for the service ring to stay visible.
- 2026-11-28: Made nearby discovery current-location-first: the map confirms
  the current location immediately, the footer offers another location instead
  of a redundant current-location prompt, and configured appliance basemap
  styles render as geographic MapLibre maps with the same pin/search flow.
- 2026-11-29: Made the discovery map resilient inside dialogs by resizing after
  layout, surfacing basemap failures, and clarifying that users choose a search
  point before explicitly searching nearby.
- 2026-11-29: Added a dedicated microzone registry with database-backed search,
  stable IDs, and paginated records so the editor sidebar remains a quick
  recent-zone picker instead of the only way to inspect saved data.
- 2026-11-29: Simplified the microzone registry into a full-width compact table;
  row selection now opens a detail dialog, while descriptions stay out of the
  list and search input resets after each search.
- 2026-11-29: Rebuilt the microzone registry as one isolated full-width ledger
  card with a compact search row, four useful columns, 20 records per page,
  and small footer pagination controls.
- 2026-11-29: Made Geo create-versus-update intent explicit and guarded the
  clear/redraw path so a newly drawn boundary cannot silently replace the
  previously selected microzone.
- 2026-11-29: Changed the Geo editor's neutral initial map view from Pune to
  Bengaluru and aligned the coordinate input example with that default.
- 2026-11-29: Added stable-ID microzone deletion to the registry through a
  single-select row and compact overflow action with destructive confirmation.
- 2026-11-29: Added a lazy-loaded registry Map tab showing every saved boundary
  with click-to-highlight name and center-coordinate popups.
- 2026-12-01: Made nearby discovery list-first: current-location search runs
  before the map renders, while the map remains an explicit custom-location
  fallback with a visible current-location marker.
- 2026-12-01: Simplified nearby access copy to a direct zonity choice and made
  the boundary-match field explicit across GeoData and Identity so members see
  an inside-zonity label instead of a center-distance value.
- 2026-12-02: Reduced the unaffiliated landing prompt heading so the join call
  to action stays compact and balanced on desktop and mobile.
- 2026-12-03: Added explicit Residential/Commercial classification and a
  read-only operator-tenant context to the Geo zone creation form, with clear
  staff guidance for commercial zones.
- 2026-12-02: Rebalanced the mobile login vertically: the artwork keeps its
  width-driven height, the authentication form centers in the remaining
  viewport, and the version/copyright footer stays at the bottom.
- 2026-11-30: Added computed center latitude/longitude and square-foot area to
  the registry list while keeping the geospatial API's square-metre storage.
- 2026-11-27: Switched desktop login to a true art|panel split so the service
  ring stays centered in the visible artwork on desktop and mobile.
- 2026-11-27: Restored the full uncropped v3f1 neighborhood artwork, and on
  mobile give the artwork half the viewport with object-fit contain so the
  image is not cropped top or bottom.
- 2026-11-27: Set the live login neighborhood art to the A2 phone-style 16:9
  crop centered on the service ring; removed draft option/preview assets.
- 2026-11-27: Updated live login neighborhood art with Indian mini-truck,
  distant vegetable cart, varied houses, edge people, and clipped corner
  house; removed draft detail-option assets.
- 2026-11-27: Installed P2 polish of the login neighborhood art (calmer
  cream/sage balance and breathing room around the ring); removed draft
  palette/polish assets.

### Offering menu

The provider’s **Menus** tab shows one card per eligible offering. Each card header shows the offering name, its item count and **Add item**. Count each item once across its variants and use **0 items** for an empty menu. The tab supplies the visible page label. Keep Dashboard focused on operating metrics.

Put variant controls inside **Add item** and **Edit item**. Item name and optional description belong to the item. Each variant row has its own required name, price, and currency. Use **Add another** within the variants group and one **Save item** action for the form.

New variants are published when saved. They appear to customers in zonities where the provider has enabled that offering. Show a short notice on an item with paused variants so the provider can open its editor and publish them.

Keep the offering name, item count and **Add item** in the card header. Inset the item list beneath that header. Give each item a compact, expandable row with a placeholder icon, item name, minimum variant price and an actions menu for editing or deleting the item. Use the base item’s currency for the displayed price and append **+** when prices in that currency vary. Expanding shows the description and variant prices. Editing opens the editor below the row for variant details and publishing controls. Confirm deletion of the item and its variants.

**Account → Zonities we serve** opens the zonity list. Sort nearby results by distance. Show a green dot and count when one or more offerings are enabled, and a red dot and zero otherwise. Expand each zonity to manage its offering switches; no separate serving switch is needed. Keep coverage outside the configured radius reachable below nearby results.

The product or service name leads the customer page and a sole provider’s name can sit directly below it. Show provider choices in a wrapping row with a full picker when the names need more space. Prices and quantity actions stay in the same row when space permits. Reuse workspace headings, fields, buttons, and spacing, with full-width wrapping at narrow viewports. The header cart shortcut shares the selected-zonity draft with menus and checkout. Keep the icon visible in the signed-in workspace and show a count only when the draft contains items.

## Member and provider dashboards

| Audience | Mobile reading order | First task |
| --- | --- | --- |
| Member with ongoing orders | Activity → advertisement → Products & services | Check the ongoing order |
| Member without ongoing orders | Advertisement → Products & services | Discover an advertisement or open a product or service |
| Provider | Work → Products & services | Check pending work or open an enabled item |

- **Products & services.** Group the icon, 16px heading and links in one card. Each link pairs a compact bundled illustration with a wrapping label. Use two columns for a small list and three when space permits. Show up to six links initially and reveal the rest in place with **Show all**.
- **Activity and Work.** Show member Activity on the dashboard when the purchase summary confirms ongoing orders. Lead with In progress and keep Completed secondary. Keep Activity in navigation for all order states. Lead provider Work with Pending and place it above the tiles. Use a compact retry state for a failed activity read and retain confirmed data during refresh.
- **Advertisement.** Reserve one member slot above the tiles, directly below ongoing Activity when present. Give each advertisement a full-card link, bundled artwork, and a visible **Sponsored** label for paid placements. A Zonited advertisement can use the slot when available. Collapse an empty advertisement list and show a single advertisement without carousel controls.
- **Multiple advertisements.** Render one advertisement at a time from the supplied list. Use horizontal swipe and labeled dot buttons, with a visually distinct current dot. Rotate on a configurable interval with a smooth transition, defaulting to seven seconds. Use an icon-only pause and resume control with an accessible name. Pause on hover, stop on keyboard entry or manual navigation, and start paused for reduced motion.
- **Initial advertisements.** Each Zonity starts with Water can delivery, Bills, and See nearby services. The operator library also includes the Common fund creative for use when that destination is available. Members with several Zonities can switch the advertisement list from the dashboard. Operators save title, link, visibility and sponsorship together and can arrange a different list for each owned Zonity.
- **Implementation.** Share the tile and summary layout. Reuse the audience, membership and selected-provider gates, current routes, and existing resource states. Keep details in the mini-app, offering report, Activity or Work as appropriate.
- **Acceptance.** Check full-surface taps, 44px minimum targets, keyboard focus and Back at 320px and desktop widths. Verify advertisement order, zero to several advertisements, swipe and button navigation, timed rotation, pause, and reduced motion. Cover failed reads, wrapped labels, and zero, one, three and more than six services. Expanding Services keeps focus on the disclosure.

Visual references for the category tiles and short labels. [Urban Company](https://uc-investor-reports.s3.ap-southeast-1.amazonaws.com/Urban_Company_Management_presentation_FY26.pdf#page=15), [Swiggy](https://www.swiggy.com/corporate/wp-content/uploads/2025/08/Corporate-Deck-FY24-25.pdf#page=4).

Card interaction references. [Queensland Design System](https://www.designsystem.qld.gov.au/components/card), [Red Hat Design System](https://ux.redhat.com/elements/card/guidelines/).

Advertisement placement references. [DoorDash homepage sponsored listings](https://merchants.doordash.com/en-us/products/sponsored-listings), [Swiggy app home screen](https://www.swiggy.com/corporate/wp-content/uploads/2025/11/Swiggy-Limited-Preliminary-Placement-Document.pdf#page=139).

Carousel interaction reference. [W3C carousel pattern](https://www.w3.org/WAI/ARIA/apg/patterns/carousel/).

## Customer dashboard

The member home shows in-progress and completed counts when an order is in
progress. Counts come from the complete customer history. Activity and
Explore remain separate primary tabs.

On Explore, keep the full locality name above the Products & services heading as
a wrapping link to My Zonities. Show the existing selection control when
several memberships are eligible. Place a confirmed active order from the current locality below
the service rows. Keep price and fulfillment descriptions on detail when the
directory response does not supply them. Explore and its detail view keep
the same session scope.

### Pilot visual review

Reviewed the fixture renders at 360, 390, 768 and 1440 CSS px. The first service
and the full locality stay visible at 360px across the normal, active-order and
long-name cases. On Work, the business and collapsed status are scannable
before expanding instructions. Visual review led to a separate provider byline
on narrow service details and the primary fulfillment action first in its
group. Chromium checks cover 320px reflow and scoped axe scans. Physical device
and installed-PWA verification are separate from these captures.

## Commerce screens

Customer Activity uses a visible page title and compact receipt cards. The
order reference and local date/time stay in the header, and each expandable
service row shows its status as text. Provider and item details sit inside the
row. Delivery instructions stay off the customer summary; provider work
retains them.

Customer Activity offers optional feedback on completed offering orders.
Failed feedback keeps the draft open with inline feedback. Provider work
shows submitted feedback; operators may complete orders and viewers remain
read-only.

The cart, Menus, and coverage screens use a shared heading with explicit
locality or business scope. Put Back at the top of checkout and show quantities,
the provider total, and **Confirm order** in each cart card. A changed quote
gets a focused recovery message and requires a new confirmation. Offer Activity
after confirmation.

Menus keeps long item names readable at phone widths and shows save feedback
in the editor. Coverage shows the configured radius, a textual enabled count,
and an outside-radius label for existing coverage. Put write feedback with the
affected zonity and let the switch show the server-confirmed state.

Reviewed before and after captures for the four routes at 360px and 1440px.
The review separated unit prices from totals, moved save and coverage feedback
to the affected controls, and promoted the previously hidden screen headings.
The browser suite exercises 320px reflow, scoped axe checks, and recoverable
read and write errors.
