# Build a standalone Zonapp

A Zonapp is a mini-app built for the Zonited platform.

Start with `zonapp-kit-v1.tar.gz` from the Zon maintainers and an empty app
directory. You can build and test here with your regular app toolchain, without
checking out the appliance repositories or building an appliance image. This
walkthrough uses Node.js 22 or newer for the kit, Go 1.22 or newer for a
standard-library example, plus `tar`, `curl`, and Podman with a running Linux
engine. Use any app toolchain that produces a compatible Linux image.

Before preparing a release submission, agree on a unique app ID and a UID in
the 12000–12999 range with the maintainers. Also confirm which appliance
architecture they are building for, `amd64` or `arm64`.

## 1. Unpack the kit and validate the starter

From an empty parent directory, set `KIT_ARCHIVE` to the archive you received.

```sh
KIT_ARCHIVE="$HOME/Downloads/zonapp-kit-v1.tar.gz"
tar -xzf "$KIT_ARCHIVE"
export KIT="$(pwd -P)/zonapp-kit-v1"

mkdir example-notes
cd example-notes
cp "$KIT/starter/app.json" "$KIT/starter/openapi.json" "$KIT/starter/Containerfile" .
node "$KIT/kit.mjs" validate app.json openapi.json
```

The starter uses the customer audience, the ID `example-notes` and UID
`12001`. The validator prints the UI prefix `/app/mini-apps/example-notes/`
and the API prefix `/api/customer/v1/applications/example-notes/`. For a
provider app, use the provider audience, the UI path
`/provider/mini-apps/<id>/`, and the API prefix
`/api/provider/v1/applications/<id>/`. Use the corresponding audience's cookie
security scheme in OpenAPI (`__Host-app_session` for customer,
`__Host-provider_session` for provider). Keep the OpenAPI and manifest
versions equal and define at least one callable operation for each declared
audience. When adopting the example for your own app, update the ID in the
manifest, API contract, implementation and image tag together.

## 2. Run a small app behind the fixture gateway

Save the following as `main.go` beside the starter files. It serves the starter's
read-only note endpoint and a public UI shell. The response includes the
authenticated caller's account so you can check which fixture reached the app.

```go
package main

import (
    "encoding/json"
    "io"
    "log"
    "net/http"
    "os"
)

func main() {
    addr := os.Getenv("ZONAPP_LISTEN_ADDR")
    if addr == "" {
        addr = ":8080"
    }

    mux := http.NewServeMux()
    for _, path := range []string{"/health/live", "/health/ready"} {
        mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
            w.WriteHeader(http.StatusOK)
        })
    }

    mux.HandleFunc("GET /app/mini-apps/example-notes/{$}", func(w http.ResponseWriter, r *http.Request) {
        w.Header().Set("Content-Type", "text/html; charset=utf-8")
        io.WriteString(w, `<!doctype html><title>Example notes</title>
<h1>Example notes</h1><a href="/api/customer/v1/applications/example-notes/note">Open my note</a>
`)
    })

    mux.HandleFunc("GET /api/customer/v1/applications/example-notes/note", func(w http.ResponseWriter, r *http.Request) {
        account := r.Header.Get("X-Appliance-Operator-Account-ID")
        user := r.Header.Get("X-Appliance-Operator-User-ID")
        if account == "" || user == "" ||
            r.Header.Get("X-Appliance-Auth-Audience") != "customer" ||
            r.Header.Get("X-Appliance-Auth-Domain") != "application" ||
            r.Header.Get("X-Appliance-Auth-Method") != "mobile_otp" {
            http.Error(w, "customer session required", http.StatusForbidden)
            return
        }

        w.Header().Set("Content-Type", "application/json")
        w.Header().Set("Cache-Control", "private, no-store")
        json.NewEncoder(w).Encode(map[string]string{
            "account": account,
            "note":    "Your first Zon mini-app is running.",
        })
    })

    log.Fatal(http.ListenAndServe(addr, mux))
}
```

Start the app in one terminal from inside `example-notes`.

```sh
ZONAPP_LISTEN_ADDR=127.0.0.1:8081 go run main.go
```

Start the fixture gateway in a second terminal from inside `example-notes`.

```sh
node ../zonapp-kit-v1/kit.mjs run app.json 8081 8080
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

## 3. Build the image and hand it off

From inside the app directory, set these variables from your manifest and the
maintainer's requested bundle architecture. The Linux executable must be named
`app` for the starter Containerfile.

```sh
APP_ID=example-notes
APP_UID=12001
TARGET_ARCH=amd64
image="registry.local/mini-app-$APP_ID:bundled"
submission="release/$TARGET_ARCH"

node ../zonapp-kit-v1/kit.mjs validate app.json openapi.json
CGO_ENABLED=0 GOOS=linux GOARCH="$TARGET_ARCH" go build -trimpath -o app main.go
mkdir -p "$submission"
podman build --network=none --platform "linux/$TARGET_ARCH" \
  --build-arg "APP_UID=$APP_UID" --tag "$image" .
podman save --format oci-archive --output "$submission/$APP_ID.oci.tar" "$image"
node ../zonapp-kit-v1/kit.mjs package app.json "$submission/$APP_ID.oci.tar" \
  "$TARGET_ARCH" "$submission/$APP_ID.release.json"
cp openapi.json "$submission/$APP_ID.openapi.json"
```

Build one platform per submission. When rebuilding an archive, generate its
descriptor in a new output directory or remove the old descriptor first.
The package command creates a new file and computes the archive checksum
and OCI image digest.

Send the maintainers the three files from `release/$TARGET_ARCH` together.
Send the matching app source revision, build instructions, and test results
alongside them for review. The release team reviews the frontend and container,
checks the pinned OCI archive and OpenAPI against the descriptor, and includes
the reviewed files in a signed appliance bundle. The app developer's handoff
ends at those reviewed inputs.
