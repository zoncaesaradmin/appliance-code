# Offering menu and ordering

Use **Offering menu** in customer and provider interfaces. Keep the product’s existing workspace navigation, typography and spacing. Inside an offering, load the only eligible provider’s menu directly when there is one. With several providers, keep the selection on the same page and give users access to the full ordered list. The provider name and price belong next to the items they describe.

## Ownership and reuse

`offering-svc` owns menus, prices, cart drafts, checkout, and orders in its existing PostgreSQL database. Operator availability, provider participation, and geographic coverage independently determine what a customer can order. `provider-svc` owns provider identity and staff roles. Application identity authorizes zonity membership. Offering-specific fulfillment rules belong in their own modules.

Use the MIT-licensed `golang-app/ecommerce` backend revision `v0.0.0-20261206214838-e744e09f6517` for product and variant modeling and cart line operations. Vendor the imported packages with the service. Zon owns authorization, persistent scope and checked money arithmetic. The upstream cart total can overflow, so checkout computes totals from locked server prices with checked arithmetic.

The development baseline is a fresh install. Bulk template loading and cross-provider settlement are future work.

## Provider workflow

Provider admins open **Menus** in the workspace navigation. The page lists the items and variants for each eligible offering, with inline controls to add items, edit prices and update publication. Dashboard shows operating metrics. **Account → Zonities we serve** manages coverage by offering and zonity. Menu drafts can be saved before selecting zonities. Publishing requires effective coverage. Preserve accepted order prices and record the actor and previous price on an edit. **Work** lists orders across offerings and shows each offering’s fulfillment status. Filters apply to the full queue, and a checkout’s offering orders appear together on an unfiltered page.

**Add item** and **Edit item** open the same form. Enter the item name and an optional description once. Add one or more variants inside the form, each with a distinct name, required price and currency. Save the item and its variants in one transaction. Existing variants keep their publication and coverage. New variants start as drafts.

**Account → Settings** sets the provider location and serving area radius in kilometers. Use the current location or pick a point on the map. The form displays the coordinates and saves `zonities.search` within the provider's settings JSON document. One settings endpoint reads or updates the document, and the provider context includes it.

## Provider coverage and discovery

The platform owns the offering definition. The operator controls where that offering is available to customers. The provider administrator manages coverage for each combination of provider, zonity and offering. A provider can serve several zonities for one offering and several offerings in one zonity. Each published menu variant inherits its provider's coverage for the offering.

### Nearby zonities for providers

1. **Zonities we serve** uses the provider location from **Settings**. Link to that setup from discovery when the provider has yet to save a location.
2. Automatically show every account-visible zonity within the provider's saved search range, nearest first. The settings form starts at **10 km** and accepts **1–100 km**. Use Geo's straight-line distance to the zonity center and a stable order for equal distances. Load more results as needed to expose the full list. The initial page has no search field or manual add step.
3. Show the zonity name and the count of offerings this provider has enabled there. Use a muted **0 enabled** label for zero coverage and green for a positive count. Expanding a row shows offering switches and availability reasons. Save each setting independently and update the count after confirmation.
4. Refresh nearby results and coverage when opening the page and when returning to it after it was backgrounded. Newly created or newly visible zonities appear in distance order, with zero enabled offerings if the provider has no coverage there. Providers just turn on the offerings they want to serve. Mark previously loaded results as stale when a refresh fails. The page works independently of notifications.
5. Include currently served zonities outside the nearby radius after the nearby results in the same list. A change to the provider's location or a zonity's center has no effect on existing coverage. Turning off coverage stops new orders and preserves existing orders.

Provider service locations belong to `provider-svc`, Geo owns zonity visibility and distance queries, and `offering-svc` stores and authorizes coverage changes. Reuse Geo's account scoping and distance logic. The customer onboarding query caps its results, so the provider flow needs pagination that preserves distance order and exposes every nearby result.

Each saved provider offering setting applies across its menu variants in the zonity. Existing per-variant coverage applies until a provider saves an offering setting for that zonity. Operator restrictions continue to apply to the affected variants. Menu discovery, the cart and checkout use the same effective coverage. A provider can configure coverage before creating menu items.

