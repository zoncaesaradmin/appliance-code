# Zonited Payments Engine plan

Status | Agreed Direct Payments implementation scope
--- | ---
Initial delivery | Direct UPI payments, provider-recorded receipts and assisted reconciliation
Future delivery | Connected bank verification, provider-owned payment gateways and Platform Billing
Owners | Platform Payments domain, shared workspace UI and participating Zonapps

## 1. Product intent and terminology

Provide one independent, optional Payments Engine that any Zonapp can use. A
Zonapp owns its orders, bills, customer balances, contribution rules and any
other business obligations. The engine owns payment options, requests,
reported payments, confirmed receipts, reconciliation and audit history. Apps
integrate using the same API and shared payment experience.

Two payment workflows use this engine.

| Workflow | Payer | Recipient | Purpose |
| --- | --- | --- | --- |
| **Direct Payments** | Customer or member | Service Provider or authorized Zonity collection account | Pay for services, goods, bills or other app-specific obligations |
| **Platform Billing** | Provider or member | Zonited platform | Pay platform subscription fees and other platform charges |

Direct Payments send funds to the provider's own receiving account. Zonited
supplies the payment tool, records and reconciliation. Platform Billing will
own subscription plans, invoices, renewals and entitlements separately and
use the same engine for payments to Zonited. Providers or members will open
the platform's own authenticated billing/payment page to pay those fees.
That page will present the amount and Zonited's eligible receiving options
configured by the platform.

Use familiar UI wording throughout.

- **Pay now** and **Payment status** in a customer Zonapp.
- **Payment options**, **Collections** and **Confirm payment received** in the provider workspace.
- **Platform Billing** for future charges payable to Zonited.

A consolidated customer Payments history can be added later. Each participating
Zonapp displays its own relevant payment status in V1.

## 2. Provider payment options

Providers manage payment options centrally and enable any combination of them
for each participating Zonapp. Model both the options and the per-app
assignments as collections. Options belong to the provider's authorized
business or the applicable Zonity collection scope.

| Option type | Setup | When available to customers |
| --- | --- | --- |
| **Direct UPI** (V1) | Enter the UPI ID or upload an existing provider QR; review the extracted receiving ID and display name | When enabled for the selected Zonapp |
| **Connected payment gateway** (future) | Connect the provider's existing merchant account, for example Razorpay, with supported credentials and verified receiving details | When an implemented connector is configured, operational and enabled for that Zonapp |

One Direct UPI option can be reused by several Zonapps; a single Zonapp can
offer several Direct UPI options. For example, Water Can may enable Business
UPI A and B, while Laundry uses A. A Zonity's Bills may use its own collection
UPI accounts. The customer can freely choose an eligible account.

The provider reviews the actual destination and can name, edit, enable or
disable an option. Decode uploaded UPI QR data locally and validate it as a
supported UPI payment destination. Generate or preserve a reusable QR with
the receiving account details, without embedding the customer's amount or an
individual request reference. Merchant-specific QR fields must be handled
according to the supported receiving bank or payment application's contract.

Keep a stable option ID and historical destination snapshot on payment
records. Changing or disabling a destination affects new requests; old
receipts remain traceable to the receiving account used. A saved QR remains
usable outside Zonited until the bank or provider retires that destination.

Use existing provider and Zonity Admin Team permissions to establish who may
manage receiving details and who may record receipts. Changes to destinations
are auditable. Authorized staff can record collections within their assigned
scope without automatically gaining authority to change receiving accounts.

## 3. Customer experience

The common payment screen opens from the relevant Zonapp. The app supplies
the authoritative amount, purpose and business reference. Show the provider
or Zonity receiving the money and the amount in the first viewport.

| Available options | Screen behavior |
| --- | --- |
| Zero | Explain that online payment is unavailable and leave the existing app-specific payment/collection arrangement available |
| One | Show the sole option and its primary pay action immediately |
| Several | Show concise, recognizable account choices and the action for the selected option; let the customer choose |

Display only configured, eligible payment options that the platform supports.
There is no customer-facing gateway choice until an actual provider gateway
is connected. When a provider later enables a gateway as well as UPI, use
**Pay online** for that option and **Pay via UPI** for Direct UPI. Show QR
actions only for the selected Direct UPI option. Cash is a provider-recorded
receipt method in V1.

### Pay via UPI

