# Provider and offering onboarding

This workflow uses the [foundation architecture](application-foundation.md) and
[current API contract](provider-offering-api.md). The complete implementation and
cleanup plan is [Application foundation and reusable approvals](application-foundation-plan.md).

1. Initialization creates the operator account; bootstrap operator staff are separate
   from the appliance administrator and share normal operator-membership operations.
2. A provider signs in using provider OTP and completes its business profile directly.
   The provider and initial administrator membership are created atomically.
3. Operator-enabled offering definitions are visible in the provider catalog.
4. The provider administrator requests participation independently of coverage.
5. Authorized operator staff approve/reject the versioned request. Decisions and
   request history are distinct from the provider's participation preferences.
6. Approval leaves participation disabled. The provider explicitly enables it.
7. Enabled participation appears on the provider offerings tab. The full catalog
   remains reachable with Enable offering +, including after approvals.
8. Provider disablement preserves approval/configuration/history; it does not delete
   the provider. Application-specific readiness and coverage requirements belong to
   that application's separately agreed design.

Business tools are platform-owned and independent of operator availability. Provider
staff, customer members and operator staff have distinct scoped authority. Providers
can exist without enabled participation or coverage. No provider-profile approval,
provider-owned channel setup, water-can ordering or delivery workflow is added here.
