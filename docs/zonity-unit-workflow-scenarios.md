# Zonity and Unit workflow scenario catalogue

**Status** Pre-implementation acceptance specification. This catalogue accompanies the [architecture and named policy inventory](zonity-unit-association-plan.md). It describes expected behavior to be translated into domain, API, browser and recovery tests after the workflow design is accepted. No executable tests are added at this stage.

## 1. Foundations to keep consistent

One application identity represents a person. The person can have a Zonity membership, independent occupancy and ownership associations for published Unit IDs, and optional scoped Admin grants. Ownership, occupancy and Admin grants have independent histories. All use the same policy and decision lifecycle, with domain-specific eligibility and mutation rules. First admission or ownership can be accepted automatically; an automatic decision is recorded and visible to the authorized team. An active approved owner of the exact unit is required for Unit Admin authority. First-owner approval accepts a self-declared association under policy; it is not evidence of legally established title.

The policy catalogue identifies defaults, authorized reviewer scopes and the difference between automatic decisions and explicit rejections or corrective decisions. Admin team membership, ownership eligibility, published unit identity, owning-account authorization and the membership admission limits are facts or constraints to reevaluate, not approval modes that a permissive configuration can bypass. Existing published unit names remain selectable identifiers, and only authorized directory editors can create, rename, retire or restore units.

### Design review findings and initial decisions

| Finding | Initial architecture decision |
| --- | --- |
| Membership type, occupancy and Admin role were easily conflated | User selects the unit relationship and optionally requests Admin access; Zonity membership classification is determined by the server. The separate facts can have independent decisions. |
| Counting requests can produce false reviewers or competing first grants | Count only effective eligible active members and Admins in the exact scope, and active approved ownership facts. Commit the first-owner and first-Admin decisions under the applicable scope lock. |
| Current membership bootstrap checks a legacy Zonity-admin table, while the implemented team uses separate Office assignments | Use the effective current Admin Team roster for both `zone-membership` and `zone-admin-appointment`; design one authoritative team role source for the clean-install schema. The actual team and its membership/work eligibility must determine review authority. |
| The implemented customer unit picker currently requires active membership, its selection is a direct update, and unit directory access is residential-only | Reuse the picker in eligible pre-join discovery, add scoped association workflows and commercial support, and maintain directory authorization and privacy independently. |
| A first ownership claim might stop onboarding when no Zonity Admin exists | `auto-if-no-owner` accepts an eligible uncontested first active claim regardless of team presence. Subsequent owner claims and disputes require Zonity Admin review. Any change becomes visible and auditable. |
| A user may withdraw after a move request is pending or conflict with the existing one-resident/one-non-resident limit | Keep current limits as the independent `zone-membership-eligibility` rule for initial implementation. An explicit move can replace an old membership atomically when the destination becomes approved; an ordinary join never implicitly removes an old one. Self-withdrawal is still available. Review that product limit separately if ownership memberships in multiple distinct Zonities are required. |
| A new policy or changed reviewer roster could unintentionally rewrite earlier outcomes | Retain the request's policy revision and completed decision history; recheck live eligibility and roster. Apply new configuration to future requests, or explicitly reevaluate a pending request with an audit event. |
| One person can be a resident, owner, Admin, provider representative or Staff across different contexts | Authorize the role and exact scope independently. Unit Admin operates in the customer identity context; Zonity Admin retains existing work-type and eligibility rules. Ownership alone never creates Unit Admin or provider authority. |
| Additional ownership, disputes, and prior revocation could be bypassed once a roster becomes empty | Additional or contested ownership claims retain their review requirement. A deliberate revoke requiring recovery is not equivalent to voluntary withdrawal. An unresolved contention is a scoped case, not an arbitrary assertion that automatically blocks access. |
| Approval alone can be mistaken for an active grant | Activation checks domain prerequisites atomically. Revocation and suspension are separate from the historical approval, and retries cannot grant authority twice. |
| Notification failures may block the onboarding path or produce duplicates | Publish decision and notification event together; deliver asynchronously with deduplication. Existing and future authorized reviewers see the durable decision history. |

### Coverage dimensions

Each scenario below is a representative outcome. Before constructing the automated suite, exercise the applicable combinations of these independent dimensions rather than assuming a specific screen or request order is the workflow.

| Dimension | Values to combine |
| --- | --- |
| Scope | Zonity, published residential unit, published commercial unit, another unit in the same Zonity, another Zonity, another account |
| Actor | First-time verified user, existing member, occupant, non-occupying owner, approved owner-occupant, eligible Admin, Staff, Operator, suspended user, unrelated user |
| Membership/roster | No members, members without an eligible Admin, one active Admin, multiple Admins, only pending/ineligible Admins, approval or revocation in flight |
| Ownership | No approved owner, one approved owner, co-owners, pending second claim, unresolved dispute, voluntarily vacated unit, previously revoked ownership, suspended owner's identity |
| Policy | Default conditional bootstrap, `auto`, `manual`, unsupported configuration, changed policy revision, scoped parent recovery |
| Request state | New, waiting for prerequisites, waiting for review, approved awaiting activation, effective, rejected, withdrawn, superseded, suspended, revoked |
| Operation | Join, approve/reject, add/amend/remove association, ownership claim or dispute, Admin request/appointment/revocation, invitation/acceptance, move, leave/rejoin |
| Timing | Sequential, concurrent same-scope, concurrent cross-scope, duplicate network request, stale screen or decision, interruption, policy/roster or directory change |
| Entry point | Existing customer discovery surfaces, WhatsApp mobile handoff, My Zonities, Unit Admin Team, Zonity Admin Team, Operator recovery, direct API |