1. The customer taps **Pay now** in their Zonapp and chooses a receiving
   option if there are several.
2. **Pay via UPI** opens a supported UPI application with the receiving ID,
   amount and unique Zonited request reference prefilled where supported.
3. The customer authorizes the payment in the UPI app and returns to Zonited.
   The request stays available if the browser is closed or the user returns
   through a different navigation path.
4. If verified payment status is available, display it. Otherwise the customer
   may paste the UPI reference or upload a payment screenshot. Either is
   optional; they can leave and the provider can record receipt independently.

Launching a UPI app or returning to Zonited establishes an attempted payment.
Confirmation requires recipient-side evidence or an authorized provider's
confirmation. Browser/app return capabilities vary by device. Keep the
request intact when a mobile UPI app cannot launch or return automatically.

### Save provider QR

Keep **Save provider QR** as the alternative action. Display the generic QR
for the selected receiving account so it can also be scanned from another
device. A customer only needs to save it once and can reuse it for future
payments made outside Zonited, entering the amount in their UPI app. There
is no copy-UPI-ID action or transaction-specific QR for saved use.

On desktops, the QR is directly scannable from a phone. On a phone where an
external UPI app cannot launch, the customer can save the QR and open it in
their payment app if gallery QR scanning is supported. A user without a
compatible payment app or a second device can still arrange payment directly
with the provider.

### Optional payment evidence

After a UPI payment, or on the relevant Zonapp payment screen after paying
with a previously saved QR, offer just two equivalent reporting actions.

- **Paste UPI reference (UTR)**. Accept the bank/UPI reference, sometimes
  labelled UTR, RRN or UPI transaction ID. Preserve it as a string, including
  leading zeroes. Do not assume an app's proprietary transaction ID is the
  bank reference.
- **Upload payment screenshot**. Accept an image showing the payment details.
  Extract the reference, amount, recipient and date with local OCR when
  available and present the result for review. The screenshot remains usable
  as evidence if extraction is unavailable or uncertain. Support paste or
  sharing the receipt from the payment app where the installed PWA supports
  it; neither is a requirement for the image-upload path.

A submitted reference or screenshot creates a reported payment awaiting
confirmation. Evidence supplied by the customer helps match a credit. The
customer can leave without submitting either. Do not introduce an additional
report-without-evidence form, a deferred-details task or a requirement for
the customer to return and supply evidence later. If the customer paid via a
previously saved QR and never opened the app, the provider can still record
the payment.

## 4. Provider Collections workflow

Offer a shared Collections workspace and a reusable entry point from each
participating Zonapp. The provider sees the customer, relevant app reference,
amount, receiving account, status and the available supporting evidence.

### Customer-initiated payment

The provider checks the reported reference or screenshot against the
payment received and confirms it. Recipient-side reconciliation can complete
the same step automatically. A provider may link a verified incoming credit
to an existing customer attempt even when the customer supplied no evidence.

### Provider-initiated payment

Handle cash received at a collection counter, UPI payments made independently,
payments made by an assisting family member, and customers who cannot use
the payment screen.

1. Select the customer and the relevant Zonapp obligation or balance. The
   Zonapp supplies the valid payable context.
2. Enter or accept the amount received; choose **Cash** or **UPI**. For UPI,
   select the receiving account and enter the reference if available. Record
   the date received, with today as the default.
3. Select **Confirm payment received**. Record the authorized staff member's
   confirmation, amount, date and payment method. The engine makes the
   confirmed receipt available to the originating Zonapp.

Provider confirmation is sufficient when the provider has received the money.
Cash requires no UPI reference. A UPI receipt can be recorded manually even
when the customer did not provide a reference. When that receipt is later
matched against a bank record, attach the verification to the existing
payment rather than create another credit.

## 5. Reconciliation

### V1 — local bulk matching and provider confirmation

Support a provider-uploaded receiving-account transaction report, starting with
the structured report format actually available to the initial providers.
Normalize incoming credit rows locally with the account, reference, amount,
currency, status and transaction date. Keep unmatched credits visible in
Collections so the provider can associate them with the correct customer and
app or an already-recorded UPI receipt where applicable.

Match a credited UPI transaction using its bank/UPI reference or a trusted
merchant request reference, the correct receiving account, and the amount
and currency. Confirm only when the match is unambiguous and the imported
record establishes a completed incoming credit. Amount, time and payer name
may suggest candidates for review. Several customers can owe identical
amounts, so amount and timing alone must never allocate a receipt automatically.

