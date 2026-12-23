# UI resource lifecycle

The UI refreshes API resources, keeping the surrounding route mounted. A card,
list and summary that share a resource key also share its data and in-flight GET.
This is an application UI mechanism; it adds no backend endpoints, deployment
stages, database storage or installation dependencies.

## Ownership and usage

`src/platform/resources.ts` owns the bounded memory cache and read lifecycle.
`ResourceBoundary` owns one cache per authenticated audience/session. Provider
selection and filters belong in domain keys. API origins are fixed by the running
UI client; a different origin runs a separate UI/cache. Never put credentials in
keys or persist resource data in browser storage. Provider/customer cookie identity
changes explicitly replace their shell scope; console/operator scopes use the
existing bearer identity and session generation. Token rotation retains identity.

Use the domain API adapter, not another domain's persistence or all-purpose client:

```tsx
const tools = useResource(
  (signal) => providerClient.listProviderTools(providerID, signal),
  { key: providerResources.tools(providerID) }
);
const action = useAction();
// A complete response needs no additional GET. Update against the latest list,
// rather than a list captured before another independent row was saved.
void action.run(
  () => providerClient.setProviderTool(providerID, toolID, body),
  (saved) => tools.update((items) => items.map((item) =>
    item.tool_id === saved.tool_id ? saved : item)),
  "Tool saved.", tools.retry, toolID
);
```

Choose the completion policy explicitly:

- `setData` / `update`: use a complete authoritative response; no local GET.
  Both fence older reads and notify same-origin peers through key invalidation.
- `reconcile`: after a write that changes a composed view, invalidate its key and
  await the active read. Peers receive invalidation; inactive views stay lazy.
- `retry`: explicit local read recovery; bypass freshness, without broadcasting a
  new change to other tabs.
- `revalidate`: read only if stale; suitable for existing operation pollers.
- `cache.invalidate([family])`: reconcile several declared related resources.
  Use `false` for the refetch argument when only marking inactive/filter projections
  stale. Do not invalidate an audience or the entire UI for an ordinary row change.

Return the reconciliation promise from the success callback. `useAction` keeps the
affected action busy until it settles, prevents rapid duplicate submissions in that
action, and separates a saved write from a failed follow-up read. Other rows can
proceed independently using their own operation keys. Completion still reconciles
the original cache after navigation, but never after that session is disposed.
Server versions, permissions and idempotency remain authoritative across clients.

Keep drafts in local component state. Do not copy every new server snapshot over
dirty fields. Versioned operator catalog edits retain their baseline versions until
the user explicitly resolves a conflict; updates never silently attach old edits
to a newer version. A complete identity change remounts the scope and clears drafts.

## Read budgets and recovery

| Resource | Policy |
| --- | --- |
| Ordinary lists, context, tools and offerings | 30 seconds stale time |
| Request queue, audit, health/runtime | 15 seconds where configured |
| Packaged version | 5 minutes |
| AI discovery / running backup status | 3 seconds while existing operation polling needs it |
| Read deadline | 15 seconds; recursive files/videos metadata collection: 60 seconds |
| Shared read concurrency | At most four per scope; required reconciliation has queue priority |
| Inactive retention | Five minutes, at most 100 entries; root arrays/request pages over 1,000 rows are discarded when inactive pruning runs |

Expiry makes data stale; it does not start a polling timer. Focus, visibility and
reconnect share one listener set. Only active, visible, stale resources refresh;
background event bursts are throttled to ten seconds per key. Keep an existing
read error through passive revalidation so a Retry control remains available
while the window regains focus. If a tap on Retry overlaps that read, attach
focus recovery to the active read. Offline cards retain
their data with an explicit warning; reconnect allows one catch-up read. No write
is queued or replayed. Read errors have no automatic retry loop. Validation errors
do not cause reads; shared actions reconcile known conflict, permission loss or
uncertain network outcomes once when their domain supplies an error callback.
401 expires the current audience. An old session's late 401 cannot clear a new one.

Each loader must pass its `AbortSignal` to the API adapter, including every cursor
or recursive directory read. Unsubscribing one consumer does not cancel another's
read. Final detachment cancels it; generation fences reject obsolete results even
when a server cannot stop work immediately. Binary downloads, uploads and accepted
server jobs retain their separate existing contracts and deadlines.

Same-origin BroadcastChannel messages contain resource keys only, never response
data or credentials. Hidden peers just mark data stale. Other origins/devices and
external API clients are observed at the next stale navigation, focus, reconnect
or explicit retry. This is not a cross-origin push channel. The service worker
continues excluding API, version and health responses from its static asset cache.

## Mutation and timer inventory

Paths identify existing API families; exact route/method contracts remain in
[UI/API routes](ui-route-map.md) and the OpenAPI bundle.

