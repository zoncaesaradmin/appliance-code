# Platform API Simulator

The simulator provides a local platform API and a same-origin gateway for the standalone UI and Zonapps. The UI and app containers serve their real screens. The gateway handles simulated sessions, routes app-owned operations to their containers, and answers the platform operations covered by the scenario.

The simulator includes these local journeys:

- **Customer onboarding.** Sign in with a new fixture phone, discover nearby Geo zones, join as a Resident and return to the Dashboard on reload.
- **Provider setup.** Create and edit an external Service Provider profile. A Resident can also enroll the same phone as a Zonity Admin and open the office workspace, including its empty unit directory. The work types are exclusive.
- **Operator workspace.** Sign in with a password, read the overview and provider directory, approve or reject a seeded access request, and save a versioned offering catalog change. Newly created providers appear in the directory.
- **Geo workspace.** Draw, save, edit, search and reopen polygon boundaries. Export, load and delete local Geo snapshots. The read-only persona can see saved boundaries. Customer discovery uses the same zone records.
- **Water Can and Bills.** The existing commerce journey covers menu, cart, checkout, provider day view, rescheduling and cancellation. Bills uses the app container, its SQLite store, and the simulated office assignment and roster. Direct Payments fixtures cover receiving options, customer evidence, provider-recorded receipts and the replayable Bills/Water Can effects. The fixture QR is a placeholder and payment destinations are synthetic; the real QR, matching and authorization behavior is exercised by platform integration tests.

All simulator state is synthetic and scoped to the workspace. Geo metrics use local approximations and snapshots stay in memory. Real message delivery, storage, and other appliance services are outside the simulation. Uncovered API operations return HTTP 501 and log the operation. Use a disposable signed appliance to certify the release. Run trusted development images in the local pod, which shares a network namespace.

## Build

Use local Podman and Node.js 22 or newer. Set the platform revision to the checkout whose public OpenAPI contract is used by the standalone UI. If you have an image built from `appliance-ui`, its labels record both values. Install images locally for the same architecture as your Podman machine.

```sh
PLATFORM_REVISION="$(git rev-parse HEAD)"
PLATFORM_CONTRACT="$(shasum -a 256 docs/openapi/public/api-contract-v1.json | cut -d ' ' -f1)"
SIMULATOR_IMAGE=localhost/platform-api-simulator:workspace

podman build --no-cache --pull=never --network=none \
  --build-arg NODE_IMAGE=docker.io/library/node:22-alpine \
  --build-arg PLATFORM_REVISION="$PLATFORM_REVISION" \
  --build-arg PLATFORM_CONTRACT_SHA256="$PLATFORM_CONTRACT" \
  -t "$SIMULATOR_IMAGE" tools/platform-api-simulator
```

## Run

Run the launcher from the root of `appliance-code`, or use the same `workspace.mjs` from the packaged Zonapp kit. The launcher requires a local simulator image, takes an optional UI image, and accepts any number of app image and OpenAPI pairs.

```sh
kit=mini-apps/kit/workspace.mjs

# Standalone UI and simulator.
node "$kit" --simulator "$SIMULATOR_IMAGE" --ui "$UI_IMAGE"

# Standalone UI, simulator, and both app containers.
node "$kit" --simulator "$SIMULATOR_IMAGE" --ui "$UI_IMAGE" \
  --app "$WATER_CAN_IMAGE" ../zonapp-water-can/openapi.json \
  --app "$BILLS_IMAGE" ../zonapp-bills/openapi.json

# Both app containers and simulator, with no standalone UI.
node "$kit" --simulator "$SIMULATOR_IMAGE" \
  --app "$WATER_CAN_IMAGE" ../zonapp-water-can/openapi.json \
  --app "$BILLS_IMAGE" ../zonapp-bills/openapi.json
```

Each invocation prints the loopback `origin`, pod name, revision pins and resolved local image IDs. Only the simulator gateway has a host port. The launcher checks app readiness, checks the UI's platform pin and hashes its served contract. Run `podman pod rm -f POD_NAME` with the reported pod name to end the workspace and discard its data.

Use the regular customer or provider sign-in page, or call the same public OTP APIs. The simulator accepts the fixture code `123456`.

| Persona | Phone | Workspace |
| --- | --- | --- |
| Customer | `+12025550101` | `/app/offerings` |
| Water Can provider | `+12025550102` | `/provider/work` |
| Zonity office admin | `+12025550103` | `/provider/office` |
| New customer | `+12025550104` | `/app/login` |
| New Service Provider | `+12025550105` | `/provider/login` |
| New Zonity Admin Team candidate | `+12025550104` | `/provider/login` after joining Cedar Grove as a Resident |

Select the US country code for these fixture numbers. Set browser geolocation near `12.9716, 77.5946` for Cedar Grove. Use `sim-operator` at `/operator/login` and `sim-geo-reader` at `/geo/login`. The local fixture password is `zon-simulator-only`.

Use separate browser contexts for the two provider personas, which share a session audience. `GET /_pilot` shows the simulated delivery day and mounted components. The shortcuts under `/_pilot/session/` are available for browser debugging. `POST /_pilot/reset` resets the platform Water Can state. Append `?scenario=no-slot` to start with both windows off. Start a fresh pod to reset onboarding, operator, Geo, and Bills state.

## Verify

Install the platform contract toolchain and the browser dependencies before running
these checks. The scripts use the sibling `appliance-ui/verification/browser` by
default. Set `PLATFORM_SIMULATOR_BROWSER_DIR` to the browser package directory if
it is elsewhere. Set each URL to the `origin` from its freshly started workspace. For the Geo test, build the standalone UI with Vite’s `VITE_MAP_STYLE=offline` so the production Geo editor uses its built-in coordinate basemap. The test blocks requests outside the workspace origin. The other platform journeys also work with the standard standalone image.

```sh
npm ci --prefix scripts/api-contract
npm ci --prefix ../appliance-ui/verification/browser
npm --prefix ../appliance-ui/verification/browser exec -- playwright install chromium
node tools/platform-api-simulator/verify-platform.mjs "$PLATFORM_URL"
node tools/platform-api-simulator/verify-workspace.mjs ui-only "$UI_ONLY_URL"
node tools/platform-api-simulator/verify-workspace.mjs app-only "$APP_ONLY_URL"
node tools/platform-api-simulator/verify-workspace.mjs integrated "$INTEGRATED_URL"
node tools/platform-api-simulator/verify-journey.mjs "$INTEGRATED_URL"
```

The platform check signs in through the real browser forms and exercises onboarding, both provider setup paths, operator review and catalog changes, and the Geo editor, registry and snapshots. It also verifies that a customer session cannot read Geo and that a Geo reader cannot write or open the operator dashboard. Set `SIMULATOR_SCREENSHOTS` to a local output directory to capture passing screens. It can run with both apps mounted or with the UI alone.

The UI-only check opens the native platform menu and provider day view without app containers. The app-only check signs in through the public API, books and moves a Water Can delivery, and issues a bill and records payment. The integrated checks cover Bills from the real office launcher and Water Can from Explore through checkout, reassignment, notification and cancellation. The checks also cover audience separation and validate successful auth and commerce exchanges against the platform OpenAPI.

The [UI separation plan](../../docs/platform-ui-separation-plan.md) covers signed release certification.
