# Zonity Admin Team implementation plan

**Status** Work enrollment, shared-channel routing and Bills authorization
through the Admin Team are implemented for local qualification. Internal
Provider remains available during cutover. The
[Zonity Admin Team ADR](adr/0015-zonity-office.md) governs naming, membership,
approval, shared sign-in, exclusive work types per phone, WhatsApp routing
and authority. This plan targets fresh installs. Existing installations
need a separate migration decision before they adopt the new contract.

## 1. Capture the baseline and map the cutover

Record the current behavior of customer sign-in and WhatsApp, provider
sign-in and work, Internal provider setup, operator Zonity administrator
assignment, staff permissions and Bills. Include the recent
membership-based setup behavior and the service-provider coverage flows.

Map the consumers of internal-provider records, roles, approval routes,
app context and signed catalog bindings. Use the
[current foundation](application-foundation.md) and [route map](ui-route-map.md)
as the baseline. Record the affected mini-app repos and the release-kit,
ingress and pack inputs before changing their contracts.

The baseline uses the existing Provider and customer OTP lanes, the local
application and provider workflow fixtures, and the Bills kit test.
The original Bills work route reads provider context from
`offering-svc`, which checks Internal Provider participation and uses
Application Identity for the roster. Provider WhatsApp delivered OTPs and
skipped inbound work messages. The signed app lock and app routes keep the
existing customer and provider audiences during cutover.

## 2. Establish Admin Team authority and exclusive work enrollment

Keep verified phone identity in the existing authentication and identity
boundary. Give Application Identity one atomic admission point for the work
type. Make Admin Team creation, provider registration, staff invitations, and
operator grants use that point. Use stable request or enrollment IDs and
idempotent completion. Define recovery for an enrollment reservation when a
downstream grant fails. Every work authorization must fail closed if its
registered work type and the requested domain differ.

Host the Admin Team domain in the existing platform runtime initially, with
ownership of its own roles, appointment requests and audit. Reuse existing
approval mechanics where they fit. Add the operator-owned first Admin and
sponsored additional Admin workflows with explicit operator approval. See the
[operator authority plan](zonity-operator-authority-plan.md). Preserve an
operator recovery path and prevent Staff from granting authority. Recheck
active Zonity membership for Admin appointments and authorized Admin
actions. Leave voting and further role presets for later increments.

**Exit checks** Cover competing first-admin requests, repeated approvals,
verified member and non-member cases, wrong Zonity and account, an
existing Admin sponsoring a second Admin, and the same verified
phone attempting both work types through different grant paths. Confirm a
customer can use the same phone for personal workflows and Admin Team work.

## 3. Route shared work sign-in and WhatsApp by registered type

Reuse the Provider work entry and its OTP flow. After verification, route
enrolled numbers to Zonity Admin Team or Service Provider. Show the work type
and scope and allow selection among authorized Zonities or businesses.
A verified but unenrolled number can start an enrollment workflow. Add
**Set up Zonity Admin Team** for eligible members and role assignment for
authorized team inviters. Keep customer sessions separate.

Use the current customer and provider WhatsApp destinations. Resolve the
provider-side sender's work type before choosing a workflow. Bind work
context to the selected scope, and pass sensitive actions to the
appropriate signed-in workspace. Check that the same phone can place a
personal order on the customer number and access Admin Team or Service Provider
work on the work number.

**Exit checks** Cover two verified phones used by the same person for
different work types, different scopes in the same work type, invitees
without community membership, unknown senders, a stale channel context,
and crossed customer, Admin Team and Service Provider requests.

The MVP WhatsApp work flow reads the enrollment on each message and directs
the sender to their authenticated work workspace. The browser handles scope
selection and sensitive work. No work grants are stored in WhatsApp
conversation state.

## 4. Move community tools and retire the internal-provider path

Introduce reviewed Zonity-scoped capabilities for community apps. Start
with Bills as the dependent app today. Replace its provider context
and offering-based authority with Admin Team role checks and a Zonity-scoped
billing grant. Identity remains the source of the roster. Preserve the
app's data ownership and the resident's access to their bills. Check any
existing internal tool bindings and operator catalog settings on the same
path.

Update the OpenAPI sources and generated contracts, clients, mini-app kit
where the work contract changes, and signed workload routing together.
Keep the current internal-provider setup available during implementation
until the replacement and its dependent apps pass local checks. Then
remove the legacy signup, team-related provider grants and duplicate
UI and configuration in the fresh-install build. Keep provider
registration, staff, offering participation and multi-Zonity coverage
working through their existing domain.

**Exit checks** Prove Admin Team setup and Bills can run without a
provider profile, provider authorization API or provider offering
participation. If the current package selection couples these services,
separate the dependency while retaining shared authentication and channel
plumbing. Verify standard provider and customer flows with the team workspace both
enabled and omitted.

## 5. Verify and complete the cutover documentation

Run `make verify` in each edited platform repo, focused authorization and
storage integration tests, the mini-app contract checks and browser flows
for both work types. For a signed run, use the normal release flow on an
authorized disposable fresh-install target. Check Bills alongside
standard service providers, then verify the Admin Team without provider
services in the agreed test profile.

Publish updated route and operator guidance only when the new workflow is
available. Update the Foundation, UI route map, application authoring and
release dependency documentation together. Keep the ADR as the source for
future changes to identity, enrollment, roles and channels. Record the
chosen package profile and acceptance results before marking cutover complete.

The local Admin Team billing exercise covers issuing from the active roster,
Staff payment recording, recipient visibility, and the denial of crossed
work types and Zonities. Signed fresh-install verification must use a
Bills 0.1.6 image with support for the `office-context` endpoint. Keep the existing billing
route until that run and the provider regression checks pass. The signed
installer currently selects standalone apps with the full application
profile. Proving a signed Admin Team installation without provider
services requires a reviewed profile and installer selection change.
Operator recovery for a team
that loses its last eligible Admin remains part of the cutover.