## 2. Discovery, identity and canonical unit selection

Admission must use authenticated, eligible discovery and published unit IDs. This applies before any approval policy is evaluated.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| ID-01 | First OTP-verified user has no memberships | Account exists and discovery is available. Signing in alone establishes no Zonity, unit, ownership or Admin grant. |
| ID-02 | Repeated OTP login or channel handoff for the same verified identity | Resolve the same application user. No duplicate memberships, ownership or roles from additional channels. |
| ID-03 | Unauthenticated, expired, suspended or wrong-audience session submits onboarding | Reject authorization or require the correct sign-in. No request/grant/notification is created from an unauthorized write. |
| ID-04 | Forged user ID, role, unit ID or account in body or header | Derive actor and canonical scope on the server. Reject mismatched or unauthorized values even under automatic modes. |
| ID-05 | New join selected by GPS or existing manual map pin | Both use the same server-validated discovery and join-radius rules. A selected location is eligibility input, not occupancy or ownership verification. |
| ID-06 | Join outside permitted radius, invisible or deleted Zonity, or stale discovery link | No membership grant; present valid discovery recovery. A transient GeoData failure must not be interpreted as authoritative deletion. |
| ID-07 | Existing admitted member later uses their unit outside the original discovery radius | Existing membership and scoped authority are checked without requiring a new nearby-join location for existing-member actions. |
| ID-08 | Platform-shared Zonity appears in discovery | Follow current visibility/admission rules and canonical owning scope. A shared view grants no management or reviewer authority over another account. |
| ID-09 | Identical text `145-001` exists in many Zonities or units across accounts | The selected stable unit ID and owning Zonity determine the association. A matching name cannot authorize any other unit. |
| ID-10 | Unit ID belongs to another Zonity, is fabricated, unpublished or already retired | Reject selection and refresh the authorized directory. No claim or association is fabricated. |
| ID-11 | Directory missing, empty, or user's unit not listed | Permit the documented membership-only declaration path; show unit association outstanding. No Unit Admin or ownership grant from the declaration. `unit-directory-correction` is a scoped manual report, not publication. |
| ID-12 | No nearby Zonity exists | Existing `zone-creation-request` workflow can request review by an Operator. No user-created Geo boundary or membership to a nonexistent scope. |
| ID-13 | Unit renamed after search or while an application is pending | Revalidate stable ID and active status. Return the current canonical name and preserve identity. A retired/replaced ID cannot be selected on the basis of its old label. |
| ID-14 | Large directory, repeated pages, filters, empty search results, slow or failed query | Bounded server paging, deterministic selection, no hidden or invented unit. A changed Zonity clears selected unit and dependent role choices. |
| ID-15 | User has no unit relationship and is only a non-resident member | Use existing non-resident membership path. No implied owner, occupant or Unit Admin status. |
| ID-16 | Commercial Zonity with shop/office units | Same IDs, selector, admission and administration workflow with neutral unit labels. Commercial association does not enable Service Provider access or residential business permissions. |
| ID-17 | Invited phone number or candidate has no eligible verified identity | Appointment/invitation cannot fabricate membership or activate an Admin grant. Use existing authenticated enrollment or acceptance path. |

## 3. Membership bootstrap and ordinary admissions

