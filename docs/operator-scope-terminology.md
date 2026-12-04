# Operator-scope terminology and implementation plan

This is the implementation checklist for the single-operator appliance model.

## Canonical model

| Concept | Meaning | User-facing term |
| --- | --- | --- |
| Operator scope | The single business and authorization boundary of one appliance | Operator |
| Operator user | A human account allowed to use the control plane | Operator user |
| Zone | A physical Geo microzone | Zone or microzone |
| Provider | An independent organization that supplies offerings | Provider |
| Offering | A provider's customer-facing catalog item | Offering |

There is no tenant layer. `operator_scope_id` is retained only as an internal
stable partition key in Geo and application-identity data. The default value is
`default-operator-scope`; the console does not ask the user to choose it or
show it.

## API and service changes

- `/api/v1/operators` is the operator-user administration API.
- Operator-user creation accepts `username` and `password`; the account gets
  the `operator-member` role.
- Tenant routes, tenant-member routes, tenant roles, and tenant storage are
  removed.
- Authenticated control-plane requests derive the operator scope from the
  principal and pass it only through trusted service headers.
- Geo contracts use `operator_scope_id` and `access_scope` values `operator`
  or `platform_shared`.
- Application Identity keeps operator scope on channels, memberships,
  onboarding state, and discovery records because those records still need a
  durable application boundary.

## UI changes

- Admin has one `Operator users` entry.
- The page creates and lists operator users; there are no tenant or member
  administration pages.
- Geo pages do not show tenant IDs, operator IDs, or operator-scope IDs. The
  authenticated operator context is implicit and read-only.

## Upgrade and compatibility

- The control-plane migration removes the old tenant table and account binding
  while preserving operator accounts and their roles.
- Geo migration renames an existing `tenant_id` column, maps old `tenant`
  access values to `operator`, and preserves zone IDs, geometry, revisions,
  and ownership under the single operator scope.
- Application-identity records retain their stable IDs and are not overwritten.
- Fresh install and upgrade converge to the same single-scope model.

## Boundaries kept separate

Packaging capabilities determine what is present in the signed appliance
bundle. Operator configuration determines which packaged offerings are
enabled. A zone may later select a subset of enabled offerings. Provider
identity and provider-owned state remain separate from operator users and
operator scope.
