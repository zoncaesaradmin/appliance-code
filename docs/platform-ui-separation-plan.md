# Platform UI separation and Water Can pilot

The platform API is the product boundary. Internal UI developers should be able to build and test the real platform UI from a standalone checkout using a versioned OpenAPI snapshot and a runnable simulator. Mini-app developers use the same simulator with a pinned platform UI image and their own app. The certified appliance release pins and tests the exact combination it ships.

## Ownership

| Repository | Owns |
| --- | --- |
| `appliance-code` | Platform services, authorization, routing, canonical OpenAPI, contract exports and the Platform API Simulator. Water Can is one simulator scenario. |
| `appliance-ui` | Internal platform UI, its HTTP server and its image. Owns the launcher and shared screens such as Cart, Activity and Work. Consumes the generated API contract and simulator artifacts. |
| `zonapp-water-can` and `zonapp-bills` | App screens, app API contracts and OCI images. Water Can uses platform commerce. Bills owns issuance, payment records and SQLite state and reads office scope and roster from the platform. |
| Zonapp kit | Workspace launcher, SDK and workspace header assets, sample app source and the curated public platform contract. |
| `appliance-release` and `appliance-ctl` | Signed release assembly, immutable image pinning, installation and installed verification. |

The standalone UI checkout carries its build inputs, frontend assets, generated types and test fixtures. It should require no sibling service implementation. The UI contract and simulator come from `appliance-code`. Keep appliance administration and operator assets available for internal builds. Review image contents separately if we later distribute a developer image to approved app teams.

## Phase 1 — Prove the local workflow

1. Build the simulator from `appliance-code/tools/platform-api-simulator`. Record its platform source revision and the public API contract SHA-256. Compare the hash to the contract served by the UI image when starting the workspace.
2. Run the existing UI image and the Water Can image behind the simulator's local gateway. Give the customer and provider separate synthetic sessions. Route platform API calls to the simulator and app-owned routes to Water Can. Fail explicitly on unimplemented API operations. Bind the workspace entrypoint to loopback and use resettable test data.
3. Use the actual browser screens to launch Water Can from Explore, show the first delivery slot, add a can and check out in platform Cart. Find that order in the provider's day view. Turn off the booked slot and verify the same order moves to the next slot. Check customer Notifications and Activity, cancel the order and exercise the no-slot scenario. Validate key HTTP exchanges against OpenAPI.
4. Record the image IDs and contract hash for the passing run. Keep the simulator in the developer toolchain.

## Phase 2 — Prove the new UI repo

1. Copy the control-plane UI at a recorded platform revision. Preserve the current UI source and release default during qualification. Preserve URLs, role boundaries, host metadata and the image runtime interface.
2. Carry the generated OpenAPI snapshot and platform revision into `appliance-ui`. Move browser test assets into the UI checkout. Future API changes originate in `appliance-code`; the UI imports a reviewed snapshot, regenerates types and verifies the result.
3. Build and export a standalone UI OCI image. Run the UI checks from the standalone checkout and repeat the Water Can journey with that image. Verify that a local UI rebuild can be tested with the same app and simulator, and that an app rebuild can be tested with the same UI image.

## Phase 3 — Qualify and switch the release input

1. Build a reviewed UI commit for the bundle architecture. Record the UI commit, platform commit, contract hash, app descriptor and OCI digests. Verify compatibility and stage the immutable UI image through the existing release-input OCI handoff. Preserve the image reference and runtime configuration expected by the charts and installer.
2. Assemble a uniquely versioned signed candidate using disposable release infrastructure. Install with `zonctl` on a disposable Ubuntu appliance. Run the same customer/provider journey against real services and synthetic accounts. Verify authorization, persistence across reload and offline operation. Keep the real setup out of this run.
3. After the signed candidate passes, make the standalone UI the default release input. Preserve the previous signed release and its image pin for rollback. Remove the old source in a later reviewed change when the release builder, contract checks and verification jobs demonstrably work from their new owners.

## Cleanup before the next mini-app

The signed build already uses the pinned `appliance-ui` checkout or an
explicit standalone OCI candidate. The operator image-refresh command also
selects `appliance-ui` for the UI image. The last recorded Zonity directory
release used separate platform and UI revisions. The UI's checked-in
`openapi/PLATFORM_REVISION` and the default release source pair can lag the
working branches. Review the exact pair for the cleanup candidate.

The in-tree `services/controlplane-ui` remains a dependency of contract
generation, local platform checks, and some packaging commands. In the
reviewed checkouts, the two UI copies also differ in browser fixture paths.
The standalone checkout already carries its own synthetic browser fixtures,
including the workspace header and advertisement image.
Preserve those standalone fixtures during consolidation.

### 1. Give the platform contract a permanent home

- Keep the OpenAPI sources, compatibility baseline, scenario inventory, and
  generators in `appliance-code`. Put generated public downloads under
  `docs/openapi/public/`, using their existing filenames and relative `$ref`
  paths. Keep the private contract and the generated provider service schema
  with their current owners. Generate the browser validator alongside the
  contract export for `appliance-ui` to import.
