# WhatsApp-native onboarding plan

> Current terminology: this plan predates ADR 0014. Where this document says
> tenant, the active contract is the resolved `operator_account_id` carried by
> the channel/application boundary. It must not be implemented as a tenant
> table or browser-selectable tenant context.
>
> The [Zonity Admin Team ADR](adr/0015-zonity-office.md) governs future work
> routing on the existing provider WhatsApp number. Resolve the sender's
> registered Admin Team or Service Provider type before choosing a work
> workflow. The customer number retains personal onboarding and requests.

## Goal

Allow a WhatsApp user to become an application user and complete the same
location-based zonity onboarding flow as the web app without an OTP and without
an app link.

WhatsApp is a channel adapter. Identity remains responsible for application
state, conversation context, membership, location validation, and join policy.
GeoData remains the authoritative zone catalog.

## State-driven behavior

The first inbound message resolves or creates the channel subject and then
evaluates both durable user state and expiring conversation context.

| State | Behavior |
| --- | --- |
| New user with no context | Start location onboarding |
| Existing user without membership | Resume location onboarding |
| Pending join request | Show pending status and offer another location only when useful |
| Active membership | Show the service menu |
| Awaiting location | Treat the next location as the requested search location |
| Awaiting zonity selection | Ask for the membership type after a zonity is selected |
| Awaiting membership type | Submit the join with the selected zonity, location and Resident or Non-resident choice |
| Expired context | Start a fresh interaction |
| Blocked subject | Return the blocked-channel response |

The common application use cases are shared by the browser and channel paths:
resolve user, inspect memberships, discover nearby zones, request a join, and
read join status. Channel-specific code only translates provider messages to
neutral inputs and neutral outputs back to WhatsApp messages.

## Internal interaction contract

Add a trusted internal endpoint:

```text
POST /internal/v1/channel/interactions
```

Input kinds:

```text
text
location
reply
list_selection
```

The request carries the tenant, channel ID, opaque channel subject ID,
provider-normalized phone, provider event ID, and one neutral input. The
response contains neutral actions:

```text
text
location_request
reply_buttons
list
```

The endpoint must be idempotent by provider event ID and must never trust a
zone name, distance, or approval result supplied by the channel.

## Conversation context

Keep authentication sessions separate from conversation context. The context
is keyed by tenant, channel, and subject and expires after a short period. It
stores the current intent/state, last submitted location, candidate zone IDs,
and the last processed provider event ID.

## WhatsApp interaction flow

1. Any first message resolves or creates the user.
2. Identity chooses onboarding, service menu, pending-request, or resume behavior.
3. When location is required, Identity sends one native location-request
   message immediately; no separate welcome text is sent.
4. GeoData returns nearby zones within 10 km.
5. WhatsApp receives a native list of zones.
6. Identity re-fetches the selected zone and checks the same 10 km center distance as discovery.
7. The result is automatically approved when no active zonity admin exists;
   otherwise it is pending admin review.

## Proactive outreach first

The first delivery milestone is company-initiated outreach to a known WhatsApp
number. The application flow is:

1. Send the approved `zonity_onboarding` marketing template.
2. The user taps `Continue`; this callback starts the same location-onboarding
   state used by all other channels.
3. Send the native WhatsApp location-request message.
4. The user taps WhatsApp's `Send location` control.
5. Continue with GeoData discovery, zonity selection, and the shared 10 km
   join limit.

Do not create separate first-time and resume templates for this milestone.
`zonity_onboarding` is the reusable invitation for a user who has not yet
completed onboarding. The native location request is deliberately not a
template: it is sent after the user's Continue action opens the active
conversation window.

The trigger is the authenticated internal endpoint:

```text
POST /internal/v1/channel/outreach/zonity-onboarding
X-Channel-Outreach-Key: <base64 outreach key>
Content-Type: application/json

{
  "channel_id": "customer-whatsapp-main",
  "phone": "+919876543210",
  "opt_in_confirmed": true
}
```

Identity is called internally before delivery. It creates or resolves the
WhatsApp channel subject, and delivery is skipped for active members, pending
join requests, suspended users, blocked subjects, or missing opt-in.

Channel Integration runtime configuration adds an explicit customer WhatsApp
section. Provider login OTPs use a separate section in the same protected
runtime descriptor; they do not inherit the customer number, token, app, or
template:

