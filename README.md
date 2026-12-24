# appliance-code

These repositories form the Zon appliance platform:

- `appliance-code` is the product source: backend services, OpenAPI, Helm charts, metadata catalogs, image definitions, and component tests.
- `appliance-ui` owns the browser UI, including the Geo editor, the UI HTTP server, and their OCI image.
- `appliance-ctl` contains `zonctl`, the installer and lifecycle controller. It validates signed release inputs, manages K3s and Helm, deploys services, handles secrets/storage, and performs health checks, upgrades, rollback, and diagnostics.
- `appliance-release` is the release orchestration and packaging layer. It builds and publishes pinned artifacts, assembles the signed offline bundle, and coordinates build/install verification.

The normal flow is: `appliance-code` and `appliance-ui` produce product artifacts → `appliance-release` packages and signs them → `appliance-ctl` installs and operates them. Cross-repository changes must keep the signed manifest, image digests, chart values, namespaces, service endpoints, installer behavior, and tests aligned.

See [PROJECT.md](PROJECT.md) for the shared functional model and working
guidelines across the platform repositories.

The platform owns shared services, workspaces, APIs, and deployment charts.
Develop app-specific screens and logic as [standalone Zonapps](docs/application-module-authoring.md).
The [appliance release loop](https://github.com/zoncaesaradmin/appliance-release/blob/main/docs/developer-guide.md#run-an-appliance-release)
selects their reviewed artifacts and builds the signed appliance packs.

For commands that span the platform checkouts, set the workstation root once.

```sh
export ZON_WS="$HOME/ws"
make -C "$ZON_WS/appliance-release" verify-api
```

Run this repo's `make verify`, `make verify-api`, or `make mini-app-kit`
directly from its own checkout for single-repository work. Standalone Zonapp
builds use `KIT` to locate an extracted developer kit.

For a local release-input tar, build and export the OCI image in `appliance-ui`.
Pass the archive path as `UI_IMAGE` and its OCI reference as
`UI_IMAGE_REFERENCE` to `make package-release-input-tar`. The signed release
builder supplies its own archive from the pinned UI source or reviewed candidate.

Repository entry points:

- `services/controlplane/` — the control-plane service (its own Go module and Makefile)
- `sdk/golang/applianceclient/` — a Go client SDK for the control-plane REST API
- `e2etests/` — external HTTP verification client and private PostgreSQL/live-service workflow tests
- `deploy/charts/appliance-control-plane/` — the appliance chart that now deploys both the control plane and the UI service (its own Go module, for chart policy tests)
- `scripts/package/` — release-input producer helpers for handoff into `appliance-release`

Each has its own `go.mod` and `Makefile`; the root has neither a `go.mod`
nor detailed targets — its `Makefile` only delegates (`make verify`, `make
build`, `make test`, ...) to each module, with one deliberate exception:
`make dev-shell`/`make dev-run` (see [docs/dev-container.md](docs/dev-container.md))
are root-level since they're about the repo as a whole, not any one
module. A local `go.work` can tie the backend modules together. If upgrading an
existing workspace, run `go work edit -dropuse ./services/controlplane-ui` from
this checkout to remove the retired UI module. Future services (and their SDKs) are added as new
entries under `services/` and `sdk/`.

`services/controlplane` depends on the shared `github.com/zoncaesaradmin/platformkit`
module (logging, context utilities) as a normal versioned `go.mod`
dependency, vendored into `services/controlplane/vendor/` — no sibling checkout
needed, and builds never require network access. Run `make -C
services/controlplane vendor` after bumping it.

V1 is an offline-first appliance: its sole production distribution is a complete signed air-gap bundle that installs and operates without public internet access.

The current v1 implementation plan is captured in [docs/control-plane-v1-plan.md](docs/control-plane-v1-plan.md).

Accepted architecture decisions and their validation gates are tracked in [docs/decision-register.md](docs/decision-register.md).

The OCI registry product and licensing comparison is in [docs/registry-options.md](docs/registry-options.md).

Phase 0 starts from the dated [compatibility candidates](docs/compatibility-candidates.md) and replaces them with verified release pins.

The production pod and storage layout is shown in the [K3s deployment topology](docs/deployment-topology.md).

The local-first end-to-end testing strategy is captured in [docs/e2e-testing-plan.md](docs/e2e-testing-plan.md).

The API contract and evolution rules are in [docs/api-product.md](docs/api-product.md).
Run `make verify-api` for the full local contract, PostgreSQL, workflow, race and
coverage gate; it requires local PostgreSQL tools and a non-root user. Reports
remain under `.run/verification`. The [implementation ledger](docs/api-product-and-verification-plan.md)
and [coverage policy](scripts/coverage-policy.md) distinguish enforced checks from
remaining operation-level coverage exclusions.

The accepted ownership and artifact handoff between this private product repo and the public release repo is defined in the [repository boundary](docs/repository-boundary.md).

The control-plane's release container image (`services/controlplane/Containerfile`, built via `make -C services/controlplane image`) is built, signed, and scanned only on the Linux build server/CI, inside the shared dev container (`make dev-shell`) — never from a developer laptop, and never from macOS at all regardless of what container tooling is installed there (see [docs/dev-container.md](docs/dev-container.md) for the exact steps). The runtime image now uses a small Alpine base and defaults to a `debug` runtime profile with common operator tools; set `RUNTIME_PROFILE=runtime` on the image build targets later if you want to cut back to the lean base packages. Day to day `make build`/`make run`/`make test` still work directly against the plain Go binary with no containers involved.
