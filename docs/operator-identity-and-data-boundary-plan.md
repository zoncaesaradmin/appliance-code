# Operator identity and data-boundary plan

This document records the boundary between appliance administrators, ordinary
control-plane users, operator users, providers, and customers. It complements
[ADR 0014](adr/0014-single-operator-account.md), which defines the single
operator-account boundary of an appliance.

## Decision

An appliance keeps one central control-plane identity store, but it does not
treat every local user as an operator user.

This is an initial fresh-install design. Development and test targets will be
factory-reset before applying it. Upgrade migration, legacy-user conversion,
and preservation of pre-existing operator data are outside this phase.

- The bootstrap administrator is an appliance/control-plane administrator.
- An ordinary control-plane user is a user created by an administrator for a
  non-operator role such as viewer, developer, or automation.
- An operator user is a user explicitly created or admitted for the operator
  workspace and recorded in the operator-user registry.
- A provider user belongs to a provider and is owned by the provider domain.
- A customer/member belongs to the application domain and is owned by the
  customer/application services.

The administrator may continue to create ordinary control-plane users. Adding
operator users must not remove or narrow that existing administrator function.

## Identity storage

The control-plane database remains the source of truth for authentication and
authorization:

```text
control-plane database
├── control-plane users, credentials, sessions, and tokens
├── roles and permissions
├── administrator users
├── operator accounts
└── operator-account memberships
```

The `operator_account_memberships` registry is separate from the general
control-plane user record. It contains only users admitted to the operator
workspace and includes the operator-account partition key, creator, state, and
timestamps. It does not contain passwords or session material.

The target logical shape is:

```text
control_plane_users
  id, username, display_name, state, credential_version, ...

operator_accounts
  id, display_name, state, created_by_user_id, ...

operator_account_memberships
  operator_account_id -> operator_accounts.id
  operator_user_id -> control_plane_users.id
  created_by_user_id -> control_plane_users.id
  state, created_at, updated_at, ...
```

The existing role assignment remains important, but the operator workspace
requires both an operator role and an `operator_account_memberships` record. This avoids
turning a general-purpose permission or role assignment into an accidental
operator login.

The administrator console should expose separate views for:

1. General control-plane users.
2. Operator users.

The general-user API is `/api/v1/users`; the operator-user API is
`/api/v1/operators`. They must not share a list response, because an ordinary
control-plane user must never appear to be operator staff merely because both
records live in the central identity database.

The administrator remains allowed to create and manage both according to the
administrator authorization policy. An operator user does not automatically
become an administrator or a general appliance user.

## Login and authorization boundary

The browser entry point selects an authentication audience, but the backend
must enforce it:

| Entry point | Required audience | Required identity | Result |
| --- | --- | --- | --- |
| Administrator console login | `administrator` | Administrator role | Appliance and control-plane administration |
| `/operator/login` | `operator` | Operator role plus `operator_users` membership | Operator workspace only |
| `/provider/login` | `provider` | Provider-domain identity | Provider workspace only |
| `/app/login` | `application` | Customer/application identity | Customer workspace only |

An administrator's valid password must not be accepted by `/operator/login`.
Likewise, an operator user's credentials must not open the administrator
console. The login response and session token carry the audience, and protected
API routes validate that audience in addition to ordinary permissions.

The username must never decide whether a user is an administrator. Role and
membership data are the source of truth.

## Business-data ownership

Authentication identity and business-data ownership are separate concerns. An
operator user may access data owned by several services, but that does not mean
the data should be copied into one operator database.

```text
control-plane database
└── identity, roles, sessions, operator-user registry, appliance administration

provider database
└── provider organizations, provider memberships,
    provider-owned configuration and audit

offering database
├── foundation: definitions, operator availability, participation and approval history
└── commerce: existing configurations, coverage and orders

future operator database, only when needed
└── operator-owned settings, workflows, preferences, or records that do not
    belong to provider, offering, Geo, or customer services
```

The current provider and offering boundaries remain in place. Operator APIs
may read or mutate their data through service APIs, using the trusted
`operator_account_id` context. Provider and offering services must not read the
control-plane database directly or accept a caller-supplied operator-account
identifier as authority.

Appliance-wide administrator scope remains usable for appliance configuration.
It is not operator membership. Operator application proxies and ForwardAuth
require an active persisted operator-account membership even when the caller
holds appliance administrator permissions.

The `identity_operator_accounts` table used by Auth Service/Application
Identity is a service-local reference needed by that database's foreign keys;
it is not a second operator-account authority. Fresh initialization seeds the
same `default-operator-account` identifier there for channel and application
records. The control-plane `operator_accounts` row remains the authoritative
business account and lifecycle record.

We should not add an empty operator database merely to mirror the operator UI.
Add it when the operator domain owns durable records that cannot be placed in an
existing service without violating ownership. When added, it must use its own
database credentials and backup/restore boundary and must not contain passwords
or sessions.

## Creation workflow

1. The bootstrap administrator is created during initialization.
2. The administrator creates ordinary control-plane users when needed.
3. The administrator creates or admits an operator user.
4. The transaction creates the central user record, operator-account
   membership, and operator role assignment together.
5. The operator signs in only through `/operator/login`.
6. Operator actions use the trusted operator-account context when calling
   provider, offering, Geo, or future operator services.

The optional release bootstrap may create one test operator through the normal
administrator API. It must not create ordinary users, grant administrator
privileges, or place administrator accounts in the operator-user registry.

## Integrity requirements

- Operator-user creation is transactional across the central user, registry,
  and role assignment records.
- Disabling or removing operator membership revokes the operator's sessions and
  access without deleting provider, offering, or customer business data.
- Deleting or disabling an ordinary control-plane user does not alter operator
  data unless that user is also an explicit operator member.
- Every downstream service derives the appliance operator context from trusted
  authentication middleware, never from browser input.
- Backups and restore reports identify the control-plane identity store and
  each business-domain database separately.