Policies are `zone-membership`, `zone-membership-amendment`, `unit-membership`, and `unit-membership-amendment`, with the explicit membership eligibility rule independent of approval mode.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| M-01 | First occupant joins an empty Zonity and empty published unit | Both admission policies may bootstrap automatically. One active Zonity membership and one active occupancy association are created. Admin authority is absent unless separately requested and eligible. |
| M-02 | First person joins only as a non-occupying owner | Zonity membership can be approved and ownership evaluated independently. The unit still has zero occupants and this person cannot join the Unit Admin Team merely through ownership. |
| M-03 | Scope has one or many ordinary members but no active eligible Admin | Conditional admission may auto-approve. Offer first-Admin choice to eligible members. Ordinary members are not an implicit voting/review team. |
| M-04 | Scope has pending Admin nominations or only inactive/revoked Admins | Those records do not count as effective reviewers. Apply live no-Admin rule, except review-required corrections or an explicit manual policy. |
| M-05 | Existing Zonity Admin Team, empty/no-Admin unit | Zonity admission awaits its team under default policy. Unit admission can bootstrap once Zonity membership is active. Unit scope is evaluated independently. |
| M-06 | Existing Zonity membership, first occupancy in another unit of that Zonity | Reuse membership. Apply target unit's admission policy without creating another membership. |
| M-07 | Established Unit Admin Team in target unit, including one Admin or several | New occupancy awaits review by that Unit Admin Team under default policy. Zonity Admin sees the request and can intervene within the authorized oversight role. |
| M-08 | Admins exist in a different unit only | They cannot review the target unit's request. Count target-scope eligible Admins only. |
| M-09 | Multiple members of one household select the same published unit | Each user can receive their own ordinary association. A unit is not exclusive to one user or one household. |
| M-10 | Same member adds a second legitimate occupancy or ownership association in the same Zonity | Reuse one membership and apply the target unit relationship policy independently. No second membership row or global change of role. |
| M-11 | A person already occupies a unit and claims ownership of another unit in that Zonity | The existing Zonity membership and occupancy remain. New ownership claim uses ownership policy and does not turn the person into a non-resident. |
| M-12 | User has one active membership of a permitted class and joins another of the same class | Current admission limit is enforced even if both join policies are automatic. Ordinary join cannot silently remove source membership. Offer explicit move or withdrawal path. |
| M-13 | User has one resident membership and joins a permitted non-resident Zonity | Independent allowed class joins under target policy; subsequent application classification depends on the requested relationship and existing context. |
| M-14 | Same-class joins concurrently in two Zonities/accounts | Serialize eligibility per person. At most one current membership of that class under the present limit. A second request cannot bypass the limit through a different scoped Admin. |
| M-15 | Zonity membership rejected or revoked while an occupancy/owner/Admin request depends on it | No active dependent grant. Pending requests show the prerequisite failure; reject/withdraw or await an authorized reapplication as appropriate. No orphaned active Unit association. |
| M-16 | Active membership plus pending occupancy in another unit | User can use existing legitimate Zonity member functions and approved existing unit scopes. No target Unit Member or Admin authority until that association is effective. |
| M-17 | Current policy is explicitly `auto` and an active Admin Team exists | Finalize eligible ordinary admission automatically, notify and expose audit decision. No bypass of authorization, ownership gates or membership limits. |
| M-18 | Current policy is explicitly `manual` and no active eligible local Admin exists | Retain pending request for configured authorized parent review or recovery. Do not invent a local reviewer or override the explicitly manual mode. |
| M-19 | Active Unit Admin approves a pending ordinary association; another eligible Admin rejects the same request concurrently | Exactly one authorized terminal decision commits. The other receives the current decision and cannot overwrite it silently. |
| M-20 | Association was previously rejected, voluntarily withdrawn, or revoked in an administrative correction | Voluntary withdrawal allows normal reapplication; after rejection create a new linked request and reevaluate. A review-restricted revocation requires authorized reinstatement/correction before new access, even when roster is empty. |

## 4. Ownership establishment, owners, disputes and transfer

