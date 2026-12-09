# Operator-account terminology and implementation plan

This is the implementation checklist for the single-operator appliance model.

The administrator may create ordinary control-plane users in addition to
operator users. The identity and data ownership details for that distinction
are recorded in [Operator identity and data-boundary plan](operator-identity-and-data-boundary-plan.md).

## Canonical model

| Concept | Meaning | User-facing term |
| --- | --- | --- |
| Operator account | The persisted business and authorization boundary of one appliance | Operator |
| Operator user | A human control-plane login linked to an operator account | Operator user |
| Zone | A physical Geo microzone | Zone or microzone |
| Provider | An independent organization that supplies offerings | Provider |
| Offering | A provider's customer-facing catalog item | Offering |

There is no tenant layer. `operator_account_id` is the stable identity of the
persisted operator organization and is used as the partition key in Geo,
provider, offering, and application-identity data. The default value is
`default-operator-account`; the console does not ask the user to choose it or
show it.

## API and service changes

- `/api/v1/operators` is the operator-user administration API.
- `/api/v1/users` is the general control-plane user administration API.
- General control-plane user administration remains available to the
  administrator; it is not replaced by operator-user administration.
- Operator-user creation accepts `username` and `password`; one transaction
  creates the control-plane user, membership in the trusted active operator
  account, and the `operator-member` role. Creation and listing validate that
  persisted account rather than selecting a default inside the service. The
  browser cannot supply an account preference.
- Tenant routes, tenant-member routes, tenant roles, and tenant storage are
  removed.
- Authenticated control-plane requests derive the operator account from the
  principal and pass it only through trusted service headers.
- Geo contracts use `operator_account_id` and `access_scope` values `operator`
  or `platform_shared`.
- Application Identity keeps operator account on channels, memberships,
  onboarding state, and discovery records because those records still need a
  durable application boundary.

## UI changes

- Admin has one `Operator users` entry.
- The page creates and lists operator users; there are no tenant or member
  administration pages.
- Geo pages do not show tenant IDs, operator IDs, or operator-account IDs. The
  authenticated operator context is implicit and read-only.

## Fresh-install model

- The control-plane schema contains operator users, roles, credentials, and
  appliance state; it contains no tenant table or tenant binding.
- Geo and application-identity schemas use `operator_account_id` only where a
  durable operator-account partition key is required.
- The default operator account is created automatically during initialization.

## Boundaries kept separate

Packaging capabilities determine what is present in the signed appliance
bundle. Operator configuration determines which packaged offerings are
enabled. A zone may later select a subset of enabled offerings. Provider
identity and provider-owned state remain separate from operator users and
operator account.
