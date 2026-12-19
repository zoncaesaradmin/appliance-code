# Local API verification and coverage

`make verify` preserves the existing no-container/no-K3s lane and explicitly runs
React tests with V8 coverage, generated OpenAPI consistency, and `api-contract`.
Build installs the locked UI dependencies before these checks. `make api-contract`
uses those dependencies for the full contract checks and installs the kit's locked
YAML parser before testing the kit. Avoid running `npm ci` in the same package
directory while its modules are in use.

`make verify-api` is the full local API gate for source qualification. Developer
release entrypoints invoke it only when `--verify-local` is explicitly requested;
it is not part of the default build/publish/install path.
It checks for `initdb`, `pg_ctl`, and a non-root test user, then runs local verify
with integration coverage, `test-api-workflows`, exchange validation, and package
coverage gates. `API_CONTRACT_TRACE_FILE` points to the run's `exchanges.jsonl`
before verification starts, so owner-handler integration tests and workflows
contribute to the same retained trace. The contract validator checks the trace
after workflows with `--require-scenarios` and before coverage gates; any failure
stops the full gate. Critical operation/status receipts are mandatory in this lane.
The workflow target/contract implementation belongs to the API/E2E owners.
This gate must never be replaced with local verify when PostgreSQL is absent.
It does not use K3s, containers, an appliance, or a configured runtime database.

Seven API services plus three foundation SDK modules share `build/test.mk`:
controlplane, the Go UI server, provider, offering, identity, auth, channel
integration, servicehealth, approval, and testdb. Root coverage delegates to their
Makefiles, and all ten modules have required retained package baselines. SDK
Makefiles select `../../../scripts/coverage-go.sh` through the shared make policy;
there is no fallback to plain tests. Test commands use native race
detection, fresh execution, and a five-minute per-package timeout. Coverage uses
atomic counters and `-coverpkg=./...`, including packages with no tests. Full
coverage passes `-tags=integration` in the same run as unit tests. No independently
generated profiles are concatenated. Repeated blocks from Go test binaries count
once in the statement denominator; inconsistent block sizes fail.

Reports live under root `.run/verification`, outside module clean paths. Each Go
report retains raw profiles, test events/counts, package/function summaries, HTML,
toolchain and revision/worktree metadata. React retains its own JSON/LCOV/HTML
reports and test results; it is never averaged with the Go UI-server number.
Both runners capture `workspace.json` using the same content fingerprint before
testing, verify it afterward, and the gate compares it with the current workspace.
This identity includes tracked and nonignored untracked content, paths, deletions,
symlink targets and executable bits. Versioned and nonignored new vendored Go
files are included: `-mod=vendor` consumes these production source inputs even
when local SDK sources or module checksums differ. HEAD alone cannot establish
freshness for uncommitted changes. Installed `node_modules`, generated reports,
build directories and Python caches are excluded. A missing fingerprint fails;
older retained reports must be regenerated, never stamped with a new identity.
Go dependencies are outside the selected module's `./...`; no product package is
hand-excluded. React includes untested TS/TSX files; tests, declarations, and the
generated OpenAPI types are excluded. Existing `.js` Geo scripts are outside
this TypeScript measurement and remain tested by the normal Vitest suite.
The React report includes `react-inventory.json`: measured files added/removed
since baseline and any unmeasured source files. New measured files contribute to
the total coverage denominator; a source file missing from measurement fails.

`coverage-baseline.json` records measured initial package values, not aspirational
percentages. Floors round the initial percentage down to the nearest five points;
the ratchet also rejects drops greater than 0.5 percentage points from baseline.
Zero coverage stays visible at zero. Packages with no statements are reported as
null, and adding statements requires an explicit baseline. Adding/removing a Go
package requires review. Baselines never update automatically; raise them with
new tests, and review any reduction as a deliberate scope decision. Statement
coverage is a signal, not a substitute for mandatory authorization/SQL scenarios.
Foundation SDK percentages are reported per package, with no aggregate product
percentage. In particular, testdb's standalone trace tests measure its own helper
code; PostgreSQL helper paths still require the separate service integration lane.

The full gate rejects missing reports, stale revisions, duplicate suites, failed
or skipped tests, missing PostgreSQL coverage, changed package inventories, and
coverage regressions. `make test-coverage-tools` exercises negative gate behavior.
The gate recomputes covered/total statements and percentages from retained atomic
profiles and checks exact agreement with each package summary. Header-only,
malformed, inconsistent or corrupted profiles cannot satisfy a passing summary.
Current-source evidence still requires the coordinated complete gate to pass.

There is no repository CI workflow or configured branch-protection check claimed
by this implementation. A source-qualification runner should invoke
`make verify-api` from the synced appliance-code checkout and retain
`.run/verification` as run artifacts. Substituting `make verify` does not exercise
the full API lane. Developer release entrypoints preserve optional verification:
`--verify-local` runs this gate once per attempt before commit/push or remote work,
and failure stops that attempt. Without the flag, local tests and coverage are
unrun; signed-artifact checks and installed health/API checks still run. Optional
developer preflight is not a claim of enforced CI or branch protection.

The V8 provider is pinned to Vitest 4.1.10. Existing release `service-build-bases`
seeding consumes the UI package/lock files and derives its cache tag from the lock
hash. Reseed that entry when the lock changes, using the existing seed workflow;
no runtime/installation download or tooling-image pin change is introduced.

Go 1.26.0 coverage can invoke an older bare `go` launcher when auto toolchain
selection occurred. The coverage runner puts the already selected GOROOT/bin
first on PATH, keeping worker tools on that same SDK. It never installs covdata
into the SDK or drops packages to bypass the failure. Genuine missing-tool
failures remain failures with retained diagnostics.