Use `unit-ownership-claim`, `unit-ownership-withdrawal` and `unit-ownership-correction`. The first eligible owner association is self-declared and automatically accepted under `auto-if-no-owner`. Contested/ additional claims use Zonity Admin review. Owner facts and occupant facts are independent.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| O-01 | First explicit ownership claimant, no approved owner and no unresolved contention | Automatically approve under the no-owner policy, record decision method, notify Zonity Admin Team. Neither ordinary member status nor Admin status alone creates an owner. |
| O-02 | No eligible Zonity Admin exists at first claim | First eligible claim still completes automatically; an immutable record is visible to the team when established. No requirement to bootstrap admin just to approve first ownership. |
| O-03 | First claim by an occupying owner who requests Unit Admin | Evaluate membership, occupancy, ownership and appointment separately. Once all prerequisites are active and no eligible Unit Admin exists, first Admin can also be automatic in the same submission. |
| O-04 | First claim by non-occupying owner | Approve ownership when eligible, grant no occupant or Unit Admin status, and enable relevant notifications. |
| O-05 | First claim submitted with Zonity admission still pending | Ownership may be requested, but it cannot become active before membership. Do not consume first-owner slot while prerequisites are unmet. |
| O-06 | Two or more distinct eligible ownership claims arrive simultaneously | Lock exact unit. Only one auto-approved first owner. Remaining competing claims are pending human review with claimant/owner notifications. |
| O-07 | Existing owner retries the same ownership claim or requests occupancy separately | Return existing decision/idempotent result. Occupancy is an independent workflow; the user's same owner association is not a second owner. |
| O-08 | Additional claimant applies where a current owner is active | Route to authorized Zonity Admin. Owner can acknowledge or object. Existing ownership and dependent roles remain effective until an authorized correction. |
| O-09 | Current owner endorses another legitimate co-owner | Treat endorsement as review evidence, with actual additional ownership decision made by Zonity Admin. Both owners can remain active. |
| O-10 | Current owner contests another claim or claims conflict about ownership | Open review with all scoped decisions and evidence references; parent team may approve co-ownership, reject, or correct. Claim alone does not revoke incumbent ownership. |
| O-11 | Ordinary unrelated user submits a false complaint | Review scoped authorization and concern intake. No immediate occupancy, owner or Admin suspension and no arbitrary lock on another unit's first legitimate claim. |
| O-12 | Claim remains contested after incumbent leaves | Review-required decision stays pending, despite zero current owners. No automatic downgrade or bypass of dispute review. |
| O-13 | Zonity Admin does not yet exist while additional/contested claim requires human review | Pending ownership decision, visible after bootstrap/recovery. Operator can recover Zonity Admin Team but cannot itself approve human ownership claims. |
| O-14 | Existing first Zonity Admin submits their own first eligible uncontested claim | It follows the same system auto-owner policy, with actor and approval method in history. Their administrative role does not itself establish ownership. |
| O-15 | Claimant is a Zonity Admin and is an additional/contested owner | No human self-approval. Another eligible Zonity Admin must decide; recover the team if none is available. |
| O-16 | One of several owners voluntarily withdraws | `unit-ownership-withdrawal` is automatic; remaining approved owners and occupant associations retained. Notify reviewers and current owners. |
| O-17 | Sole owner voluntarily withdraws with no unresolved contention; another person later claims ownership | New uncontested claim is eligible for the no-owner policy. Unit Admin effective authority suspends until approved ownership returns. Record change and notify. |
| O-18 | Sole owner is revoked for an ownership concern or scope has open contention | Hold subsequent claims for review rather than treating the dispute as a vacant-unit shortcut. A Zonity Admin's corrective decision determines what becomes effective. |
| O-19 | Owner wants to transfer to a new claimant while another approved owner remains | Apply separate new claim and outgoing withdrawal/correction. Review the additional/contested claim. No unilateral replacement of another owner's record. |
| O-20 | Owner moves out, remains a Zonity member, and retains ownership | Withdraw occupancy only. Preserve approved ownership and owner notifications; revoke only their associated occupancy-dependent Unit Admin authority. |
| O-21 | Owner's user account is temporarily suspended | Ownership record stays established if membership/association facts remain active, preventing a new first-owner shortcut. No owner acting permissions from the suspended identity. |
| O-22 | Explicit ownership or Zonity membership withdrawal deactivates the last owner's association | Reevaluate Unit Admin authority and pending appointments, preserving historical ownership and decisions. No legal title conclusion or unrelated association deletion. |
| O-23 | Unit is renamed, retired, removed, or its ownership claim awaits manual review when the directory changes | Recheck stable identity and active status. Rename uses same ID; retirement blocks activation and prevents current scoped authority. Historical facts remain traceable. |
| O-24 | Unit Admin or Operator tries to approve a subsequent ownership claim through an API or parent recovery action | Deny human ownership approval outside the authorized Zonity Admin role. Only the configured system bootstrap policy can automatically approve a qualifying first claim. |
| O-25 | Last approved owner withdraws while a first Unit Admin appointment is activating | Serialize the two decisions. If withdrawal wins, appointment waits; if appointment wins, withdrawal suspends its effective authority. No state has effective Unit Admin access without approved ownership. |

## 5. Admin appointments, eligibility and reviewer authority