| UI owner / API family | Completion policy |
| --- | --- |
| Provider profile POST/PATCH `/api/provider/v1/provider/providers` | Create: resolve context once; edit: patch returned profile into context; no offering/tool reads |
| Provider users POST `.../providers/{id}/users` | Reconcile staff and context, including self-demotion; retain children |
| Provider offering request POST / participation PATCH | One composed `operator-offerings` collection shared by Offerings and Dashboard. Auto-approved participation needs no extra enable write. |
| Provider menu product POST `.../menu-products` | Save the item and all variants transactionally. Reconcile the returned variants in the selected offering menu. Create retries reuse the same creation identifier. |
| Provider tool PATCH `.../providers/{id}/tools/{tool}` | Patch returned tool; zero follow-up GET |
| Operator offering catalog PUT `/api/v1/operator/offerings` | Replace returned complete catalog/version; zero follow-up GET |
| Operator offering request review POST | Replace returned request on the unfiltered current page; mark other request filters/counts stale; no history scan |
| Operator user POST `/api/v1/operators` | Reconcile user list once |
| Console user POST `/api/v1/users` | Append complete returned user |
| Customer join POST `/api/app/v1/onboarding/join` | Invalidate memberships once, even after discovery unmount; preserve current map/search state |
| File/video upload/delete | Reconcile respective metadata collection; preserve other cards/player; no binary refetch |
| Focus PUT `/api/v1/focus-content` | Invalidate focus only |
| Token POST/DELETE `/api/v1/tokens` | Create: read metadata list; revoke: remove returned identifier locally. The one-time token secret remains page-local |
| Password, OTP, login, refresh, logout | Existing auth handling and explicit identity reset; no blanket resource invalidation |
| DNS PUT/DELETE `/api/v1/dns/records` | One DNS collection reconciliation |
| Registry grant POST/DELETE `/api/v1/registry/grants` | Append/remove authoritative grant; repository/tag browsing independent |
| Notification acknowledge POST | Remove confirmed notification; no follow-up GET |
| Base entitlement POST / license PUT | Use returned licensing state; explicit setup/alerts/bootstrap effects |
| Profile validate/activate POST | Validate: local result only. Activate: invalidate profiles/setup/licensing and request bootstrap once |
| Metadata validate/install/rollback | Validate: local result only. Install/rollback: returned metadata state plus profiles/setup/licensing/alerts/bootstrap effects |
| Host Wi-Fi enable/apply, AP apply, mDNS apply | Existing returned host state and draft semantics; Wi-Fi connects poll only while connecting, with existing 75-second timeout |
| Inference import/load/delete | Accepted operation state and affected runtime/models/nodes/catalog; terminal operation refresh; identity stays cached |
| Configuration backup/export/restore | Save refreshes the verified backup inventory. Export downloads a portable file. Restore previews the selected source, then refreshes the affected DNS and profile resources and the shell bootstrap state. |
| System backup/restore POST | Returned operation card, GET `/api/v1/system-backups/{id}` every three seconds only while running; stop on terminal/error |
| Outreach POST, AI workspace launch, video playback-session POST | Delivery result or launch/session side effect only; no unrelated collection refresh |

`pollVisible` schedules Wi-Fi/AI/backup reads without overlapping work and pauses
hidden/offline polling. Operation owners retain their cadence and terminal states.
AI initial empty inventory retries are bounded to five; normal status reads use
the existing 30-second cadence, while pending discovery uses three seconds.
The video player's playback-cookie renewal timer deliberately stays independent:
it maintains a streaming authorization lease, including background playback, and
does not reload the library or media. Poster timeout, copy feedback and object-URL
cleanup timers perform no resource polling. Geo retains its separate document and
editor lifecycle; shared links preserve that navigation boundary.

## Evidence and extension rules

The deterministic fixture journeys assert one offering write plus one composed
read, zero post-toggle tool GETs, shared warm navigation, explicit staff/context
reads, version-safe catalog editing, independent dashboard failure recovery, and
terminal operation polling. Deferred reads test mutation fences, invalidation
during reads, navigation/session replacement, errors, bounded concurrency and
eviction. Real transport tests check that cancellation reaches console fetches.
See `platform/*.test.*`, `workspaces/operator/refresh.test.tsx`,
`app/App.refresh.test.tsx` and `pages/BackupRestorePage.test.tsx`.

The operator overview uses one authenticated summary read with exact counts and
at most five recent pending requests. The owner performs two fixed SQL reads in
one read-only snapshot and at most one internal provider-count request. A missing
provider count is shown as unavailable, never as zero. Catalog replacement still
needs the complete small catalog. This bounds network payload and request counts;
no production latency improvement is claimed from local fixture counts alone.

For each future offering module, define keys and mutation effects alongside its
domain adapter, declare the smallest sufficient reads and response updates, and
add request-count/race tests. Share the coordinator rather than creating a new
global event bus. Keep module data behind its API and audience authorization.
