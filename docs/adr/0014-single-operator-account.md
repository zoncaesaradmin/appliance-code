# ADR 0014: One operator account per appliance

- Status: Accepted
- Date: 2026-12-04
- Supersedes: ADR 0013's operator/tenant hierarchy

## Decision

An appliance represents one operator account. The product uses **operator** for
the organization that owns and operates the appliance and **operator user** for
a human control-plane account. There is no tenant entity, tenant membership,
tenant administrator role, tenant creation API, or tenant UI.

`default-operator-account` remains a stable internal operator-account marker for Geo and
application-identity records. It is not selected by a browser, entered by a
user, or displayed in the console. The authenticated control-plane principal
supplies the trusted operator-account context to downstream services.

Operator users are created through the existing operator-account API and UI.
The request requires only a username and password; the new account receives
the operator-member role. The appliance bootstrap administrator remains the
only account allowed to manage operator users and roles.

Geo zones, application-identity channels, memberships, onboarding records,
and offerings use `operator_account_id` where a durable operator-account key
is needed.
This is an internal data boundary, not a second business entity. Geo access
scope values are `operator` and `platform_shared`; the former replaces the
old `tenant` value.

## Required changes

- Remove control-plane tenant tables, tenant bindings, tenant services, tenant
  routes, tenant roles, and tenant/member pages.
- Keep `operator_user_id` for human account identity and `operator_account_id`
  for the appliance boundary; neither is user-editable in Geo screens.
- Forward only `X-Appliance-Operator-Account-ID` and
  `X-Application-Operator-Account-ID` in trusted service-to-service requests.
- Create the default operator account during fresh initialization and use its
  `operator_account_id` for default Geo/application records.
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
