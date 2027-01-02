# Approval policy

The control-plane chart renders one boot-time approval policy file for the
approval-using application services. The source is `approvalPolicy.workflows`
in the chart values.

```yaml
approvalPolicy:
  workflows:
    offering-participation: auto
    zone-membership: auto-if-no-admin
```

Supported modes are deliberately small:

- `manual`: create a pending request for an authoritative reviewer.
- `auto`: complete an eligible request automatically. Domain validation and
  activation prerequisites still apply.
- `auto-if-no-admin`: use the effective eligible Admin Team roster at the exact
  scope. Automatically approve eligible requests when no active Admin exists.
- `auto-if-no-owner`: allow an eligible, uncontested initial ownership claim
  while a unit has no approved owner. Additional claims retain human review.

The file is read once at service startup. Changing the chart policy changes the
pod-template checksum and rolls both policy consumers so the updated rules take
effect. An empty path preserves the built-in
defaults for local development and older deployments. Invalid JSON or an
unsupported mode stops the affected service at startup.

Provider offering requests are auto-approved and enabled by default, so a provider
uses one action to request access and start using an operator-enabled offering.
Set `offering-participation: manual` when an operator review queue is required.
The policy controls new requests. It does not rewrite existing request history
or change already-approved memberships and participations.

See the [Zonity Unit association plan](zonity-unit-association-plan.md) for the canonical named policy list and the [approval implementation plan](zonity-approval-execution-plan.md) for implementation status and DBOS integration.