### Customer visibility

Start with the offerings the operator makes available in the selected zonity. An offering stays visible when its last provider stops serving that zonity. Show “No provider serves this offering in your zonity yet.” inside the offering when there are no eligible providers. A sole eligible provider opens directly, and several eligible providers are shown in a list. A provider with coverage and an empty menu shows that its menu has no items yet. Cart and checkout must revalidate coverage independently of what the customer previously saw.

## Customer workflow

### Water Can delivery schedules

Provider admins manage one Water Can schedule per provider and Zonity. The
editor shows the selected Zonity, enabled setting, weekly windows and date
exceptions. A weekly window can apply to several weekdays and can be disabled
independently. An exception replaces the entire local day. An empty exception
closes the day and removing the exception restores its weekly windows.
Overlapping active windows and overnight windows are rejected.

Times use India Standard Time. Orders close one hour before a window starts.
A configured schedule that is paused or has no eligible window blocks new
orders and retains the customer's cart. Existing unscheduled checkout remains
available where no schedule has been saved. Checkout validates the quote
against the next window under the same database lock used by schedule edits
and saves the occurrence on the order in the checkout transaction. Idempotent
retries return the original receipt.

The supplier menu shows up to three upcoming windows. The cart confirms the
first, and Activity shows the recorded window. Provider **Work → Delivery
schedule** shows an entire date across Zonities, including empty planned
windows and bookings retained after a schedule change. Past dates show booked
windows. Each run shows order and can counts and links to its orders. Distances
use the straight line from the saved provider location to each Zonity centre.

### Water Can rates

`offering-svc` keeps the menu variant's default price. It stores a Zonity
override only when configured, keyed by variant and Zonity. It stores a
nonzero customer adjustment only when configured, keyed by operator account,
provider, offering, customer, and currency. A price change or discount setting
updates one row. Clearing a setting removes the exception.

In **Menus**, **Zonity price** lists the selected variant's saved overrides.
Choose a row to edit it or use **Use base price** to remove the override.
Search for a Zonity from **Add Zonity price**. Both pricing dialogs close
after a successful save and retain the entered amount if the save fails.

The customer price is the Zonity price when present, or the variant default,
plus the signed adjustment in the same currency. Discounts stop at a final
price of zero. The menu and cart resolve only their selected variants with one
additional query using the exception keys. Checkout re-resolves the same prices
for the locked items before validating the reviewed quote, and persists the
confirmed unit price in the order lines. No prices are materialized for every
customer and Zonity combination.

In **Menus**, a Water Can variant has **Zonity price**, and the Water Can
section has **Customer pricing**. Administrators select a recent customer
from the dropdown. The customer's order
identifies the customer and currency. Saving a rate recalculates the unit prices
and totals for submitted, acknowledged, and accepted Water Can orders from that
supplier. It also sets the rate for new orders. Open orders use their saved
Zonity or supplier base. Earlier active orders capture their current applicable
base on the first adjustment edit. Closed orders keep their recorded amounts.
**Work** starts with open orders and offers status filters for history.

Select a zonity, open an offering, browse a provider’s menu, and add items. Drafts are scoped by account, customer and zonity, with lines grouped by provider and offering. The cart shows distinct provider checkouts. Compatible offerings from the same provider and currency can be submitted together, with independent offering orders under one reference. The initial flow records an order request and shared delivery or pickup details for fulfillment by the provider. Revalidate availability and prices on submission, preserve drafts on failure, and make retries return the original receipt for the same customer and account, even after membership changes. **Activity** shows the order and its fulfillment status.

## Verification

Verify zero, one and many providers, variant and price editing, isolation across providers and zonities, concurrent cart edits, stale quotes, repeated checkout, and independent order statuses. For nearby coverage, verify a missing service location, distance sorting across pages, newly visible zonities at zero, independent offering toggles, and continued access to coverage outside the radius. Update the API contracts and route map with the implementation. Run `make verify` and `make verify-api` in the product repository.
