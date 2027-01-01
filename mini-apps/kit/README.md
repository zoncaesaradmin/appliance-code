# Build a standalone Zonapp

A Zonapp is a mini-app built for the Zonited platform.

Start with `zonapp-kit-v1.tar.gz` from the Zon maintainers and an empty app
directory. You can build and test here with your regular app toolchain, without
checking out the appliance repositories or building an appliance image. This
walkthrough uses Node.js 22 or newer for the kit tools, Bash, Make, and Go 1.22
or newer for Example mini-app. It also uses `tar`, `curl`, and Podman with a running Linux engine.
Use any app toolchain that produces a compatible Linux image.

Before preparing a release submission, agree on a unique app ID and a UID in
the 12000–12999 range with the maintainers. Also confirm which appliance
architecture they are building for, `amd64` or `arm64`.

## 1. Put the kit and app in the workspace

Set `ZON_WS` to the absolute path where you keep your app checkout. If you
downloaded the archive and checksum, run this from the download directory.
Platform developers can use the kit already staged under the same workspace.

```sh
export ZON_WS="$HOME/ws"
shasum -a 256 -c zonapp-kit-v1.tar.gz.sha256 &&
  mkdir -p "$ZON_WS/zonapp-kit" &&
  tar -xzf zonapp-kit-v1.tar.gz -C "$ZON_WS/zonapp-kit" --strip-components=1
```

Open your existing app checkout under `ZON_WS`. To start with the example
app code, copy the kit's starter into a new app directory.

```sh
mkdir "$ZON_WS/example-mini-app" &&
  cp -R "$ZON_WS/zonapp-kit/starter/." "$ZON_WS/example-mini-app/" &&
  cd "$ZON_WS/example-mini-app"
```

