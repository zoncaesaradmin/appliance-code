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
