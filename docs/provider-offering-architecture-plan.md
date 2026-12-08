# Provider and offering architecture

The current architecture is documented in [Application foundation](application-foundation.md).
The accepted implementation scope, findings, ownership decisions and cleanup gates
are in [Application foundation and reusable approvals plan](application-foundation-plan.md).

The earlier 2026-12-04 design has been superseded. Its duplicate identity/channel
ownership and migration-era recommendations are not current contracts. See the
[API contract](provider-offering-api.md), [UI route map](ui-route-map.md), and
[single-operator-account ADR](adr/0014-single-operator-account.md) for their owners.

Applications have separate domain designs and integrate through foundation APIs or
module interfaces. This foundation includes no water-can business implementation.
