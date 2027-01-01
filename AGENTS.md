# Appliance Development Invariants

These rules apply to all implementation and documentation in this repository.

## Project Context

This repository is the product source for the Zon Appliance /
Zonited platform. Read `PROJECT.md` before changing product behavior. The
release repository packages this repository's signed inputs, and `appliance-ctl`
installs them. `appliance-ui` owns the browser UI and image. Check affected
consumers across the repositories.

Current functional boundaries:

- Appliance administrator and general console users are distinct from the
  operator domain. One persisted `default-operator-account` is created during
  initialization; bootstrap operator credentials create a human operator user
  linked to it, and multiple operator staff users may share it.
- `provider-svc` owns provider profiles, provider staff, provider roles and
  platform business-tool preferences. `offering-svc` owns catalog definitions,
  operator availability, provider participation, approval history and existing
  generic commerce. Do not duplicate membership or offering ownership across
  services.
- Follow the accepted [Zonity Admin Team ADR](docs/adr/0015-zonity-office.md) for
  Admin Team and Service Provider enrollment, authentication, roles and channels.
  Enforce exclusive work type for each verified phone and authorize each
  Admin Team action against the Zonity. Keep the current Internal provider
  behavior until the [cutover plan](docs/zonity-office-plan.md) replaces it.
- Provider profile completion is direct and needs no approval. Provider
  offering requests are auto-approved/enabled by default for now; manual policy
  and approval history remain reusable capabilities. Business tools are
  platform-wide and independent of operator offering availability.
- The foundation contains no water-can implementation. New applications must
  use explicit APIs or isolated modules, own their own schemas/rules/screens,
  and must not read another domain's SQL tables or impose universal commerce
  semantics.
- Console, operator, provider and customer sessions are separate audiences.
  Host-based entrypoints are convenient routing only; API authorization remains
  authoritative. Use clean API/service prefixes rather than suffix-based route
  exceptions.
- OpenAPI is the stable product boundary for UI, clients and services. Use
  categorized public sources in `zon-api`; import its reviewed artifacts. Keep
  private definitions and implementation bindings in `docs/openapi/source/`.
  Update handlers, route metadata, clients and conformance tests together.

UI mutations should invalidate and refresh only the affected resource/card or
bounded collection. Avoid full-page reloads and redundant fetches. Preserve
the appliance palette for console UI and the Zonited brand palette for
operator/provider/customer application UI.

For workspace UI, follow the typography and spacing rules in
`appliance-ui/DESIGN.md`. Reuse the existing workspace tokens and
component styles for titles, rows and action groups.

### Frontend workflow

- Start with [the UX guide](docs/frontend-ux.md) and the nearest journey or route
  contract. For a significant change, record the actor, visible scope, primary
  action, first viewport, data source, and applicable states before editing.
- Use the existing workspace shell, semantic tokens and primitives. Look in the
  dev showcase before creating another variant. When a defect recurs, correct
  its shared owner and verify the affected consumers.
- Use `WorkspaceHeader` and `WorkspaceNavigation` for app headers, tabs and
  account destinations. Check the current link on detail routes and after
  browser Back, plus keyboard dismissal and focus return in account menus.
- Use `Icon` and `workspace-icon-control` for icon-only workspace actions. Give
  each control an accessible name with context for repeated actions. Check
  glyph alignment, touch targets, visible focus, and keyboard operation.
- Lead routine actions with familiar icons and short labels. Use a full tile
  as the tap target for a single destination. Keep copy that helps users act,
  understand a status or recover. Check that the main task can be found from
  the visual cues at phone width.
- Use the shared skip link and main landmark in application shells. Test
  keyboard navigation through route changes, dialogs, forms and recovery at
  phone and desktop widths. Keep labels stable, link field errors, and verify
  focus stays visible above sticky navigation. Check 4.5:1 normal text and
  3:1 control and focus contrast on the actual surfaces.
- Use `WorkspaceDialog` for app modals. Verify initial focus, Escape, close
  and cancel actions, and focus return. For a write inside a dialog, cover
  pending, failure, and success, including when the original opener is removed.
