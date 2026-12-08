# ADR 0014: One operator account per appliance

- Status: Accepted
- Date: 2026-12-04
- Supersedes: ADR 0013's operator/tenant hierarchy

## Decision

An appliance represents one operator account. The product uses **operator** for
the persisted organization that owns and operates the appliance and **operator
user** for a human control-plane login. The bootstrap administrator is an
appliance administrator; it is not operator staff. The bootstrap operator and
later operator staff are separate operator-user identities linked through
`operator_account_memberships` to the same operator account. There is no tenant
entity, tenant membership, tenant administrator role, tenant creation API, or
tenant UI.

`default-operator-account` is created as a real account row during fresh
initialization. It has no password and is not a login identity. It is not
selected by a browser, entered by a user, or displayed in the console. The
authenticated control-plane principal resolves the persisted membership and
supplies the trusted account context to operator application services. An
appliance administrator may resolve the appliance's account scope for appliance
configuration, but that does not grant operator membership or application access.

Operator users are created through the existing operator-user API and UI. The
request requires only a username and password; the transaction creates the
control-plane login, its operator-account membership, and the operator-member
role together. The appliance bootstrap administrator remains the only account
allowed to manage operator users and roles.

Geo zones, application-identity channels, memberships, onboarding records,
and offerings use `operator_account_id` where a durable operator-account key
is needed.
This is an internal data boundary, not a second business entity. Geo access
scope values are `operator` and `platform_shared`; the former replaces the
old `tenant` value.

Application Identity/Auth Service may keep a service-local
`identity_operator_accounts` reference row for its own foreign keys. That row
must use the same stable ID and is not an independent account or bootstrap
authority; the control-plane `operator_accounts` row is authoritative.

## Required changes

- Remove control-plane tenant tables, tenant bindings, tenant services, tenant
  routes, tenant roles, and tenant/member pages.
- Keep `operator_user_id` for human account identity and `operator_account_id`
  for the appliance boundary; neither is user-editable in Geo screens.
- Forward only `X-Appliance-Operator-Account-ID` and
  `X-Application-Operator-Account-ID` in trusted service-to-service requests.
- Rename the old human-login `operator_accounts` table to
  `control_plane_users`; use `operator_accounts` only for persisted business
  operator organizations.
- Create the default operator account during fresh initialization and use its
  `operator_account_id` for default Geo/application records.
- Resolve the provider's operator account from a candidate-account list. V1
  requires exactly one distinct account and returns that stable account ID;
  operator-user IDs are never used as the provider's account ID.
- Keep provider and offering boundaries separate from operator account. Package
  capabilities decide what is shipped; operator configuration decides which
  offerings are enabled; zones may later select a subset.

## Consequences

There is one authorization boundary to explain and operate. No tenant setup is
needed after installation: the bootstrap administrator creates additional
operator users if required, and those users operate on the appliance's single
operator account. Future multi-instance or hosted isolation can introduce a higher-level
deployment boundary without reintroducing tenant terminology into this
appliance model.