Use `zone-admin-appointment`, `unit-admin-appointment`, corresponding resignation/revocation/recovery policies and existing Zonity Team Staff policies. One first automatic Admin per eligible scope; remaining appointments follow the live policy.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| A-01 | First member declines optional Admin checkbox | Remains ordinary member; no Admin assignment created by membership or ownership. |
| A-02 | First eligible Zonity Admin applicant requests access as part of admission | Wait for approved Zonity membership and qualifying work eligibility, then apply conditional bootstrap policy automatically if the team has no active eligible Admin. No unit ownership is required at Zonity scope. |
| A-03 | First eligible Unit Admin applicant has active occupancy and an active approved owner exists | First Unit Admin appointment auto-approves under default policy. Owner may be a different person or a non-occupying owner. |
| A-04 | First Unit Admin applicant is an occupant before ownership is established | Appointment waits for approved ownership. Membership and occupancy can already be usable under their policies. |
| A-05 | First user selects ownership, occupancy and both eligible Admin requests in one submission | Evaluate independent conditions and decisions; first owner and both first Admin grants can complete without manual review when every prerequisite is satisfied. |
| A-06 | Verified non-occupying owner or unassociated Zonity member requests Unit Admin | Ineligible for Unit Admin unless an active occupant association is established; ownership and Zonity membership alone are insufficient. |
| A-07 | Active Unit Admin already exists, another eligible occupant requests Admin | Route the new appointment to another active Unit Admin under default review policy. Ordinary approved occupancy is not blocked by the separate pending role request. |
| A-08 | Existing Zonity Admin and Unit Admin team membership are independently populated | Request/review roles at their own scopes. One user can legitimately hold both roles if eligible. Neither grants the other role automatically. |
| A-09 | Four candidates request membership and both Admin roles concurrently | Each person's request is independent. At most one first automatic appointment per scope. Remaining undecided membership/appointment requests follow live roster policy; earlier approved memberships continue. Ownership decisions follow their separate rule. |
| A-10 | Two first-Admin requests were displayed as eligible before one commits | Reevaluate server state at activation. One first appointment wins, remaining request receives pending-review state rather than losing the entire onboarding submission. |
| A-11 | Existing Admin nominates an eligible same-scope member | Invitation/nomination records the actor; candidate opts in via authenticated acceptance. The eligible nominator's explicit approval can satisfy peer review. No role before acceptance and prerequisites. |
| A-12 | Candidate declines or cancels an Admin request/invitation | Close the request without disturbing ordinary membership or ownership; candidate may request again. |
| A-13 | Existing Admin tries to approve their own pending appointment, a nomination outside their scope, or after losing authority | Reject the decision regardless of UI state. A previous Admin, ordinary member or Staff cannot act as a reviewer. |
| A-14 | Eligible Admin Team member with existing Service Provider-exclusive work enrollment requests Zonity Admin | Apply existing verified-phone/work-type exclusivity and Zonity Admin role requirements. Admin admission can be rejected while customer membership and eligible Unit Admin participation remain independently usable. |
| A-15 | Active resident Zonity member has no published directory yet | Existing Zonity Admin eligibility applies to declared residential membership. First Zonity Admin can establish administration and directory; Unit Admin cannot be granted without approved occupancy and owner. |
| A-16 | Existing Staff appointment invited by authorized Zonity Admin or Operator | Apply `zone-staff-appointment` with existing work enrollment, candidate eligibility and Staff authority; Staff does not count as an Admin reviewer. No Unit Staff role is introduced. |
| A-17 | Last Admin resigns, loses scope membership, or becomes ineligible | Effective count becomes zero. Authorized first-Admin/bootstrap or parent recovery may proceed under current policy. Ordinary member grants and ownership retain their own states. |
| A-18 | Operator recovers Zonity Admin Team, or Zonity Admin recovers the Unit Admin Team | Use respective explicit recovery workflow and actor audit; require candidate eligibility and, for Unit Admin, approved ownership. No ownership-claim approval through recovery. |
| A-19 | An Admin resigns, then requests appointment again; a different Admin had been explicitly revoked for an incident | Voluntary resignation can reenter the normal current policy. Explicit review-restricted revocation requires authorized recovery/correction before reappointment. |
| A-20 | Admin is temporarily suspended then reinstated, or last approved owner changes | Recompute effective authority using live prerequisites and current approved assignments. A previously revoked assignment remains revoked. Do not create a second approval record just because an existing eligible grant resumes. |
| A-21 | Last approved owner exits while one or more Unit Admins are present | Suspend effective Unit Admin authority and dependent pending appointments. New ordinary association still follows its scope policy. Once ownership returns, reevaluate surviving eligible Admin assignments. |
| A-22 | Team has multiple eligible Admins | Any single authorized eligible peer may decide a subsequent manual appointment. Notify other Admins; simultaneous reviewers cannot issue contradictory terminal decisions. |

## 6. Amendments, moves, departures and corrections

