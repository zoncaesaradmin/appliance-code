# ADR 0014: One operator scope per appliance

- Status: Accepted
- Date: 2026-12-04
- Supersedes: ADR 0013's operator/tenant hierarchy

## Decision

An appliance represents one operator scope. The product uses **operator** for
the organization that owns and operates the appliance and **operator user** for
a human control-plane account. There is no tenant entity, tenant membership,
tenant administrator role, tenant creation API, or tenant UI.

`default-operator-scope` remains a stable internal scope marker for Geo and
application-identity records. It is not selected by a browser, entered by a
user, or displayed in the console. The authenticated control-plane principal
supplies the trusted operator-scope context to downstream services.

Operator users are created through the existing operator-account API and UI.
The request requires only a username and password; the new account receives
the operator-member role. The appliance bootstrap administrator remains the
only account allowed to manage operator users and roles.

Geo zones, application-identity channels, memberships, onboarding records,
and offerings use `operator_scope_id` where a durable scope key is needed.
This is an internal data boundary, not a second business entity. Geo access
scope values are `operator` and `platform_shared`; the former replaces the
old `tenant` value.

## Required changes

- Remove control-plane tenant tables, tenant bindings, tenant services, tenant
  routes, tenant roles, and tenant/member pages.
- Keep operator-account identity IDs for resource addressing and auditing, but
  remove operator-scope IDs from public account/session representations and
  from user-facing Geo screens.
- Forward only `X-Appliance-Operator-Scope-ID` and
  `X-Application-Operator-Scope-ID` in trusted service-to-service requests.
- Migrate existing Geo `tenant_id` data to `operator_scope_id`, map old
  `tenant` access values to `operator`, and preserve zone/user/application
  records during upgrades.
- Keep provider and offering boundaries separate from operator scope. Package
  capabilities decide what is shipped; operator configuration decides which
  offerings are enabled; zones may later select a subset.

## Consequences

There is one authorization boundary to explain and operate. No tenant setup is
needed after installation: the bootstrap administrator creates additional
operator users if required, and those users operate on the appliance's single
scope. Future multi-instance or hosted isolation can introduce a higher-level
deployment boundary without reintroducing tenant terminology into this
appliance model.
