# UI resource freshness and performance plan

- Date: 2026-12-09
- Status: implemented; completion audit below, local verification recorded in the task report
- Scope: shared web UI data lifecycle, provider/operator/customer workflows, and existing console consumers
- Related: [foundation](application-foundation.md), [API product](api-product.md), [UI/API routes](ui-route-map.md), [UI design](https://github.com/zoncaesaradmin/appliance-ui/blob/main/DESIGN.md)

## 1. Outcome and design decision

After a successful write, the affected UI must show the authoritative result and
make the next action safe. Refresh the affected resources, preserving the mounted
screen, edits, focus and scroll. Use mutation responses where complete; otherwise
perform a targeted read. Apply this to POST, PATCH, PUT, DELETE and uploads by
business effect, rather than adding a blanket POST interceptor.

Build on the existing resource hooks and view-sync entrypoints with a single,
scoped resource coordinator. Keep domain dependencies in domain query/mutation
adapters, independent of the transport and visual components. Resource caching
must reduce requests without treating cached permissions as backend authority.

The earlier suggestion needs four refinements:

1. Browser invalidation reaches only its local runtime and optionally same-origin
   tabs. It cannot notify operator/provider/customer deployments on different
   origins or changes made through an external API client.
2. Mutation completion and read reconciliation are different outcomes. A committed
   write followed by a failed GET must not be presented as a failed write.
3. A known validation failure needs no refresh, but conflict, permission loss or an
   uncertain write outcome can require targeted reconciliation even on an error.
4. Caching requires bounded memory, session isolation and protection against older
   GET results overwriting newer mutation results. Tags alone do not provide these.

No new backend event service, polling of ordinary pages, schema change, installation
mode or Kubernetes deployment separation is justified by this review. Backend/API
changes require measured evidence and their own documented producer/consumer scope.

## 2. Evidence from the current implementation

These are source-review findings, not measurements from a deployed appliance.

| Finding | Current evidence | Consequence / planned correction |
| --- | --- | --- |
| Resource refresh clears data | `src/platform/useResource.ts` resets state to loading without previous data | Background refresh causes blank/loading transitions; split initial loading from refreshing |
| Refresh is not awaitable | `useResource.retry` increments a React revision; `useAction.run` calls a void callback | Next actions can become available before authoritative reconciliation; provide an awaitable completion contract |
| Success depends on the initiating component still being mounted | `useAction.run` guards its success callback with `active.current` | A write finishing after navigation may never invalidate its resources; commit cache/invalidation work outside component lifetime |
| Resource requests have no shared identity | Each `useResource` instance fetches independently | No shared cache or in-flight deduplication; define scoped keys |
| Context refresh remounts children | `ProviderContextBoundary` renders children only while `resource.data` exists | Staff refresh indirectly reloads staff through a disruptive unmount; preserve children and explicitly reconcile staff/context |
| Refresh policies differ per feature | Offerings retry catalog; tools patch a local list; operator catalog/review patch their own lists | Sibling views and summaries have no consistent dependency contract |
| Dashboard repeats list reads | `OperatorHomePage.loadOverview` separately loads providers, catalog and every pending-request page | Reuse independently keyed resources; measure list/page counts before introducing summary APIs |
| Broad sync already exists | `lib/viewSync.ts` and hooks publish region/tag generations; only selected console pages subscribe | Adapt existing consumers into one coordinator; avoid parallel independent invalidation buses |
| Bootstrap can feed back into itself | `App.tsx` sync effect depends on `shellState.session` and replaces that object once a sync generation is nonzero | Add a regression test and consume sync generations once; stable identity, bounded refresh and no feedback cycle |
| Navigation can discard SPA state | Provider offering/tool links use plain anchors; `navigate.ts` provides history navigation | Introduce a shared internal link preserving native browser behavior and deliberate document entrypoints |
| Transport has a long general timeout | `requestJSON` uses a 120-second timeout | Choose bounded read/reconciliation deadlines without changing upload/job behavior indiscriminately |
| Operational polling already has special semantics | AI inventory/catalog/import/model and Wi-Fi connection pages own timers | Inventory every timer; retain domain completion behavior and consolidate duplicate reads |
| API responses bypass the PWA cache | `public/sw.js` excludes `/api/` | Preserve this rule; authenticated resource data stays in session-scoped memory |

Paths in this table are relative to the UI checkout.

## 3. Architecture and ownership

### 3.1 Resource identity

Use typed tuple keys, constructed centrally per domain. Include runtime API origin,
audience, authenticated-session epoch, operator account, selected provider/zonity,
resource, normalized filters, sort and cursor wherever relevant. A provider cookie
is HttpOnly: scope its cache through the authenticated shell lifetime/session epoch;
do not read or store the cookie. Anonymous discovery has its own isolated scope.

Never put bearer tokens, OTPs, passwords or secret discovery tokens in cache keys,
logs or tab messages. A sensitive discovery context uses an opaque local identity.
Fresh data cannot cross a provider selection, account, audience or login boundary.
Bearer token rotation within the same identity must not unnecessarily flush data.

Define distinct resource keys and invalidation families. Prefix matching must be
structural and scope-aware, never an unbounded string wildcard across tenants.
Keys model API resources; enabled-only tabs derive their views from shared results.

### 3.2 Coordinator and React adapter

- One stable coordinator per authenticated scope, with explicit destruction/reset.
- One subscription snapshot per resource; notify only affected subscribers.
- Share one active read per key. A component detaching must not cancel another
  component's read. Abort when no consumers remain unless an explicit reconciliation
  still needs the request; never keep detached work alive indefinitely.
- Distinguish no data, initial loading, refreshing, stale, error and last success.
  Preserve successful data during same-scope refresh. Switching identities must
  never show the preceding scope as placeholder data.
- A successful mutation advances the affected read generation. Reject obsolete
  results even when AbortController cannot stop network/server work.
- If invalidation occurs during a read, that earlier read cannot mark the resource
  fresh. Coalesce the pending invalidation into one required follow-up read.
- Protect direct cache updates from older GET results with the same generation
  mechanism. Use server versions where supplied, without comparing versions of
  unrelated resources.
- Inactive resources become stale without a GET. On next use, revalidate as needed.
- Preserve referentially unchanged data when practical so unrelated controls do not
  rerender; do not add a normalized entity graph or expensive deep-diff framework.

Retain a small public hook interface over the coordinator. The implementation
checkpoint must compare the required guarantees with a pinned query library before
building a substantial custom framework. Existing hooks/view-sync are the preferred
integration boundary, not a requirement to hand-build every cache primitive. If a
library is selected, retire duplicate machinery, document dependency size and locked
offline build inputs, and keep its aggressive defaults explicitly configured.
This plan itself introduces no dependency or runtime internet requirement.

### 3.3 Mutation lifecycle

Domain mutation adapters declare affected resource families, optional authoritative
cache updates and any required next-step reconciliation. All callers of an adapter
share that policy; visual pages do not independently duplicate it.

1. Capture the initiating scope and intent; prevent duplicate submission for that
   resource/action. Independent rows may proceed independently when safe.
2. Execute the write once using existing authentication and idempotency semantics.
3. On acknowledged success, advance affected generations, apply complete response
   projections and mark dependent resources stale in a single notification batch.
4. Reconcile active derived resources once. Inactive related views wait until used.
5. Await only resources essential for the next dependent action. Ordinary navigation
   and unrelated actions remain responsive; avoid awaiting every dashboard/sidebar.
6. Separate saved/refreshing/refresh-failed states. A failed follow-up GET offers
   retry of the read and does not encourage duplicate submission of the write.

Cache/invalidation work runs even if the source page unmounts, provided its scope
is still current. A late write response after logout or scope replacement must
never populate the new identity's cache. Do not infer that aborting a browser
request rolled back a server mutation.

Do not optimistically approve participation, grant permissions or alter versioned
catalog state before a confirmed response. Update simple saved tool/profile
projections from successful responses; recompute composed actions through the owner
API when that response does not contain the whole displayed resource.

### 3.4 Error and freshness boundaries

| Outcome | Resource behavior | User behavior |
| --- | --- | --- |
| Known rejected validation, no write | Keep saved state; no automatic refresh | Preserve draft and show validation |
| Version conflict (409) | Mark affected resource stale and fetch the current baseline once | Keep local draft separate; explain conflict and allow review/retry |
| 401 / confirmed session loss | Delegate to audience auth handling; cancel/clear protected scope | Return to appropriate login; never replay under another identity |
| 403 / role change | Reconcile context/affected authorization once; stop forbidden retries | Disable unavailable actions; preserve safe read-only data as permitted |
| GET outage / transient network error | Retain last same-scope data with stale indication | Retry read; do not interpret 5xx/offline as logout |
| Write timeout/network disconnect | Outcome is uncertain; targeted read when reachable | Do not blindly resubmit a non-idempotent write |
| Write accepted as asynchronous job | Track returned operation only with bounded domain polling | Show accepted/in progress until terminal result |
| Confirmed write, reconciliation failure | Keep returned saved result, mark remaining projections stale | Say saved but latest state unavailable; block only dependent actions |

The backend remains authoritative on every action. UI freshness is not a replacement
for server permission, membership, availability, version or idempotency checks.

## 4. Practical workflow and dependency matrix

Invalidations below are scope-local. Cross-origin/operator-to-provider changes are
discovered on navigation, focus, reconnect or explicit refresh (section 5).

| Workflow | Response reuse | Targeted reads / invalidation |
| --- | --- | --- |
| First provider profile creation | Use returned profile where complete | Resolve provider context/initial role once before unlocking management; no repeat completion form |
| Provider profile edit | Patch authoritative profile in current context | Invalidate affected profile projections; do not reload tools/offerings/staff |
| Staff addition / role update | Patch member only if full membership projection returned | Refresh staff and relevant provider context; self-demotion disables management promptly without unmounting the page |
| Provider offering request, auto-approved | Display returned approved/enabled result | Reconcile composed provider catalog/actions once; refresh active history if shown; no second enable write |
| Manual offering approval/rejection | Replace authoritative request result | Invalidate affected request filters and provider composed catalog in reachable local scope; next enable action uses current permissions |
| Offering disable / re-enable | Apply returned participation fields where safe | Reconcile derived catalog/actions once; enabled cards/full catalog share data |
| Tool enable/disable | Update full returned tool in shared resource | Zero follow-up GET if complete; enabled tab and full catalog derive from one resource |
| Operator catalog bulk save | Replace authoritative returned catalog/version | Invalidate related local projections; no compulsory catalog GET and no provider-wide refresh fan-out |
| Operator decision queue | Replace result; invalidate filtered pages/cursor membership | Refresh current affected page once where membership/count changes; next pages remain lazy |
| Operator dashboard | Compose catalog, providers and queue resource subscriptions | Refresh only changed constituent; partial failure must not blank unrelated successful cards |
| Operator/console user creation and edits | Reuse complete returned record | Invalidate only corresponding user list/detail and affected permissions when applicable |
| Customer zonity join | Show returned pending/approved outcome | Reconcile memberships and affected discovery selection once; do not restart geolocation/map on unrelated refresh |
| Customer profile and future modules | Declare resource dependencies in each module | Reuse coordinator; no generic order/payment workflow invented by this work |
| Files/videos upload, delete, focus selection | Use result for immediate item state | Refresh relevant directory or focus metadata; preserve preview/player; no binary refetch |
| Notifications, account password/tokens | Apply confirmed dismissal/token changes | Invalidate only affected session/account/alert data; credentials never enter cache |
| License/profile/metadata changes | Reuse full authoritative responses | Explicit bounded shell/setup/alerts effects through existing sync adapter; no app-wide remount |
| Wi-Fi/model/download/import jobs | Display returned operation/status | Existing domain polling follows only active operation; stop terminal/timeout; prevent overlap |
| Registry and other console forms | Inventory each write and its displayed dependencies | Give each mutation a response-update, targeted-read, async-operation or explicit no-data-effect policy |
| Login, OTP challenge, logout, launch/playback-session POSTs | Respect their distinct contracts | Auth reset/navigation or explicit no-resource effect; never globally invalidate because HTTP method is POST |

## 5. Backend efficiency and initial resource budgets

These are proposed initial settings, to be validated with deterministic request
counts and representative local timings. They are not claimed production results.

| Resource / trigger | Initial policy |
| --- | --- |
| Ordinary lists, tools, provider catalog | 30-second stale time; invalidation overrides it immediately |
| Operational request queue/dashboard data | 15-second stale time; no idle polling |
| Packaged platform definitions | 5-minute stale time where independent of mutable preferences; explicit invalidation still applies |
| Permissions/context | Revalidate on relevant staff/auth change and stale resume; block unsafe actions during uncertain permission reconciliation |
| Focus + visibility + reconnect burst | One shared listener set; revalidate visible stale resources, coalesced and throttled to one background trigger per key per 10 seconds |
| Explicit user retry / successful local write | Bypass background throttle when required; deduplicate with compatible current reads |
| Ordinary idle visible page / hidden tab | Zero periodic resource requests; hidden invalidations mark stale for resume |
| Background GET retries | No automatic retry by default in phase one; explicit retry/reconnect/focus recovery; never retry 4xx repeatedly |
| Mutation retry | No generic automatic replay; preserve only existing audited auth-refresh/idempotent behavior |
| Reconciliation GET deadline | Target 15 seconds, overridable for documented slow reads; preserve separate upload/job deadlines |
| Inactive memory retention | Evict after 5 minutes unused; initial cap 100 inactive entries per scope; stop retaining oversized inactive page collections |
| Background read concurrency | Initial maximum 4 resource reads per scope; interactive/required reconciliation takes priority |

Deduplicate focus/reconnect/invalidation/manual-retry triggers. Batch a burst of
invalidations in the same scheduling turn; do not delay immediate successful UI
updates for an arbitrary debounce. Bound queued work and detach listeners/timers.
Stale-time expiry alone must not create a timer that continually fetches.

Measure HTTP requests as well as logical resources: `collectPages` may issue many
GETs for one resource. Keep full collection for today's small offering catalog,
especially the atomic complete catalog PUT. Do not fetch all request-history pages
on every dashboard refresh. First reuse keys and measure existing full-count reads;
if growth requires it, propose an authenticated operator summary/count projection
with explicit OpenAPI, owner tests and bounded SQL. Never present a partial page's
length as a complete count or silently break the whole-catalog replacement API.

Same-origin tabs may send lightweight invalidation messages containing only scope
and resource identifiers, with burst coalescing and no echo loops. No entity data,
credentials or duplicated immediate reads in hidden tabs. BroadcastChannel is an
optional enhancement; without it, navigation/focus/reconnect still work. Different
hostnames, browser devices and external API writers remain eventually observed.
A continuously visible ordinary page does not promise immediate remote updates;
provide a refresh action when the use case needs it. Live cross-origin delivery is
a future evidence-driven feature, not an implied property of this design.

The PWA service worker continues caching static assets only. Do not persist private
queries to Cache Storage/localStorage or queue offline writes. Offline stale reads
must be labeled; offline mode does not grant eligibility for new operations.

## 6. UI smoothness and edit safety

- Show initial skeleton/loading only when no same-scope data is available. Same-key
  revalidation keeps content mounted with a small accessible refresh indicator.
- Preserve focus, keyboard operation, scroll, expanded cards, menus where relevant,
  and video/map state. Do not replace the entire route with a loading view.
- Track form drafts separately from server state. A background GET updates the
  saved baseline, not dirty fields. For versioned forms retain the version paired
  with the draft baseline; never silently pair stale edits with a newer version.
- On successful save, reset only the submitted draft fields when appropriate;
  preserve edits made while reconciliation is running. Explain server conflicts.
- On provider/account/zonity change, reset dependent drafts and old data explicitly;
  retain a confirmation only where the existing UX already protects unsaved work.
- Use a shared internal link with real hrefs, modifier/middle-click/new-tab support,
  and native download/external/hash behavior. Keep Geo's deliberate separate HTML
  navigation and host/audience boundaries. No universal anchor click interception.
- Isolate busy state to the affected operation. Two rapid clicks on the same action
  produce one write; independent resources do not freeze the entire workspace.
- Do not repeatedly announce background refreshes to assistive technology or hide
  saved-success feedback during reconciliation.

## 7. Detailed implementation work items

The work items below are retained as the acceptance checklist. Earlier
profile-navigation and auto-approval changes in the worktree are prerequisite
context; the implementation audit is in section 11.

| ID | Work item and likely ownership | Completion evidence |
| --- | --- | --- |
| P01 | Inventory every UI mutation, query, timer and entrypoint; expand section 4 with exact operation IDs/consumers | Every write has an explicit response-update/read/async/auth/no-effect policy; no blanket interceptor |
| P02 | Baseline request traces for cold/warm navigation, offerings/tools/staff/catalog, dashboard, customer join and operational pages | Record request counts, page counts, payload size and local timing without tokens/private content |
| P03 | Finalize coordinator implementation choice behind existing hook boundary; compare small implementation versus pinned library | Review complexity, bundle delta, tests, offline dependency inputs; one implementation selected before framework work |
| P04 | Add typed key factories and scoped invalidation families in `src/platform` and domain adapters | Tests for filter/cursor normalization, selection and audience/account/session isolation |
| P05 | Add bounded in-memory cache and per-resource subscription lifecycle | Shared reads, inactive eviction and no listener/timer/memory growth after navigation/logout |
| P06 | Implement read dedupe, shared cancellation, generation fencing and invalidation coalescing | One read per key; old read cannot overwrite mutation or consume a newer invalidation |
| P07 | Extend resource hook states and awaitable refresh API | Initial loading versus background refresh; existing data retained; explicit reset on key change |
| P08 | Implement shared mutation lifecycle with domain-declared effects | Reconciliation runs after page unmount in valid scope; late completion after identity replacement is ignored |
| P09 | Separate mutation outcome from reconciliation outcome and classify errors | Saved+GET failure, validation, conflict, 401/403 and uncertain network outcome behave as section 3.4 |
| P10 | Integrate `viewSync` regions/tags with coordinator and migrate existing console subscribers | One publication route; no tag+region double fetch; delete superseded generation/cache logic |
| P11 | Fix/test shell bootstrap feedback and transient-error handling | One capabilities/session pair per requested sync; ordinary transient read failure does not cause a logout |
| P12 | Wire auth epochs for console/operator bearer and provider/customer cookie shells | Clear/cancel protected state at login/logout/expiration; normal token refresh retains current scope |
| P13 | Add visibility/focus/reconnect scheduler and optional same-origin tab invalidation | Hidden tabs idle; bursts coalesce; unavailable browser APIs degrade cleanly; cross-origin limits documented |
| P14 | Introduce shared SPA internal link and replace relevant provider/operator/customer links | No repeat boot/session/context cycle for ordinary internal navigation; Geo/native link semantics intact |
| P15 | Migrate provider context/profile and staff using explicit dependencies | Children remain mounted; staff and self-demotion permissions reconcile without accidental remount reads |
| P16 | Migrate provider offering request/disable/enable plus enabled/full catalog | One write and one composed read chain per successful change; auto-approval immediately visible; actions authoritative |
| P17 | Migrate tool preferences and enabled/full tool views | Shared authoritative cache update; zero post-save GET when response is complete |
| P18 | Migrate operator catalog, review queue and users | Returned versions preserved, dirty draft safety, correct filtered cursor handling and targeted dependencies |
| P19 | Compose operator dashboard from independent shared resource queries | Reuse catalog/provider/queue reads when keys match; only affected card queries refresh; partial failures isolated |
| P20 | Migrate customer memberships/join/discovery at their actual boundaries | No repeat geolocation/map load; membership refresh once; anonymous token scope isolated |
| P21 | Audit/migrate remaining console mutations: files/videos/focus, account/tokens, DNS, registry, notifications, license/profile/metadata and other P01 entries | No omissions; special upload/launch/credential response semantics retained |
| P22 | Consolidate operational polling scheduling for Wi-Fi and AI jobs | Domain transitions/timeouts retained; no overlapping shared reads; pause hidden work and revalidate on return where safe |
| P23 | Update feedback components, draft handling and per-resource busy controls | No flashing empty state, lost inputs, scroll/focus reset or misleading save failure |
| P24 | Add deterministic resource/mutation tests using deferred promises and fake time | Cover section 8, including budgets and identity/race boundaries |
| P25 | Add representative browser journeys and API request-count checks | Actual route behavior, offline/reconnect, warm navigation and PWA API-cache exclusions validated |
| P26 | Review SQL/API amplification using P02/P25 evidence | Document remaining pagination/summary needs; no speculative endpoint or backend cache added |
| P27 | Update `DESIGN.md`, route map, foundation/API integration notes and module-author guidance | Future applications can declare resource keys/effects without importing another domain's persistence or broad client |
| P28 | Delete replaced callbacks, indirect remount refreshes and duplicate event/listener logic as callers migrate | Caller search and review show one owner per refresh effect; no permanent parallel systems |
| P29 | Run focused tests, generated contract checks where relevant and root `make verify`; review complete diff | Evidence recorded, all edited repos verified, previous provider/approval behavior preserved |

Sequence: P01–P03 baseline/choice; P04–P14 coordinator/auth/navigation;
P15–P20 primary product workflows; P21–P23 remaining console/polling;
P24–P29 acceptance and cleanup. Add boundary tests alongside each phase rather than
postponing all verification until the end. Migrate callers in reviewable batches;
the completion audit must account for all inventoried consumers.

## 8. Acceptance checks and request budgets

| Scenario | Required evidence |
| --- | --- |
| Two components request same key | One in-flight resource read; both receive result; unmounting one does not cancel the other |
| Warm tools/catalog navigation within stale window | Reuse shared same-scope data; zero duplicate GET/boot calls |
| Local offering request/disable | One write; one composed catalog collection (N GETs only if N catalog pages); zero unrelated staff/tools/boot calls |
| Tool toggle | One PATCH; zero follow-up GET when full tool response is usable |
| Profile/staff save | Only declared context/member resources reconcile; no route remount or unrelated read cascade |
| Catalog PUT | One write; authoritative result reused; no redundant catalog GET |
| Dashboard after relevant mutation | Refresh only affected constituents; no all-history scan accidentally added |
| Focus + reconnect + visibility event burst | At most one eligible background read per key per throttle window; no idle/hidden polling |
| Invalidation during old GET / mutation during GET | Old result cannot mark fresh or overwrite acknowledged change; one necessary final reconciliation |
| Mutation finishes after route unmount | Correct old-scope resources invalidated even without mounted initiator; new scope untouched |
| Two writes / reverse completion | Latest authoritative state wins; per-resource intent ordering or bounded reconciliation tested |
| Refresh failure after successful write | Saved result retained; independent refresh warning; no duplicate write on Retry |
| Dirty editor background refresh / 409 | Draft and draft baseline version preserved; current server version available for explicit resolution |
| Logout/login or selected provider change | No old data flash, stale permission reuse or late cache writes across scopes |
| Backend outage / 403 / 401 | Distinct stale/error/permission/auth behavior; no retry or bootstrap loop |
| Other origin/device changes | Next stale navigation/focus/manual refresh observes new state; tests do not claim immediate push delivery |
| Paginated request change | Filter membership, opaque cursors and next/previous behavior remain coherent; inactive pages stay lazy |
| Offline PWA and reconnect | No private API persistence or write replay; last same-session data labeled stale; one bounded catch-up read |
| Operational jobs and binary content | Correct terminal states; bounded nonoverlapping polling; no duplicate video/download payloads |
| Long navigation session | Inactive cache cap/eviction and listener cleanup enforced; stable memory envelope |

Request-count assertions are deterministic acceptance criteria. Timing comparisons
must use the same fixture, latency and payload settings before/after; record them
as evidence instead of promising an unmeasured universal latency improvement.

## 9. Scope, verification and completion

Implementation belongs in `appliance-code` application UI and its existing API
adapters/tests. `appliance-ctl` and `appliance-release` require no changes under the
proposed design. Confirm sibling contracts if a proven dependency appears; do not
change install/bootstrap/upgrade/reset, chart routing, pinned images or dependency
tooling to solve a UI resource problem. No historical data migration work is needed.

Plan-only work runs repository verification as required by AGENTS.md. Future local
unit/UI/browser/coverage checks remain separate from deployment scripts; this work
does not make them automatic deployment stages. Real target runs require a current
explicit user request under the setup guardrail.

Complete only when every P01 mutation has a declared policy, all primary journeys
meet section 8, superseded refresh mechanisms are removed, and verification plus
the full working diff are reviewed. Remaining backend optimizations, if any, need
measured justification with explicit acceptance criteria before implementation.

## 10. Review references

- [React: fetching data in Effects](https://react.dev/reference/react/useEffect#fetching-data-with-effects) describes race handling and the cost of missing shared caching/deduplication.
- [TanStack Query: important defaults](https://tanstack.com/query/latest/docs/framework/react/guides/important-defaults) documents stale-time and lifecycle-triggered refetch behavior; proposed budgets above are product decisions, not copied library defaults.
- [TanStack Query: invalidation from mutations](https://tanstack.com/query/latest/docs/framework/react/guides/invalidations-from-mutations) supports targeted invalidation and awaiting essential reconciliation.

These references inform the review. They do not select a new dependency or change
the platform's offline runtime and portable bundle requirements.

## 11. Implementation audit

Implementation is confined to application UI code/adapters, tests and documentation
in `appliance-code`. The already-pending profile navigation and auto-approval
changes remain intact. This refresh work changes no API wire shape, database,
chart, packaging, release scripts or sibling repository. The appliance console
retains its palette; brand overrides are scoped to provider/operator/customer shells.

| Items | Delivered evidence |
| --- | --- |
| P01–P02 | [Lifecycle guide](ui-resource-lifecycle.md) inventories mutations/timers, policies and request budgets. The pre-change hook issued independent reads on each mount and cleared data; fixture journeys now assert shared warm navigation and scoped mutation request counts. These are request-count comparisons, not production latency benchmarks |
| P03 | Selected the small internal coordinator behind existing hooks instead of introducing a pinned query package. Existing React/transport/session/viewSync APIs cover the current finite key/invalidation needs; no optimistic graph, persistence, retry framework or dependency inputs added. Concurrency, cancellation, fences, eviction and scope semantics are explicitly tested. Reconsider a library if these requirements materially expand |
| P04–P07 | `platform/resources.ts`, keyed `useResource`, domain key factories; shared reads, stable snapshots, background content retention, generation fences and bounded inactive memory |
| P08–P10 | Shared `useAction`, domain response updates/reconciliation, viewSync-to-resource bridge; no POST interceptor or parallel page-generation refresh machinery in migrated consumers |
| P11–P13 | Once-consumed bootstrap generations, session epochs/boundaries, opaque-cookie resets, shared resume/offline listeners and optional key-only same-origin messages; transient reads do not clear credentials |
| P14 | `ResourceLink`, same-URL navigation guard, native modifier/download/hash behavior and existing Geo document routing |
| P15–P17 | Provider context/profile/staff/offerings/tools use scoped resources; shared enabled/full catalog data; no child remount on reconciliation; complete tool/profile responses reused |
| P18–P20 | Version-safe operator catalog drafts, independent overview resources and cursor pages; customer join invalidates memberships without resetting discovery/map state |
| P21–P23 | Console file/video metadata, focus, audit, users, tokens, DNS, registry, notification, license/profile/metadata reads migrated. Host workflows retain returned status/drafts. Poll scheduling shared for Wi-Fi/AI and backup operation status; content, edits and per-row busy state retained |
| P24–P25 | Resource/hook/real-transport fixture tests, operator version/conflict and partial-failure tests, auth-bootstrap tests, existing customer/AI/provider tests. Local browser journeys checked provider offering/tools toggles, operator/customer brand surfaces, separate console palette and 390px mobile width. Offline/reconnect and races use deterministic tests; no real target or external messaging used |
| P26 | Exact pending count still follows its existing pagination; complete catalog replacement still loads every catalog cursor. No speculative backend summary/cache or SQL change. Large data and production latency profiling remain measurement work when growth warrants it |
| P27–P28 | Lifecycle author guide, DESIGN and route mapping updated; removed indirect staff remount, duplicated initial reads, obsolete manual collection state and overlapping job timer scheduling. Playback-cookie renewal remains a documented lease exception |
| P29 | Required commands: UI typecheck/tests/build, generated API check, diff whitespace check and root `make verify`. Final results belong in the task report; deployment scripts remain unchanged |

Request-count fixtures use a one-page catalog: enabling an offering is one POST
and one subsequent catalog GET, a tool toggle is one PATCH and zero subsequent
GETs, and staff mutation reconciles one staff/context read each. Warm navigation
does not repeat those reads within freshness. Catalog PUT reuses its response.
No numeric end-to-end speedup or payload/SQL reduction is asserted without a
controlled production-like benchmark. Cross-origin changes remain eventually
observed on stale navigation/focus/reconnect/manual recovery, as designed.