Use the named amendment, withdrawal, correction, resignation and revocation policies. A move can compose source and destination decisions while keeping already effective associations until the user explicitly withdraws or the replacement takes effect.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| E-01 | Member corrects Zonity classification without changing their unit association | Evaluate `zone-membership-amendment`; maintain valid old membership until approved. Check current admission limits and corresponding role eligibility. |
| E-02 | Requested classification change would exceed existing class limit | Keep old membership and report limit; user may make an explicit move/withdrawal. An automatic mode cannot grant a conflicting membership. |
| E-03 | Member removes last unit occupancy but remains in the Zonity | Self-withdrawal completes and dependent Unit Admin is revoked. Membership is still a community relationship; prompt to amend its declared classification if their Zonity relationship changed. |
| E-04 | User moves from unit A to unit B in same Zonity, target review required | Keep source occupancy/permissions until approved replacement; target Unit Admin reviews. No new grant to B before approval, and no unintended ownership withdrawal for A. |
| E-05 | Move is approved where no eligible target Admin exists | Target association can auto-approve. Apply explicitly requested source closure consistently, rechecking both scopes. Revoke source Unit Admin role; ownership remains independently held. |
| E-06 | Target move is rejected, withdrawn or unit becomes retired | Source association remains effective unless user independently withdrew it. Failed move cannot silently remove an existing approved association. |
| E-07 | User chooses to have multiple units instead of replacing one | Create additional association using target policy without closing source. Only explicit replacement or withdrawal closes an old relationship. |
| E-08 | User explicitly moves between Zonities with an existing same-class membership | While review pending, source stays active. On approved move, apply source withdrawal and target activation atomically under applicable policies/eligibility. The old scope cannot continue granting active access. |
| E-09 | Concurrent shared-class move or different join changes source/target eligibility | Recheck the current source association, destination availability, class limit and request version. Refuse stale replacement, retain valid facts and request reconfirmation. |
| E-10 | Occupant requests becoming occupying owner | Leave current occupancy active; route new `unit-ownership-claim` through no-owner or review policy exactly as during onboarding. |
| E-11 | Non-occupying approved owner moves in | Retain the ownership record and evaluate Unit occupancy/amendment and any required Zonity classification change independently. Unit Admin is optional and requires active occupancy. |
| E-12 | Occupying owner moves out and elects to retain ownership | Remove occupancy, revoke occupancy-dependent Admin assignment, retain owner association and applicable notifications. |
| E-13 | User requests ownership change or transfer with another owner still active | Additional claim or disputed correction requires review; prior owner state stays effective until the authorized decision or explicit withdrawal. No free-form owner identity or unit ID can be injected. |
| E-14 | User withdraws ownership only while retaining occupant association | Self-withdrawal is automatic, does not imply leaving the unit or Zonity. Reevaluate Unit Admin authority if last owner was withdrawn. |
| E-15 | User requests edit of pending application, e.g. different unit/relationship | Supersede old request with new version and dependent requests; old pending reviewers cannot approve the superseded request. Completed historical decisions remain intact. |
| E-16 | Edit an approved unit name or number as an ordinary user or Unit Admin | Reject directory write; member can choose another published ID or request manual directory correction. Association approval does not grant directory management. |
| E-17 | Unit or Zonity Admin reports an incorrect ordinary association | Concern enters review; an authorized corrective action applies the appropriate correction policy and records actual deciding actor. No overwriting original auto approval. |
| E-18 | Authorized admin revokes another user's Admin assignment | Apply scoped revocation policy, ensure actor's current authority, journal correction and grant invalidation. Do not remove the user's ordinary member/owner association unless distinctly requested and authorized. |
| E-19 | User leaves a Zonity entirely | Revoke membership-scoped occupancy and active ownership associations and grants, retain history and past statements. Warn about affected independent owner access. User account persists and can rejoin later. |
| E-20 | User who owns a unit wants to stop living there while keeping owner access | Offer occupancy removal/relationship change, not automatic Zone withdrawal; approved ownership stays active while their required membership remains. |
| E-21 | User voluntarily withdraws/cancels all relationships or Admin requests while pending | Cancel dependent requests that can no longer activate. If review/approval raced the withdrawal, serialize; final effective authority reflects withdrawal. Preserve completed decision history. |
| E-22 | A member/admin is administratively removed and immediately retries under no-Admin policy | Corrective review-required state is retained. Ordinary voluntary withdrawal and reapplication differ from explicit revocation or disqualification. Recovery authority decides reinstatement. |
| E-23 | Member requests non-resident classification while still occupying a unit within that Zonity | Require an explicit compatible occupancy change. No inconsistent activation, silent removal or automatic conversion of ownership. |
| E-24 | Sole active Admin requests a personally beneficial membership amendment under review policy | They still count in the active roster and the scope is not unadministered. Require another eligible reviewer or authorized parent review; no self-approval through the no-Admin shortcut. |

## 7. Policy state, authorization races and reliable decisions

