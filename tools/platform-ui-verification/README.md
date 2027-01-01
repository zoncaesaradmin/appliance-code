# Platform UI integration verification

Build and launch the simulator using the [Zonapp Kit](https://github.com/zoncaesaradmin/zonapp-kit) instructions. The installed kit is available as `../zonapp-kit`; its source is in `../zonapp-kit-src`. The simulator uses the pinned public API and checks the standalone UI contract hash.

Run these private integration checks from the appliance-code checkout using the
workspace URLs printed by the kit launcher. For Bills, set
`ZONAPP_DATABASE_DSN_BILLS` to a disposable development PostgreSQL database
before starting the workspace.

## Verify

Install the browser dependencies before running these checks. Each check
installs the pinned platform contract toolchain for its duration. The scripts use the sibling `appliance-ui/verification/browser` by
default. Set `PLATFORM_SIMULATOR_BROWSER_DIR` to the browser package directory if
it is elsewhere. Set each URL to the `origin` from its freshly started workspace. For the Geo test, build the standalone UI with Vite’s `VITE_MAP_STYLE=offline` so the production Geo editor uses its built-in coordinate basemap. The test blocks requests outside the workspace origin. The other platform journeys also work with the standard standalone image.

```sh
npm ci --prefix ../appliance-ui/verification/browser
npm --prefix ../appliance-ui/verification/browser exec -- playwright install chromium
python3 scripts/run-api-contract-tools.py node tools/platform-ui-verification/verify-platform.mjs "$PLATFORM_URL"
python3 scripts/run-api-contract-tools.py node tools/platform-ui-verification/verify-workspace.mjs ui-only "$UI_ONLY_URL"
python3 scripts/run-api-contract-tools.py node tools/platform-ui-verification/verify-workspace.mjs app-only "$APP_ONLY_URL"
python3 scripts/run-api-contract-tools.py node tools/platform-ui-verification/verify-workspace.mjs integrated "$INTEGRATED_URL"
python3 scripts/run-api-contract-tools.py node tools/platform-ui-verification/verify-journey.mjs "$INTEGRATED_URL"
```

The platform check signs in through the real browser forms and exercises onboarding, both provider setup paths, operator review and catalog changes, and the Geo editor, registry and snapshots. It also verifies that a customer session cannot read Geo and that a Geo reader cannot write or open the operator dashboard. Set `SIMULATOR_SCREENSHOTS` to a local output directory to capture passing screens. It can run with both apps mounted or with the UI alone.

The UI-only check opens the native platform menu and provider day view without app containers. The app-only check signs in through the public API, books and moves a Water Can delivery, and issues a bill and records payment. The integrated checks cover Bills from the real office launcher and Water Can from Explore through checkout, reassignment, notification and cancellation. The checks also cover audience separation and validate successful auth and commerce exchanges against the platform OpenAPI.

The [UI separation plan](../../docs/platform-ui-separation-plan.md) covers signed release certification.
