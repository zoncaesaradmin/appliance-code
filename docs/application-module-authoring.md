# Authoring a standalone Zonapp

Start with the [public Zonapp Kit](https://zonity.in/developers/) and its
[README](https://github.com/zoncaesaradmin/zonapp-kit/blob/main/README.md). Author and test the app in its own
repository. Use the [appliance release guide](https://github.com/zoncaesaradmin/appliance-release/blob/main/docs/developer-guide.md#ship-reviewed-mini-apps-in-a-regular-appliance-release)
to qualify the app and pin its reviewed artifacts in a release.

## App and platform ownership

An app owns its screens, API contract, data and authorization decisions.
Use documented platform APIs for identity, provider roles, Zonity membership,
offering participation, and any shared commerce your app uses. Keep each
app's storage behind its own API. A catalog definition describes an offering.
Operator availability and provider participation are separate platform decisions.

Use the kit's [visual action tiles](https://github.com/zoncaesaradmin/zonapp-kit/blob/main/README.md#make-the-main-actions-easy-to-recognize)
for common destinations. During app review, check the main task at 320 px.
Look for recognizable icons, short labels, full-surface taps and visible
keyboard focus. Keep essential status and recovery cues available to screen readers.

The signed app catalog drives the workload, workspace navigation and routes:

| Audience | Screen | API |
| --- | --- | --- |
| Customer | `/app/mini-apps/<id>/` | `/api/customer/v1/applications/<id>/` |
| Provider | `/provider/mini-apps/<id>/` | `/api/provider/v1/applications/<id>/` |

Zonity Admin Team uses the Provider transport with a separate, reviewed Admin
Team app binding. It grants capabilities for one selected Zonity and allows
roster reads only for Admins. Apps using the private `office-context` endpoint
depend on Application Identity for these grants and the roster.

The gateway forwards API requests with trusted audience identity and strips
browser credentials before sending them to the app. Static app routes strip
identity headers. The gateway also strips app-issued cookies. App handlers
authorize account, actor, and record access. Reviewed browser code runs on
the workspace origin, so review covers its use of the current audience
session as well as the container image.

Bills keeps billing records and decides which billing actions to allow.
The private provider context supplies verified provider and participation facts.
The platform serves active member data only for a reviewed app and a currently
authorized provider administrator of the linked Zonity. Water Can
uses the shared menu, cart, checkout and order APIs. The app code for both
lives in their own repositories.

The [Zonity Admin Team cutover plan](zonity-office-plan.md) moves Bills
to Zonity-scoped Admin Team authority. This guide describes the current provider
context contract until the Admin Team app grant and signed routing ship.

The platform catalog keeps the Water Can offering available to shared commerce
when the standalone app is omitted. The platform controls availability and
participation in either configuration. The app provides a Water Can workspace
and uses the platform's existing item coverage screen.

## Runtime and storage

Every signed Zonapp declares stateless or managed PostgreSQL storage and
concurrent-replica safety. Helm runs one replica in the singleton profile and
two on separate enrolled servers in the HA profile, with a numeric UID/GID
and a read-only root filesystem. Runtime logs use
`/data/zon/logs/mini-app-<id>/` with mode `2755`.

PostgreSQL apps use an isolated logical database and connection Secret from
the platform provider. The installer prepares log directories and verifies
the running app, replica count, image pin, ingress, database connection and
log ownership. Browser calls use the workspace origin. Server egress permits
only the reviewed platform endpoints and the app's managed database route.
The signed chart carries reviewed context bindings independently of app metadata.

Managed Zonapp databases are included in portable PostgreSQL recovery sets.
Apps initialize their own schema idempotently during normal startup.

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

Author app operations in the app repository's OpenAPI document. Run kit
validation and test each declared audience, denied requests, account isolation,
and durable data where applicable. The release guide owns the reviewed
three-file handoff and fresh-install qualification.

For platform APIs used by apps, update the categorized platform OpenAPI sources
and run `make api-contract` and `make verify` in this repository.
