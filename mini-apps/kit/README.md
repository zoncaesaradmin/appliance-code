# Build a standalone Zonapp

A Zonapp is a mini-app built for the Zonited platform.

Start with `zonapp-kit-v1.tar.gz` from the Zon maintainers and an empty app
directory. You can build and test here with your regular app toolchain, without
checking out the appliance repositories or building an appliance image. This
walkthrough uses Node.js 22 or newer for the kit tools, Bash, Make, and Go 1.22
or newer for Example Notes. It also uses `tar`, `curl`, and Podman with a running Linux engine.
Use any app toolchain that produces a compatible Linux image.

Before preparing a release submission, agree on a unique app ID and a UID in
the 12000–12999 range with the maintainers. Also confirm which appliance
architecture they are building for, `amd64` or `arm64`.

## 1. Unpack the kit and validate the starter

From an empty parent directory, set `KIT_ARCHIVE` to the verified archive you
received. Workspace developers can skip extraction and set `ZON_WS` to the
absolute directory containing `zonapp-kit`. Use `KIT` for a standalone kit
or to select a specific extracted version.

```sh
KIT_ARCHIVE="$HOME/Downloads/zonapp-kit-v1.tar.gz"
tar -xzf "$KIT_ARCHIVE"
export KIT="$(pwd -P)/zonapp-kit-v1"

mkdir example-notes
cd example-notes
cp -R "$KIT/starter/." .
make test
```

The starter uses the customer audience, the ID `example-notes` and UID
`12001`. The validator prints the UI prefix `/app/mini-apps/example-notes/`
and the API prefix `/api/customer/v1/applications/example-notes/`. For a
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
derived manifest, run `node "$KIT/kit.mjs" manifest openapi.json`.

## 2. Run a small app behind the fixture gateway

The included [`main.go`](starter/main.go) serves a public UI shell and a
read-only note. The note response includes the authenticated caller's account
so you can check which fixture reached the app. The Go helpers are compiled
into the same app binary.

Start the app in one terminal from inside `example-notes`.

```sh
ZONAPP_LISTEN_ADDR=127.0.0.1:8081 make run
```

Start the fixture gateway in a second terminal from inside `example-notes`.

```sh
kit_dir="${KIT:-${ZON_WS:?Set ZON_WS or KIT}/zonapp-kit}"
node "$kit_dir/kit.mjs" run openapi.json 8081 8080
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
note_url="$origin/api/customer/v1/applications/example-notes/note"
cookies="$(mktemp -d)"

curl -fsS http://127.0.0.1:8081/health/live
curl -fsS http://127.0.0.1:8081/health/ready
curl -fsS "$origin/app/mini-apps/example-notes/"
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
console, then follow **Open my note**. Use the session endpoints in
`platform.openapi.json` for signed-in UI state. Installed users sign in at
`/app/login` or `/provider/login` with appliance sessions. The synthetic login
endpoints belong to the fixture gateway.

Use relative asset URLs and same-origin API calls. The installed container
listens on port 8080, runs as its allocated numeric UID/GID, and has a
read-only root filesystem and restricted network access. For a stateful app,
write data under `/var/lib/zon-app`, check its writability in readiness, and test
that a record created in one account is inaccessible from the other. Write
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

From the Go app directory, set the architecture requested by the maintainer.
The script reads the app ID and numeric UID from its metadata, tests the app,
and compiles a Linux binary. Keep the starter `Containerfile` convention:
the image build context contains the `Containerfile` and the binary named `app`.

```sh
make package TARGET_ARCH=amd64
```

You can rerun this command to refresh the local submission after app or SDK
changes. The script uses Podman to produce the OCI archive and records the kit
version and source commit on the image.

Apps using a different toolchain can produce a compatible OCI archive and use
`kit.mjs validate`, `package`, and `contract` directly. Legacy apps with
separate `app.json` and `openapi.json` pass both files to `validate`, pass
`app.json` to `run` and `package`, and submit the validated OpenAPI file.

Send the maintainers the OCI archive, exported OpenAPI contract and release
descriptor from `release/<architecture>/` together.
Send the matching app source revision, build instructions, and test results
alongside them for review. The release team reviews the frontend and container,
checks the pinned OCI archive and OpenAPI against the descriptor, and includes
the reviewed files in a signed appliance bundle. The app developer's handoff
ends at those reviewed inputs.
