# Adding an application to the offering runtime

## Independently built mini-apps

The kit maintainer builds the archive from the appliance-code checkout.

```sh
npm ci --prefix services/controlplane-ui
make mini-app-kit
```

Give developers `.run/mini-app-kit/zon-app-kit-v1.tar.gz`. The archive's
[README](../mini-apps/kit/README.md) walks through the complete local workflow
from an empty directory through fixture tests and an OCI submission. The
developer uses the extracted kit and their app toolchain. The release team owns
the signed bundle handoff described in the appliance-release Developer Guide.

Product review accepts a descriptor, a pinned OCI archive and the app's OpenAPI
document. The product export checks audience ownership and the archive's target
architecture, pins and numeric user. `--mini-app-input-dir` on the existing
release-input packager carries these inputs into the signed release. The
installer enables selected standalone apps only on application-capable profiles.
Their documents use `/app/mini-apps/<id>/` or `/provider/mini-apps/<id>/` and
their API uses `/api/<audience>/v1/applications/<id>/` behind the corresponding
session bridge. The gateway replaces identity headers on API requests, removes
them from static routes, and strips browser credentials before forwarding to
the private app service. The app cannot set browser cookies through the gateway.
The PWA shell leaves these paths to the browser. Reviewed app JavaScript runs
on the workspace origin and can act with the browser's current audience
session, so product review covers both the frontend and the image.

The v1 standalone template deploys one restricted pod with its own PVC and an
allocated numeric UID/GID. Its PVC binds to the app-owned `2770` directory under
`/data/zon/mini-apps/<id>/` on the bootstrap server. Logs under
`/data/zon/logs/mini-app-<id>/` use mode `2755` and are the documented writable
host mount exception. `zonctl` prepares both directories before applying the
chart, and readiness checks app storage. Appliance backups currently exclude
app-local volumes. Uninstall and backup-authorized reset preserve them, while
factory reset with `--force-data-loss` clears them. Egress is denied and browser
requests use the same-origin platform API when needed. Qualification covers
fresh installs and interrupted fresh-install reruns.
`zonctl verify` checks the recorded workload's readiness, image pin, ingress
route, bound claim and host-directory ownership on the bootstrap server.

## Compiled applications

The offering catalog describes supported concepts. It does not load code, grant
access, or make an application runnable. Generic commerce remains a separate
optional component; a future application does not need an order, price, payment,
Geo dependency, or coverage model. No water-can business workflow is implemented
by this foundation work.

## Ownership and composition

Create an application package with its own operations, repositories and schema.
Its constructor receives narrow interfaces for the owner APIs it actually needs.
Do not import another application's repository or issue SQL against its tables.
Same-process calls may use explicit module interfaces; calls to another service
use its documented internal API. The composition root owns DB pools, shutdown,
timeouts and background workers.

Add a compiled `application.Component` descriptor and handlers in offering-svc's
composition root. Declare its catalog slug, supported audiences, dependencies,
exact route prefixes, synchronous idempotent initialization, and readiness checks.
Application routes use `/api/<audience>/v1/applications/<slug>/…`. The runtime
rejects unknown catalog slugs, duplicate ownership, overlapping subtrees, missing
handlers and missing/cyclic dependencies. Catalog registration alone is insufficient.

Shared customer/provider application prefixes are routed to the runtime using
their respective cookie authentication bridges. They require foundation and
application identity/authentication, independently of commerce and Geo. The bridge
reconstructs trusted identity/account headers with empty business scopes. The
application must authorize its own operations; a valid session is not a business
permission. Unknown applications remain runtime 404s. Operator application entry
support awaits a defined consumer and its authorization contract.

The product chart selects compiled apps through `config.compiledApplications`.
The resolved list goes to `OFFERING_SVC_COMPILED_APPLICATIONS` as a JSON array.
An empty list omits the implementation, its schema initialization and its
application routes. Fresh catalog seeding also skips the omitted compiled app's
operator and provider entry. Shared commerce and non-compiled offerings such
as Water Can and Common fund keep their own entries. Use
`["monthly-fee"]` explicitly when launching a billing-enabled offering service
outside the chart. The identity URL configures the transport.

The production manifest comes from `application.CompiledManifest`; local tooling
exports it through `cmd/module-manifest`. Backend, catalog, UI and API agreement
is checked by `make api-contract`. The synthetic components in composition tests
are test fixtures and must never be added to production catalogs or Helm values.

## API and UI integration

Document operations in the categorized OpenAPI source. Add `x-zon.application`
with the catalog slug alongside owner, audience, permission, capability and
implementation metadata. Shared definitions belong in `source/shared.yaml`.
Use standard problem responses and generated wire types. Specify bounded paging,
conflict/version behavior and idempotency only where those operations require it.
Never turn a browser-supplied account ID into an authenticated principal.