An account may be shared across multiple apps, and aliases may point to the
same underlying receiving account. Treat the same incoming credit as one
payment across apps and aliases. An uploaded report is provider-supplied
evidence; record the source as **Matched from report**. The provider reviews
ambiguous, missing or conflicting entries and can confirm a known receipt
directly. Re-importing a report must be safe.

### Future — connected verification and payment gateways

Some provider-owned merchant bank accounts can supply authenticated
transaction status or credit notifications. Add supported connectors later
when account onboarding, authenticated status checks and deployment
connectivity have been reviewed. Attach this verification capability to the
receiving option. A verified success must correlate to the expected amount,
currency, recipient and transaction; retries and duplicate notifications must
converge on the same receipt.

A provider who already has a payment gateway can connect their own merchant
account in a later phase. The engine can create a gateway checkout and
receive verified results using that account. The provider's gateway owns its
merchant settlement relationship. The customer's UI offers this supported
automatic-payment option only when configured, without presenting an empty
gateway choice or asking the customer to understand reconciliation methods.
The gateway connector and bank connectivity are deferred from V1.

The implementation preserves the appliance's offline-first contract. QR
generation, payment records, provider confirmation and report matching work
locally with public network egress denied. A customer's external UPI
application handles the banking connection. Any future external connector
requires an explicit supported connectivity design; core appliance operation
remains independent of that connector's availability.

## 6. Status and audit history

Keep the customer status clear. Use a pending/awaiting-confirmation state for
reported or processing payments, and **Payment confirmed** after receipt has
been established. Show failures, cancellations or reversals when known and
allow the user to recover from an unclear result without prompting a repeat
payment while the original transfer is processing.

The payment's origin, payment method and confirmation method are three
distinct facts. Show them with the actual authenticated actor and time in the
provider payment detail and audit history.

| Initiated by | Method | Confirmation | Status |
| --- | --- | --- | --- |
| Customer | UPI | Awaiting confirmation | Pending |
| Customer | UPI | Provider confirmation | Confirmed |
| Customer | UPI | Matched from report | Confirmed |
| Provider | Cash | Provider confirmation | Confirmed |
| Provider | UPI | Provider confirmation | Confirmed |
| Customer | UPI or connected gateway (future) | Verified by bank or gateway | Confirmed |

Keep the initiator unchanged when a different actor reconciles the payment.
If a provider records a payment independently, record the provider as the
initiator and associate the receipt with the customer whose obligation was
paid. A different person may have transferred the funds; retain actual
remitter details when they are available in the evidence. If the provider
confirms an existing customer request, retain the customer as the initiator.
Record the confirmer's identity for a human action or the evidence source and
external transaction ID for automated reconciliation. Preserve any later
verification, correction or reversal in history.

## 7. Minimal engine and app contract

Implement Payments as a platform-owned domain with its own schema and stable
authenticated API. Its runtime placement can follow the existing platform
composition once implementation is reviewed. Keep domain code independent of
mini-app data schemas, service-specific rules and app deployment. The engine
needs only the following concepts.

| Concept | Responsibility |
| --- | --- |
| Receiving option and app assignment | Authorized payee, supported method and eligible app collection |
| Payment request/attempt | Originating app, opaque business reference, payer, selected payee snapshot, amount, currency, request reference and known processing state |
| Payment record | Actual or reported receipt, amount, method, bank reference when available, link to originating app/reference, origin and confirmation provenance |
| Reconciliation evidence | Customer evidence, imported credit or later authenticated bank/gateway transaction, with enough history to account for each receipt |

Use integer minor currency units; V1 Direct UPI uses INR. A Zonapp determines
its payable amount and whether a partial payment is permitted. The engine
validates the current authorized app context instead of trusting a browser
to specify arbitrary recipients or amounts. Use the existing canonical
identity, provider roles, Zonity assignments and app binding to enforce payer,
payee and account isolation. A provider's payment option can only be exposed
through an app where that provider is authorized to collect. Provider
authorization is rechecked for each confirmation and receiving-option edit.

Keep each receipt associated with one app-owned obligation or balance in V1.
An app can apply a receipt across its own bills according to its own
allocation rules. Other apps receive no credit from that receipt. Sharing a
UPI account across apps does not share their balances or customer records.

