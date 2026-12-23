# Browser verification

Run the complete browser check from the `appliance-code` root:

```sh
make verify-ui-browser
```

The target installs both locked dependency sets and the matching Chromium
revision, then runs the suite. A Linux runner also needs Chromium's system
libraries. After setup, `npm run test:browser` in `services/controlplane-ui`
reruns the suite without reinstalling dependencies.

Playwright starts a loopback Vite mock server on port 5187, exercises the
normal SPA routes with per-test API fixtures, and blocks external requests.
The tests fail on unexpected endpoints and uncaught page errors. Use the same
zone-scoped and provider-scoped payloads as the production clients, including
missing optional fields, without using real accounts or appliance hosts.
The separate browser lockfile avoids changing the signed build's web
dependencies. Browser installation is a developer or CI setup step.

Run a narrow check with
`npm --prefix verification/browser test -- --grep "provider retry"`.
In an interactive local terminal, add `--ui` or `--headed` to inspect a run.
Use `npm run dev:mock` and open `/ui-showcase/` to inspect the reusable
primitives at phone and desktop widths. Open **Read recovery** or **Write
recovery** for interactive examples of failed reads, reconnecting, keeping a
draft, reviewing a changed version, and retrying a read after a confirmed
save. The showcase is a development entry outside the production Vite inputs.

## Evidence

### Screen-reader recovery pass

Run the same journey on Customer Activity, Provider Activity and Operator Users
with VoiceOver and TalkBack. Start at the main landmark, navigate to Retry,
activate it with the reader, and exercise these states in one pass:

- Initial read failure, pending retry, repeated failure, and eventual success
  with an empty result or restored content. Record what the reader announces.
- A retry activated as the app comes to the foreground. Check that the existing
  read is used and that the control stays in place during the request.
- A successful read when the user stays on Retry, and one after the user has
  moved on. Check the focus target and the next gesture or Tab stop.
- A save that succeeds before its follow-up read fails. Check that the saved
  result stays clear while the reader announces the recovery action.

Record the platform, reader version and browser or WebView. Capture speech
output or the reader's own captions separately from the accessibility tree.
The automated counterpart is `npm run test:browser -- feedback.e2e.ts`.

Run the focused keyboard and contrast checks with
`npm run test:browser -- accessibility.e2e.ts`. At 320px and 1440px, this
checks keyboard bypass, route and history focus, cart updates, provider row
menus and editor focus, and operator form labels. The checks use rendered
styles for representative field and focus contrast and axe for selected views.
Use a device and screen reader to verify announcements and touch exploration.

- The main suite covers the 360 × 800 variants, 390 × 844, 768 × 1024 and
  1440 × 900 captures, and 320px reflow. See `browser/results/` and
  `browser/playwright-report/` after a run. The `capture` script takes
  comparable customer, provider and operator route screenshots; set
  `UI_RESULTS_DIR=results-before` to keep a separate before run.
  To keep both artifacts for a run, pair it with
  `PLAYWRIGHT_HTML_OUTPUT_DIR=playwright-report-before`.
- Automated checks cover scoped navigation, retry, offline and reconnect,
  keyboard interaction, dialog focus restoration, overflow and scoped axe
  scans. Open the actual screenshots and check hierarchy, clipping,
  wrapping, contrast, targets, and sticky bars. Compare against the brief
  and include the defects corrected and remaining device checks.
- Button checks verify measured touch targets and wrapping in customer
  dialogs and quantity steppers, provider row menus, and operator assignment
  actions at 320px. They exercise keyboard focus, dismissing controls and
  restoring focus, and capture representative phone and desktop states.
- Form checks exercise native selects and labeled checkboxes, keyboard
  switches, disabled and read-only states, and inline validation across the
  three workspaces. They verify field sizing at narrow widths and retain
  captures for representative customer, provider and operator forms.
- Record checks cover the wrapped customer membership table with native
  headers, visible provider access statuses, and semantic operator review
  badges. Captures cover 320px and desktop layouts. Order, catalog, and
  outreach checks continue to exercise status changes during writes.
