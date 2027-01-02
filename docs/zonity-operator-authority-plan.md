# Zonity operator authority and Admin appointments

Status: agreed implementation scope.

## Authority and approval

The owning operator account is responsible for each Zonity from creation onward. Authorized operator staff can perform the Zonity Admin Team's management actions within that owned Zonity, including maintenance when there is no active Admin. These actions use the operator's authenticated identity and are audited. Membership and administrative grants are separate.

- An active Resident may request Admin appointment under the shared `zone-admin-appointment` policy. The default permits one automatic first eligible appointment when no effective Admin remains. Membership and an appointment request remain independent; activation requires eligibility.
- Multiple eligible requests can be pending. The existing Admin Team reviews additional self-appointment requests. The Operator retains explicit recovery authority, including when a manual bootstrap request has no eligible local reviewer. Recheck membership, user status, Zonity ownership and work-type exclusivity when approving or appointing.
- An active Zonity Admin can invite verified Staff directly and nominate another eligible Resident for Admin. Admin nominations require operator approval. Staff cannot supply authority to another person.
- The operator can appoint Admins or Staff directly, approve or reject requests, and revoke active team grants. To replace an Admin, appoint the new person and revoke the previous grant. Other operators or Zonities have no authority over these decisions. Keep historical decisions and existing active grants for compatibility.
- An operator can maintain the unit directory and resolve unit corrections before and after an Admin is appointed, through the same authoritative directory. The operator can also use the enabled Zonity-owned applications through an explicit, Zonity-scoped operator grant. An operator action retains the actual operator identity in the application's records and uses the application's own business rules.

## User experience

Use **Zonities → Administrators** for selecting an owned Zonity, reviewing current team members and pending requests, approving or rejecting Admin applications, appointing a member by verified mobile number and role, and revoking team access. The same page offers links to unit controls and enabled Zonity tools. The provider workspace shows the resident's pending decision after submitting a setup request and refreshes the current work identity after approval. A pending resident can continue personal customer activity normally.

Keep the existing operator permission for the initial implementation. Later, the operator account can delegate approval, team management, directory management and application actions through separate capabilities. The owning account remains the authorization boundary. Platform console credentials and Service Provider grants follow their existing audiences.

## Implementation and checks

Application Identity owns the Admin Team assignments, appointment decisions and exclusive work enrollment. Reuse the existing Admin Team endpoints and add one operator team-management API scoped to an owned Zonity. Keep the legacy operator Internal Provider assignment API for existing callers, and limit resident-side legacy claims to resolving existing profiles and use the canonical Admin Team API from the operator's administrator screen. Maintain operator-authenticated scope for unit editing and installed Zonapps that support operator Office grants. Bills 0.1.22 is the first such app; earlier Bills releases retain their existing Admin Team routes. Record the actor, candidate, role, decision and timestamps.

Verify conditional first-Admin bootstrap, manual pending recovery and multiple applicants, direct appointment, rejection, subsequent nomination, staff invitation, revoked and ineligible users, operator recovery with no eligible Admin, operator controls before and after appointment, cross-Zonity and cross-account denial, deduplication and retries, and the operator, Admin and customer application workflows. Preserve existing grants and unit membership references.
