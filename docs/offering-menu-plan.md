# Offering menu and ordering

Use **Offering menu** in customer and provider interfaces. Keep the product’s existing workspace navigation, typography and spacing. Inside an offering, load the only eligible provider’s menu directly when there is one. With several providers, keep the selection on the same page and give users access to the full ordered list. The provider name and price belong next to the items they describe.

## Ownership and reuse

`offering-svc` owns menus, prices, cart drafts, checkout, and orders in its existing PostgreSQL database. Operator availability, provider participation, and geographic coverage independently determine what a customer can order. `provider-svc` owns provider identity and staff roles. Application identity authorizes zonity membership. Offering-specific fulfillment rules belong in their own modules.

Use the MIT-licensed `golang-app/ecommerce` backend revision `v0.0.0-20261206214838-e744e09f6517` for product and variant modeling and cart line operations. Vendor the imported packages with the service. Zon owns authorization, persistent scope and checked money arithmetic. The upstream cart total can overflow, so checkout computes totals from locked server prices with checked arithmetic.

The development baseline is a fresh install. Bulk template loading and cross-provider settlement are future work.

## Provider workflow

Provider admins open **Offering menu** from an offering’s dashboard card. They can add an item, give it purchasable variants, edit prices, publish or pause variants, and select the zonities they serve by name. Only offerings marked for menus have this editor. Preserve accepted order prices and record the actor and previous price on an edit. A provider can manage independent menus for several offerings. **Work** lists orders across those offerings and shows each offering’s fulfillment status. Filters apply to the full queue, and a checkout’s offering orders appear together on an unfiltered page.

## Customer workflow

Select a zonity, open an offering, browse a provider’s menu, and add items. Drafts are scoped by account, customer and zonity, with lines grouped by provider and offering. The cart shows distinct provider checkouts. Compatible offerings from the same provider and currency can be submitted together, with independent offering orders under one reference. The initial flow records an order request and shared delivery or pickup details for fulfillment by the provider. Revalidate availability and prices on submission, preserve drafts on failure, and make retries return the original receipt for the same customer and account, even after membership changes. **Activity** shows the order and its fulfillment status.

## Verification

Verify zero, one and many providers, variant and price editing, isolation across providers and zonities, concurrent cart edits, stale quotes, repeated checkout, and independent order statuses. Update the API contracts and route map with the implementation. Run `make verify` and `make verify-api` in the product repository.