These outcomes cross all policy-enabled workflows. Exercise at least each scope, each supported mode, a prerequisite and a human reviewer, together with conflicting decisions and repeated requests.

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| P-01 | Initial default `auto-if-no-admin` with no eligible local reviewer | Automatically decide the eligible action once prerequisites hold; store the policy key, revision, mode, system actor and reason. |
| P-02 | `auto-if-no-admin` with live eligible reviewers | Pending human review from the correct scoped team; no grant while awaiting. |
| P-03 | Explicit `auto` mode on a supported routine action with a team present | Automatic decision still recorded and visible. Eligibility, scope and hard ownership prerequisites remain enforced. |
| P-04 | Explicit `manual` mode and no local reviewer | Wait for authorized parent recovery/decision if enabled for that action. Ownership human review never falls back to Operator. |
| P-05 | `auto-if-no-owner` with zero active owners and no unresolved contention | First eligible claim can auto-approve; additional/contested claim remains manual and audit records the branch. |
| P-06 | Missing policy key, unsupported mode, malformed policy configuration | Domain validates modes and required/default policy behavior explicitly before service activation. No silent bypass or accidental auto mode. Unrelated product-domain keys remain supported by the shared loader. |
| P-07 | Initial config changes while an application is pending | Original request policy revision is retained by default. New requests use new policy. Any deliberate pending-request policy reevaluation records the change; completed approvals remain historical. |
| P-08 | Last eligible Admin leaves while review is pending under conditional policy | Reevaluate live roster under the pinned conditional mode. An eligible no-Admin request may now auto-complete. A manual-only, contested or explicitly review-restricted request stays pending. |
| P-09 | An Admin or owner appears before a previously waiting request becomes eligible | Recheck live scope state at activation; the first-Admin or first-owner shortcut is not reserved at submission. No two first grants. |
| P-10 | Independent ownership review completes while required Zonity membership is pending | Keep recorded review decision; no active owner/occupancy/grant until applicable prerequisites hold. If the prerequisite is rejected, dependent activation is prevented. |
| P-11 | Approval recorded by a currently authorized reviewer; later reviewer leaves before another prerequisite activates | The historical review remains attributable and valid unless revoked by corrective decision. Recheck active target prerequisites at activation; no new actions can be taken by departed reviewer. |
| P-12 | Reviewer clicks Approve with stale scope selection or reviewer revoked since page loaded | Backend rejects unauthorized or stale action. The pending request remains available to other eligible reviewers. |
| P-13 | Two authorized reviewers concurrently approve or approve/reject the same request | Compare/serialize the request's current state. Exactly one terminal result; repeat identical decision returns result. Conflicting decision receives current state. |
| P-14 | Client sends duplicate request due double tap, HTTP timeout, browser back or WhatsApp retry | Same scoped request key and payload gives original result and no duplicate relationships, admin grants, audit decisions or notifications. |
| P-15 | Client reuses request key with different target, relationship or role | Reject mismatch; require a new request or explicit amendment. |
| P-16 | User submits same logical claim or appointment through two different request keys | One current fact and one compatible pending intent per scoped user/action. Merge/reuse or reject duplicate intent consistently; retain separate genuine reapplications after a terminal decision. |
| P-17 | Application process crashes before commit | No partially approved grant, history or notification event. Retry safely. |
| P-18 | Application process crashes after commit but before responding or delivering notification | State and event are durable; retry returns committed result; outbox delivery may resume without duplicate user-visible events. |
| P-19 | Multiple dependencies satisfy concurrently | Evaluate once with atomic state transition and scope locks. No duplicate appointment or ownership grant from multiple wakeups. |
| P-20 | Request pending for a long time with no reviewer or prerequisite | Show the concrete reason and any permitted cancel/recovery action. Default no silent expiration; a future expiry policy records an explicit terminal decision. |
| P-21 | Complaint filed after an automatic approval | Open scoped concern review. Preserve the original decision; correction or revocation requires the corresponding authorized action. A complaint is not a decision. |
| P-22 | Parent Admin or Operator issues explicit authorized recovery while local team exists or is unable to act | Record the actual parent scope, action and actor. Current eligibility checks and ownership reviewer restrictions still apply. A parent action cannot masquerade as local peer decision. |
| P-23 | Owner, occupant or Admin becomes suspended during an in-flight operation | Recheck authorization at protected action/activation. Temporary loss of eligibility suspends effective permissions as applicable, preserving ownership facts and prior decision audit. |
| P-24 | Notifications send fails, recipient no longer eligible, or team not yet formed | Approval remains committed. Deliver only to authorized recipients with deduplication; durable inbox/history is available to authorized members when the team is established. |

## 8. Downstream authority, directory lifecycle and isolation

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| S-01 | Occupant attempts to modify a published unit, make a new unit, change numbering or retire an entry | Deny directory authority. The member can only choose valid IDs or request the separate manual directory correction. |
| S-02 | Unit Admin attempts to modify directory, approve ownership, manage another unit or review Zonity membership | Deny outside their scoped team permissions. They can manage their unit's approved workflow and raise concerns to Zonity Admin. |
| S-03 | Zonity Admin tries to review unit in another Zonity or account | Deny based on canonical owning scope, even if unit name, user or shared discovery result is similar. |
| S-04 | Operator performs legitimate directory edit or Zonity Admin recovery | Preserve existing authorized operator path and audit identity. No direct human ownership approval from the Operator role. |
| S-05 | Non-occupying owner attempts Unit Admin action or private resident roster access | Deny occupancy-dependent administration and unrelated private details. Their relevant ownership decisions and notifications remain available. |
| S-06 | Ordinary customer/Service Provider/Staff credential calls Admin API or selects a workspace hostname | Require API-specific audience and live role scope independently of location and UI visibility. No inferred authority from a hostname or a different role. |
| S-07 | Unit association pending while ordinary Zonity membership is effective | Existing Zonity-level customer activities remain available as permitted. Unit-specific capabilities require their actual effective scope. |
| S-08 | User leaves Zonity or loses unit authority with an old session, browser tab or deep link | Reauthorize each protected operation with current membership and grant facts. No stale Admin session grants access. Personal historic orders/statements preserve existing authorized access contracts. |
| S-09 | Scope-specific work enrollment suspended or revoked while customer session remains valid | Zonity Admin work access is denied; independent eligible customer and unit permissions are evaluated separately. Unit Admin does not create conflicting work enrollment. |
| S-10 | Authorized unit directory editor retires a unit with occupants, owners, admins or requests | Stop new activation and dependent effective authority for that retired scope. Preserve stable ID and history, expose impacted associations to authorized editors. |
| S-11 | Reactivation or republishing of a previously retired unit | Use authorized existing directory workflow; stable ID stays traceable. Existing withdrawn/revoked grants do not silently return; eligible restoration or new request is evaluated explicitly. |
| S-12 | GeoData temporary error, snapshot access unavailable or unit data read fails | Fail relevant scope checks without deleting approved membership/ownership facts or creating phantom memberships. Recover upon valid data return. |
| S-13 | Intentional Zonity removal or authoritative absence | Disable affected effective access and prevent pending activations; retain historic records. Treat a confirmed missing scope differently from a transient outage. Rejoining another eligible scope uses normal membership policy. |
| S-14 | Directory publication and association activation race | Reuse scoped transactional locking. Either active unit association wins before valid retirement (followed by retirement effects), or activation detects retired ID and fails. No orphan authority. |
| S-15 | Two Admins edit the directory concurrently | Preserve existing directory revision/preview contract. Losing publisher must reload and review rather than overwrite. Association workflow does not change authoritative directory size or names. |
| S-16 | Search or pre-join picker for published unit | Expose names, stable selection identifiers and minimal eligibility/approval context only. No member phone, owner identity, occupancy roster or private application records. |
| S-17 | Residential and commercial units use identical unit names and association choices | Both use shared membership/ownership/Admin logic with neutral terminology. Retain current domain-specific work eligibility and provider permissions; no implicit commerce capability. |

