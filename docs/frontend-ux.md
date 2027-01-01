# Zonited frontend UX

Use this guide with [DESIGN.md](https://github.com/zoncaesaradmin/appliance-ui/blob/main/DESIGN.md), the
[route and API inventory](ui-route-map.md), and the
[browser workflow](https://github.com/zoncaesaradmin/appliance-ui/blob/main/verification/README.md).

## Users and journeys

| Audience | Main job and route | Interaction priorities |
| --- | --- | --- |
| Resident on a phone | Sign in and start at `/app`. Customers with no active membership see Find a Zonity and can search nearby communities. Members open products and services in Explore at `/app/offerings` and follow orders in `/app/activity`. | Show current locality and useful actions without a tour. Use names people recognize. Keep a clear way back and show confirmed order status. |
| Provider staff in the field | Select the business, open Activity at `/provider/work`, inspect a request, and take an authorized action. | Keep business and status visible, provide large touch targets, and preserve filters and open context during a confirmed write or retry. |
| Provider manager | Use `/provider/menus`, Account → Products & services, Staff, and Zonities we serve to manage a business. | Keep management and fulfillment distinct. Show the owning business, read-only state and saved state. Reuse the workspace form and list patterns. |
| Zone operator at a desk | Start from `/operator`, review access requests, provider access, or the catalog. | Favor scan-friendly rows, visible scope, keyboard navigation and a clear review step for consequential actions. The appliance console serves a separate audience. |

Plan first for affordable Android phones, constrained networks, and users who
may be unfamiliar with the product. Use visible labels, plain action verbs,
and a single leading task per view. Locale-format money, numbers and dates.
Allow long names and labels to wrap at 320 CSS px. Test enlarged text and a
representative longer local-script string when reviewing a localized flow.
Icons and status color support the text. Keep a typed or browse path if a
future journey adds voice. Specify microphone consent, record, stop, review,
discard, upload error, and retry before adding that interaction.

Use **Explore** for member discovery and **Products & services** for headings
that name the collection. Use **Catalog** where operators manage availability.
`offering` and `offerings` are technical terms for routes, APIs, and code.

### Zonity pickers

Use tap targets and short Zonity names. When the task has a location, preserve
the search radius and load the closest matches first. **More Zonities** reveals
the next results in the same distance order. Show the distance when it helps
selection. Include previously configured coverage where it is still eligible.
For lists scoped to memberships or assignments, show the eligible Zonities by
name without asking for location. Operator directories can also offer an
optional name lookup for account-wide administration.

### Upcoming delivery slots

Use the Zonapp Kit’s Calendar tiles on customer menus and checkout. Menus
show the next slot and up to two later slots in chronological order. Checkout
shows the slot tied to the current quote. Highlight the next delivery and
its cutoff, and show the localized date and time without adding tap targets.
See the [Zonapp Kit guidance](https://github.com/zoncaesaradmin/zonapp-kit/blob/main/README.md#show-upcoming-deliveries-as-calendar-tiles).

### Dashboard advertisements

Show the selected Zonity’s advertisements below ongoing activity. Give
members with several Zonities a switcher on the dashboard. Keep services and
activity available while they choose. Show Sponsored only when the operator
marks the advertisement as sponsored. Use dots, swipe and a pause control for
multiple cards. An empty advertisement list leaves room for services.

In the operator workspace, open on the Ad library with a New advertisement
action and read-only cards showing the artwork and whether it can be placed.
Use a dialog for the title, customer destination, and image. In Zonity
placements, choose an owned Zonity, then add, reorder, hide or remove ads and
save that dashboard’s list. Only assigned, enabled ads with an image are visible
to members. A library deletion affects every Zonity and requires confirmation.
Show the latest saved list on request after a version conflict.

## States and boundaries

| Situation | Expected behavior |
| --- | --- |
| Initial load | Keep the shell and known scope stable. Announce loading and hide actions that require data. |
| Ready or empty | Label the authorized scope. An empty message requires a successful read. Give a useful next action where the user has one. |
| Read error | Show a local retry. Retain valid context and distinguish unavailable capability from an empty list. |
| Refresh or reconnect | Retain content when scope is still valid. Make stale data clear and prevent writes that require fresh state. Revalidate using the shared resource policy. |
| Scope or permission change | Clear the previous scoped view and its drafts when the identity changes. Re-resolve eligible data and controls. The server authorizes every read and write. |
| Write success or failure | Confirm success from the response, reconcile the affected resource, and preserve unanswered input. A failed follow-up fetch differs from an unconfirmed write. Avoid replaying ambiguous submissions. |

### Back and session recovery

Use the same history on phone and desktop. Keep the selected Zonity or business
in the address when users change it. An in-app Back link has an explicit parent
for direct entry and uses browser history when that parent is the previous page.
Revalidate active reads when the browser restores a document. A failed read
offers retry at the same address. A confirmed expired session returns to the
original local address after sign-in. Verify Back and Forward across scoped
routes as well as transitions between the app, mini-app documents, and Geo.

## Pilot briefs

**Explore.** A signed-in resident confirms locality and opens a product or
service. At 360 × 800, the locality and first row are visible above the
navigation. A confirmed order summary sits after the directory. The locality
link wraps and opens My Zonities. Pricing and fulfillment appear on detail
when backed by menu items. Verify navigation,
the browser Back path, retry, and isolation between two memberships. Include
an active order found on a later Activity page and a failed continuation.

Use [Urban Company’s home](https://uc-investor-reports.s3.ap-southeast-1.amazonaws.com/Urban_Company_Management_Presentation_August_2026.pdf#page=28)
for locality-first hierarchy, [Swiggy Café](https://yourstory.com/2024/09/swiggy-launches-cafe-for-15-min-snack-and-beverage-delivery)
for grouping a name with known fulfillment information, and
[Uber Eats tracking](https://baymard.com/ecommerce-design-examples/63-order-tracking-page)
for a compact status and next step. Use the Zonited palette, text and icons.

**Provider Activity.** A provider staff member sees the business and order status,
opens the row for instructions, and progresses an order if authorized.
The dashboard's Activity card opens all open orders for the business. A
shared commerce tile opens the same list filtered to that product or service.
Confirm the server update in place. Verify an update failure, a read-only
role, an empty queue, and switching to another business without stale orders
or controls from the previous one. Keep the existing status transitions and
server ordering.

### Feedback after actions

- **Show the result in the control.** While a switch saves, show its pending
  state. Once confirmed, the switch and related count show the outcome. Use
  `ActionFeedback` with `announceSuccessOnly` when the updated UI already
  confirms the save. [Apple feedback guidance](https://developer.apple.com/design/human-interface-guidelines/feedback) and [WCAG status messages](https://www.w3.org/WAI/WCAG22/Understanding/status-messages.html).
- **Keep routine confirmations brief.** Use `ActionFeedback` with
  `temporarySuccess` when a save would otherwise be easy to miss. It shows
  the confirmation for five seconds and leaves focus where it is. Keep
  receipts, payment references, and essential next actions in the workflow.
  [Android snackbar guidance](https://developer.android.com/develop/ui/compose/components/snackbar).
- **Keep recovery beside the problem.** Show what failed and the next action
  near the affected field, row, or section. Preserve input and keep the error
  available until recovery. If a confirmed save is followed by a failed read,
  retain the committed state and offer Retry for the affected section.
  [GOV.UK validation guidance](https://design-system.service.gov.uk/patterns/validation/).
- **Finish where the user expects.** Close a save-and-return dialog after the
  save is confirmed and return focus to its opener. Continue to a receipt or
  next screen when that is the expected result. Use a modal alert when the
  user needs to make a decision before continuing.
  [Apple alerts guidance](https://developer.apple.com/design/human-interface-guidelines/alerts).

Use these patterns in the Provider and Member workspaces and in Zonapps.
Keep resource failures beside the list, with one read retry. Keep write
failures beside the submit button or affected row, with the draft intact.
A confirmed write followed by a failed read should lead to a read retry
without asking the user to repeat the write.

### Commerce screen briefs

| Screen | First viewport and main action | Recovery and scope |
| --- | --- | --- |
| Customer Activity | A visible Activity heading and receipt rows that lead with the service and named status. Open a receipt for provider and item details, or leave feedback on a completed order. | Activity belongs to the signed-in account. Retry a failed read in place. Keep feedback input on a failed write and confirm it only after saving. |
| Customer cart | Put Back at the top of the cart. Show the selected locality and each provider’s items, quantity controls, total, and **Confirm order** on the same card. | Use the displayed locality-scoped quote. Refresh the cart after a price or availability conflict and require another confirmation. Suppress stale actions while refreshing and link confirmation to Activity. |
| Provider Menus | Show the selected business, eligible offering, item name, price, and a clear Add item action. Open a row to inspect variants or use its actions to edit. | Use the existing provider-scoped catalog and menu writes. Separate empty and failed reads. Keep draft content visible on a failed save. |
| Provider coverage | Show the selected business and configured radius. Expand a Zonity to see each product or service with its coverage switch on the same row. Indent Delivery schedule under Water Can and make it available when coverage is enabled. Keep existing coverage in the same distance-ordered list. | Use the existing coverage and nearby-Zonity reads. Switches and counts show confirmed values. Announce a successful toggle to assistive technology. Keep the opened Zonity available when retrying a write, and keep paging and settings accessible. |
| Water Can delivery day | Show windows for the selected date in time order. Provider admins turn windows off or on from their rows. Link to the weekly plan. | Turning off a window moves open orders to the next available window or marks them as waiting. Customers see a notice in Activity and Notifications and can cancel affected open orders. Show the confirmed state after a failed write. |

### Operator screen briefs

| Screen | First viewport and main action | Recovery and scope |
| --- | --- | --- |
| Overview | Operator staff see the pending request count and recent provider and offering names before secondary metrics. One clearly labeled action opens the request queue. Shortcuts lead to the provider network and platform offerings. | Read only the existing bounded operator overview. Show a clear retry when it fails, keep navigation usable, and distinguish a confirmed empty queue or unavailable provider count from zero. Mark retained results during a failed refresh. |
| Providers | Operator staff scan the provider network by name, type and active status. Open Zonity administrators, find an owned Zonity, and assign or transfer access with an active member's mobile number. The transfer dialog names the Zonity and states whose access will end. | Read provider and Zonity records from their existing operator APIs. Distinguish empty results from failed reads, offer retry, and retain the number after a failed write. A changed assignment requires a fresh review of the current status before submitting again. |
| Offering access requests | Operator staff scan provider, offering and status, then expand one request to read its reason and take an authorized decision. Previous decisions and request identifiers are available in the same disclosure. | Read the existing operator queue with opaque cursors. Keep the decision reason after a failed write, announce the outcome beside the request, and update the status in place. Use the latest confirmed version and server-authorized actions. |
| Offering catalog | Operator staff scan availability by provider type, change permitted switches and save the catalog together. Show saved availability alongside any pending change. | A failed read offers retry. Keep edits after a failed save. When newer versions arrive, show what is currently saved and let staff keep eligible edits against the latest catalog or discard them. |
| Operator users | Staff with user-read access scan usernames and status for the current operator account. Staff with create access open Add operator user and enter the new user's login details. | Use the existing operator-user list and create API. Distinguish empty and failed reads, retain the masked form after a rejected write, and confirm creation before refreshing the list. A refresh failure after creation offers a list retry. |
| Outreach | Staff with outreach permission enter customer phone numbers, optionally select the configured WhatsApp channel by ID, and confirm opt-in. Send onboarding and review one outcome per recipient. | Use the existing audited, single-recipient API. Flag invalid input before sending, process duplicate numbers once, and distinguish channel acceptance, eligibility skips and errors. Keep results visible and offer an explicit retry for confirmed rejections. Mark an uncertain response as unconfirmed. |

## Workflow for the next screen

**Geo Zone Editor.** Operator staff work with the microzones visible to their
Geo session. The map fills the first viewport, with Zones, Snapshots, and Full
registry in the top toolbar. The map editing toolbar groups New zone, Draw,
Edit vertices, and Clear. The Zones panel offers Current location beside manual coordinate
navigation. Draw and finish a boundary on the map, then enter its details and
save in a desktop side panel or a mobile bottom sheet. The
existing Geo list and save endpoints own visibility, write access, and
revisions. Verify empty and failed reads, unfinished boundaries, save
recovery, and reopening a saved zone. Closing a panel keeps the draft.

Before editing, write the actor and scope, one success task, first-viewport
order, real data owners, and applicable states. Link any reference with the
specific pattern it informs and turn the brief into a small set of checkable
outcomes. For a small fix, point to the existing brief or rule. Pick existing
components in the dev showcase, render with fixtures, and inspect the changed
view before proposing a new shared variant.

When the same defect repeats, fix its shared owner and verify the affected
consumers. Record what visual or functional evidence was inspected and what
still requires a device or user check. Validate new journeys on a budget
Android device when available, including touch, system Back, larger text and
TalkBack. Observe whether a representative resident or provider can finish
the flow without coaching.

## Foundation audit and tool decisions

- Source inventory found React, TypeScript, Vite, Tailwind and workspace CSS,
  separate role shells, shared navigation and feedback, and Vitest/jsdom
  tests. The packaged PWA uses a static shell service worker. Production
  acceptance for installability and the offline shell is a separate check.
- Before captures at 360px and 1440px exposed missing locality on Offerings,
  competing card borders, stacked narrow Work filters, and fulfillment notes
  ahead of the actionable order status. The operator catalog capture showed
  the existing desktop navigation and nested panels. Follow-up captures
  showed the active catalog tab clipped at 360px. The operator navigation
  now wraps and the two offering pages start with task titles and compact rows.
- Use existing React components, Tailwind/CSS custom properties and the
  Zonited SVG icon set. A second component system such as shadcn/ui or a
  second icon set such as Lucide would overlap current primitives. Revisit
  them for a specific missing behavior, or Storybook when the dev showcase
  can no longer cover the state inventory efficiently.
- Browser tests use Playwright and a scoped axe audit. Keep them opt-in for
  frontend review. Test dependencies and synthetic API responses live outside
  the runtime npm dependency tree and Vite production entry points.