Give the app a stable payment ID, confirmed amount and replayable status/effect
through a bounded authenticated API. Reuse the same app integration for a
customer payment and a provider-recorded receipt. The app can read confirmed
payments for a business reference, or apply them idempotently to its own
ledger using the stable receipt ID. An app-side effect must survive retry or
restart. Persist the receipt and history atomically and allow an app to catch
up after a failed response or interrupted update. Avoid a general-purpose
event framework; implement the smallest durable notification/read path
required by the pilot apps. Only refresh the affected payment and app
resource when its state changes.

Handle repeated taps, retries, report imports, duplicate claims and eventual
gateway callbacks with idempotency. Never apply one confirmed receipt twice.
Serialize conflicting confirmation operations and surface stale state for
review. Existing independently recorded receipts may lack a bank reference;
when new evidence cannot be matched reliably, require a provider decision
before posting another credit.

Platform Billing later supplies a separate platform-owned payee and an
authorized platform invoice reference. The engine consumes the same basic
payment contract. Subscription entitlement and renewal logic remains in
Platform Billing.

## 8. Review of gaps and cases

These are the necessary edge cases for the agreed workflows. Handle them in
the existing payment and Collections screens.

| Case | Planned behavior |
| --- | --- |
| Customer reports nothing or forgets altogether | Provider records a receipt against the app context; existing customer evidence remains optional |
| Customer opens UPI app then closes, cancels or returns without status | Preserve the request; leave the bill in its latest confirmed state until receipt is established |
| UPI is processing or debited but credit is unclear | Show pending where known; check or reconcile before offering another attempt |
| Saved QR was used by a family member or on another phone | Provider can link a credit to the correct customer and app; the payer's phone identity alone does not determine the customer |
| Two payments have identical amounts | Match by bank reference or trusted unique merchant reference; send ambiguous matches to the provider |
| Same UTR submitted again, including to a different Zonapp | Prevent duplicate credit; link supporting evidence to the existing record when authorized |
| Partial amount or overpayment | Record the actual received amount; follow the app's partial-payment/allocation policy, and leave excess or unexpected credits for provider review |
| Wrong receiving account or disabled option | Preserve the actual destination, route the mismatch for provider review and avoid incorrectly crediting the selected app obligation |
| Provider recorded a UPI payment before the bank report arrived | Match and enrich the existing receipt; if ambiguity remains, review before crediting again |
| Error, refund, or reversal after confirmation | Authorized correction/reversal referencing the original receipt with visible audit history; inform the app so its balance can be corrected once. External refund execution is deferred |
| Provider staff or Zonity role changes | Recheck current scope for writes and protect prior financial records from cross-scope access |
| Gateway or bank connector unavailable | Keep existing eligible Direct UPI options and provider recording available; no fake confirmation or silent switch of recipient |

The current pilot implementations also reveal two specific integration gaps.

| Pilot | Current behavior | Required integration |
| --- | --- | --- |
| `zonapp-bills` | `RecordPayment` in `store.go` marks an individual issued bill paid in full and requires a nonempty payment reference. | Link a confirmed engine receipt to the issued bill and use the engine receipt ID for replay. A cash payment without a bank reference must work. Keep full-bill payment as the initial Bills policy unless partial installments are explicitly added by Bills. |
| Water Can | `RecordWaterKhataPayment` in `services/offering-svc/internal/commerce/water_khata.go` already accepts partial amounts and optional references, locks an account scoped by supplier, customer and currency, and posts into the current month's ledger. | Keep its scope, balance checks and monthly ledger behavior. Apply the engine's stable receipt ID exactly once, through an app-specific payment adapter. Use the opaque balance reference in the shared engine so Water Can's current order-based customer lookup remains an application concern. |

Both existing provider payment entry points must use or consume the same
engine receipt for new payments. Preserve the already-confirmed business
effect across retries and refresh the app's relevant payment/balance view.

Implementation preparation should resolve three practical details with the
pilot providers before choosing dependencies or writing parsers.

1. Obtain representative sanitized UPI or merchant transaction report samples,
   including the receiving-account and reference fields. Start with one
   supported structured format and add real formats based on need.
