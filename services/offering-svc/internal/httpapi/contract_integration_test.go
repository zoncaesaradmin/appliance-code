//go:build integration

package httpapi

import (
	"appliance-code/sdk/golang/approval"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const contractProvider = "22222222222222222222222222222222"
const contractActor = "11111111111111111111111111111111"

// This directory is the explicit provider-service boundary; persistence and HTTP
// behavior under test below use production stores, schemas and handlers.
type contractDirectory struct{}

func (contractDirectory) Resolve(_ context.Context, actor, id string) (foundation.ProviderAccess, error) {
	if id != contractProvider || (actor != "" && actor != contractActor) {
		return foundation.ProviderAccess{}, foundation.ErrForbidden
	}
	return foundation.ProviderAccess{ProviderID: id, OperatorAccountID: "operator-a", Name: "Fixture", Role: "provider-admin", Active: true}, nil
}

type contractZones struct{}

func (contractZones) Validate(_ context.Context, account, zone string) error {
	if account != "operator-a" || zone != "zone-a" {
		return foundation.ErrInvalid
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
	if _, err := db.ExecContext(t.Context(), `INSERT INTO offering_catalog(slug,name) VALUES('contract-fixture','Contract fixture')`); err != nil {
		t.Fatal(err)
	}
	manualPolicy := approval.Policy{Workflows: map[string]approval.Mode{"offering-participation": approval.ModeManual}}
	f, err := foundation.NewPostgresStoreWithPolicy(db, contractDirectory{}, nil, manualPolicy)
	if err != nil {
		t.Fatal(err)
	}
	c, err := commerce.NewPostgresStore(db, f, contractZones{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{CustomerAccess: allowCustomerAccess{}, Catalog: f, Participation: f, Listings: c, Orders: c, ChannelID: "test-web"})
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, audience string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Request-ID", "offering-contract")
		r.Header.Set("Idempotency-Key", "contract-order")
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
}
