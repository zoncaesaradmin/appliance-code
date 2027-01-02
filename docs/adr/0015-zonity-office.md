# ADR 0015 — Zonity Admin Team authority and work identity

Status **Accepted product decision. Implementation planned.** The existing
Internal provider workflow remains the current implementation until the
[cutover plan](../zonity-office-plan.md) is complete.

## Ownership and roles

**Zonity Admin Team** is the group responsible for a Zonity and the workspace
where it carries out that work. A service provider is a business or
individual that offers services to one or more Zonities. Customer
membership, Admin Team authority and provider staff access are separate
relationships linked by the canonical application user ID from the
verified mobile number.

GeoData remains authoritative for the Zonity ID and its owning operator
account. Application Identity owns the application identity and community
membership. Admin Team assignments and appointment requests are scoped to the
Zonity and its owning operator account. The provider store continues to own
service-provider profiles and staff. Admin Team authorization and community
tools depend on Zonity-scoped roles and capabilities. A provider profile
or offering participation grant cannot supply Admin Team authority.

| Role | Eligibility and authority |
| --- | --- |
| **Admin** | Must remain an active member of that Zonity. Manages the team and appoints Staff. Receives the team capabilities defined for the role. |
| **Staff** | May be an invited non-member worker. Has permissions for assigned work in the inviting Zonity. A team invitation leaves community membership unchanged. |

An active Resident member may explicitly request Admin appointment. Under the
shared `zone-admin-appointment` bootstrap policy, the first eligible request
can auto-approve while there is no eligible Admin. Existing Admins review
subsequent self-appointment requests. An explicitly manual policy may require
operator recovery when no local team is available. Joining a Zonity and
requesting Admin access are separate workflow decisions. Activation creates
the team and grant atomically and rechecks the candidate's eligibility.
See the [shared approval implementation plan](../zonity-approval-execution-plan.md)
for the revised policy and adjacent nomination, correction and removal work.

An existing authorized Admin can nominate another eligible Resident for an
operator-approved Admin appointment or invite a verified Staff member directly.
The owning operator may directly appoint, approve, reject or revoke team grants
and can exercise the Zonity's management controls independently of its team.
Every action is scoped to the owned Zonity and records the actual actor. Existing
Appoint/Staff records remain traceable. See the [operator authority plan](../zonity-operator-authority-plan.md)
for the detailed workflow and later granular operator permissions.

## Shared work sign-in and the phone rule

Reuse the Provider work entry at `/provider/login`, mobile OTP plumbing and
Provider WhatsApp number. The two work choices are **Zonity Admin Team** and
**Service Provider**. The Admin Team retains the stored work type `office`,
the `/provider/office` workspace route, and the `office.*` permissions.
Keep the selected work type and the current Zonity or business visible
throughout the work session. Issue each work session for exactly one
registered work type and reject work requests when that binding or its
grant changes. The customer app remains the entry for personal use.
Keep customer and work sessions distinct, even for the same user.

One verified phone number can have **one work type on the appliance** at a
time. Apply that rule across all Zonities, provider organizations and
channels. An Admin Team phone can have roles in several Zonities, and a
Service Provider phone can represent several authorized businesses. The user selects the applicable scope when more
than one is available. Serving multiple Zonities remains a provider
coverage decision.

A person doing both kinds of work must verify a different phone number for
the other work type. An Admin's work phone must resolve to their active
Zonity membership. Normally they keep their member phone for
customer and Admin Team activity and use a business phone for Service Provider
work. A second phone creates a separate phone-backed identity. Roles and
memberships are assigned to the verified identity through their normal
workflows.

Application Identity owns a durable enrollment keyed by the canonical
application user ID for the normalized verified phone. Enforce exclusivity
atomically when reserving or granting a work type, including onboarding,
invitations, operator actions and retries. At sign-in and on each work
operation, resolve the registered work type and authorize the specific
Zonity or business. Hostnames, labels, route choices and browser-supplied
scope cannot grant authority. The MVP rejects conflicting enrollment.
An eventual operator-controlled change of work type must first retire the
old grants and invalidate their sessions and channel context.

## WhatsApp and record scope

Keep the existing **customer WhatsApp number** for personal workflows and
the **provider WhatsApp number** for work. On the work number, resolve the
verified sender to the registered work type before routing to the Admin Team or
Service Provider. Unknown or ineligible senders receive sign-in or
enrollment guidance. When several valid scopes exist, have the user select
one explicitly. Conversation state and deep links carry the work type and
scope and must be reauthorized. Message wording and a shared destination
number cannot grant work access. Admin Team actions that open in the app
use the team work context.

Personal orders and bill reads use the customer's account and identity.
Admin Team actions use the owning operator account, Zonity and acting user.
Service Provider actions use the owning operator account, provider and acting
user. Audit writes in the owning domain with those attributes. Bills
continues to own its billing schema and rules. It scopes bills to the
Zonity and grants access through the recipient identity or Admin Team permissions.
The platform supplies those permissions and the authorized Zonity roster.
