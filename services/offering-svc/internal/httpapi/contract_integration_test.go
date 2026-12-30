//go:build integration

package httpapi

import (
	"appliance-code/sdk/golang/approval"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/identityclient"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const contractProvider = "22222222222222222222222222222222"
const contractOtherProvider = "44444444444444444444444444444444"
const contractActor = "11111111111111111111111111111111"
const contractTimeZone = "America/New_York"

// This directory is the explicit provider-service boundary; persistence and HTTP
// behavior under test below use production stores, schemas and handlers.
type contractDirectory struct{}

func (contractDirectory) Resolve(_ context.Context, actor, id string) (foundation.ProviderAccess, error) {
	if (id != contractProvider && id != contractOtherProvider) || (actor != "" && actor != contractActor) {
		return foundation.ProviderAccess{}, foundation.ErrForbidden
	}
	name := "Fixture"
	radius := 20.0
	business := &foundation.ProviderBusinessSettings{TimeZone: contractTimeZone}
	if id == contractOtherProvider {
		name = "Second provider"
		radius = 10
		business = nil
	}
	latitude, longitude := 12.72, 77.71
	return foundation.ProviderAccess{
		ProviderID: id, OperatorAccountID: "operator-a", Name: name, Role: "provider-admin", Active: true,
		Settings: &foundation.ProviderSettings{
			Zonities: &foundation.ProviderZonitySettings{Search: &foundation.ZonitySearch{
				Latitude: &latitude, Longitude: &longitude, RadiusKM: radius,
			}},
			Business: business,
		},
	}, nil
}

type contractZones struct{ unavailable bool }

func (z *contractZones) Validate(_ context.Context, account, zone string) error {
	if z.unavailable {
		return foundation.ErrUnavailable
	}
	if account != "operator-a" || (zone != "zone-a" && zone != "zone-b") {
		return foundation.ErrInvalid
	}
	return nil
}

func (z *contractZones) ValidateOwned(ctx context.Context, account, zone string) error {
	if zone == "shared-zone" {
		return foundation.ErrForbidden
	}
	return z.Validate(ctx, account, zone)
}

func (contractZones) Search(context.Context, string, string, int) (commerce.ZonityPage, error) {
	return commerce.ZonityPage{Zonities: []commerce.ZonityOption{{ID: "zone-a", Name: "North Court"}}, Total: 1}, nil
}

func (z *contractZones) Zonity(ctx context.Context, account, id string) (commerce.ZonityOption, error) {
	if err := z.Validate(ctx, account, id); err != nil {
		return commerce.ZonityOption{}, err
	}
	names := map[string]string{"zone-a": "North Court", "zone-b": "South Court"}
	return commerce.ZonityOption{ID: id, Name: names[id]}, nil
}

func (contractZones) Nearby(_ context.Context, account string, search foundation.ZonitySearch, offset int, selected []string) (commerce.ZonityPage, error) {
	if account != "operator-a" || search.Latitude == nil || *search.Latitude != 12.72 ||
		search.Longitude == nil || *search.Longitude != 77.71 {
		return commerce.ZonityPage{}, foundation.ErrInvalid
	}
	page := commerce.ZonityPage{Zonities: []commerce.ZonityOption{}, Total: 1}
	if offset == 0 {
		for _, id := range selected {
			switch id {
			case "zone-a":
				distance := 3.0
				page.Selected = append(page.Selected, commerce.ZonityOption{ID: id, Name: "North Court", DistanceKM: &distance})
			case "zone-b":
				distance := 21.0
				page.Selected = append(page.Selected, commerce.ZonityOption{ID: id, Name: "South Court", DistanceKM: &distance})
			}
		}
		return page, nil
	}
	if offset != 1 || len(selected) != 1 || selected[0] != "zone-b" {
		return commerce.ZonityPage{}, foundation.ErrInvalid
	}
	if search.RadiusKM == 20 {
		page.Zonities = []commerce.ZonityOption{{ID: "zone-b", Name: "South Court"}}
		page.Total++
	}
	return page, nil
}

type contractCustomerAccess struct{ denied bool }

func (a *contractCustomerAccess) Check(context.Context, string, string, string) error {
	if a.denied {
		return identityclient.ErrForbidden
	}
	return nil
}

func TestOfferingHTTPContract(t *testing.T) {
	db := testdb.Start(t).Open(t, "")
	if err := foundation.EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := commerce.EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	// A generic fixture application exercises existing commerce independently
	// of any production application implementation.
	if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_catalog(slug,name,menu_enabled) VALUES('contract-fixture','Contract fixture',true)`); err != nil {
		t.Fatal(err)
	}
	manualPolicy := approval.Policy{Workflows: map[string]approval.Mode{"offering-participation": approval.ModeManual}}
	f, err := foundation.NewPostgresStoreWithPolicy(db, contractDirectory{}, nil, manualPolicy)
	if err != nil {
		t.Fatal(err)
	}
	zones := &contractZones{}
	c, err := commerce.NewPostgresStore(db, f, zones)
	if err != nil {
		t.Fatal(err)
	}
	admission := &contractCustomerAccess{}
	h, err := New(Handler{CustomerAccess: admission, Catalog: f, Participation: f, Listings: c, Orders: c, Menus: c, Advertisements: c, ChannelID: "test-web"})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, audience string, want int, keys ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Request-ID", "offering-contract")
		key := "contract-order"
		if len(keys) > 0 {
			key = keys[0]
		}
		r.Header.Set("Idempotency-Key", key)
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	// Every successful protected operation also executes an audience rejection
	// through that same method/path; rejected requests must never mutate state.
	success := func(method, path, body, audience string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := request(method, path, body, audience, want)
		request(method, path, body, "appliance", 403)
		return w
	}
	request("GET", "/api/offering/v1/release", "", "customer", 200)
	catalogResponse := success("GET", "/api/operator/v1/offerings", "", "operator", 200)
	var catalog foundation.CatalogPage
	if err := json.Unmarshal(catalogResponse.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	var updates []struct {
		Slug    string `json:"slug"`
		Enabled bool   `json:"enabled"`
		Version int64  `json:"version"`
	}
	for _, entry := range catalog.Offerings {
		updates = append(updates, struct {
			Slug    string `json:"slug"`
			Enabled bool   `json:"enabled"`
			Version int64  `json:"version"`
		}{entry.Slug, entry.Slug == "contract-fixture", entry.Version})
	}
	payload, err := json.Marshal(map[string]any{"offerings": updates})
	if err != nil {
		t.Fatal(err)
	}
	enable := string(payload)
	success("PUT", "/api/operator/v1/offerings", enable, "operator", 200)
	// Switch to an independently initialized store and handler; repeated
	// requests and optimistic versions must still see the committed state.
	f, err = foundation.NewPostgresStoreWithPolicy(db, contractDirectory{}, nil, manualPolicy)
	if err != nil {
		t.Fatal(err)
	}
	c, err = commerce.NewPostgresStore(db, f, zones)
	if err != nil {
		t.Fatal(err)
	}
	h, err = New(Handler{CustomerAccess: admission, Catalog: f, Participation: f, Listings: c, Orders: c, Menus: c, Advertisements: c, ChannelID: "test-web"})
	if err != nil {
		t.Fatal(err)
	}
	request("PUT", "/api/operator/v1/offerings", enable, "operator", 409)
	const operatorCatalog = "/api/provider/v1/offering/operator-offerings"
	success("GET", operatorCatalog+"?provider_id="+contractProvider, "", "provider", 200)
	w := success("POST", operatorCatalog+"/contract-fixture/request", `{"provider_id":"`+contractProvider+`","reason":"Fixture participation"}`, "provider", 201)
	var pending foundation.AccessRequest
	if err := json.Unmarshal(w.Body.Bytes(), &pending); err != nil {
		t.Fatal(err)
	}
	success("GET", "/api/operator/v1/offering-access-requests", "", "operator", 200)
	success("POST", "/api/operator/v1/offering-access-requests/"+pending.ID, fmt.Sprintf(`{"status":"approved","version":%d,"reason":"Reviewed"}`, pending.Version), "operator", 200)
	const access = "/api/provider/v1/offering/offering-access/" + contractProvider
	success("PATCH", access+"/contract-fixture", `{"enabled":true}`, "provider", 200)
	for _, media := range []string{"", "text/plain"} {
		r := httptest.NewRequest("PATCH", access+"/contract-fixture", strings.NewReader(`{"enabled":false}`))
		r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", "provider")
		if media != "" {
			r.Header.Set("Content-Type", media)
		}
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != 415 {
			t.Fatalf("media %q: %d %s", media, w.Code, w.Body)
		}
	}
	success("GET", access, "", "provider", 200)
	const statistics = "/api/provider/v1/offering/order-statistics?provider_id=" + contractProvider
	type report struct {
		CommerceEnabled bool                               `json:"commerce_enabled"`
		ReportingZone   string                             `json:"reporting_time_zone"`
		Offerings       []commerce.OfferingOrderStatistics `json:"offerings"`
	}
	readStatistics := func() report {
		t.Helper()
		w := success("GET", statistics, "", "provider", 200)
		var value report
		if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		if !value.CommerceEnabled || value.ReportingZone != "UTC" || value.Offerings == nil {
			t.Fatalf("invalid order statistics: %+v", value)
		}
		return value
	}
	if value := readStatistics(); len(value.Offerings) != 0 {
		t.Fatalf("unexpected orders before checkout: %+v", value)
	}
	request("GET", "/api/provider/v1/offering/order-statistics?provider_id=33333333333333333333333333333333", "", "provider", 403)
	const listings = "/api/provider/v1/offering/offerings/" + contractProvider
	const input = `{"catalog_slug":"contract-fixture","name":"Fixture service","description":"Fixture","price_minor":125,"currency":"INR","capabilities":[],"availability":{}}`
	w = success("POST", listings, input, "provider", 201)
	var offering commerce.Offering
	if err := json.Unmarshal(w.Body.Bytes(), &offering); err != nil {
		t.Fatal(err)
	}
	resource := listings + "/" + offering.ID
	success("GET", listings, "", "provider", 200)
	success("GET", resource, "", "provider", 200)
	success("PATCH", resource, input, "provider", 200)
	success("POST", resource+"/publish", "", "provider", 200)
	success("PUT", resource+"/coverage/zone-a", "", "provider", 200)
	success("GET", resource+"/coverage", "", "provider", 200)
	success("GET", "/api/offering/v1/offerings?geo_zone_id=zone-a", "", "customer", 200)
	w = success("POST", "/api/offering/v1/orders", `{"geo_zone_id":"zone-a","lines":[{"offering_id":"`+offering.ID+`","quantity":2}]}`, "customer", 201)
	var order commerce.Order
	if err := json.Unmarshal(w.Body.Bytes(), &order); err != nil {
		t.Fatal(err)
	}
	if order.TotalMinor != 250 || len(order.Lines) != 1 {
		t.Fatalf("invalid persisted order: %+v", order)
	}
	success("GET", "/api/offering/v1/orders/"+order.ID, "", "customer", 200)
	opCoverage := "/api/operator/v1/offering-coverage/" + offering.ID
	success("GET", opCoverage, "", "operator", 200)
	success("DELETE", opCoverage+"/zone-a", "", "operator", 204)
	success("PUT", opCoverage+"/zone-a", "", "operator", 200)
	success("DELETE", resource+"/coverage/zone-a", "", "provider", 204)
	success("POST", resource+"/archive", "", "provider", 200)
	success("POST", resource+"/draft", "", "provider", 200)
	var count int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM offering_orders`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("order effects: count=%d err=%v", count, err)
	}
	// An additional line for the same catalog slug must not inflate the
	// dashboard count. A historic order and another account exercise both scope
	// and reporting boundaries without exposing individual orders in the API.
	if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_order_lines
		SELECT order_id, 2, offering_id, offering_name, unit_price_minor, quantity, line_total_minor
		FROM offering_order_lines WHERE order_id = $1 AND line_number = 1`, order.ID); err != nil {
		t.Fatal(err)
	}
	insertOrder := func(id, account, state string, created time.Time) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), `
			INSERT INTO offering_orders (operator_account_id, id, user_id, provider_id, geo_zone_id, channel_id, correlation_id, status, currency, total_minor, created_at)
			SELECT $2, $3, user_id, provider_id, geo_zone_id, channel_id, correlation_id, $4, currency, total_minor, $5 FROM offering_orders WHERE id = $1
		`, order.ID, account, id, state, created); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_order_lines
			SELECT $2, line_number, offering_id, offering_name, unit_price_minor, quantity, line_total_minor
			FROM offering_order_lines WHERE order_id = $1 AND line_number = 1`, order.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	insertOrder("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "operator-a", "fulfilled", time.Now().UTC().AddDate(0, 0, -40))
	insertOrder("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "operator-b", "cancelled", time.Now().UTC())
	value := readStatistics()
	want := commerce.OfferingOrderStatistics{
		CatalogSlug: "contract-fixture", ReceivedToday: 1, ReceivedThisMonth: 1, Total: 2,
		ByStatus: commerce.OrderStatusCounts{Submitted: 1, Fulfilled: 1},
	}
	if len(value.Offerings) != 1 || value.Offerings[0] != want {
		t.Fatalf("order statistics: got %+v, want %+v", value.Offerings, want)
	}
	// The same provider sells a second offering with independent fulfillment.
	if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_catalog(slug,name,menu_enabled) VALUES('contract-second','Contract second',true);
		INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled) VALUES('operator-a','contract-second',true);
		INSERT INTO offering_access_requests(id,provider_id,catalog_slug,operator_account_id,status,requested_by)
		VALUES('cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd','22222222222222222222222222222222','contract-second','operator-a','approved','11111111111111111111111111111111');
		INSERT INTO offering_participations(provider_id,catalog_slug,operator_account_id,current_request_id,enabled,suspended)
		VALUES('22222222222222222222222222222222','contract-second','operator-a','cdcdcdcdcdcdcdcdcdcdcdcdcdcdcdcd',true,false)`); err != nil {
		t.Fatal(err)
	}
	const menu = "/api/provider/v1/offering/menu-items"
	success("GET", "/api/provider/v1/offering/menu-zonities?provider_id="+contractProvider, "", "provider", 200)
	for _, scenario := range []struct{ provider, want string }{{contractProvider, `"radius_km":20`}, {contractOtherProvider, `"radius_km":10`}} {
		path := "/api/provider/v1/offering/menu-zonities?nearby=true&offset=1&selected=zone-b&radius_km=99&provider_id=" + scenario.provider
		w := success("GET", path, "", "provider", 200)
		if !strings.Contains(w.Body.String(), scenario.want) {
			t.Fatalf("search did not use the saved provider range: %s", w.Body)
		}
	}
	const menus = "/api/offering/v1/menus?geo_zone_id=zone-a&offering_slug=contract-fixture"
	const purchases = "/api/offering/v1/purchases"
	const cart = "/api/offering/v1/cart"
	const work = "/api/provider/v1/offering/work"
	decode := func(w *httptest.ResponseRecorder, target any) {
		t.Helper()
		if err := json.Unmarshal(w.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	encode := func(value any) string {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	create := func(slug, variant, product string, zonities []string) commerce.MenuItem {
		t.Helper()
		input := commerce.MenuItem{ProductID: product, Name: "Refill", Description: "Ready to order", Variant: variant, Price: 4000, Currency: "INR", ProviderID: contractProvider, Slug: slug, Published: true, Zones: zonities}
		var saved commerce.MenuItem
		decode(success("POST", menu, encode(input), "provider", 200), &saved)
		return saved
	}
	const zonityCoverage = "/api/provider/v1/offering/zonity-coverage"
	setCoverage := func(slug, zone string, enabled bool) {
		t.Helper()
		change := commerce.MenuCoverageChange{ProviderID: contractProvider, MenuCoverageKey: commerce.MenuCoverageKey{Slug: slug, ZonityID: zone}, Enabled: &enabled}
		success("PUT", zonityCoverage, encode(change), "provider", 204)
	}
	setCoverage("contract-second", "zone-a", true)
	setCoverage("contract-second", "zone-b", true)
	var savedCoverage commerce.MenuCoverageSettings
	decode(success("GET", zonityCoverage+"?provider_id="+contractProvider, "", "provider", 200), &savedCoverage)
	if len(savedCoverage.Enabled) != 2 || len(savedCoverage.OutsideRange) != 1 || savedCoverage.OutsideRange[0].ID != "zone-b" {
		t.Fatalf("unexpected provider coverage before creating items: %+v", savedCoverage)
	}
	decode(success("GET", zonityCoverage+"?provider_id="+contractOtherProvider, "", "provider", 200), &savedCoverage)
	if len(savedCoverage.Enabled) != 0 {
		t.Fatalf("coverage crossed providers: %+v", savedCoverage)
	}
	const products = "/api/provider/v1/offering/menu-products"
	testPrice := int64(1200)
	preStart := commerce.MenuProductUpdate{ProviderID: contractProvider, Slug: "contract-second", CreationID: "77777777777777777777777777777777", Name: "Before start", Variants: []commerce.MenuVariantUpdate{{Name: "Standard", Price: &testPrice, Currency: "INR"}}}
	success("POST", products, encode(preStart), "provider", 200)
	var beforeStart commerce.MenuPage
	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-a&offering_slug=contract-second", "", "customer", 200), &beforeStart)
	if len(beforeStart.Items) != 1 {
		t.Fatalf("enabled coverage did not expose offering: %+v", beforeStart)
	}
	setCoverage("contract-second", "zone-a", false)
	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-a&offering_slug=contract-second", "", "customer", 200), &beforeStart)
	if len(beforeStart.Items) != 0 {
		t.Fatalf("disabled coverage still exposed offering: %+v", beforeStart)
	}
	setCoverage("contract-second", "zone-a", true)
	success("DELETE", products, encode(commerce.MenuProductDelete{ProviderID: contractProvider, Slug: "contract-second", ProductID: preStart.CreationID}), "provider", 204)
	first := create("contract-fixture", "20 L", "", []string{"zone-a"})
	variant := create("contract-fixture", "10 L", first.ProductID, []string{"zone-a"})
	second := create("contract-second", "", "", nil)
	if second.HasCoverage == nil || !*second.HasCoverage {
		t.Fatal("new menu item did not inherit offering coverage")
	}
	success("GET", menu+"?provider_id="+contractProvider+"&offering_slug=contract-fixture", "", "provider", 200)
	var listing commerce.MenuPage
	decode(success("GET", menus, "", "customer", 200), &listing)
	if len(listing.Menus) != 1 || len(listing.Items) != 2 || listing.Menus[0].ProviderName != "Fixture" || variant.ProductID != first.ProductID {
		t.Fatalf("unexpected single provider menu: %+v", listing)
	}
	add := func(id string, qty int, version int64) {
		t.Helper()
		success("PUT", cart, encode(commerce.CartChange{Zone: "zone-a", Item: id, Quantity: qty, Version: version}), "customer", 204)
	}
	add(first.ID, 1, 0)
	add(second.ID, 2, 1)
	request("PUT", cart, encode(commerce.CartChange{Zone: "zone-a", Item: first.ID, Quantity: 2, Version: 0}), "customer", 409)
	readCart := func() commerce.CartView {
		t.Helper()
		var state commerce.CartView
		decode(success("GET", cart+"?geo_zone_id=zone-a", "", "customer", 200), &state)
		if len(state.Groups) != 1 || len(state.Lines) != 2 {
			t.Fatalf("unexpected cart: %+v", state)
		}
		return state
	}
	state := readCart()
	checkout := commerce.PurchaseInput{Zone: "zone-a", Provider: contractProvider, Currency: "INR", Quote: state.Groups[0].Quote}
	setCoverage("contract-fixture", "zone-a", false)
	decode(success("GET", menus, "", "customer", 200), &listing)
	if len(listing.Menus) != 0 || len(listing.Items) != 0 {
		t.Fatalf("disabling coverage left legacy variants orderable: %+v", listing)
	}
	var unavailable commerce.CartView
	decode(success("GET", cart+"?geo_zone_id=zone-a", "", "customer", 200), &unavailable)
	for _, line := range unavailable.Lines {
		if line.Available != (line.Slug == "contract-second") {
			t.Fatalf("disabling coverage affected another offering: %+v", unavailable)
		}
	}
	request("POST", purchases, encode(checkout), "customer", 409)
	setCoverage("contract-fixture", "zone-a", true)
	first.Price = 5000
	zones.unavailable = true
	decode(success("POST", menu, encode(first), "provider", 200), &first)
	zones.unavailable = false
	request("POST", purchases, encode(checkout), "customer", 409)
	checkout.Quote = readCart().Groups[0].Quote
	var receipt, again commerce.PurchaseReceipt
	checkoutWithoutDetails := map[string]string{"geo_zone_id": checkout.Zone, "provider_id": checkout.Provider, "currency": checkout.Currency, "quote": checkout.Quote}
	decode(success("POST", purchases, encode(checkoutWithoutDetails), "customer", 201), &receipt)
	admission.denied = true
	decode(success("POST", purchases, encode(checkout), "customer", 201), &again)
	request("POST", purchases, encode(checkout), "customer", 403, "different-purchase")
	changed := checkout
	changed.Currency = "USD"
	request("POST", purchases, encode(changed), "customer", 409)
	changed = checkout
	changed.Details = "Changed instructions"
	request("POST", purchases, encode(changed), "customer", 409)
	admission.denied = false
	if receipt.ID == "" || receipt != again {
		t.Fatalf("duplicate purchase: %v, %v", receipt, again)
	}
	var orders commerce.WorkPage
	decode(success("GET", purchases, "", "customer", 200), &orders)
	if len(orders.Orders) != 4 || orders.Orders[0].PurchaseID != receipt.ID || orders.Orders[1].PurchaseID != receipt.ID || orders.Orders[1].Details != "" || orders.Orders[0].ProviderName != "Fixture" || orders.Orders[2].ID != order.ID {
		t.Fatalf("not a combined checkout: %+v", orders)
	}
	queue := work + "?provider_id=" + contractProvider
	decode(success("GET", queue, "", "provider", 200), &orders)
	updated, acceptedSlug := orders.Orders[0].ID, orders.Orders[0].Slug
	success("PATCH", work, encode(map[string]string{"provider_id": contractProvider, "order_id": updated, "status": "submitted", "next_status": "accepted"}), "provider", 204)
	decode(success("GET", queue, "", "provider", 200), &orders)
	if orders.Orders[0].Status != "accepted" || orders.Orders[1].Status != "submitted" {
		t.Fatalf("status crossed offerings: %+v", orders)
	}

	decode(success("GET", queue+"&offering_slug="+acceptedSlug+"&status=accepted", "", "provider", 200), &orders)
	if len(orders.Orders) != 1 || orders.Orders[0].ID != updated {
		t.Fatalf("work filters did not select the accepted order: %+v", orders)
	}
	request("GET", queue+"&status=unknown", "", "provider", 400)

	// Fill 29 newer references so the combined purchase lands at the page boundary.
	if _, err = db.ExecContext(t.Context(), `WITH inserted AS (
		INSERT INTO offering_orders(id,user_id,operator_account_id,provider_id,geo_zone_id,channel_id,correlation_id,status,currency,total_minor,created_at)
		SELECT md5('contract-page-'||v),o.user_id,o.operator_account_id,o.provider_id,o.geo_zone_id,o.channel_id,o.correlation_id,o.status,o.currency,o.total_minor,now()+interval '1 minute'
		FROM offering_orders o CROSS JOIN generate_series(1,29) v WHERE o.id=$1 RETURNING id)
		INSERT INTO offering_order_lines(order_id,line_number,offering_id,offering_name,unit_price_minor,quantity,line_total_minor)
		SELECT i.id,l.line_number,l.offering_id,l.offering_name,l.unit_price_minor,l.quantity,l.line_total_minor FROM inserted i CROSS JOIN offering_order_lines l WHERE l.order_id=$1`, order.ID); err != nil {
		t.Fatal(err)
	}
	decode(success("GET", purchases, "", "customer", 200), &orders)
	if orders.Summary == nil || orders.Summary.Total != 32 || orders.Summary.InProgress != 31 || orders.Summary.Completed != 1 {
		t.Fatalf("summary must count all checkout groups across pages: %+v", orders.Summary)
	}
	if len(orders.Orders) != 31 || orders.Next != receipt.ID || orders.Orders[29].PurchaseID != receipt.ID || orders.Orders[30].PurchaseID != receipt.ID {
		t.Fatalf("checkout straddled a page boundary: %d orders, cursor %q", len(orders.Orders), orders.Next)
	}
	next := orders.Next
	orders = commerce.WorkPage{}
	decode(success("GET", purchases+"?cursor="+next, "", "customer", 200), &orders)
	if len(orders.Orders) != 2 || orders.Next != "" || orders.Orders[0].ID != order.ID {
		t.Fatalf("unexpected continuation: %+v", orders)
	}

	feedback := map[string]any{"order_id": updated, "rating": 1, "not_served": true, "comment": "Not delivered"}
	request("PATCH", purchases, encode(feedback), "customer", 404)
	success("PATCH", work, encode(map[string]string{"provider_id": contractProvider, "order_id": updated, "status": "accepted", "next_status": "fulfilled"}), "provider", 204)
	request("PATCH", purchases, encode(map[string]any{"order_id": updated, "rating": 6}), "customer", 400)
	success("PATCH", purchases, encode(feedback), "customer", 204)
	duplicate := request("PATCH", purchases, encode(map[string]any{"order_id": updated, "rating": 5, "comment": "Replacement"}), "customer", 409)
	var problem struct{ Code string }
	decode(duplicate, &problem)
	if problem.Code != "feedback_already_submitted" {
		t.Fatalf("unexpected duplicate feedback error: %s", duplicate.Body)
	}
	decode(success("GET", queue, "", "provider", 200), &orders)
	var foundFeedback bool
	for _, item := range orders.Orders {
		if item.ID == updated && item.Feedback != nil && item.Feedback.NotServed && item.Feedback.Rating != nil && *item.Feedback.Rating == 1 && item.Feedback.Comment == "Not delivered" {
			foundFeedback = true
		}
	}
	if !foundFeedback {
		t.Fatalf("provider did not receive the original feedback: %+v", orders)
	}
	if err := c.SaveFeedback(foundation.WithOperatorAccount(t.Context(), "operator-a"), "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", commerce.FeedbackInput{OrderID: updated, OrderFeedback: commerce.OrderFeedback{NotServed: true}}); !errors.Is(err, foundation.ErrNotFound) {
		t.Fatalf("another customer could submit feedback: %v", err)
	}

	if _, err = db.ExecContext(t.Context(), `INSERT INTO offering_access_requests(id,provider_id,catalog_slug,operator_account_id,status,requested_by)
		VALUES('abababababababababababababababab','44444444444444444444444444444444','contract-fixture','operator-a','approved','11111111111111111111111111111111');
		INSERT INTO offering_participations(provider_id,catalog_slug,operator_account_id,current_request_id,enabled,suspended)
		VALUES('44444444444444444444444444444444','contract-fixture','operator-a','abababababababababababababababab',true,false)`); err != nil {
		t.Fatal(err)
	}
	var other commerce.MenuItem
	decode(success("POST", menu, encode(commerce.MenuItem{ProviderID: contractOtherProvider, Slug: "contract-fixture", Name: "Refill", Description: "Second provider item", Price: 4500, Currency: "INR", Published: true, Zones: []string{"zone-a"}}), "provider", 200), &other)
	decode(success("GET", menus, "", "customer", 200), &listing)
	if len(listing.Menus) != 2 || len(listing.Items) != 0 {
		t.Fatalf("multi-provider menu selected a provider: %+v", listing)
	}
	decode(success("GET", menus+"&provider_id="+contractOtherProvider, "", "customer", 200), &listing)
	if len(listing.Items) != 1 || listing.Items[0].ID != other.ID {
		t.Fatalf("menu included another provider's item: %+v", listing)
	}
	coverage := "/api/operator/v1/offering-coverage/" + first.ID + "/zone-b"
	success("DELETE", coverage, "", "operator", 204)
	var cleared commerce.Coverage
	decode(success("PUT", coverage, "", "operator", 200), &cleared)
	if cleared.Active || cleared.Restricted {
		t.Fatalf("operator restriction changed provider coverage: %+v", cleared)
	}

	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-b&offering_slug=contract-fixture", "", "customer", 200), &listing)
	if len(listing.Menus) != 0 {
		t.Fatalf("menu crossed zonity boundaries: %+v", listing)
	}
	setCoverage("contract-fixture", "zone-b", true)
	success("DELETE", coverage, "", "operator", 204)
	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-b&offering_slug=contract-fixture", "", "customer", 200), &listing)
	if len(listing.Items) != 1 || listing.Items[0].ID != variant.ID {
		t.Fatalf("offering coverage bypassed a restriction or failed to reach a variant: %+v", listing)
	}
	add(other.ID, 1, 3)
	add(first.ID, 1, 4)
	var split commerce.CartView
	decode(success("GET", cart+"?geo_zone_id=zone-a", "", "customer", 200), &split)
	if len(split.Groups) != 2 {
		t.Fatalf("distinct providers share a checkout: %+v", split)
	}
	add(other.ID, 0, 5)
	decode(success("GET", cart+"?geo_zone_id=zone-a", "", "customer", 200), &split)
	if len(split.Lines) != 1 || split.Lines[0].ID != first.ID {
		t.Fatalf("remove affected the other provider: %+v", split)
	}

	// Pausing must remain possible when eligibility or the external Geo owner is down.
	if _, err := db.ExecContext(t.Context(), `UPDATE offering_participations SET enabled=false WHERE provider_id=$1 AND catalog_slug=$2`, first.ProviderID, first.Slug); err != nil {
		t.Fatal(err)
	}
	zones.unavailable = true
	first.Published = false
	decode(success("POST", menu, encode(first), "provider", 200), &first)
	if first.Published {
		t.Fatal("menu item stayed published")
	}

	const creationID = "281b4ca43afc4252ad2ee1281ea27001"
	priceSmall, priceLarge, priceXL := int64(3000), int64(5000), int64(7500)
	product := commerce.MenuProductUpdate{ProviderID: contractProvider, Slug: "contract-second", CreationID: creationID, Name: "Test item", Variants: []commerce.MenuVariantUpdate{
		{Name: "Small", Price: &priceSmall, Currency: "INR"},
		{Name: "Large", Price: &priceLarge, Currency: "INR"},
	}}
	// The second variant fails inside the write transaction after the first insert.
	invalidProduct := product
	invalidProduct.Name = strings.Repeat("a", 100)
	invalidProduct.Variants = append([]commerce.MenuVariantUpdate{}, product.Variants...)
	invalidProduct.Variants[1].Name = strings.Repeat("b", 70)
	request("POST", products, encode(invalidProduct), "provider", 400)
	var persisted int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM offering_menu_products WHERE id=$1`, creationID).Scan(&persisted); err != nil || persisted != 0 {
		t.Fatalf("failed create left a partial item: %d, %v", persisted, err)
	}
	var created, retry struct{ Items []commerce.MenuItem }
	decode(success("POST", products, encode(product), "provider", 200), &created)
	decode(success("POST", products, encode(product), "provider", 200), &retry)
	if len(created.Items) != 2 || len(retry.Items) != 2 || retry.Items[1].ID != created.Items[1].ID || created.Items[0].Description != "" || created.Items[1].Price != priceLarge || !created.Items[0].Published || !created.Items[1].Published {
		t.Fatalf("item with an optional description or creation replay failed: %+v, %+v", created, retry)
	}
	var createdMenu commerce.MenuPage
	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-a&offering_slug=contract-second", "", "customer", 200), &createdMenu)
	if len(createdMenu.Items) != 3 {
		t.Fatalf("saved variants did not appear in the covered zonity: %+v", createdMenu)
	}
	visible := created.Items[0]
	visible.Published = false
	decode(success("POST", menu, encode(visible), "provider", 200), &visible)
	updatedPrice := priceSmall + 100
	edit := commerce.MenuProductUpdate{ProviderID: contractProvider, Slug: product.Slug, ProductID: creationID, Name: "Updated item", Variants: []commerce.MenuVariantUpdate{
		{ID: visible.ID, Version: visible.Version, Name: "Small", Price: &updatedPrice, Currency: "INR"},
		{ID: created.Items[1].ID, Version: created.Items[1].Version + 1, Name: "Large", Price: &priceLarge, Currency: "INR"},
		{Name: "Extra large", Price: &priceXL, Currency: "INR"},
	}}
	request("POST", products, encode(edit), "provider", 409)
	var unchangedPrice int64
	if err := db.QueryRowContext(t.Context(), `SELECT price_minor FROM offering_offerings WHERE id=$1`, visible.ID).Scan(&unchangedPrice); err != nil || unchangedPrice != priceSmall {
		t.Fatalf("conflicting edit changed a variant: %d, %v", unchangedPrice, err)
	}
	edit.Variants[1].Version--
	var edited struct{ Items []commerce.MenuItem }
	decode(success("POST", products, encode(edit), "provider", 200), &edited)
	if len(edited.Items) != 3 || edited.Items[0].Published || !edited.Items[2].Published || edited.Items[0].Price != updatedPrice || edited.Items[1].Name != edit.Name {
		t.Fatalf("group edit lost item or variant state: %+v", edited)
	}
	var historyOld, historyNew int64
	if err := db.QueryRowContext(t.Context(), `SELECT old_price,new_price FROM offering_menu_price_history WHERE item_id=$1 AND version=$2`,
		visible.ID, edited.Items[0].Version).Scan(&historyOld, &historyNew); err != nil || historyOld != priceSmall || historyNew != updatedPrice {
		t.Fatalf("group edit did not record the price change: %d to %d, %v", historyOld, historyNew, err)
	}
	deleteItem := commerce.MenuProductDelete{ProviderID: contractProvider, Slug: product.Slug, ProductID: creationID}
	success("DELETE", products, encode(deleteItem), "provider", 204)
	success("DELETE", products, encode(deleteItem), "provider", 204)
	var remaining struct{ Items []commerce.MenuItem }
	decode(success("GET", menu+"?provider_id="+contractProvider+"&offering_slug=contract-second", "", "provider", 200), &remaining)
	for _, item := range remaining.Items {
		if item.ProductID == creationID {
			t.Fatalf("deleted product remains in provider menu: %+v", item)
		}
	}
	decode(success("GET", "/api/offering/v1/menus?geo_zone_id=zone-a&offering_slug=contract-second", "", "customer", 200), &createdMenu)
	for _, item := range createdMenu.Items {
		if item.ProductID == creationID {
			t.Fatalf("deleted product remains in customer menu: %+v", item)
		}
	}
	request("POST", products, encode(edit), "provider", 404)

	// Verify Water Can prices using the same checkout and authorization paths.
	{
		zones.unavailable = false
		if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_catalog(slug,name,menu_enabled) VALUES('water-can','Water Can',true)
			ON CONFLICT (slug) DO UPDATE SET menu_enabled=true;
			INSERT INTO offering_operator_catalog(operator_account_id,catalog_slug,enabled) VALUES('operator-a','water-can',true)
			ON CONFLICT (operator_account_id,catalog_slug,provider_type) DO UPDATE SET enabled=true;
			INSERT INTO offering_access_requests(id,provider_id,catalog_slug,operator_account_id,status,requested_by)
			VALUES('dededededededededededededededede','22222222222222222222222222222222','water-can','operator-a','approved','11111111111111111111111111111111');
			INSERT INTO offering_participations(provider_id,catalog_slug,operator_account_id,current_request_id,enabled,suspended)
			VALUES('22222222222222222222222222222222','water-can','operator-a','dededededededededededededededede',true,false);
			DELETE FROM offering_menu_carts WHERE account_id='operator-a' AND user_id='11111111111111111111111111111111'`); err != nil {
			t.Fatal(err)
		}
		refill := create("water-can", "20 L", "", []string{"zone-a", "zone-b"})
		candidates := "/api/provider/v1/offering/menu-zonities?provider_id=" + contractProvider + "&item_id=" + refill.ID
		checkCandidates := func(expected ...string) {
			t.Helper()
			var page commerce.ZonityPage
			decode(success("GET", candidates, "", "provider", 200), &page)
			if page.Zonities == nil || page.Total != len(expected) || len(page.Zonities) != len(expected) || page.RadiusKM != 20 {
				t.Fatalf("unexpected pricing choices: %+v", page)
			}
			for i, id := range expected {
				if page.Zonities[i].ID != id || page.Zonities[i].DistanceKM == nil {
					t.Fatalf("unexpected pricing choice at %d: %+v", i, page.Zonities[i])
				}
			}
		}
		checkCandidates("zone-a", "zone-b")
		request("GET", candidates, "", "customer", 403)
		request("GET", strings.Replace(candidates, contractProvider, contractOtherProvider, 1), "", "provider", 404)

		const pricing = "/api/provider/v1/offering/menu-pricing"
		method := httptest.NewRequest("DELETE", pricing, nil)
		method.Header.Set("X-Appliance-Auth-Audience", "provider")
		method.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		method.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		unsupported := httptest.NewRecorder()
		h.ServeHTTP(unsupported, method)
		if unsupported.Code != 405 || unsupported.Header().Get("Allow") != "GET, PUT" {
			t.Fatalf("invalid method returned %d with Allow %q", unsupported.Code, unsupported.Header().Get("Allow"))
		}
		var rate commerce.MenuPricing
		zoneQuery := pricing + "?provider_id=" + contractProvider + "&item_id=" + refill.ID + "&geo_zone_id=zone-a"
		const zonityPrices = "/api/provider/v1/offering/menu-zonity-prices"
		priceList := zonityPrices + "?provider_id=" + contractProvider + "&item_id=" + refill.ID
		request("GET", priceList, "", "customer", 403)
		request("GET", zonityPrices+"?provider_id="+contractOtherProvider+"&item_id="+refill.ID, "", "provider", 404)
		var overrides commerce.ZonityPricePage
		decode(success("GET", priceList, "", "provider", 200), &overrides)
		if overrides.Overrides == nil || len(overrides.Overrides) != 0 {
			t.Fatalf("expected an empty overrides array: %+v", overrides)
		}
		request("GET", pricing+"?provider_id=33333333333333333333333333333333&item_id="+refill.ID+"&geo_zone_id=zone-a", "", "provider", 403)
		request("PUT", pricing, `{`, "provider", 400)
		request("PUT", pricing, encode(commerce.MenuPricingKey{ProviderID: contractProvider, ItemID: refill.ID, ZoneID: "zone-a"}), "provider", 400)
		decode(success("GET", zoneQuery, "", "provider", 200), &rate)
		if rate.Amount != nil || rate.Default == nil || *rate.Default != 4000 {
			t.Fatalf("unexpected default: %+v", rate)
		}
		write := func(scope commerce.MenuPricingKey, amount any) string {
			return encode(struct {
				commerce.MenuPricingKey
				Amount any `json:"amount_minor"`
			}{scope, amount})
		}
		zoneKey := commerce.MenuPricingKey{ProviderID: contractProvider, ItemID: refill.ID, ZoneID: "zone-a"}
		request("PUT", pricing, write(zoneKey, -500), "provider", 400)
		success("PUT", pricing, write(zoneKey, 4600), "provider", 204)
		checkCandidates("zone-b")
		secondZoneKey := commerce.MenuPricingKey{ProviderID: contractProvider, ItemID: refill.ID, ZoneID: "zone-b"}
		success("PUT", pricing, write(secondZoneKey, 0), "provider", 204)
		setCoverage("water-can", "zone-b", false)
		decode(success("GET", priceList, "", "provider", 200), &overrides)
		if len(overrides.Overrides) != 2 || overrides.Overrides[0] != (commerce.ZonityPriceOverride{
			ZoneID: "zone-a", Name: "North Court", Amount: 4600, Currency: "INR", Editable: true,
		}) || overrides.Overrides[1] != (commerce.ZonityPriceOverride{
			ZoneID: "zone-b", Name: "South Court", Amount: 0, Currency: "INR", Editable: false,
		}) {
			t.Fatalf("unexpected configured overrides: %+v", overrides)
		}
		request("PUT", pricing, write(secondZoneKey, 200), "provider", 404)
		success("PUT", pricing, write(secondZoneKey, nil), "provider", 204)
		checkCandidates()
		setCoverage("water-can", "zone-b", true)
		checkCandidates("zone-b")
		decode(success("GET", priceList, "", "provider", 200), &overrides)
		if len(overrides.Overrides) != 1 || overrides.Overrides[0].ZoneID != "zone-a" {
			t.Fatalf("reset left a saved override: %+v", overrides)
		}
		readRate := func(user, zone string) commerce.MenuItem {
			t.Helper()
			page, err := c.CustomerMenus(foundation.WithOperatorAccount(t.Context(), "operator-a"), user, zone, "water-can", contractProvider, "", "")
			if err != nil || len(page.Items) != 1 {
				t.Fatalf("menu price: %+v, %v", page, err)
			}
			return page.Items[0]
		}
		if readRate(contractActor, "zone-a").Price != 4600 || readRate(contractActor, "zone-b").Price != 4000 {
			t.Fatal("Zonity price did not replace the default only in Zone A")
		}
		cartState := func() commerce.CartView {
			t.Helper()
			var result commerce.CartView
			decode(request("GET", cart+"?geo_zone_id=zone-a", "", "customer", 200), &result)
			return result
		}
		orderInput := func(state commerce.CartView) string {
			t.Helper()
			return encode(commerce.PurchaseInput{Zone: "zone-a", Provider: contractProvider, Currency: "INR", Quote: state.Groups[0].Quote})
		}
		add(refill.ID, 1, cartState().Version)
		var purchase commerce.PurchaseReceipt
		decode(request("POST", purchases, orderInput(cartState()), "customer", 201, "water-price-first"), &purchase)
		purchaseOrderID := func(purchaseID string) string {
			t.Helper()
			var id string
			if err := db.QueryRowContext(t.Context(), `SELECT order_id FROM offering_purchase_orders WHERE purchase_id=$1`, purchaseID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}
		readAdjustment := func(orderID string) *int64 {
			t.Helper()
			var result commerce.MenuPricing
			decode(success("GET", pricing+"?provider_id="+contractProvider+"&order_id="+orderID, "", "provider", 200), &result)
			return result.Amount
		}
		orderID := purchaseOrderID(purchase.ID)
		customerKey := commerce.MenuPricingKey{ProviderID: contractProvider, OrderID: orderID}
		assertOrderRate := func(id string, unit, total int64, delivered ...int) {
			t.Helper()
			for _, view := range []struct{ path, audience string }{
				{work + "?provider_id=" + contractProvider + "&offering_slug=water-can", "provider"},
				{purchases, "customer"},
			} {
				path := view.path
				for {
					var page commerce.WorkPage
					decode(request("GET", path, "", view.audience, 200), &page)
					index := slices.IndexFunc(page.Orders, func(order commerce.WorkOrder) bool { return order.ID == id })
					if index >= 0 {
						order := page.Orders[index]
						if order.Total != total || len(order.Lines) != 1 || order.Lines[0].UnitPriceMinor != unit || order.Lines[0].LineTotalMinor != total {
							t.Fatalf("%s price should be %d per can and %d total: %+v", view.audience, unit, total, order)
						}
						if len(delivered) != 0 {
							line := order.Lines[0]
							if order.Status != "fulfilled" || line.Quantity != delivered[0] ||
								line.DeliveredQuantity == nil || *line.DeliveredQuantity != delivered[0] ||
								line.OrderedQuantity == nil || *line.OrderedQuantity != 2 ||
								order.DeliveredTotal == nil || *order.DeliveredTotal != total {
								t.Fatalf("%s order should show 2 cans ordered and be settled at %d cans and %d total: %+v", view.audience, delivered[0], total, order)
							}
						}
						break
					}
					if page.Next == "" {
						t.Fatalf("%s could not find order %s", view.audience, id)
					}
					separator := "?"
					if strings.Contains(view.path, "?") {
						separator = "&"
					}
					path = view.path + separator + "cursor=" + page.Next
				}
			}
		}
		request("GET", pricing+"?provider_id="+contractOtherProvider+"&order_id="+orderID, "", "provider", 404)
		if _, err := db.ExecContext(t.Context(), "UPDATE offering_order_lines SET water_base_price_minor=NULL WHERE order_id=$1", orderID); err != nil {
			t.Fatal(err)
		}
		success("PUT", pricing, write(customerKey, 500), "provider", 204)
		assertOrderRate(orderID, 5100, 5100)
		customerPrice := readRate(contractActor, "zone-a")
		if customerPrice.Price != 5100 || customerPrice.BasePrice == nil || *customerPrice.BasePrice != 4600 || customerPrice.CustomerAdjustment != 500 {
			t.Fatalf("unexpected customer surcharge: %+v", customerPrice)
		}
		if another := readRate("77777777777777777777777777777777", "zone-a"); another.Price != 4600 || another.CustomerAdjustment != 0 {
			t.Fatalf("adjustment crossed customers: %+v", another)
		}
		add(refill.ID, 1, cartState().Version)
		var adjustedPurchase commerce.PurchaseReceipt
		decode(request("POST", purchases, orderInput(cartState()), "customer", 201, "water-price-surcharge"), &adjustedPurchase)
		laterKey := commerce.MenuPricingKey{ProviderID: contractProvider, OrderID: purchaseOrderID(adjustedPurchase.ID)}
		const customersPath = "/api/provider/v1/offering/pricing-customers"
		customerList := customersPath + "?provider_id=" + contractProvider
		var customers struct{ Customers []commerce.PricingCustomer }
		decode(success("GET", customerList, "", "provider", 200), &customers)
		if len(customers.Customers) != 1 || customers.Customers[0].OrderID != laterKey.OrderID {
			t.Fatalf("recent pricing customers must be unique and newest: %+v", customers)
		}
		decode(request("GET", customerList+"&order_ref="+strings.ToUpper(purchase.ID[:8]), "", "provider", 200), &customers)
		if len(customers.Customers) != 1 || customers.Customers[0].OrderID != orderID {
			t.Fatalf("order search failed: %+v", customers)
		}
		decode(request("GET", customersPath+"?provider_id="+contractOtherProvider+"&order_ref="+purchase.ID[:8], "", "provider", 200), &customers)
		if len(customers.Customers) != 0 {
			t.Fatalf("pricing lookup crossed businesses: %+v", customers)
		}
		request("GET", customerList+"&order_ref=invalid", "", "provider", 400)
		request("GET", customersPath+"?provider_id=33333333333333333333333333333333", "", "provider", 403)
		if amount := readAdjustment(laterKey.OrderID); amount == nil || *amount != 500 {
			t.Fatal("a later order could not read the saved customer adjustment")
		}
		add(refill.ID, 2, cartState().Version)
		previousQuote := orderInput(cartState())
		success("PUT", pricing, write(laterKey, -1000), "provider", 204)
		if amount := readAdjustment(orderID); amount == nil || *amount != -1000 {
			t.Fatal("editing from the later order did not update the customer's rate")
		}
		request("POST", purchases, previousQuote, "customer", 409, "water-price-second")
		discounted := cartState()
		if len(discounted.Groups) != 1 || discounted.Groups[0].Total != 7200 {
			t.Fatalf("unexpected discounted cart: %+v", discounted)
		}
		var nextPurchase commerce.PurchaseReceipt
		decode(request("POST", purchases, orderInput(discounted), "customer", 201, "water-price-second"), &nextPurchase)
		deliveryOrder := purchaseOrderID(nextPurchase.ID)
		assertOrderRate(orderID, 3600, 3600)
		assertOrderRate(laterKey.OrderID, 3600, 3600)
		assertOrderRate(deliveryOrder, 3600, 7200)
		success("PUT", pricing, write(customerKey, -7000), "provider", 204)
		assertOrderRate(deliveryOrder, 0, 0)
		if price := readRate(contractActor, "zone-a"); price.Price != 0 || price.CustomerAdjustment != -4600 {
			t.Fatalf("discount did not stop at zero: %+v", price)
		}
		success("PUT", pricing, write(laterKey, nil), "provider", 204)
		assertOrderRate(deliveryOrder, 4600, 9200)
		if readAdjustment(orderID) != nil {
			t.Fatal("removing the adjustment from one order left it set on another")
		}
		if price := readRate(contractActor, "zone-a"); price.Price != 4600 || price.CustomerAdjustment != 0 || price.BasePrice != nil {
			t.Fatalf("the customer menu still exposed an adjustment after removal: %+v", price)
		}
		// A historical Water Can order without a purchase link identifies the
		// same customer and currency through its order lines.
		if _, err := db.ExecContext(t.Context(), `DELETE FROM offering_purchase_orders WHERE order_id=$1`, orderID); err != nil {
			t.Fatal(err)
		}
		success("PUT", pricing, write(customerKey, 500), "provider", 204)
		if amount := readAdjustment(laterKey.OrderID); amount == nil || *amount != 500 {
			t.Fatal("the historical order could not set the shared customer adjustment")
		}
		success("PUT", pricing, write(laterKey, 0), "provider", 204)
		if readAdjustment(orderID) != nil {
			t.Fatal("saving zero did not clear the customer adjustment")
		}
		success("PUT", pricing, write(zoneKey, nil), "provider", 204)
		if price := readRate(contractActor, "zone-a"); price.Price != 4000 || price.CustomerAdjustment != 0 {
			t.Fatalf("default was not restored: %+v", price)
		}

		const customerKhata = "/api/offering/v1/water-khata"
		const providerKhata = "/api/provider/v1/offering/water-khata"
		providerStatement := providerKhata + "?provider_id=" + contractProvider + "&order_id=" + deliveryOrder
		var empty commerce.WaterKhata
		decode(success("GET", customerKhata, "", "customer", 200), &empty)
		if len(empty.Accounts) != 0 {
			t.Fatalf("an undelivered order entered the khata: %+v", empty)
		}
		request("GET", customerKhata+"?month=not-a-month", "", "customer", 400)
		request("GET", providerKhata+"?provider_id="+contractOtherProvider+"&order_id="+deliveryOrder, "", "provider", 404)
		change := func(id, from, to string, lines any, want int) {
			t.Helper()
			body := map[string]any{"provider_id": contractProvider, "order_id": id, "status": from, "next_status": to}
			if lines != nil {
				body["delivered_lines"] = lines
			}
			request("PATCH", work, encode(body), "provider", want)
		}
		count := func(quantity int) any {
			return []map[string]int{{"line_number": 1, "quantity": quantity}}
		}
		change(orderID, "submitted", "accepted", nil, 204)
		change(orderID, "accepted", "cancelled", nil, 204)
		change(orderID, "accepted", "fulfilled", count(1), 409)
		add(refill.ID, 1, cartState().Version)
		var declined commerce.PurchaseReceipt
		decode(request("POST", purchases, orderInput(cartState()), "customer", 201, "water-price-declined"), &declined)
		declinedID := purchaseOrderID(declined.ID)
		change(declinedID, "submitted", "declined", nil, 204)
		change(deliveryOrder, "submitted", "accepted", count(1), 400)
		change(deliveryOrder, "submitted", "accepted", nil, 204)
		success("PUT", pricing, write(laterKey, -1000), "provider", 204)
		assertOrderRate(deliveryOrder, 3600, 7200)
		assertOrderRate(orderID, 4600, 4600)
		assertOrderRate(declinedID, 4000, 4000)
		change(deliveryOrder, "accepted", "fulfilled", nil, 409)
		change(deliveryOrder, "accepted", "fulfilled", []map[string]int{{"line_number": 1}}, 400)
		change(deliveryOrder, "accepted", "fulfilled", count(0), 400)
		change(deliveryOrder, "accepted", "fulfilled", count(1001), 400)
		completeInventory := func(returned, opening int, want int) {
			t.Helper()
			request("PATCH", work, encode(map[string]any{"provider_id": contractProvider, "order_id": deliveryOrder,
				"status": "accepted", "next_status": "fulfilled", "delivered_lines": count(1), "empty_cans_returned": returned,
				"opening_cans": opening}), "provider", want)
		}
		completeInventory(5, 3, 409)
		completeInventory(1, 3, 204)
		completeInventory(1, 3, 204)
		completeInventory(2, 3, 409)
		success("PUT", pricing, write(laterKey, nil), "provider", 204)
		assertOrderRate(deliveryOrder, 3600, 3600, 1)
		assertOrderRate(laterKey.OrderID, 4600, 4600)
		var open commerce.WorkPage
		decode(request("GET", work+"?provider_id="+contractProvider+"&offering_slug=water-can&status=open", "", "provider", 200), &open)
		if len(open.Orders) != 1 || open.Orders[0].ID != laterKey.OrderID {
			t.Fatalf("open Work queue includes closed orders: %+v", open)
		}
		decode(request("GET", customerList+"&order_ref="+nextPurchase.ID[:8], "", "provider", 200), &customers)
		if len(customers.Customers) != 1 || customers.Customers[0].OrderID != deliveryOrder {
			t.Fatalf("completed orders must still resolve customer pricing: %+v", customers)
		}
		change(deliveryOrder, "accepted", "fulfilled", count(1), 204)
		change(deliveryOrder, "accepted", "fulfilled", count(2), 409)
		assertStatement := func(path, audience string, cans, opening, charges, payments, balance int64) commerce.WaterKhata {
			t.Helper()
			var statement commerce.WaterKhata
			decode(success("GET", path, "", audience, 200), &statement)
			if len(statement.Accounts) != 1 {
				t.Fatalf("expected one khata account: %+v", statement)
			}
			got := statement.Accounts[0]
			if got.ProviderID != contractProvider || got.Currency != "INR" || got.Cans != cans ||
				got.Opening != opening || got.Charges != charges || got.Payments != payments || got.Balance != balance {
				t.Fatalf("unexpected khata: %+v", statement)
			}
			return statement
		}
		assertStatement(providerStatement, "provider", 1, 0, 3600, 0, 3600)
		assertStatement(customerKhata, "customer", 1, 0, 3600, 0, 3600)
		assertCans := func(path, audience string, opening, delivered, returned, held int64) {
			t.Helper()
			var statement commerce.WaterKhata
			decode(success("GET", path, "", audience, 200), &statement)
			if len(statement.CanInventory) != 1 {
				t.Fatalf("unexpected can inventory: %+v", statement.CanInventory)
			}
			got := statement.CanInventory[0]
			if got.ProviderID != contractProvider || !got.Tracked || got.Opening != opening || got.Delivered != delivered || got.Returned != returned || got.Held != held {
				t.Fatalf("unexpected can balance: %+v", got)
			}
		}
		assertCans(providerStatement, "provider", 3, 1, 1, 3)
		assertCans(customerKhata, "customer", 3, 1, 1, 3)
		overviewPath := "/api/provider/v1/offering/water-khata/overview?provider_id=" + contractProvider
		request("GET", overviewPath+"&offset=-1", "", "provider", 400)
		var overview commerce.WaterKhataOverview
		decode(success("GET", overviewPath, "", "provider", 200), &overview)
		if overview.CustomerCount != 1 || len(overview.Customers) != 1 || len(overview.Totals) != 1 || overview.Totals[0].Charges != 3600 ||
			overview.Inventory.Held != 3 || len(overview.Items) != 1 || overview.Items[0].Cans != 1 || overview.Items[0].Charges != 3600 {
			t.Fatalf("unexpected completed-order Khata overview: %+v", overview)
		}
		returnBody := func(amount int64) string {
			return encode(commerce.WaterCanReturn{ProviderID: contractProvider, OrderID: deliveryOrder, Returned: amount})
		}
		request("PATCH", providerKhata, returnBody(0), "provider", 400, "can-return-0")
		request("PATCH", providerKhata, returnBody(2), "appliance", 403, "can-return-1")
		request("PATCH", providerKhata, returnBody(4), "provider", 409, "can-return-2")
		request("PATCH", providerKhata, returnBody(2), "provider", 204, "can-return-1")
		request("PATCH", providerKhata, returnBody(2), "provider", 204, "can-return-1")
		request("PATCH", providerKhata, returnBody(1), "provider", 409, "can-return-1")
		assertCans(customerKhata, "customer", 3, 1, 3, 1)
		assertCans(providerStatement, "provider", 3, 1, 3, 1)
		assertStatement(providerStatement, "provider", 1, 0, 3600, 0, 3600)
		other, err := c.CustomerWaterKhata(foundation.WithOperatorAccount(t.Context(), "operator-a"), "77777777777777777777777777777777", "")
		if err != nil || len(other.Accounts) != 0 || len(other.CanInventory) != 0 {
			t.Fatalf("khata entries crossed customers: %+v, %v", other, err)
		}
		var deliveredWork commerce.WorkPage
		decode(request("GET", work+"?provider_id="+contractProvider+"&offering_slug=water-can&status=fulfilled", "", "provider", 200), &deliveredWork)
		if len(deliveredWork.Orders) != 1 || deliveredWork.Orders[0].DeliveredTotal == nil || *deliveredWork.Orders[0].DeliveredTotal != 3600 ||
			deliveredWork.Orders[0].Lines[0].DeliveredQuantity == nil || *deliveredWork.Orders[0].Lines[0].DeliveredQuantity != 1 {
			t.Fatalf("work omitted actual delivery: %+v", deliveredWork)
		}
		if deliveredWork.Orders[0].EmptyCansReturned == nil || *deliveredWork.Orders[0].EmptyCansReturned != 1 ||
			deliveredWork.Orders[0].CanBalance == nil || deliveredWork.Orders[0].CanBalance.Held != 1 {
			t.Fatalf("work omitted empty can balance: %+v", deliveredWork)
		}
		payment := func(amount int64) string {
			return encode(commerce.WaterKhataPayment{ProviderID: contractProvider, OrderID: deliveryOrder, Amount: amount, Reference: "UPI confirmation"})
		}
		request("POST", providerKhata, "{", "provider", 400)
		request("POST", providerKhata, payment(1000), "provider", 400, "")
		request("POST", providerKhata, payment(1000), "appliance", 403, "khata-upi-one")
		request("POST", providerKhata, payment(1000), "provider", 204, "khata-upi-one")
		request("POST", providerKhata, payment(1000), "provider", 204, "khata-upi-one")
		request("POST", providerKhata, payment(1100), "provider", 409, "khata-upi-one")
		request("POST", providerKhata, payment(2700), "provider", 409, "khata-too-much")
		statement := assertStatement(customerKhata, "customer", 1, 0, 3600, 1000, 2600)
		assertStatement(providerStatement, "provider", 1, 0, 3600, 1000, 2600)
		// Age the posted month in this isolated database to verify the next
		// statement carries the balance without carrying delivery counts.
		if _, err := db.ExecContext(t.Context(), `UPDATE offering_water_khata_months SET month=month-interval '1 month'
			WHERE account_id=$1 AND user_id=$2 AND provider_id=$3`, "operator-a", contractActor, contractProvider); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), `UPDATE offering_water_can_movements SET recorded_at=recorded_at-interval '1 month'
			WHERE account_id=$1 AND user_id=$2 AND provider_id=$3`, "operator-a", contractActor, contractProvider); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), `UPDATE offering_water_deliveries SET delivered_at=delivered_at-interval '1 month' WHERE order_id=$1`, deliveryOrder); err != nil {
			t.Fatal(err)
		}
		postingMonth, err := time.Parse("2006-01", statement.Month)
		if err != nil {
			t.Fatal(err)
		}
		previous := postingMonth.AddDate(0, -1, 0).Format("2006-01")
		assertStatement(customerKhata+"?month="+previous, "customer", 1, 0, 3600, 1000, 2600)
		request("POST", providerKhata, payment(500), "provider", 204, "khata-upi-two")
		assertStatement(customerKhata, "customer", 0, 2600, 0, 500, 2100)
		assertStatement(providerStatement, "provider", 0, 2600, 0, 500, 2100)
		assertCans(customerKhata+"?month="+previous, "customer", 3, 1, 3, 1)
		assertCans(providerStatement, "provider", 1, 0, 0, 1)
		decode(success("GET", overviewPath+"&month="+previous, "", "provider", 200), &overview)
		if len(overview.Items) != 1 || overview.Items[0].Cans != 1 || overview.Items[0].Charges != 3600 || overview.Inventory.Held != 1 {
			t.Fatalf("previous month overview: %+v", overview)
		}
		decode(success("GET", overviewPath, "", "provider", 200), &overview)
		if len(overview.Items) != 0 || len(overview.Totals) != 1 || overview.Totals[0].Opening != 2600 || overview.Inventory.Opening != 1 {
			t.Fatalf("overview did not carry balances without deliveries: %+v", overview)
		}
		results := make(chan error, 2)
		for _, request := range []struct{ key, orderID string }{{"parallel-return-a", deliveryOrder}, {"parallel-return-b", laterKey.OrderID}} {
			go func() {
				results <- c.RecordWaterCanReturn(foundation.WithOperatorAccount(t.Context(), "operator-a"), contractActor, request.key,
					commerce.WaterCanReturn{ProviderID: contractProvider, OrderID: request.orderID, Returned: 1})
			}()
		}
		var succeeded, conflicts int
		for range 2 {
			err := <-results
			if err == nil {
				succeeded++
			} else if errors.Is(err, foundation.ErrConflict) {
				conflicts++
			} else {
				t.Fatal(err)
			}
		}
		if succeeded != 1 || conflicts != 1 {
			t.Fatalf("simultaneous returns succeeded=%d conflicts=%d", succeeded, conflicts)
		}
		assertCans(providerStatement, "provider", 1, 0, 1, 0)

		for _, quantity := range []int{2, 3} {
			add(refill.ID, 2, cartState().Version)
			var receipt commerce.PurchaseReceipt
			decode(request("POST", purchases, orderInput(cartState()), "customer", 201, fmt.Sprintf("water-delivered-%d", quantity)), &receipt)
			id := purchaseOrderID(receipt.ID)
			change(id, "submitted", "accepted", nil, 204)
			change(id, "accepted", "fulfilled", count(quantity), 204)
			change(id, "accepted", "fulfilled", count(quantity), 204)
			change(id, "accepted", "fulfilled", count(quantity-1), 409)
			total := int64(quantity) * 4000
			assertOrderRate(id, 4000, total, quantity)
			var order commerce.Order
			decode(request("GET", "/api/offering/v1/orders/"+id, "", "customer", 200), &order)
			if order.Status != "fulfilled" || order.TotalMinor != total || len(order.Lines) != 1 ||
				order.Lines[0].Quantity != quantity || order.Lines[0].LineTotalMinor != total ||
				order.Lines[0].OrderedQuantity == nil || *order.Lines[0].OrderedQuantity != 2 {
				t.Fatalf("customer order should show 2 cans ordered and be settled at %d cans and %d total: %+v", quantity, total, order)
			}
		}
		assertStatement(customerKhata, "customer", 5, 2600, 20000, 500, 22100)
		assertStatement(providerStatement, "provider", 5, 2600, 20000, 500, 22100)
		otherCustomer := "77777777777777777777777777777777"
		ctx := foundation.WithOperatorAccount(t.Context(), "operator-a")
		if err := c.ChangeCart(ctx, otherCustomer, commerce.CartChange{Zone: "zone-a", Item: refill.ID, Quantity: 2}); err != nil {
			t.Fatal(err)
		}
		otherCart, err := c.Cart(ctx, otherCustomer, "zone-a")
		if err != nil || len(otherCart.Groups) != 1 {
			t.Fatalf("second customer's cart: %+v, %v", otherCart, err)
		}
		otherDemand := otherCart.Groups[0].Total
		otherPurchase, err := c.Checkout(ctx, otherCustomer, "overview-customer-b", "test-web", "overview-b", commerce.PurchaseInput{
			Zone: "zone-a", Provider: contractProvider, Currency: "INR", Quote: otherCart.Groups[0].Quote, Details: "Overview customer B"})
		if err != nil {
			t.Fatal(err)
		}
		otherOrder := purchaseOrderID(otherPurchase.ID)
		change(otherOrder, "submitted", "accepted", nil, 204)
		request("PATCH", work, encode(map[string]any{"provider_id": contractProvider, "order_id": otherOrder, "status": "accepted",
			"next_status": "fulfilled", "delivered_lines": count(2), "empty_cans_returned": 1}), "provider", 204)
		decode(success("GET", overviewPath, "", "provider", 200), &overview)
		if overview.CustomerCount != 2 || len(overview.Customers) != 2 || len(overview.Totals) != 1 || overview.Totals[0].Cans != 7 ||
			overview.Totals[0].Charges != 20000+otherDemand || overview.Totals[0].Balance != 22100+otherDemand || overview.Inventory.Held != 6 ||
			len(overview.Items) != 1 || overview.Items[0].Cans != 7 || overview.Items[0].Charges != 20000+otherDemand {
			t.Fatalf("overview across customers: %+v", overview)
		}
		decode(success("GET", overviewPath+"&q=Overview%20customer%20B", "", "provider", 200), &overview)
		if overview.CustomerCount != 2 || overview.MatchingCustomers != 1 || len(overview.Customers) != 1 || overview.Customers[0].OrderID != otherOrder ||
			len(overview.Customers[0].Accounts) != 1 || overview.Customers[0].Accounts[0].OrderID != otherOrder || overview.Totals[0].Charges != 20000+otherDemand {
			t.Fatalf("search must not change provider-wide totals: %+v", overview)
		}
		decode(success("GET", overviewPath+"&offset=2", "", "provider", 200), &overview)
		if len(overview.Customers) != 0 || overview.MatchingCustomers != 2 || overview.Totals[0].Charges != 20000+otherDemand {
			t.Fatalf("empty page must retain totals: %+v", overview)
		}
		decode(success("GET", "/api/provider/v1/offering/water-khata/overview?provider_id="+contractOtherProvider, "", "provider", 200), &overview)
		if overview.CustomerCount != 0 || len(overview.Customers) != 0 || len(overview.Totals) != 0 {
			t.Fatalf("another business saw Khata data: %+v", overview)
		}

		const schedulePath = "/api/provider/v1/offering/water-schedule"
		const dayPath = "/api/provider/v1/offering/water-delivery-day"
		const legacyWaterID = "98989898989898989898989898989898"
		const legacyOrders = "/api/offering/v1/orders"
		legacyOrder := `{"geo_zone_id":"zone-b","lines":[{"offering_id":"` + legacyWaterID + `","quantity":1}]}`
		if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_offerings(id,provider_id,catalog_slug,name,price_minor,currency,status)
			VALUES($1,$2,'water-can','Legacy water',4000,'INR','published');
			`, legacyWaterID, contractProvider); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_zonity_coverage (offering_id,geo_zone_id) VALUES($1,'zone-b')`, legacyWaterID); err != nil {
			t.Fatal(err)
		}
		scope := "?provider_id=" + contractProvider + "&zonity_id=zone-b"
		var schedule commerce.WaterSchedule
		decode(success("GET", schedulePath+"?provider_id="+contractOtherProvider+"&zonity_id=zone-b&time_zone=Europe/London", "", "provider", 200), &schedule)
		if schedule.TimeZone != "Europe/London" || schedule.Version != 0 {
			t.Fatalf("a new schedule without an override should use the provider device time zone: %+v", schedule)
		}
		decode(success("GET", schedulePath+scope+"&time_zone=Europe/London", "", "provider", 200), &schedule)
		if schedule.TimeZone != contractTimeZone {
			t.Fatalf("new schedule time zone = %q, want %q", schedule.TimeZone, contractTimeZone)
		}
		request("GET", schedulePath+scope, "", "customer", 403)
		businessZone, err := time.LoadLocation(contractTimeZone)
		if err != nil {
			t.Fatal(err)
		}
		tomorrow := time.Now().In(businessZone).AddDate(0, 0, 1)
		date := tomorrow.Format("2006-01-02")
		schedule.Weekly = []commerce.WaterWeeklyWindow{
			{WaterHours: commerce.WaterHours{Start: "06:00", End: "07:00"}, Days: []int{int(tomorrow.Weekday())}, Enabled: true},
		}
		schedule.Exceptions = []commerce.WaterDateException{
			{Date: date, Windows: []commerce.WaterHours{{Start: "08:00", End: "10:00"}, {Start: "16:00", End: "18:00"}}},
		}
		firstSave := encode(schedule)
		decode(success("PUT", schedulePath+scope, firstSave, "provider", 200), &schedule)
		request("PUT", schedulePath+scope, firstSave, "provider", 409)
		request("PUT", schedulePath+scope, `{"version":1}`, "provider", 400)
		// A previously paused schedule still has its saved delivery windows.
		if _, err := db.ExecContext(t.Context(), `UPDATE offering_water_schedules
			SET settings = settings || '{"enabled":false}'::jsonb WHERE provider_id=$1 AND zone_id='zone-b'`, contractProvider); err != nil {
			t.Fatal(err)
		}
		request("GET", dayPath+"?provider_id="+contractProvider+"&date="+date, "", "customer", 403)
		dayURL := dayPath + "?provider_id=" + contractProvider + "&date=" + date
		var day commerce.WaterDeliveryDay
		decode(success("GET", dayURL, "", "provider", 200), &day)
		if len(day.Runs) != 2 || day.Runs[0].Start.In(businessZone).Format("15:04") != "08:00" ||
			day.Runs[0].Zonity.DistanceKM == nil || *day.Runs[0].Zonity.DistanceKM != 21 || day.Runs[1].Orders != 0 {
			t.Fatalf("date exception did not replace weekly windows or report distance: %+v", day)
		}
		firstWindow := day.Runs[0].WaterWindow
		secondWindow := day.Runs[1].WaterWindow
		zoneBMenu := "/api/offering/v1/menus?geo_zone_id=zone-b&offering_slug=water-can"
		var zoneBListing commerce.MenuPage
		decode(success("GET", zoneBMenu, "", "customer", 200), &zoneBListing)
		if len(zoneBListing.Menus) != 1 || zoneBListing.Menus[0].WaterDelivery == nil ||
			zoneBListing.Menus[0].WaterDelivery.Windows[0] != firstWindow {
			t.Fatalf("supplier showed a different next window: %+v", zoneBListing.Menus)
		}
		request("POST", legacyOrders, legacyOrder, "customer", 409, "water-legacy-scheduled")
		var zoneBCart commerce.CartView
		cartBURL := cart + "?geo_zone_id=zone-b"
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		success("PUT", cart, encode(commerce.CartChange{Zone: "zone-b", Item: refill.ID, Quantity: 3, Version: zoneBCart.Version}), "customer", 204)
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		orderB := commerce.PurchaseInput{Zone: "zone-b", Provider: contractProvider, Currency: "INR", Quote: zoneBCart.Groups[0].Quote}
		var booked commerce.PurchaseReceipt
		decode(request("POST", purchases, encode(orderB), "customer", 201, "water-window-first"), &booked)
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		success("PUT", cart, encode(commerce.CartChange{Zone: "zone-b", Item: refill.ID, Quantity: 2, Version: zoneBCart.Version}), "customer", 204)
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		stale := orderB
		stale.Quote = zoneBCart.Groups[0].Quote
		off, on := false, true
		dayChange := commerce.WaterDayWindowChange{WaterWindow: firstWindow, ZonityID: "zone-b", Enabled: &off}
		request("PATCH", dayURL, encode(dayChange), "customer", 403)
		missing := dayChange
		missing.End = missing.End.Add(time.Minute)
		request("PATCH", dayURL, encode(missing), "provider", 409)
		success("PATCH", dayURL, encode(dayChange), "provider", 204)
		success("PATCH", dayURL, encode(dayChange), "provider", 204)
		decode(success("GET", dayURL, "", "provider", 200), &day)
		if len(day.Runs) != 2 || !day.Runs[0].CanChange || !day.Runs[0].Skipped || day.Runs[0].Scheduled ||
			day.Runs[0].WaterWindow != firstWindow || day.Runs[0].Orders != 0 || day.Runs[1].Orders != 1 {
			t.Fatalf("the skipped window did not move its open booking: %+v", day.Runs)
		}
		bookedID := purchaseOrderID(booked.ID)
		updatesURL := purchases + "?delivery_updates=true"
		var updates commerce.WorkPage
		decode(success("GET", updatesURL, "", "customer", 200), &updates)
		if len(updates.Orders) != 1 || updates.Orders[0].ID != bookedID || updates.Orders[0].DeliveryChange == nil ||
			updates.Orders[0].DeliveryChange.Previous != firstWindow || updates.Orders[0].WaterDelivery == nil ||
			*updates.Orders[0].WaterDelivery != secondWindow {
			t.Fatalf("the customer did not receive the expected delivery update: %+v", updates)
		}
		decode(success("GET", zoneBMenu, "", "customer", 200), &zoneBListing)
		if delivery := zoneBListing.Menus[0].WaterDelivery; delivery == nil || len(delivery.Windows) == 0 || delivery.Windows[0] != day.Runs[1].WaterWindow {
			t.Fatalf("customers can still book the skipped window: %+v", zoneBListing.Menus)
		}
		request("POST", purchases, encode(stale), "customer", 409, "water-window-skipped")
		dayChange.Enabled = &on
		success("PATCH", dayURL, encode(dayChange), "provider", 204)
		decode(success("GET", dayURL, "", "provider", 200), &day)
		if !day.Runs[0].Scheduled || day.Runs[0].Skipped || day.Runs[0].Orders != 0 || day.Runs[1].Orders != 1 {
			t.Fatalf("restoring the window moved an order back from its replacement: %+v", day.Runs)
		}

		weeklyURL := dayPath + "?provider_id=" + contractProvider + "&date="
		nextWeek := weeklyURL + tomorrow.AddDate(0, 0, 7).Format("2006-01-02")
		followingWeek := weeklyURL + tomorrow.AddDate(0, 0, 14).Format("2006-01-02")
		decode(success("GET", nextWeek, "", "provider", 200), &day)
		weeklyChange := commerce.WaterDayWindowChange{WaterWindow: day.Runs[0].WaterWindow, ZonityID: "zone-b", Enabled: &off}
		success("PATCH", nextWeek, encode(weeklyChange), "provider", 204)
		request("PUT", schedulePath+scope, encode(schedule), "provider", 409)
		decode(success("GET", nextWeek, "", "provider", 200), &day)
		if len(day.Runs) != 1 || day.Runs[0].Scheduled || !day.Runs[0].Skipped || day.Runs[0].Orders != 0 {
			t.Fatalf("a skipped window with no orders is missing from the day view: %+v", day.Runs)
		}
		decode(success("GET", followingWeek, "", "provider", 200), &day)
		if len(day.Runs) != 1 || !day.Runs[0].Scheduled || day.Runs[0].Skipped {
			t.Fatalf("skipping one date changed the following week's window: %+v", day.Runs)
		}
		weeklyChange.Enabled = &on
		success("PATCH", nextWeek, encode(weeklyChange), "provider", 204)
		decode(success("GET", schedulePath+scope, "", "provider", 200), &schedule)
		if len(schedule.Exceptions) != 1 || len(schedule.Exceptions[0].DisabledWindows) != 0 || len(schedule.Weekly) != 1 {
			t.Fatalf("dated changes altered the weekly plan: %+v", schedule)
		}
		schedule.Exceptions = append(schedule.Exceptions, commerce.WaterDateException{
			Date: tomorrow.AddDate(0, 0, 14).Format("2006-01-02"), Windows: []commerce.WaterHours{},
		})
		decode(success("PUT", schedulePath+scope, encode(schedule), "provider", 200), &schedule)
		decode(success("GET", followingWeek, "", "provider", 200), &day)
		if len(day.Runs) != 1 || !day.Runs[0].Skipped || !day.Runs[0].CanChange {
			t.Fatalf("an existing closure should show its weekly window as off: %+v", day.Runs)
		}
		weeklyChange.WaterWindow = day.Runs[0].WaterWindow
		success("PATCH", followingWeek, encode(weeklyChange), "provider", 204)
		decode(success("GET", schedulePath+scope, "", "provider", 200), &schedule)
		if len(schedule.Exceptions) != 1 {
			t.Fatalf("restoring the weekly window did not remove the old closure: %+v", schedule)
		}
		schedule.Exceptions[0].Windows = []commerce.WaterHours{{Start: "16:00", End: "18:00"}}
		decode(success("PUT", schedulePath+scope, encode(schedule), "provider", 200), &schedule)
		request("POST", purchases, encode(stale), "customer", 409, "water-window-second")
		var replay commerce.PurchaseReceipt
		decode(request("POST", purchases, encode(orderB), "customer", 201, "water-window-first"), &replay)
		if replay.ID != booked.ID {
			t.Fatal("replay changed the booking")
		}
		decode(success("GET", dayURL, "", "provider", 200), &day)
		if len(day.Runs) != 1 || day.Runs[0].WaterWindow != secondWindow || !day.Runs[0].Scheduled ||
			day.Runs[0].Cans != 3 || day.Runs[0].OpenOrders != 1 {
			t.Fatalf("editing moved or hid a booked order: %+v", day.Runs)
		}
		var run commerce.WorkPage
		runPath := work + "?provider_id=" + contractProvider + "&run_zone=zone-b&run_start=" + secondWindow.Start.Format(time.RFC3339) + "&run_end=" + secondWindow.End.Format(time.RFC3339)
		decode(success("GET", runPath, "", "provider", 200), &run)
		if len(run.Orders) != 1 || run.Orders[0].PurchaseID != booked.ID || run.Orders[0].WaterDelivery == nil ||
			*run.Orders[0].WaterDelivery != secondWindow {
			t.Fatalf("drilldown returned the wrong orders: %+v", run.Orders)
		}
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		stale.Quote = zoneBCart.Groups[0].Quote
		setCoverage("water-can", "zone-b", false)
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		if len(zoneBCart.Lines) != 1 || zoneBCart.Groups[0].Available {
			t.Fatalf("disabling coverage did not preserve the cart and stop checkout: %+v", zoneBCart)
		}
		request("POST", purchases, encode(stale), "customer", 409, "water-coverage-off")
		request("POST", legacyOrders, legacyOrder, "customer", 404, "water-legacy-coverage-off")
		legacyListing := success("GET", "/api/offering/v1/offerings?geo_zone_id=zone-b", "", "customer", 200)
		if strings.Contains(legacyListing.Body.String(), legacyWaterID) {
			t.Fatal("disabled Water Can coverage still exposed the legacy item")
		}
		request("PUT", schedulePath+scope, encode(schedule), "provider", 403)
		decode(success("GET", dayURL, "", "provider", 200), &day)
		if len(day.Runs) != 1 || day.Runs[0].WaterWindow != secondWindow || day.Runs[0].Scheduled {
			t.Fatalf("disabling coverage moved an existing order or showed an empty run: %+v", day.Runs)
		}

		setCoverage("water-can", "zone-b", true)
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		group := zoneBCart.Groups[0]
		if !group.Available || group.WaterDelivery == nil || len(group.WaterDelivery.Windows) == 0 ||
			group.WaterDelivery.Windows[0].Start.In(businessZone).Format("15:04") != "16:00" {
			t.Fatalf("re-enabling coverage did not reuse the saved windows: %+v", group)
		}
		schedule.Weekly = []commerce.WaterWeeklyWindow{}
		decode(success("PUT", schedulePath+scope, encode(schedule), "provider", 200), &schedule)
		dayChange.WaterWindow, dayChange.Enabled = secondWindow, &off
		success("PATCH", dayURL, encode(dayChange), "provider", 204)
		updates = commerce.WorkPage{}
		decode(success("GET", updatesURL, "", "customer", 200), &updates)
		if len(updates.Orders) != 1 || updates.Orders[0].ID != bookedID || updates.Orders[0].WaterDelivery != nil ||
			updates.Orders[0].DeliveryChange == nil || updates.Orders[0].DeliveryChange.Previous != secondWindow {
			t.Fatalf("an order without a replacement window was not shown as waiting: %+v", updates)
		}
		dayChange.Enabled = &on
		success("PATCH", dayURL, encode(dayChange), "provider", 204)
		updates = commerce.WorkPage{}
		decode(success("GET", updatesURL, "", "customer", 200), &updates)
		if len(updates.Orders) != 1 || updates.Orders[0].WaterDelivery == nil || *updates.Orders[0].WaterDelivery != secondWindow {
			t.Fatalf("restoring an available window did not assign the waiting order: %+v", updates)
		}
		const cancel = `{"status":"cancelled"}`
		request("PATCH", legacyOrders+"/"+bookedID, cancel, "provider", 403)
		request("PATCH", legacyOrders+"/12345678901234567890123456789012", cancel, "customer", 404)
		success("PATCH", legacyOrders+"/"+bookedID, cancel, "customer", 204)
		success("PATCH", legacyOrders+"/"+bookedID, cancel, "customer", 204)
		decode(success("GET", legacyOrders+"/"+bookedID, "", "customer", 200), &order)
		if order.Status != "cancelled" {
			t.Fatalf("order cancellation was not persisted: %+v", order)
		}
		decode(success("GET", schedulePath+scope, "", "provider", 200), &schedule)
		stale.Quote = group.Quote
		schedule.Weekly = []commerce.WaterWeeklyWindow{}
		schedule.Exceptions = []commerce.WaterDateException{}
		success("PUT", schedulePath+scope, encode(schedule), "provider", 200)
		request("POST", purchases, encode(stale), "customer", 409, "water-schedule-cleared")
		zoneBCart = commerce.CartView{}
		decode(success("GET", cartBURL, "", "customer", 200), &zoneBCart)
		group = zoneBCart.Groups[0]
		if !group.Available || group.WaterDelivery != nil {
			t.Fatalf("clearing the schedule should restore regular ordering: %+v", group)
		}
		orderB.Quote = group.Quote
		var regular commerce.PurchaseReceipt
		decode(request("POST", purchases, encode(orderB), "customer", 201, "water-regular-after-clearing"), &regular)
		var bookedWindow bool
		if err := db.QueryRowContext(t.Context(), `SELECT EXISTS (
			SELECT 1 FROM offering_water_order_windows WHERE order_id=$1)`, purchaseOrderID(regular.ID)).Scan(&bookedWindow); err != nil || bookedWindow {
			t.Fatalf("regular order had a scheduled window: %t, %v", bookedWindow, err)
		}
		request("POST", legacyOrders, legacyOrder, "customer", 201, "water-legacy-regular")
	}
	library := success("GET", "/api/operator/v1/advertisements", "", "operator", 200)
	var advertisements struct {
		Advertisements []commerce.Advertisement `json:"advertisements"`
	}
	decode(library, &advertisements)
	if len(advertisements.Advertisements) != 4 || !advertisements.Advertisements[0].HasImage {
		t.Fatalf("starter advertisement library: %+v", advertisements.Advertisements)
	}
	createdAdvertisement := success("POST", "/api/operator/v1/advertisements", `{"title":"Courtyard notice","href":"/app/offerings"}`, "operator", 201)
	var notice commerce.Advertisement
	decode(createdAdvertisement, &notice)
	success("GET", "/api/operator/v1/advertisements/"+notice.ID, "", "operator", 200)
	success("PATCH", "/api/operator/v1/advertisements/"+notice.ID, fmt.Sprintf(`{"title":"Courtyard update","version":%d}`, notice.Version), "operator", 200)
	request("PATCH", "/api/operator/v1/advertisements/"+notice.ID, `{"title":"","version":2}`, "operator", 400)
	var creative bytes.Buffer
	if err := jpeg.Encode(&creative, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	imageReq := func(method, path, audience string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(creative.Bytes()))
		if method == http.MethodPut {
			r.Header.Set("Content-Type", "image/jpeg")
		}
		r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Request-ID", "offering-contract")
		w := testdb.TraceHTTP(t, h, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	imageReq("PUT", "/api/operator/v1/advertisements/"+notice.ID+"/image", "operator", 200)
	imageReq("PUT", "/api/operator/v1/advertisements/"+notice.ID+"/image", "appliance", 403)
	imageReq("GET", "/api/operator/v1/advertisements/"+advertisements.Advertisements[0].ID+"/image", "operator", 200)
	imageReq("GET", "/api/operator/v1/advertisements/"+advertisements.Advertisements[0].ID+"/image", "appliance", 403)
	request("GET", "/api/operator/v1/zonities/shared-zone/advertisements", "", "operator", 403)
	zonity := success("GET", "/api/operator/v1/zonities/zone-a/advertisements", "", "operator", 200)
	var zoneSet commerce.ZonityAdvertisementSet
	decode(zonity, &zoneSet)
	if len(zoneSet.Advertisements) != 3 {
		t.Fatalf("starter zonity advertisements: %+v", zoneSet)
	}
	request("PUT", "/api/operator/v1/zonities/zone-a/advertisements", fmt.Sprintf(`{"version":%d}`, zoneSet.Version), "operator", 400)
	var revised commerce.ZonityAdvertisementSet
	decode(success("PUT", "/api/operator/v1/zonities/zone-a/advertisements", fmt.Sprintf(`{"version":%d,"advertisements":[{"id":"%s"},{"id":"%s","enabled":false}]}`, zoneSet.Version, zoneSet.Advertisements[0].ID, notice.ID), "operator", 200), &revised)
	customer := success("GET", "/api/offering/v1/advertisements?geo_zone_id=zone-a", "", "customer", 200)
	var customerPage commerce.CustomerAdvertisementPage
	decode(customer, &customerPage)
	if len(customerPage.Advertisements) != 1 {
		t.Fatalf("customer advertisements: %+v", customerPage)
	}
	image := imageReq("GET", customerPage.Advertisements[0].ImageURL, "customer", 200)
	if image.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("image cache: %q", image.Header().Get("Cache-Control"))
	}
	admission.denied = true
	imageReq("GET", customerPage.Advertisements[0].ImageURL, "customer", 403)
	admission.denied = false
	imageReq("GET", "/api/offering/v1/advertisements/"+notice.ID+"/image?geo_zone_id=zone-a", "customer", 404)
	imageReq("GET", "/api/offering/v1/advertisements/"+customerPage.Advertisements[0].ID+"/image?geo_zone_id=zone-a", "appliance", 403)
	success("DELETE", "/api/operator/v1/advertisements/"+notice.ID, "", "operator", 204)
	request("PUT", "/api/operator/v1/zonities/zone-a/advertisements", fmt.Sprintf(`{"version":%d,"advertisements":[]}`, revised.Version), "operator", 409)
	var afterDeletion commerce.ZonityAdvertisementSet
	decode(success("GET", "/api/operator/v1/zonities/zone-a/advertisements", "", "operator", 200), &afterDeletion)
	if afterDeletion.Version != revised.Version+1 || len(afterDeletion.Advertisements) != 1 {
		t.Fatalf("list after deleting a library entry: %+v", afterDeletion)
	}
}