- The commerce browser tests exercise Activity feedback, direct cart confirmation and
  quote recovery, menu item creation, and coverage toggles against the same
  local fixture server. Checkout verifies both a new key for a changed quote
  and reuse of the same key for an explicit retry of the same order intent.
  Activity, Menus and coverage exercise failures during the refresh after a
  write. Menus also checks that a concurrent edit requires reopening the item.
  The four screens have phone and desktop captures and a 320px reflow check.
- The operator browser tests cover keyboard expansion, approval and rejection,
  read-only history, cursor navigation, and retry after a failed review with
  the reason retained. Catalog tests cover failed-read retry, draft discard,
  permission-limited availability, stale-version recovery, and a complete
  versioned save across both provider types. Both routes have phone, tablet and
  desktop captures and accessibility and reflow checks at 320px.
- Provider network tests cover read retry, paged Zonity search, empty results,
  mobile number validation, membership rejection, assignment, and explicit
  transfer after a revision conflict. They check keyboard focus and run with
  synthetic operator records on phone, tablet and desktop viewports.
- Overview tests cover an unavailable read, retry, a confirmed empty queue,
  and unavailable provider counts. They follow the request queue and both
  shortcuts, exercise browser Back, and inspect phone, tablet and desktop
  renders with accessibility and reflow checks at narrow widths.
- Operator Users tests cover list retry, a confirmed empty list, read-only
  access, duplicate-username recovery, creation, and list retry after a
  confirmed create. They check keyboard focus and capture the flow on phone,
  tablet and desktop viewports.
- Operator Outreach tests use synthetic numbers and intercepted channel
  responses. They cover navigation, validation, consent, duplicate numbers,
  acceptance, eligibility skips, unconfirmed results and retry after correcting
  a rejected channel selection. Captures cover phone, tablet and desktop.
- Navigation tests cover the three workspace bars and account disclosures at
  320px and 1440px, including exact and parent active states, browser history,
  keyboard focus and Escape, wrapped operator links, and current account
  destinations. A short viewport checks keyboard access to the last option.
- Dialog journeys cover the customer Zonity picker, provider item deletion and
  operator administrator transfer at 320px and 1440px. They check initial
  focus, keyboard and pointer dismissal, focus return, and shared action
  sizing. Deletion covers pending, retry, and focus after row removal. A short
  viewport checks that a long list scrolls while the picker actions stay in
  view. Provider network journeys also check transfer revision-conflict recovery.
- Feedback journeys hold the first read and retry in Chromium so they can
  inspect loading, failed reads and confirmed empty states for each audience at
  320px and 1440px. They check that keyboard focus stays on Retry while pending
  and that pressing it again sends one request. Write journeys cover rejected
  changes, retained input, confirmed saves, and recovery from a failed refresh.
- Page layout journeys check shared headings, section gaps, gutters, and
  content widths at 320px and 1440px. They cover discovery and service details,
  provider Menus and Profile, and operator Overview and Account.
- Reference screenshots cover customer Offerings and checkout, provider Activity
  and Menus, operator requests, the three mobile dialogs, representative
  feedback states, and the recovery showcase. They use Apple Silicon,
  macOS 27.2.1, and the lockfile's Playwright
  Chromium. Run
  `UI_COMPARE=1 make verify-ui-browser` at the repo root on the baseline
  platform. On other platforms use `make verify-ui-browser` for interaction,
  accessibility, layout and captures. Keep the report and results directories
  as artifacts for review, including traces and image diffs on failure.
  Inspect actual/expected/diff before explicitly updating the intended
  references from the UI directory, for example
  `UI_COMPARE=1 npm run test:browser -- --grep "showcase" --update-snapshots`.
- The test harness blocks service workers for deterministic fixture traffic.
  Check installed-PWA, offline shell, touch and screen-reader behavior on a
  suitable local device separately. Report that coverage separately from
  Chromium viewports and automated accessibility checks.

Repository `make verify` continues to run the existing source, unit, and
contract checks. Run `make verify-ui-browser` after it exits. Both commands
can reinstall the UI dependencies that the Vite test server reads.