2. Exercise actual Android and iOS UPI app launch/return and the generic QR
   path, including allowed merchant receiving IDs. Test the clipboard and
   screenshot paths across supported browsers. Confirm whether lightweight
   local OCR is available; the provider can review the image even without
   automatic extraction.
3. Trace the existing Bills and Water Can payment entry points to agree the
   business-reference, partial-payment, correction and replay behavior for
   both. Confirm backup/restore coverage for the engine and any app-local
   payment effects. The existing standalone app volume backup limitation in
   the [app authoring guide](application-module-authoring.md#runtime-and-storage)
   needs explicit qualification when an app persists payment effects.

Keep credentials secret, and retain only necessary evidence. A customer's UPI
PIN is handled by their payment app. Restrict receipt images and bank report
data to their authorized collection scope; parse locally, minimize retained
fields, and define evidence retention. Avoid sensitive payloads in logs or
support bundles. These requirements follow the existing appliance security
and storage rules.

## 9. Implementation sequence

1. **Core contract** — implement independent payment option/assignment,
   request, receipt and provenance operations with scoped authorization and
   duplicate protection. Publish the categorized OpenAPI contract and app
   integration guidance.
2. **Direct Payments UI** — shared provider option setup; customer UPI launch
   and reusable QR; optional reference/screenshot; provider Collections and
   cash/UPI receipt confirmation. Include zero, one and several options.
3. **Assisted reconciliation** — implement the selected structured report
   import, unambiguous matching, unmatched-credit review and correction.
4. **Prove reuse** — integrate Bills and Water Can through the same APIs and
   UI patterns. Bills owns its issuance and member billing records. Water
   Can owns its supplier/customer balance and delivery rules. Replace each
   participating app's payment-recording path with the shared contract for
   new payments. Follow the current fresh-install development baseline for
   historical app data. Keep application-specific ledgers and allocation
   rules in their respective owners.
5. **Later** — qualify direct bank verification and provider-owned gateway
   connectors; add Platform Billing as a separate consumer; revisit a
   consolidated customer payment history when needed.

Use the established platform simulator, Zonapp Kit, generated contracts and
shared UI primitives. Test the complete customer and provider flows using
synthetic accounts, no internet egress, no real payment funds and no real
target appliances. Include account isolation, zero/one/many payment options,
same-device launch failure, payment without customer evidence, cash,
concurrent/replayed confirmation, report re-import, duplicate receipt across
apps, partial payments, reversals, app update retry and persistence after
restart. Cover phone and desktop browser layouts, and qualify on supported
mobile devices before advertising direct UPI launch as supported.

For implementation changes, synchronize domain APIs, clients, routing,
simulator and participating Zonapps. Qualify the signed bundle and deployed
contract via the established release process; include payment storage and
backup/restore in the install, upgrade and diagnostic checks. Keep actual
payment gateway integration, Platform Billing and consolidated customer
history outside the initial implementation.

## References from the UPI workflow review

- [NPCI UPI merchant FAQ](https://www.npci.org.in/what-we-do/upi/faqs) describes QR, intent and merchant acquiring-bank transaction support.
- [Google Pay Android payment integration](https://developers.google.com/pay/india/api/android/in-app-payments) and [iOS integration](https://developers.google.com/pay/india/api/ios/in-app-payments) describe launching a UPI app and the device-specific return behavior.
- [Google Pay merchant web response](https://developers.google.com/pay/india/api/web/handle-response) describes checking payment status through the payment service provider.
- [Google Pay bank statement verification](https://support.google.com/pay/india/answer/16919844) describes comparing the UPI transaction ID and amount with the receiving bank's record.
- [Paytm UPI reference guidance](https://paytm.com/support/upi/what-is-upi-reference-number-and-how-to-find-it-paytm) describes copying the UTR from payment details.
- [Web Share Target guidance](https://developer.mozilla.org/en-US/docs/Web/Progressive_web_apps/Manifest/Reference/share_target) describes installed PWA sharing and its limited browser availability.
- [Axis Bank UPI services](https://www.axis.bank.in/payments/payment-methods/upi) and [ICICI Bank collections APIs](https://www.icici.bank.in/business-banking/cms/corporate-api-suite/collections-api) illustrate future merchant-bank verification options.
- [Razorpay webhooks](https://razorpay.com/docs/webhooks) describes authenticated gateway notification, retries and duplicate-event handling for a future provider-owned gateway integration.
