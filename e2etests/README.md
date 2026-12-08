# E2E Tests

This directory contains external HTTP clients and local workflow tests. The
clients import no service internals. Local tests own only private fixtures.

Run `make -C e2etests test-local` (also reached by controlplane's `test-live`).
It requires local `initdb` and `pg_ctl` and a non-root user. It creates a private
Unix-socket PostgreSQL server and isolated provider/offering schemas, builds the
production binaries from vendored inputs with public module lookup disabled,
waits for readiness and calls the real upstream HTTP endpoints on ephemeral
loopback ports. Processes, schemas and temporary data are cleaned up. No personal
configuration, runtime database, K3s, container or real host is used. Failed
process diagnostics appear in test output for the outer gate to retain.

The workflow covers profile/staff permissions, last-administrator protection,
business tool preferences, operator catalog defaults/version conflicts,
participation requests/decisions/replay, explicit enablement and account isolation.
Owner-package `integration` tests additionally exercise production PostgreSQL
bootstrap/account/user relations and auth/identity handlers. They use the
production schemas and the shared `sdk/golang/testdb` helper. Identity's Auth/Geo
protocol dependencies are explicit local fixtures.

These source-tree tests do **not** exercise Traefik, TLS termination, installed
network policies, or public-to-upstream route mappings. The upstream trusted
identity headers are fixtures, not evidence that ingress authenticated them.
The installed lane must exercise those boundaries through the real public URL.

Set `API_CONTRACT_TRACE_FILE` to an absolute output file to collect sanitized
NDJSON exchanges from `apiverify` and owner `testdb.TraceHTTP` tests. Use one file
per suite/process; retain it outside clean paths. Each record includes method,
actual URI (including query), status, headers and JSON bodies. Credentials are
redacted before writing. Feed the result to
`node scripts/api-contract.mjs exchanges <file>` from the repository root.
Non-JSON bodies are represented by an omission marker, not guessed JSON.

`apiverify.Client` is the reusable external client. `HTTPClient()` lets the
existing typed appliance SDK share its bounded, origin-bound, redirect-denying
transport and recorder. Read-only installed verification uses `ReadOnly=true`
and `Smoke(ctx, checks)`, which permits GET only and validates explicit expected
statuses plus successful JSON responses. Supply checks appropriate to enabled
capabilities and existing credentials; capability denials are explicit checks.
Smoke never logs in, requests OTPs, refreshes sessions, bootstraps, or writes
preferences. Thus it cannot prove a stateful onboarding/approval workflow.

For local development the same package has a command:

```sh
go run ./cmd/api-smoke --base-url https://appliance.example --checks-file /protected/checks.json
```

The protected input is an array of `{name,path,status,headers}`; header values
are arrays. Keep session credentials in that file, never command arguments.
The release/product binary owner can call the package from an existing shipped
binary to avoid introducing a second signed client artifact. This directory
does not change packaging or install any new artifact.

Appliance auth, refresh/replay, logout, password reset, users, roles and tokens
remain covered by active control-plane owner tests and the real-server curl lane.
`internal/bootstrap/recovery_test.go` checks the recovery service path used by the
node-local CLI, including old-password rejection and session/refresh/API-token
revocation. The obsolete, uninvoked SDK scenario executable has been removed;
it is not counted as product coverage or presented as an available E2E lane.
`internal/httpapi/mcp_protocol_test.go` retains initialize/ping/tools-list/delete
and deleted-session replay checks over the real owner HTTP test server.

The detailed plan is in [../docs/e2e-testing-plan.md](../docs/e2e-testing-plan.md).

Current layout:

```text
e2etests/
  go.mod
  apiverify/          # external client, recorder and read-only smoke checks
  cmd/api-smoke/      # development adapter; installed delivery owned by release
  local/
    api/             # executable Go tests with private PostgreSQL/processes
```

Rules for this area:

- tests here must behave like external clients
- they must not import `services/controlplane/internal/...` packages
- REST flows use public HTTP contracts; typed SDKs can use `apiverify.HTTPClient()`
- local E2E must run without K3s, packaging, or containers
- installed-appliance validation should reuse these clients from the release
  repo where possible
