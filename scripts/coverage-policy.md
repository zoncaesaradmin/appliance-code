# Local API verification and coverage

`make verify` runs the platform checks without containers or K3s.
`make api-contract` installs the pinned Zon API tooling for its checks and
removes its local `node_modules` when finished, including on failure.
`make verify-api` shares one installation across its nested verification and
exchange checks and removes it when the full gate exits. A checkout-local lock
serializes toolchain installations. For direct contract commands use
`python3 scripts/run-api-contract-tools.py node scripts/api-contract.mjs ...`.
The standalone `appliance-ui` `make verify` checks the generated TypeScript,
React coverage and Go UI server.

`make verify-api` is the full local API gate for source qualification. Developer
release entrypoints invoke it only when `--verify-local` is explicitly requested;
it is not part of the default build/publish/install path.
It checks for `initdb`, `pg_ctl`, a non-root test user, and the pinned native MinIO and NATS executables. Install the native fixtures at `.run/qualification-fixtures/minio` and `.run/qualification-fixtures/nats-server` in the product checkout, or set `ZON_TEST_MINIO` and `ZON_TEST_NATS_SERVER` to their executable paths. The default locations also work for the release runner's `--verify-local` invocation without environment overrides. The local PostgreSQL server must have PostGIS available for the Geo HA test. Each HA test starts its own private PostgreSQL cluster. The API gate starts a disposable loopback MinIO process and cleans up its data on exit; the distributed MinIO and NATS tests start their own isolated members. An explicitly supplied `ZON_TEST_MINIO_ENDPOINT` must refer to a disposable loopback object store. No installed host is used. The gate then runs local verify
with integration coverage, `test-api-workflows`, exchange validation, and package
coverage gates. `API_CONTRACT_TRACE_FILE` points to the run's `exchanges.jsonl`
before verification starts, so owner-handler integration tests and workflows
contribute to the same retained trace. The contract validator checks the trace
after workflows with `--require-scenarios` and before coverage gates; any failure
stops the full gate. Critical operation/status receipts are mandatory in this lane.
The workflow target/contract implementation belongs to the API/E2E owners.
This gate must never be replaced with local verify when PostgreSQL is absent.
It does not use K3s, containers, an appliance, or a configured runtime database.

Six API services plus three foundation SDK modules share `build/test.mk`:
controlplane, provider, offering, identity, auth, channel
integration, servicehealth, approval, and testdb. Root coverage delegates to their
Makefiles, and all nine modules have required retained package baselines. SDK
Makefiles select `../../../scripts/coverage-go.sh` through the shared make policy;
there is no fallback to plain tests. Test commands use native race
detection, fresh execution, and a five-minute per-package timeout. Coverage uses
atomic counters and `-coverpkg=./...`, including packages with no tests. Full
coverage passes `-tags=integration` in the same run as unit tests. No independently
generated profiles are concatenated. Repeated blocks from Go test binaries count
once in the statement denominator; inconsistent block sizes fail.

Reports live under root `.run/verification`, outside module clean paths. Each Go
report retains raw profiles, test events/counts, package/function summaries, HTML,
toolchain and revision/worktree metadata. Automatic retention runs when coverage
or the full API verification finishes, keeping the three newest reports for each
module and suite, the three newest successful API runs, and the newest failed
or interrupted API run. All coverage directories referenced by retained API
indices are preserved, along with manually collected evidence. A shared
verification lock defers cleanup while any report producer or API gate is
active. Export evidence required beyond this retention window to a separate
artifact location. To preview manual cleanup, run
`python3 scripts/verification-retention.py prune --dry-run`; omit `--dry-run`
to apply it. Coverage producers capture `workspace.json` using the same content fingerprint before
testing, verify it afterward, and the gate compares it with the current workspace.
This identity includes tracked and nonignored untracked content, paths, deletions,
symlink targets and executable bits. Versioned and nonignored new vendored Go
files are included: `-mod=vendor` consumes these production source inputs even
when local SDK sources or module checksums differ. HEAD alone cannot establish
freshness for uncommitted changes. Installed `node_modules`, generated reports,
build directories and Python caches are excluded. A missing fingerprint fails;
older retained reports must be regenerated, never stamped with a new identity.
Go dependencies are outside the selected module's `./...`. All product packages
in the module participate. The standalone UI reports React separately from its Go
server and keeps its own coverage baseline.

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

The UI V8 provider is pinned to Vitest 4.1.10. Release `service-build-bases`
seeding consumes the UI package/lock files and derives its cache tag from the lock
hash. Reseed that entry when the lock changes, using the existing seed workflow;
no runtime/installation download or tooling-image pin change is introduced.

Go 1.26.0 coverage can invoke an older bare `go` launcher when auto toolchain
selection occurred. The coverage runner puts the already selected GOROOT/bin
first on PATH, keeping worker tools on that same SDK. It never installs covdata
into the SDK or drops packages to bypass the failure. Genuine missing-tool
failures remain failures with retained diagnostics.