- Give `scripts/api-contract/` a locked toolchain of its own for Redocly, YAML,
  schema validation, and generation. Move UI-specific Vite and static-asset
  checks to `appliance-ui`. Keep platform OpenAPI validation, route and policy
  checks, compatibility, and exchange checks in `appliance-code`.
- First generate both paths and prove the public contract bytes and generated
  validator match their current outputs. In the standalone checkout, import
  the artifacts from the reviewed platform revision, regenerate TypeScript,
  and verify that the UI serves `/api-contract-v1.json` and `/api-contracts/v1/`
  as before. Keep the Zonapp Kit export based on its curated platform sources.

### 2. Rewire release, local packaging, and verification

- Update `appliance-release` bundle assembly, candidate validation, source-pin
  checks, and installed API smoke tests to read the neutral contract export
  from the exact pinned platform commit. Update their fixtures together.
  Validate the platform revision, UI provenance, contract hash, architecture,
  and archive before assembling the bundle. Rebuild historical pins with
  their matching release scripts and retain prior signed artifacts for rollback.
- In `appliance-code`, make the local `package-release-input-tar` path consume
  an explicit UI archive and reference through `archive-release-input.sh`.
  Retire `package-ui-image-archive` and its legacy exporter once callers have
  moved. Update release component documentation and keep archive-based
  `appliance-run image-refresh` working for UI and backend services.
- Transfer the UI Go, React, browser, coverage, and container build-context
  checks to `appliance-ui`, including their current coverage expectations.
  Remove the old UI from the platform Go workspace and Makefile loops after
  those checks are running there. Update `verify-api` and coverage inventory
  so the platform still measures its own API behavior and authorization.
- Keep simulator scenarios and API checks with the platform. Run browser
  journeys with a locked Playwright installation owned by the UI checkout or
  supplied explicitly by the test harness. Update the simulator's three
  `verify-*.mjs` scripts and documentation so they can run with the old UI
  directory absent. Preserve the kit's launcher, app-only mode, and pinned
  host UI mode.

### 3. Delete the duplicate UI once both repos stand on their own

- Compare the tracked React, server, asset, and verification files. Carry
  forward any applicable fixes and keep the standalone build and fixture
  ownership. Move the active UI development instructions to `appliance-ui`
  and update `PROJECT.md`, `AGENTS.md`, and active runbooks across the repos.
- In a disposable checkout, run platform `make verify` and `make verify-api`
  with `services/controlplane-ui` absent. Run UI `make verify` and
  `make verify-browser` with no sibling platform checkout. Check that the
  active build paths, documentation, and test entry points resolve from the
  correct repo. Then delete the old source and the temporary duplicate exports.
- Keep chart and installer consumers of `artifacts.uiImage` working through
  the existing archive and runtime contract. The UI still ships in the
  appliance bundle. Leave server-side app routing, authorization, and Open
  WebUI integration in their current owners.

### Ready for the next mini-app

- Produce a signed bundle from the reviewed platform/UI pair and qualify it on
  a disposable appliance. Verify the install and supported upgrade path, image
  preload, launch, served contract hash, and the four sign-in audiences.
- Exercise UI-only, app-only, and integrated simulator modes. Run Water Can
  ordering and provider fulfillment and Bills office access and roster flows
  on the disposable appliance. Verify API denial cases and offline asset
  loading. Keep online and LAN-only build modes on the same packaging path.
- Onboard the next app using the versioned kit, supported workspace header,
  simulator, reviewed app descriptor, and pinned OCI artifact. Keep its
  screens, data, and rules in its own repo. Inventory any remaining
  Water Can-specific platform code separately and establish its consumers and
  replacement before proposing a move. This cleanup covers the standalone UI
  cutover and the mini-app development inputs it shares.

## Development and release boundary

```text
Browser or API test → Local simulator gateway → Platform API scenario
                             │
                             ├─ Platform UI container, optional
                             └─ Zonapp containers, optional
                                   └─ Scoped context → Simulator
```

The internal UI team uses the standalone UI checkout and the common launcher.
An app team can use the same launcher, simulator image, OpenAPI and shared
workspace assets. The standalone UI image lets them exercise the integrated
shell with their app. They can also use API-driven flows without a UI image.
Both development paths use the same public routes as the installed platform.

The simulator currently covers synthetic sign-in and customer onboarding,
Service Provider and Zonity Admin Team setup, operator provider access review
and catalog changes, the Geo editor and snapshots, Water Can commerce, and the
Bills office assignment and roster. The app containers run their own
production code. The simulator returns HTTP 501 for unsupported
platform operations. Add coverage by complete user journey, including the
required platform operations, failure cases, and OpenAPI checks.

The signed release pins the platform revision, UI revision and app images.
Verify each integrated journey against real services on a disposable appliance
before certifying the bundle. The simulator is a development image and does
not ship in an installed appliance. See the [workspace commands](../tools/platform-api-simulator/README.md).
