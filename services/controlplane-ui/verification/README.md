# Browser verification

From the control-plane UI directory, bootstrap the two local npm installs:

```sh
npm ci
npm --prefix verification/browser ci
npm --prefix verification/browser exec -- playwright install chromium
npm run test:browser
```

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
primitives. The showcase is a development entry and is absent from the
production Vite inputs.

## Evidence

- The main suite covers the 360 × 800 variants, 390 × 844, 768 × 1024 and
  1440 × 900 captures, and 320px reflow. See `browser/results/` and
  `browser/playwright-report/` after a run. The `capture` script takes
  comparable customer, provider and operator route screenshots; set
  `UI_RESULTS_DIR=results-before` to keep a separate before run.
- Automated checks cover scoped navigation, retry, offline and reconnect,
  keyboard interaction, dialog focus restoration, overflow and scoped axe
  scans. Open the actual screenshots and check hierarchy, clipping,
  wrapping, contrast, targets, and sticky bars. Compare against the brief
  and include the defects corrected and remaining device checks.
- The commerce browser tests exercise Activity feedback, checkout review and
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
- Reference screenshots are small and platform-specific. The initial pair
  use Apple Silicon, macOS 27.2.1, and the lockfile's Playwright Chromium.
  Run
  `UI_COMPARE=1 npm run test:browser` on the baseline platform. Confirm
  actual/expected/diff before refreshing via the explicit Playwright
  `--update-snapshots` flag. Use the same browser, OS and font environment
  for comparison. Ordinary functional runs still capture on other platforms.
- The test harness blocks service workers for deterministic fixture traffic.
  Check installed-PWA, offline shell, touch and screen-reader behavior on a
  suitable local device separately. Report that coverage separately from
  Chromium viewports and automated accessibility checks.

Repository `make verify` continues to run the existing source, unit, and
contract checks. Run the browser suite after it exits. The build stage
reinstalls the UI dependencies that the Vite test server reads.
