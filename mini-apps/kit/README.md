# Zon mini-app developer kit v1

The kit runs from a local archive with Node.js, `tar`, and your app's normal
build tools. Copy the starter manifest, OpenAPI example, and OCI Containerfile
for a Linux executable into your app repository.
Assign a stable app ID and a numeric UID from the range agreed with the product
maintainers. `node /path/to/kit/kit.mjs validate app.json` prints the owned routes.

## App contract

- Listen on port 8080 in the container and serve `GET /health/live` and
  `GET /health/ready`. `ZON_APP_LISTEN_ADDR` can select a different local port.
- Serve each declared UI under its printed path. Use relative URLs for app
  assets and the same-origin API for data. The UI document is public shell
  content. Fetch private data only from authenticated API endpoints.
- Customer and provider API prefixes each get their own session bridge. On
  the private service, require the expected `X-Appliance-Auth-Audience`,
  `X-Appliance-Auth-Domain: application`, `X-Appliance-Auth-Method: mobile_otp`,
  `X-Appliance-Operator-User-ID`, and `X-Appliance-Operator-Account-ID`. The
  ingress replaces these headers with its authenticated values. Scope owned
  records to the account and user or an explicitly verified business grant.
- Call the platform session endpoints described in `platform.openapi.json`.
  Their `authenticated` session field is enough to choose the signed-in
  screen. Use `/app/login` or `/provider/login` for sign-in. Send JSON for
  writes so the browser supplies its same-origin `Origin` header.
- The runtime runs the app as its numeric UID/GID, with a read-only root.
  Write app data under `/var/lib/zon-app` and the application log under
  `/data/zon/logs/mini-app-<id>/application.log`. Use UTC structured logs and
  omit session material, request bodies, and secrets. Include the app's own
  OpenAPI contract and contract tests in the source submission.

## Local loop

Start the app on `127.0.0.1:8081`, then start the fixture gateway:

```sh
node /path/to/kit/kit.mjs run app.json 8081 8080
```

The gateway binds to loopback. It serves the two session-contract endpoints
and proxies your app's routes. Tests obtain synthetic sessions with a
same-origin `POST /_zon/fixture-session/customer`,
`/_zon/fixture-session/customer-other-account`, or `/_zon/fixture-session/provider`.
Send the returned cookie in subsequent requests. For browser work you can run
`fetch('/_zon/fixture-session/customer', {method: 'POST'})` in the console on the
gateway origin and then open the printed customer route. These sessions and
their endpoints belong to the local gateway. Installed authorization uses the
appliance session and audience bridges.

## Produce reviewed release inputs

Build your Linux binary as `app`, then build a scratch image with the starter
Containerfile and export a single-platform OCI archive:

```sh
podman build --network=none --platform linux/arm64 --build-arg APP_UID=12001 \
  --tag registry.local/mini-app-example-notes:bundled .
podman save --format oci-archive --output app.oci.tar registry.local/mini-app-example-notes:bundled
node /path/to/kit/kit.mjs package app.json app.oci.tar arm64 app.release.json
```

Use the actual app ID, numeric UID and target architecture in your build.
Submit the OCI archive and descriptor together. Zon reviews the app and admits
the pinned artifact through its signed release-input flow. The developer kit
and its synthetic sessions are development artifacts.

Use `node /path/to/kit/kit.mjs validate app.json openapi.json` to check your API
prefixes and session requirements. Define at least one callable operation for
each declared audience. Submit the three reviewed files as
`<id>.oci.tar`, `<id>.release.json`, and `<id>.openapi.json`.