## 9. Operational and interaction scenarios

| ID | Scenario | Expected outcome |
| --- | --- | --- |
| UX-01 | A first-time customer from app discovery or WhatsApp chooses unit, relationship and optional Admin participation | All use one authenticated, selectable confirmation flow and the same canonical request policy. Search text filters the list and never invents an association. |
| UX-02 | Selected unit or Zonity changes before submission | Clear dependent selections, recalculate eligibility/approval context, and revalidate on the server. Do not retain a request for a previously selected scope. |
| UX-03 | No actual unit found within selected directory | Show missing-unit or no-directory option and existing scoped report/assistance workflow. Existing requests can remain pending while personal Zonity membership is usable. |
| UX-04 | Both Admin choices, ownership and occupancy requested together, with different approval timing | Show individual statuses (membership, association, ownership, Zonity Admin, Unit Admin). A pending role does not imply the whole onboarding failed. Offer existing authorized actions immediately. |
| UX-05 | Role or ownership context changes between reading the form and submitting | Actual server decision overrides stale UI expectation. Explain pending outcome and allow retry/refresh without resubmitting successful parts. |
| UX-06 | Member changes relationship from occupant to owner or moves to another unit | Reuse the original searchable selectable control and show previous effective relationship, requested change and policy status. One submission creates applicable linked requests. |
| UX-07 | Mobile or desktop Admin review of automatic and manual decisions | Show canonical unit, relationship, requester, policy outcome and current review authority. Handle approve, reject, correction, disabled actions, refresh and failure recovery without redundant full-page reloads or private data leaks. |
| UX-08 | Member self-withdraws or performs an explicit move | Explain precise affected associations and roles, and confirm scope. Preserve independent ownership when only occupancy changes. Show resulting membership and any pending target decision accurately. |
| OPS-01 | Fresh installation with approved initial policy defaults | New schema, no legacy association migrations, canonical API and shared workflow initialization. Existing operator/provider/customer session boundaries and deployment profiles remain in force. |
| OPS-02 | Service restarts while requests await review or prerequisites | Restore durable state and resume eligible reevaluation and pending notification delivery idempotently. No lost or duplicate decisions. |
| OPS-03 | Backup and restoration of the new data model | Restore canonical scope IDs, policy decisions, active/history records, pending requests and notification outbox consistently. Reauthorize against current live prerequisites. No accidental first-Admin/owner grant on restore. |
| OPS-04 | Missing/invalid approval mode on boot or unsupported policy revision | Fail closed at the responsible domain's policy validation. Do not silently substitute a different approval mode. |
| OPS-05 | Installation policy changes with the service restarted | Load valid mode revision, preserve completed decisions, apply new policy to new requests or explicitly audited reevaluation of pending ones. |
| OPS-06 | Public/OpenAPI consumer, private service bindings and UI use the new model | Shared schemas, operation ownership, policies, handlers, generated types, clients and API scenarios agree on stable IDs, eligibility, decision states, errors and dependent outcomes. |

## 10. Implementation readiness and test design

Before implementation, confirm the proposed policy keys and initial modes in the architecture plan, including the named correction/recovery policies. Carry the membership admission rule explicitly into the product contract. If the existing one-resident/one-non-resident cap changes, adjust its eligibility design and concurrent-admission cases rather than introducing special approval shortcuts. No live migration or destructive deployment is required for planning.

Build a small policy evaluator test matrix generated from the supported modes, scope states and action definitions. Add transaction/integration tests for first-claim/first-Admin concurrency, live eligibility changes, duplicate requests, activation dependencies, membership moves and notification outbox. Test authorization at actual endpoints for the scope and actor combinations, in addition to browser workflows of both discovery paths, onboarding, member edits and team review. Use a clean synthetic database, no existing-data migration assumptions. Verify the same normal interaction at phone and desktop widths and the WhatsApp browser handoff. Add contract tests for each named workflow's supported request and result schema and negative authorization cases. A plan review is complete when every scenario maps to an explicit domain rule, named policy or lifecycle/authorization invariant; creating tests and implementation comes next.
