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
- `auto`: complete the request automatically. This is currently supported by
  offering participation.
- `auto-if-no-admin`: preserve the zone-membership behavior that automatically
  joins a user only when the zone has no active admin.

The file is read once at service startup. An empty path preserves the built-in
defaults for local development and older deployments. Invalid JSON or an
unsupported mode stops the affected service at startup.

Provider offering requests are auto-approved and enabled by default, so a provider
uses one action to request access and start using an operator-enabled offering.
Set `offering-participation: manual` when an operator review queue is required.
The policy controls new requests. It does not rewrite existing request history
or change already-approved memberships and participations.