The build and handoff command is in [step 3](#3-build-the-image-and-hand-it-off).

The starter uses the customer audience, the ID `example-mini-app` and UID
`12001`. The validator prints the UI prefix `/app/mini-apps/example-mini-app/`
and the API prefix `/api/customer/v1/applications/example-mini-app/`. For a
provider app, use the provider audience, the UI path
`/provider/mini-apps/<id>/`, and the API prefix
`/api/provider/v1/applications/<id>/`. Use the corresponding audience's cookie
security scheme in OpenAPI (`__Host-app_session` for customer,
`__Host-provider_session` for provider). Define at least one callable operation
for each declared audience.

Use `info.title` and `info.version` for your app's title and release version.
The `x-application` extension holds `apiVersion`, `id`, `audiences`, and
`runAsUser`. When adopting the example for your own app, update the ID in the
extension, API paths, implementation, and image tag together. To inspect the
derived manifest, run `node "$ZON_WS/zonapp-kit/kit.mjs" manifest openapi.json`.

## 2. Run the app with the Platform API Simulator

Ask the Zon maintainers for a local simulator image for your platform contract.
The standalone platform UI image is optional. Use the same launcher with a
single app, several apps, or the platform UI alone. The launcher accepts local
images and each app's OpenAPI file and prints a loopback workspace origin.

```sh
node "$ZON_WS/zonapp-kit/workspace.mjs" --simulator "$SIMULATOR_IMAGE" \
  --app "$APP_IMAGE" openapi.json
```

Add `--ui "$UI_IMAGE"` to open the full platform shell alongside your app.
Both the platform shell and your app use the same gateway origin. The app owns
its HTML and API. Shared platform UI assets used by the starter ship with the
app through the SDK. The gateway serves the simulator's platform APIs and
forwards app API calls to the app container. A missing operation returns
HTTP 501. A PostgreSQL app requires a dedicated development database reachable
from Podman. Set `ZONAPP_DATABASE_DSN_<APP_ID>` with the app ID uppercased
and hyphens replaced by underscores, such as `ZONAPP_DATABASE_DSN_BILLS`.

The starter is a sample UI implementation. Sign in as the synthetic customer
at `/app/login` with `+12025550101` and code `123456` when the standalone UI
is mounted. In app-only mode, start and verify the same OTP challenge directly
through the API. The example uses a cookie jar and the workspace's reported
origin. It requires Node.js and curl.

```sh
origin="$WORKSPACE_URL"
cookies="$(mktemp)"
challenge="$(curl -fsS -H "Origin: $origin" -H 'Content-Type: application/json' \
  -d '{"phone":"+12025550101"}' "$origin/api/app/v1/auth/otp/challenges" | \
  node -pe 'JSON.parse(require("node:fs").readFileSync(0)).challenge_id')"
curl -fsS -c "$cookies" -H "Origin: $origin" -H 'Content-Type: application/json' \
  -d "{\"challenge_id\":\"$challenge\",\"code\":\"123456\"}" "$origin/api/app/v1/auth/otp/verify"
curl -fsS -b "$cookies" "$origin/api/customer/v1/applications/example-mini-app/note"
```

In a browser you can use `/_pilot/session/customer` and then open
`/app/mini-apps/example-mini-app/`. Select **My note** to see a real app API
response after the sample UI checks the platform session. The direct sign-in
shortcut in app-only mode may land on an unmounted dashboard. The browser
still has the session cookie when you open the example app.

The released kit includes the shared workspace header and UI assets, Go SDK,
image tools, a starter app with source, a workspace launcher, and the public
OpenAPI slice exercised by these workflows. The simulator and standalone UI
are separate, version-matched images. The fixture gateway below is for quick,
isolated app work. Use the integrated workspace for changes involving the
shell, platform APIs, or multiple apps. Signed appliance verification remains
part of the platform release process.

### Preview a single app with the fixture gateway

The included [`main.go`](starter/main.go) serves a public UI shell and a
read-only note. The note response includes the authenticated caller's account
so you can check which fixture reached the app. The Go helpers are compiled
into the same app binary.

From inside `example-mini-app`, start the app and gateway together.

```sh
make preview
```

Open the customer URL printed by the command. Preview waits for the app to
be ready and stops it when you press Ctrl+C. Both listeners use loopback and
available ports. Set `ZONAPP_PREVIEW_PORT=8082` for a stable browser URL. For
PostgreSQL apps, set `ZONAPP_DATABASE_DSN` to a dedicated development database.
A stable browser URL also preserves
browser storage for apps such as Water Can.

For separate app and gateway processes, start the app in one terminal.

```sh
ZONAPP_LISTEN_ADDR=127.0.0.1:8081 make run
```

Start the fixture gateway in a second terminal from inside `example-mini-app`
with the same `ZON_WS`.

```sh
node "$ZON_WS/zonapp-kit/kit.mjs" run openapi.json 8081 8080
```

The gateway serves the app at `http://127.0.0.1:8080`. Test through that
address so the gateway authenticates the fixture session and forwards the
derived application identity headers. Keep the app's listener private. In a
real app, apply business authorization to each operation and scope owned data
to the authenticated account and user or an explicitly verified business grant.

Use these checks from a third terminal. The gateway requires the exact
same-origin `Origin` header for writes, including fixture sign-in.

```sh
origin=http://127.0.0.1:8080
note_url="$origin/api/customer/v1/applications/example-mini-app/note"
cookies="$(mktemp -d)"

curl -fsS http://127.0.0.1:8081/health/live
curl -fsS http://127.0.0.1:8081/health/ready
curl -fsS "$origin/app/mini-apps/example-mini-app/"
curl -sS -o /dev/null -w '%{http_code}\n' "$note_url" # 401

curl -fsS -c "$cookies/customer" -X POST -H "Origin: $origin" \
  "$origin/_zon/fixture-session/customer"
curl -fsS -b "$cookies/customer" "$origin/api/app/v1/auth/session"
printf '\n'
# {"authenticated":true}
curl -fsS -b "$cookies/customer" -H 'X-Appliance-Operator-Account-ID: forged' "$note_url"
# The response still contains "account":"fixture-a".

curl -fsS -c "$cookies/other" -X POST -H "Origin: $origin" \
  "$origin/_zon/fixture-session/customer-other-account"
curl -fsS -b "$cookies/other" "$note_url"
# The response contains "account":"fixture-b" for the same synthetic user ID.

curl -fsS -c "$cookies/provider" -X POST -H "Origin: $origin" \
  "$origin/_zon/fixture-session/provider"
curl -sS -o /dev/null -w '%{http_code}\n' -b "$cookies/provider" "$note_url" # 403
```

For a browser check, open the UI path on the gateway, run
`fetch('/_zon/fixture-session/customer', {method: 'POST'})` in the browser
console, then select **My note**. Use the session endpoints in
`platform.openapi.json` for signed-in UI state. Installed users sign in at
`/app/login` or `/provider/login` with appliance sessions. The synthetic login
endpoints belong to the fixture gateway. The gateway adds
`X-Zonapp-Fixture: 1` to both session responses, including when signed out.
Read that response header to show fixture sign-in on a plain app URL.
The session JSON stays compatible with the platform contract.

### Use the shared workspace header

Register `sdk.RegisterWorkspaceHeader(mux, prefix)` for each trailing-slash
UI route you serve. The Go SDK embeds the header and the customer and provider
workspace logos in the app image. The installed app and local preview serve
these assets with the app. In the app HTML, link `workspace-header/header.css`
and put an empty `<header id="workspace-header"></header>` before `<main>`.
The header adds a visible **Dashboard** link with the house icon. Pass the
page's single `<h1>` as `title` to move it into the header. Use `actions`
for an optional app control such as Cart.

```js
import { mountWorkspaceHeader } from "./workspace-header/header.js";

const header = mountWorkspaceHeader(document.querySelector("#workspace-header"), {
  backHref: "/provider",
  title: document.querySelector("h1")
});
// After the platform context read confirms the selected business and role:
header.setContext(context.role, selectedBusiness.name);
header.setBack(`/provider?${new URLSearchParams({ provider_id: selectedBusiness.id })}`);
```

Use the scope the platform confirmed for the session. For the Admin Team,
use the selected assignment's role and Zonity and return to `/provider/office`
with its `zonity_id`. Show a fixed scope in the header when it matters to the
task. When the page has a scope selector, pass just the confirmed role to
`setContext(role)` and show the name in the selector. Call `setContext()` when
there is no active scope.
Use `--zonapp-content-width` and `--zonapp-page-gutter` to align the header
with the app content. Account switching and sign-out live in the workspace.

Use `createWorkspaceBack({ label, onBack })` from the same module for a
step within the app, or pass a scoped `href` for a link to a parent screen.
Place the arrow beside the screen heading and name its destination in the
label, such as **Back to schedules**. The app owns its history entries and
drafts. When Back returns to a list, restore the opener and keep any draft
available to reopen.

For a mini-app launched from the workspace, use
`header.setPrevious(workspaceBackDestination(sources, fallback))`. Supply an
object of allowed launcher paths and their accessible labels, plus a scoped
`{ href, label }` for direct entry. Call `header.setPrevious()` to clear the
arrow, such as on a step with an existing Close or Cancel action.

### Make the main actions easy to recognize

- Lead with a familiar picture and a short label, such as a receipt and **Bills**.
- Use one action per tile. Keep the whole tile tappable, with a visible focus ring.
- Give icon-only controls an accessible name. Pair status colors with an icon or short label.
- Check the main journey at 320 px, with touch, keyboard and enlarged text. Ask someone to find the next action without coaching.

For numeric fields, import `appendNumberField` from
`workspace-header/number-field.js`. Pass the parent, label and a native
`input` of type `number`. The control retains native validation and keyboard
entry and adds touch-sized decrement and increment buttons. A fractional
validation step such as `0.01` still permits paise entry; the buttons and arrow
keys adjust the value by one whole currency unit.

Use `createWorkspaceTile({ href, label, icon })` from `workspace-header/header.js`.
It requires a destination, a visible label and an SVG or image icon. It builds
one native link and treats the image as decorative for screen readers. Place
tiles in a `zon-workspace-tiles` list with one tile in each list item. The
included stylesheet provides 44 px minimum targets and a wrapping grid.

Keep guidance close to the task. Show detailed instructions where a user
needs them. Keep sponsored placement on the platform dashboard.

### Show upcoming deliveries as Calendar tiles

Use a vertical ordered list for upcoming delivery slots. Give each tile a
compact calendar block with weekday, day and month, followed by the time
range. Highlight the first tile in sage and label it **Next delivery**.
Show its **Order by** time when there is a cutoff. Use a small decorative
truck for the section heading and a clock beside the cutoff.

Start with the next slot and up to two later slots. Use only the slot tied
to the current quote at checkout. Display these as read-only list items
without a focus stop or chevron. Use a separate control when a customer
actually chooses a slot.

Use the customer’s saved or device time zone. Show the end date when a
slot crosses midnight and include the date when the cutoff is on another
day. Wrap the visible date pieces in an `aria-hidden` element and include
the full localized date once for assistive technology inside a
`<time datetime="…">` element. Let the time range wrap at phone width.
Keep paused or unavailable delivery states in the same location as the
list, using short status copy.

### Choose a Zonity

Use tappable choices ordered by distance when the task has a current or saved
location. Keep the configured radius when loading **More Zonities**, and append
the next choices in that order. Show only a short distance label. For a picker
scoped to existing memberships or assignments, list the eligible names
alphabetically and keep the selection available without a location prompt.

### Report action results

- Show a confirmed change in its control or row. Announce it with a
  mounted `role="status"` live region. Use a brief confirmation if the
  change is easy to miss. Keep receipts and next steps available.
- Use a local `role="alert"` for a failed action. Keep the draft and make
  the next action easy to reach. Offer Retry for a failed read, and keep
  the result of a confirmed write while refreshing its view.
- After saving in a dialog, return focus to the opener or the nearest
  useful heading. Check that a failed action stays recoverable at phone
  width and when using a keyboard.

### Put checkout actions where users shop

For a mini-app that adds items to the platform cart, show a prominent **View cart**
action on the ordering page after the first item is saved. Keep it reachable
while browsing, show the saved item count, and make it available alongside any
header shortcut. Wait for a pending cart save before continuing to checkout.

Link to the shared `/app/cart?zone_id=…` for the selected, authorized Zonity.
The shared cart lets the customer review items, current prices, and delivery
details before choosing **Place order**. For other multi-step workflows, put
the next meaningful action beside the work. Verify the full journey at phone
and desktop widths, including keyboard focus and the empty cart state.

### Add selectable fixture cases

An app can put `fixture-cases.json` in its root. List the default case first.
Each case has a unique lowercase ID and a label for the picker.

```json
[
  { "id": "ready", "label": "Ready to order" },
  { "id": "empty", "label": "No orders" }
]
```

With `make preview`, the session responses also include
`X-Zonapp-Fixture-Case` when the app declares cases. The selected case is shared
between customer and provider pages in the same browser on that preview port.
Import the gateway’s `/_zon/fixture-picker.mjs` when the header is present and
call `mountFixturePicker(container)` to render the case picker and get the
selected ID. The picker reloads the current page after **Apply case**. The app
uses the selected ID to choose its own fixture data and behavior.

Pass `mountFixturePicker(container, { onReset })` to show **Reset fixture**.
After confirmation, the picker calls the app’s reset function and reloads the
current page. The function clears the app’s fixture data. The preview keeps
the selected case and fixture session.

Use relative asset URLs and same-origin API calls. The installed container
listens on port 8080, runs as its allocated numeric UID/GID, and has a
read-only root filesystem and restricted network access. A PostgreSQL app uses
its managed connection, checks database readiness, and tests that records
created in one account are inaccessible from another. Write
structured app logs under `/data/zon/logs/mini-app-<id>/application.log` and
exclude session material, request bodies, and secrets.

### Use the Go library in an existing app

Import `miniapp/sdk` from your Go app and use the starter's `Makefile`. It
delegates to `build-app.sh` in the kit. The script joins the app's `go.mod`
and the selected kit's SDK in a temporary Go workspace. Apps migrating
from an SDK copy can remove that copy and its `require` and `replace`
entries from `go.mod`. The script will use a refreshed kit on the next
invocation. Record the kit archive checksum with your build inputs so
teammates can use the same revision.

- `NewServer` supplies the default port and HTTP timeouts. Set
  `ZONAPP_LISTEN_ADDR=127.0.0.1:8081` when running the starter locally.
- `RegisterHealth` adds the appliance probe paths. Give a stateful app a
  readiness function that checks its own storage. Pass `nil` for a stateless app.
- `OpenLogger` writes JSON to stdout and the appliance log file when configured
  with `ZON_APP_LOG_PATH`.
- `PrincipalFromRequest` reads the account and user from identity headers
  replaced by the gateway for the requested customer or provider audience.
  Keep the app listener private and apply app-owned authorization to each
  operation and record. Consume platform-owned roles and membership through
  their documented APIs.

## 3. Build the image and hand it off

Run the build from the app checkout.

```sh
bash "$ZON_WS/zonapp-kit/build-app.sh"
```

The build defaults to AMD64. Use `--target arm64` for an ARM64 appliance.
The script runs the tests and uses the SDK currently in the workspace kit.
It builds a Linux binary and packages the OCI archive, OpenAPI contract and
release descriptor under `release/<architecture>/`. The starter Containerfile
receives the Linux binary as `app`.

Bump `info.version` in `openapi.json` and commit it with your app changes.
Share the commit with the platform maintainer. For a prebuilt candidate,
include all three files built from that commit.

Apps using a different toolchain can produce a compatible OCI archive and use
`kit.mjs validate`, `package`, and `contract` directly. Legacy apps with
separate `app.json` and `openapi.json` pass both files to `validate`, pass
`app.json` to `run` and `package`, and submit the validated OpenAPI file.


### Storage and availability

Every signed application declares `storage` as `stateless` or `postgres`
and `replicaSafe: true`. The declaration confirms that concurrent requests
and background jobs are safe. The HA profile runs two replicas on distinct
enrolled servers; the singleton profile runs one.

Stateless apps need no app-owned persistent disk. PostgreSQL apps receive an
isolated logical database and the writable service endpoint through
`ZONAPP_DATABASE_DSN`. They initialize their schema idempotently during normal
startup, coordinating concurrent instances through the database. The platform
owns physical backup and restoration. The app owns its schema, business rules,
and tenant isolation.
