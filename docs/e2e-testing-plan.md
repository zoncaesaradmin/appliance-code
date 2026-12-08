# E2E verification: implementation and strategy

Reviewed against the source tree on 2026-12-08. This document describes the
delivered test lanes and their limits. The earlier single-executable proposal has
been replaced by executable Go tests, owner tests, and a reusable external HTTP
client. There is no reserved or uninvoked E2E driver.

The [API product and verification plan](api-product-and-verification-plan.md)
defines the broader contract and coverage work. The
[E2E README](../e2etests/README.md) provides client usage. Current Makefiles and
retained run reports determine which checks actually executed; a target existing
in source is not evidence that a particular release passed it.

## Delivered local lanes

| Command | Executed boundary |
| --- | --- |
| `make verify` | Module tests, SDK tests, React coverage/generated types, API contract checks, the real control-plane curl flow, Go coverage, and static chart checks. |
| `make test-api-workflows` | Root entry point for the production provider/offering process workflow against private PostgreSQL. |
| `make -C e2etests test-local` | The same workflow, reached directly; `services/controlplane test-live` delegates to it. |
| `make verify-api` | Root verification with integration coverage, then the process workflow, required HTTP operation/status receipts, and coverage gates. |

The full API lane is implemented in [verify-api.sh](../scripts/verify-api.sh).
It exports `API_CONTRACT_TRACE_FILE` before module integration tests, retains the
process-workflow output, and validates the combined exchanges with
`--require-scenarios`. Module/helper compilation alone cannot satisfy this gate.

These lanes run without K3s, containers, packaging, personal runtime files, or an
existing appliance database. Provisioned build dependencies and the repository's
Go, Node, Python and chart tooling are required. Real SQL lanes additionally
require local `initdb`/`pg_ctl` and a non-root user; their required entry points
reject missing prerequisites rather than reporting a successful skipped run.

## Process workflow and SQL tests

The local process fixture has three components: compiled production
`provider-svc`, compiled production `offering-svc`, and a private PostgreSQL
server. PostgreSQL listens only on a private Unix socket. Each service has an
isolated schema initialized by production code; HTTP listeners use ephemeral
loopback ports. The test waits for readiness and cleans up its processes and data.
Failure diagnostics are emitted for the outer gate to retain.

The external workflow exercises provider profile/staff permissions, last-admin
protection, business tools, operator catalog defaults and version conflicts,
participation requests, approval/replay, enablement and account isolation. It
uses the real provider-directory HTTP client between offering and provider.

Owner-package integration tests separately exercise production PostgreSQL for
auth, identity, bootstrap/operator accounts, provider and offering persistence.
They include customer/provider OTP and session lifecycles, renamed-cookie and
channel isolation, scoped customer admission, membership changes, concurrency,
transaction behavior and dependency failures. Identity's Auth/Geo protocol
fixtures are explicitly local substitutes; they are not evidence of installed
cross-service routing.

Trusted upstream identity headers in provider/offering process tests are fixture
inputs. Those tests do not simulate Traefik or claim that ingress authenticated
the headers. Public proxy mappings and owner HTTP behavior have separate tests;
installed TLS, ingress and network policy remain the installed lane's boundary.

## Retained appliance coverage

Removing the old uninvoked executable did not remove its meaningful checks:

- Active control-plane owner tests and the real-server curl flow cover appliance
  login/session/refresh, users, roles, tokens, permissions and registry operations.
- `internal/bootstrap/lifecycle_test.go` covers refresh rotation/replay, logout
  and password reset. `recovery_test.go` exercises the recovery service path used
  by the CLI: password policy, old-password rejection, access/refresh/API-token
  revocation, and successful login with the replacement password. This is service
  behavior coverage, not a claim that the recovery CLI process was invoked.
- `internal/httpapi/mcp_protocol_test.go` exercises the production MCP handler
  over TCP: initialize, ping, tools/list, delete and deleted-session replay.
  MCP retains its native JSON-RPC contract rather than being treated as REST.

The obsolete driver, password CLI flags, fixed ports and unused Makefile
variables were removed. It no longer appears as a phantom zero-coverage package.

## External client and installed ownership

`e2etests/apiverify` owns the reusable external HTTP client, sanitized exchange
recorder, and read-only smoke checks. Clients consume public HTTP contracts and
must not import service `internal` packages. Typed SDKs can reuse its transport;
an SDK is not a prerequisite for testing a supported HTTP operation.

`e2etests/local/api` owns disposable process fixtures and executable Go tests.
Owner tests remain beside their implementation. New applications add their own
domain scenarios while reusing these boundaries; this does not require a generic
test DSL or a new runtime service.

`appliance-release` owns installed target orchestration and consumes the shared
client through the supported product artifact path. Installed checks exercise
the actual public URL and capability composition. Read-only smoke permits GET
only, uses existing credentials, and checks explicit success/disabled-capability
expectations. It cannot prove stateful OTP, onboarding or approval workflows.
Stateful installed scenarios need disposable fixtures and explicit execution
authority. No real host is contacted by source-tree verification.

## Evidence and limits

The focused foundation runs retained in
`.run/verification/t03-t04-8Szwks/` passed auth SQL/race tests and 61 auth HTTP
exchanges, identity SQL/race tests and 11 exchanges, and bootstrap SQL/race tests
and 8 exchanges. The active process workflow, recovery/MCP tests and E2E module
verification also passed their focused runs. These are scoped results, not a
claim that the final combined gate or an installed release passed.

Full API runs retain their own `.run/verification/api-*` reports, transcripts,
coverage index and completion status. Check those reports for revision/worktree,
executed/skipped tests and final result. Product Go coverage, React coverage,
external-client coverage and chart checks must remain distinguishable.

## Historical strategy and future extension

The original plan proposed one SDK-only executable, a single control-plane
process, and future `test-e2e*` targets. Those implementation choices are
superseded by the delivered commands above. Root verification already includes
real HTTP curl checks; the required full API gate adds SQL and process scenarios.

Future work should add meaningful application workflows and installed disposable
scenarios as their contracts are introduced. Keep protocol fixtures and measured
boundaries explicit, retain real failure evidence, and reuse the external client
without duplicating scenario implementations across repositories.