```json
{
	"customer_whatsapp": {
		"default_channel_id": "customer-whatsapp-main",
		"channels": [
			{
				"verify_token": "<customer Meta verify token>",
				"app_secret": "<customer Meta app secret>",
				"graph_access_token": "<customer number token>",
				"phone_number_id": "<customer Meta phone number ID>",
				"graph_api_version": "v27.0",
				"operator_account_id": "default-operator-account",
				"channel_id": "customer-whatsapp-main",
				"otp_template_name": "zonited_login_verification_code_en",
				"otp_template_language": "en_US",
				"outreach_key": "<base64 32-byte key>",
				"onboarding_template_name": "zonity_onboarding",
				"onboarding_template_language": "en_US"
			}
		]
	},
	"provider_whatsapp": {
		"default_channel_id": "provider-whatsapp-main",
		"channels": [
			{
				"verify_token": "<provider Meta verify token>",
				"app_secret": "<provider Meta app secret>",
				"graph_access_token": "<provider number token>",
				"phone_number_id": "<provider Meta phone number ID>",
				"graph_api_version": "v27.0",
				"operator_account_id": "default-operator-account",
				"channel_id": "provider-whatsapp-main",
				"otp_template_name": "zonited_provider_login_verification_code_en",
				"otp_template_language": "en_US"
			}
		]
	}
}
```

The `channel_id` is the identity of one configured channel sender, not a
generic WhatsApp provider name. Each number must use a distinct, stable value
within its audience, for example `customer-whatsapp-main` and
`provider-whatsapp-main`. During a temporary migration the two sections may
intentionally use the same `phone_number_id`, but this is an explicit shared
Meta-number configuration: provider OTP delivery still selects the provider
section, while inbound webhook routing cannot distinguish provider traffic
from customer traffic until a second number is configured. The two sections
never inherit credentials, access tokens, or templates from one another.

On startup, Channel Integration registers or reconciles customer entries with
Identity as audience `customer`, enabled, and `auto_register: true`. Provider
entries are routed to Provider Service and are not registered as customer
channels. The legacy flat `channels` form remains accepted for existing
appliances, but new runtime descriptors should use the two explicit sections.

The channel registration is idempotent. If the same channel ID is already
owned by another tenant or audience, startup fails closed instead of silently
changing ownership. Incoming messages are routed by Meta's
`phone_number_id`; proactive requests include the target `channel_id`.

The outreach key is separate from the application-identity key. Both are
protected runtime secret values.

`template_language` is the default language for all WhatsApp templates and
defaults to `en_US` when omitted. A template-specific language can be added
only when a template uses a different Meta-approved language:

```json
{
  "otp_template_language": "en",
  "onboarding_template_language": "hi"
}
```

## Meta message inventory

These are dynamic interactive messages and do not need pre-created templates
when the WhatsApp customer-service window is active:

- `location_request`: ask the user to send a current or selected location.
- `list`: show nearby zonities.
- `reply_buttons`: `Try another location`, `Join another zonity`, `Services`,
  and `Help` where appropriate.
- Text confirmations and error responses.

Create these approved templates in Meta for messages sent outside the active
customer-service window. The proactive invitation is Marketing; membership
status notifications are Utility.

### `zonity_onboarding`

Category: Marketing.

Purpose: proactive invitation or incomplete-onboarding re-engagement.

Body:

```text
Welcome to Zonited. Tap Continue to find and join a zonity near you.
```

Quick reply: `Continue`

### `zonity_join_pending`

Category: Utility.

Purpose: notify the user that an admin review is pending.

Body:

```text
Your request to join {{1}} is waiting for approval from the zonity admin.
```

### `zonity_join_approved`

Category: Utility.

Purpose: notify the user that a join request was approved.

Body:

```text
You have joined {{1}}. You can now explore services in your zonity.
```

Quick reply: `Services`

### `zonity_join_rejected`

Category: Utility.

Purpose: notify the user that a join request was rejected.

Body:

```text
Your request to join {{1}} was not approved. You can choose another zonity.
```

Quick reply: `Choose another`

The first-time onboarding template is therefore `zonity_onboarding`; it is
not only a resume template. The same template can safely resume an incomplete
onboarding journey because the response is still selected from the stored
user/context state.

## Delivery phases

1. Add the shared channel-interaction and conversation-context contract.
2. Add Identity state evaluation and common onboarding actions.
3. Add WhatsApp input parsing and neutral-action rendering.
4. Add native location, list, and reply-button delivery.
5. Add Meta template configuration and delivery outside the active window.
6. Add idempotency, retry, expiry, and state-transition tests.
7. Run application-code verification and the targeted identity/channel image
   refresh workflow.