- Use `ResourceState` and `ActionFeedback` for app reads and writes. Verify
  loading, confirmed empty, and retry. Preserve valid data and drafts, and
  keep the committed state visible if a follow-up read fails. Follow the
  [feedback guidance](docs/frontend-ux.md#feedback-after-actions) for
  confirmations, retries, and closing a flow after success. For shared recovery
  changes, run the same keyboard and touch flow across the affected audiences.
  Follow the screen-reader recovery pass in the browser verification guide.
- Use `workspace-main`, `workspace-page`, and `workspace-section` for page and
  section layout. Check the shared gutters and heading scale at 320px and on
  desktop. Keep the primary action and relevant context reachable on mobile.
- For visible or interactive changes, run the affected route with synthetic
  fixtures, exercise the main action and recovery, and inspect actual captures
  at the relevant narrow and wide sizes. Run `make verify-browser` in `appliance-ui` after
  `make verify` and use the browser evidence workflow in
  `appliance-ui/verification/README.md`. Report remaining visual,
  accessibility or device gaps. Keep browser dependencies and fixtures local
  to verification and outside production assets.

## Collections and selection

- Model repeatable domain entities as collections even when the first deployment
  or a fixture contains one. Handle zero, one and many results in API consumers,
  state and UI. Use a scalar only when the domain contract guarantees one value
  or when it represents an explicitly selected item.
- Use stable IDs (including scope when needed). Validate a selection against
  the current collection. A sole eligible item may be selected automatically;
  never silently select the first of several unless the product defines that
  default. Preserve server ranking and give users access to the full eligible
  list, using pagination or progressive loading when appropriate.

## Offline-First Product

- V1 has one production package: the complete air-gapped appliance bundle produced by `appliance-release`.
- Installation, startup, normal operation, authentication, builds, registry use, backup, restore, diagnostics, and upgrade must not require public internet access.
- Do not add a connected installer, install-time downloader, remote package repository requirement, phone-home behavior, external license check, dynamic plugin fetch, or background internet updater.
- Every executable, required host package, OCI image, K3s artifact, chart, CRD, scanner database, migration, schema, and static asset required by the released product must be pinned, verified, and present in the signed air-gap bundle.
- Runtime components must remain functional with public egress denied. Tests must exercise this condition.
- Product updates arrive only as new signed offline bundles. Components must not self-update.

## Allowed Network Use

- Clients may access the appliance over its configured local or enterprise network.
- User-directed workflows may access explicitly allowlisted operator-provided services such as an internal Git server, backup target, DNS/NTP service, or future enterprise identity provider. These are deployment inputs, not hidden product dependencies.
- Build definitions must not assume public package repositories or public base-image registries. Required build inputs must be available from the Artifact Server, the submitted context, or explicitly configured internal allowlists.
- Controlled release assembly and development dependency acquisition may use the internet outside the installed appliance, but those actions must produce pinned, verified bundle inputs and must never occur during installation or runtime.

## Packaging Boundary

- This repo owns product code, the canonical Helm chart, workflow templates, compatibility evidence, and signed immutable release inputs.
- `appliance-release` owns the one complete air-gap bundle and host lifecycle tooling.
- Preserve modular interfaces for future change, but do not add package profiles or alternate connected/offline implementation paths in v1.

## Workload Identity And Storage Security

- Run K3s rootful for the initial appliance baseline, but require appliance application containers and workflow workloads to run as non-root.
- Assign fixed numeric UID/GID values for every component and keep them stable across releases; never rely only on Linux usernames in charts, generated workflow specs, diagnostics, or docs.
- Use pod-level `runAsUser`, `runAsGroup`, `runAsNonRoot`, `fsGroup`, and `fsGroupChangePolicy: OnRootMismatch` for application and workflow pods.
- Use distinct per-component UIDs/GIDs and a separate shared filesystem GID for writable storage shared across components or workflow pods. The shared GID must not be the same number as a service UID.
- Use setgid directories and group-writable modes such as `2770` for shared writable storage; never use `chmod 777` as the normal solution.
- Give each service its own PVC unless the storage is genuinely shared. Treat every writable host mount or `hostPath` as a security-sensitive product interface that must be documented, ownership-checked, and preserved or wiped only by explicit lifecycle policy.
- Builder workspace source trees live under `/data/zon/workspaces` and must survive factory reset by default; wipe them only when an explicit workspace-wipe lifecycle option such as `zonctl factory-reset --wipe-workspaces` is implemented, documented, and invoked.
- Runtime service logs live under the appliance data path `/data/zon/logs/<service>/`, not under the system log tree.
- Runtime service log directories are an operator-facing inspection interface: keep them service-owner writable, but host-user readable/traversable, normally mode `2755`. Do not treat them like private shared writable workspace storage.
- Keep application container root filesystems read-only and mount only explicit writable paths.
- Use root init containers only as documented, narrow ownership-preparation or migration mechanisms.
- Validate normal workloads against Pod Security Admission, preferably the Restricted profile. Any required exception, such as a documented host-visible workspace or host log path, must be explicit.
- Installer, health APIs, support reports, and diagnostics must include storage ownership and writeability checks for appliance-owned writable paths, including service log directories and builder workspace storage.
- Test fresh install, upgrade, rollback, backup restore, and machine migration paths when changing UID/GID, storage, PVC, hostPath, or ownership behavior.

## Host Agent Boundary

- Treat the host agent as a host-observability and host-control bridge, not as a container-local inspector.
- New host-agent collection and execution logic must execute on the host OS context. The K3s pod may expose the API, enforce agent-local policy, and forward requests, but it must not become the source of truth for host facts or the place where host-management commands actually run.
- Do not add new host-agent features by scraping additional host files from a mounted host root as the long-term mechanism. Mounted host files may be used only for narrowly documented bootstrap or compatibility cases while the host-execution bridge is being established.
- Prefer an explicit host execution bridge such as a pinned host-side agent or another documented host-context mechanism over ad-hoc per-field inspection inside the container.
- Avoid generic unrestricted shell tunneling from the pod into the host. Prefer a small allowlisted host-operation API with structured request/response types, auditable logging, and explicit timeout/error handling.
- Any change to the host-agent execution model must document the security boundary, required privileges, lifecycle ownership, upgrade path, failure modes, and how the control plane and appliance API remain the only externally exposed entry points.

## Local Verification Discipline

- Any time you edit this repository, run `make verify` in this repository before considering the work complete.
- Apply this even for small code, chart, workflow, test, Makefile, or documentation changes unless the user explicitly tells you not to run verification.
- If `make verify` fails, fixing that failure becomes the first follow-up task before any further feature work or close-out.
- Do not treat the task as done while `make verify` is failing. Either fix the failure or report the exact blocker and the failing log/location.
- Check whitespace before running verification or handing changes to the release runner. Run `git diff --check` for working-tree edits and `git diff --cached --check` for staged edits. After staging the intended commit, run the staged check again before committing.
- Check untracked additions too, especially files created by `go mod vendor` and other generators. Use `git diff --no-index --check -- /dev/null <path>` for each new file when leaving the index untouched. A clean addition can return status `1` because the file differs from `/dev/null`. Fix any whitespace diagnostics before handoff.
- Vendored documentation can contain extra blank lines at EOF. Limit the edit to the reported whitespace, then repeat the checks on the final diff.

## End-To-End Fix Discipline

- Full dependency map, OCI contract, change→check matrix, and done-gate: `.cursor/rules/appliance-cross-repo-e2e.mdc` (always applied).
- Before closing any bug fix that touches packaging, install, image preload, charts, workflows, or cross-repo contracts, walk the full operator path: export → release-input → signed bundle → zonctl preload/import/tag → Helm values/config → control-plane → workflow engine/workload image resolve → observable success.
- A change is incomplete if it only updates one side of a producer/consumer pair (for example packaging writes `registry.local/<name>:bundled` while zonctl still requires annotation == digest pin). Update every dependent check, test, docs/example, and sibling repo in the same fix set.
- Do not treat “make verify passed in one repo” as sufficient when the release flow spans `appliance-release`, `appliance-ctl`, and `appliance-code`; verify each edited repo and explicitly re-check the shared contract.
- Do not hand off another long release-flow run while a known cross-repo contract mismatch remains.

## Change Scope And Frozen-Artifact Discipline

- Do not alter an application catalog reference, third-party image pin, or
  bundled OCI digest merely because an unrelated packaging or release run
  exposed a mismatch. Treat that as a separate defect until its full
  producer-to-consumer chain has been proven and the user has authorized its
  scope.
- A catalog/runtime digest change requires matched evidence for the pinned
  source, online export, offline seeded export, frozen archive, signed bundle,
  and workload consumer. A digest observed in one mode alone is insufficient.
- Before requesting an end-to-end run, inspect the complete diff and report
  any changes outside the requested feature. Revert or isolate unrelated work
  rather than allowing it to ride with the requested change.


## UI To API Observability Contract

- When the browser talks to the UI service and the UI service talks to the control-plane API on the browser's behalf, keep that boundary explicit in code, logs, and documentation.
- Loggers are mandatory runtime dependencies. Service startup or constructor wiring must fail immediately if a required logger is nil instead of silently continuing or creating ad-hoc fallback logger behavior.
- Do not scatter `if logger != nil` or `if Logger != nil` guards through request handling or application flow code. Validate logger presence once at construction/startup time, then use it unconditionally.
- Every UI route that wraps a control-plane REST or MCP call must be documented in an operator-facing mapping document that names:
  - the browser-visible UI route and method
  - the UI handler/function
  - the downstream control-plane method and path
  - the success behavior returned to the browser, such as HTML, fragment HTML, or redirect
- Every new UI route, UI-to-control-plane call, or modification to an existing control-plane API integration must update that mapping document in the same change.
- Runtime observability must let an operator determine whether a browser action stopped at the UI service or reached the control-plane API.
- The UI service and control plane must each write their code-level functional flow logs to their own durable service file under `/data/zon/logs/<service>/application.log`, not only to process stdout/stderr.
- For browser-mediated API flows, runtime logs must show the request that reached the UI or control plane boundary and the response returned there, with enough identifiers to correlate the path across both services.
- Request/response logging for these downstream UI-to-control-plane calls must never leak secrets, bearer tokens, passwords, refresh tokens, or private key material. Redact or omit sensitive fields by default.
- UI handlers should minimize downstream control-plane calls where possible. Avoid redundant preflight fetches, repeated status reads on pages that do not display that data, and extra round-trips when the UI already has the identifier needed to perform the next API action.