Register the UI component for each implemented audience in
`src/offerings/registry.ts` and declare matching entries in `modules.json`.
The latter is a checked build manifest, not a feature flag or permission source.
Definition-only offerings have neither a UI component nor runnable status.
Every mounted application API prefix needs a contract annotated with its catalog
slug and the audience selected by that prefix. Declare the component's required
capabilities, including those inherited from its compiled dependencies; the local
agreement check rejects missing audience contracts and prerequisite drift.
Resource keys and mutation effects belong beside the application's API adapter.
Publish complete mutation responses directly; invalidate only affected projections.
Preserve drafts, conflict versions, session isolation and inactive-resource behavior.
See [UI resource lifecycle](ui-resource-lifecycle.md).

Appliance administration retains the console palette. Customer, provider and
operator applications use their scoped brand tokens. Preserve explicit login paths
on shared LAN/IP origins, host-based entrypoints, provider manifest identity and
predictable profile/sign-out navigation.

## Approvals and side effects

The approval SDK validates decisions, versions and replay. The application owns
actor authorization, target validity and an atomic transaction containing its
decision, business effect and audit. Reuse the SDK without creating a universal
approval database or inheriting another application's lifecycle.

A request that commits a business change must not depend on a best-effort
notification sent after commit. For an actual durable notification requirement,
write an outbox entry in the same owner transaction. A worker delivers after
commit with a stable event ID, bounded retry/backoff, expiry and observable terminal
failure; consumers deduplicate by event ID. Record effect type and identifiers,
not credentials or OTP plaintext. Define recovery and retention before shipping.
The current participation workflow has no required external notification producer,
so no unused outbox tables, worker or generic event framework are added here.

Existing OTP delivery uses durable JetStream redelivery and a bounded process-local
successful-send cache. It is at-least-once delivery, not exactly-once: a restart or
send/ack failure can duplicate a delivery. Keep the single-replica constraint until
provider-side idempotency or a shared durable delivery store is designed and tested.
An OTP event is not an approval outbox or a distributed transaction guarantee.

Current producer inventory:

| Producer | Current guarantee and failure behavior | Durable-effect disposition |
| --- | --- | --- |
| Offering participation decisions | Decision, enablement and audit share the owner transaction; no external notification is emitted | No outbox producer exists |
| Auth-service OTP challenge | Challenge is persisted, then an encrypted event is published; synchronous publish failure attempts revocation and returns an error. A crash before publish can leave a short-lived unused challenge | User requests another challenge; this is not a consequential business decision or exactly-once delivery guarantee |
| Channel-integration OTP consumer | Durable broker redelivery and bounded process-local successful-send suppression; sender acceptance is distinct from recipient delivery | Shared durable deduplication/provider idempotency is required before increasing replicas |
| Opted-in onboarding outreach | Synchronous sender call; failure is returned to the caller. Existing `sent` response/event names describe submission, not confirmed recipient delivery | No transactional approval notification is promised; keep submission wording honest |
| Inbound channel replies/actions | Synchronous responses after identity interaction, with process-local webhook deduplication and failure accounting | Reply failure can require retry and may duplicate a submission; no exactly-once reply or notification outbox is claimed |

Existing auth, messaging, OTP delivery, outreach and webhook tests exercise these
paths. Crash-safe commit-plus-notification dispatch remains a prerequisite for an
application that actually requires that guarantee; it is not claimed as shipped.

## Checks and release

- Test owner SQL constraints, scoped access, failure paths and concurrency with
  private temporary PostgreSQL fixtures; never use a runtime DSN for local tests.
- Exercise success and denial through real HTTP and add required status receipts
  to `scenarios-v1.json`. Do not inherit legacy owner-test-only exclusions.
- Test module readiness, route ownership, UI audience entries and mutation request
  budgets. Test another account and each wrong audience, not just an empty session.
- Run `node scripts/api-contract.mjs bundle` and regenerate UI OpenAPI types after
  contract edits. Review generated public/private bundles and compatibility checks.
- Run `make verify-sdk-vendor` after SDK changes. Regenerate affected consumer
  vendor directories offline and review only intended local SDK differences.
- Run `make verify-api` explicitly for the integrated change. Both release scripts
  run it only with `--verify-local`; default deployment retains artifact and
  installed checks without adding local coverage/integration work.

A new application normally uses the existing signed service/UI images and runtime.
It does not automatically require a pod, installer branch, capability or ingress
rule. A separate runtime is a deliberate operational decision with a producer/
consumer contract review. Install-time origins belong to zonctl configuration;
target DNS names and IP addresses must not be baked into product bundles.
