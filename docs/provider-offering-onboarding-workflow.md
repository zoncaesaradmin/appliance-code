# Provider and Offering Onboarding Workflow

This is the application contract for the first provider workflow: a provider
offering water-can service to one or more Zonities. It applies across the
operator console, provider workspace, offering service, provider service, and
customer discovery. It does not change the appliance installer, release
bundle, upgrade, or reset paths.

## Account hierarchy

An appliance has one persisted `default-operator-account`, created during
initialization without a password. The bootstrap administrator is the
appliance administrator, not an operator staff identity. The bootstrap operator
and every operator user created later have separate login IDs and explicit
membership rows pointing to the same operator account.

The provider is a separate business principal. Provider OTP proves control of
the mobile number and creates an authenticated provider-domain principal. OTP
does not grant access to any provider or operator account. Provider access is
granted only by an active provider membership created after operator approval.

The initial release models one provider administrator and one provider WhatsApp
channel. Staff memberships and multiple channels can be added later without
changing the onboarding boundary.

## Separate domains and routes

| Area | Canonical browser routes | Authorization boundary |
| --- | --- | --- |
| Operator console | `/console/login`, `/operator/...` | Appliance operator session and operator permissions |
| Provider workspace | `https://provider.zonited.com/` → `/provider/login`, `/provider/...` | Provider OTP session plus active provider membership |
| Customer application | `/app/login`, `/app/...` | Customer session or approved customer access |
| Operator workspace | `https://operator.zonited.com/` → `/operator/login`, `/operator/...` | Appliance operator session and operator permissions |

The operator console uses `/operator` as the canonical prefix. Existing
`/admin/...` links may remain as redirects during the transition, but `admin`
is not used as the product-wide URL vocabulary. `administrator` remains a role
name where the authorization model needs it.

Provider APIs remain provider-domain APIs under `/api/provider/v1`. Operator
provider-management APIs are exposed through the appliance API under
`/api/v1/operator/...`; they are never authorized by a browser-supplied
provider ID or provider audience.

## Workflow

### 1. Platform catalog

Platform support owns the catalog of supported offerings. The initial entries
are `water-can`, `common-fund`, and `monthly-fee`; all are disabled by default.
A catalog entry is not a provider and is not a customer listing.

The operator console shows the platform catalog at `/operator/offerings`. The
operator enables or disables catalog entries for this appliance. The operator
page stages changes and saves the complete catalog in one atomic request.
Disabling a catalog entry prevents new participation and removes its provider
listings from customer discovery; it does not delete provider data or
historical requests.

### 2. Provider application

1. A new provider opens the provider domain and signs in with mobile OTP.
2. The authenticated principal is shown a limited onboarding state when it has
   no active provider membership.
3. The provider submits one provider-level application containing the business
   name, description/contact information, and the verified principal identity.
4. The application is visible to operator users at
   `/operator/providers/requests`.

The initial application does not contain a Zonity list or an offering claim.
Those are separate workflows. A provider may submit an application without
serving any Zonity and may remain an approved provider with zero coverage.

An applicant may update or resubmit only while the application is pending or
when the operator requests more information. Repeated submissions must not
create duplicate provider records.

### 3. Operator approval

An operator reviews the application and can approve, reject, or request more
information. Approval performs one transaction in provider ownership:

- create the provider master record under the appliance's default operator
  account, resolved from the trusted single-operator account resolver;
- create the initial `provider-admin` membership for the verified applicant
  principal; and
- mark the application approved with reviewer and timestamp audit data.

Rejecting an application does not create a provider membership. The provider
can still authenticate and see the application status, but cannot use provider
workspace data APIs.

### 4. Provider participation in an enabled offering

After approval, the provider sees the catalog entries enabled by the operator.
The provider can request participation in `water-can` (or another enabled
offering) independently of Zonity coverage.

Participation has its own lifecycle: `requested -> active`. An operator may
reject a request or deactivate an active participation. A provider with no
active participation remains a valid provider and can use provider account
functions that do not require a service listing.

### 5. Zonity coverage

For an active provider participation, the provider requests coverage for one or
more Zonities. Each provider/offering/Zonity relationship is independent, so a
provider can add or remove one Zonity without changing its provider account or
other coverage.

Coverage uses these states: `requested -> active -> inactive`.

The provider may deactivate its own active coverage. An operator may also
deactivate coverage and must record the actor, reason, and timestamp. The
provider remains active when coverage is deactivated. Reactivation after an
operator deactivation is a new request; it is not an implicit undo.

Multiple providers may have active coverage for the same offering and Zonity.

### 6. Customer discovery

Customer discovery returns a provider listing only when all of these are true:

- the platform catalog entry is enabled;
- the provider is active;
- provider participation is active;
- the provider's concrete offering is published and active; and
- the provider/offering/Zonity coverage is active.

An inactive provider, disabled catalog entry, rejected/inactive participation,
or inactive coverage must not appear in customer discovery. Orders must apply
the same predicate at write time, not only at read time.

## Integrity requirements

- The verified OTP principal is the source of applicant identity. The browser
  must not be trusted to supply a phone number or operator account ID.
- Provider authorization is membership-based. A provider ID in a URL is never
  sufficient authorization.
- Provider ownership and operator account ownership are separate concepts.
- Provider application approval, offering participation approval, and Zonity
  coverage approval are separate audit events.
- Deactivation is a state change, not a hard delete. Historical requests and
  audit records remain available.
- Database writes that create an approved provider and its first membership are
  transactional and idempotent for one application.
- Customer listing and order creation use the same active-state predicate.
- Provider login, operator login, and customer login retain separate audiences,
  cookies, and ingress boundaries.

## Implementation scope

The current change is application code and fresh-install schema initialization
only. No installer, release-input, bundle, image preload, upgrade, or factory
reset behavior is changed. The three repositories remain one release unit, but
this workflow is implemented in `appliance-code`; `appliance-ctl` and
`appliance-release` are unchanged unless a later contract review proves that a
runtime route or packaged artifact must be adjusted.
