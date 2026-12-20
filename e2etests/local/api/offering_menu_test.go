//go:build integration

package api_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/e2etests/apiverify"
	"appliance-code/sdk/golang/testdb"
)

func TestWaterCanCheckoutAndFulfillmentWithoutBills(t *testing.T) {
	const (
		account  = "operator-fixture"
		vendor   = "11111111111111111111111111111111"
		operator = "22222222222222222222222222222222"
		customer = "33333333333333333333333333333333"
		neighbor = "44444444444444444444444444444444"
		zone     = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
		slug     = "water-can"
	)
	providerKey := strings.Repeat("p", 48)
	identityKey := base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32)))
	dependencies := http.NewServeMux()
	dependencies.HandleFunc("POST /internal/v1/customer-access/check", func(w http.ResponseWriter, r *http.Request) {
		var access struct {
			User    string `json:"user_id"`
			Account string `json:"operator_account_id"`
			Zonity  string `json:"geo_zone_id"`
		}
		if r.Header.Get("X-Application-Identity-Key") != identityKey || json.NewDecoder(r.Body).Decode(&access) != nil ||
			access.Account != account || access.Zonity != zone || (access.User != customer && access.User != neighbor) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	dependencies.HandleFunc("GET /internal/v1/geodata/zones/"+zone, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Application-Identity-Key") != identityKey || r.Header.Get("X-Application-Operator-Account-ID") != account {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"id": zone, "name": "Terrace Commons", "operator_account_id": account, "zone_type": "residential",
		})
	})
	dependencyServer := httptest.NewServer(dependencies)
	t.Cleanup(dependencyServer.Close)

	cluster := testdb.Start(t)
	providerURL := startService(t, "provider-svc", "PROVIDER_SVC", cluster.Open(t, ""), map[string]string{
		"PROVIDER_SVC_INTERNAL_AUTH": providerKey,
	})
	offeringURL := startService(t, "offering-svc", "OFFERING_SVC", cluster.Open(t, ""), map[string]string{
		"OFFERING_SVC_PROVIDER_URL": providerURL, "OFFERING_SVC_INTERNAL_AUTH": providerKey,
		"OFFERING_SVC_COMMERCE_ENABLED": "true",
		"OFFERING_SVC_IDENTITY_URL":     dependencyServer.URL, "OFFERING_SVC_IDENTITY_KEY": identityKey,
		"OFFERING_SVC_GEO_URL": dependencyServer.URL, "OFFERING_SVC_GEO_KEY": identityKey,
	})
	provider, _ := apiverify.New(providerURL)
	offering, _ := apiverify.New(offeringURL)
	headers := func(audience, actor string) http.Header {
		return http.Header{"X-Appliance-Operator-User-Id": {actor}, "X-Appliance-Operator-Account-Id": {account},
			"X-Appliance-Auth-Audience": {audience}, "X-Appliance-Scopes": {"providers.manage"}}
	}
	call := func(client *apiverify.Client, method, path string, h http.Header, body any, want int, out any) {
		t.Helper()
		result, err := client.Do(t.Context(), method, path, h, body)
		if err != nil || result.Status != want {
			t.Fatalf("%s %s: got %d %s (%v), want %d", method, path, result.Status, result.Body, err, want)
		}
		if out != nil {
			if err := json.Unmarshal(result.Body, out); err != nil {
				t.Fatalf("decode %s %s: %v", method, path, err)
			}
		}
	}
	providerHeaders := headers("provider", vendor)
	providerHeaders.Set("Origin", "https://provider.example.test")
	operatorHeaders, customerHeaders := headers("operator", operator), headers("customer", customer)
	var business struct {
		ID   string `json:"id"`
		Type string `json:"provider_type"`
	}
	call(provider, "POST", "/api/provider/v1/provider/providers", providerHeaders, map[string]string{"name": "Terrace Water"}, 201, &business)
	if business.ID == "" || business.Type != "external" {
		t.Fatalf("expected a new external provider: %+v", business)
	}
	const catalogPath = "/api/operator/v1/offerings"
	var catalog struct {
		Offerings []struct {
			Slug    string `json:"slug"`
			Type    string `json:"provider_type"`
			Menu    bool   `json:"menu_enabled"`
			Version int64  `json:"version"`
		} `json:"offerings"`
	}
	call(offering, "GET", catalogPath, operatorHeaders, nil, 200, &catalog)
	var updates []map[string]any
	waterAvailable := false
	for _, item := range catalog.Offerings {
		enableWater := item.Slug == slug && item.Type == business.Type
		waterAvailable = waterAvailable || (enableWater && item.Menu)
		updates = append(updates, map[string]any{"slug": item.Slug, "provider_type": item.Type, "version": item.Version, "enabled": enableWater})
	}
	if !waterAvailable {
		t.Fatalf("fresh catalog omitted Water Can for external providers: %+v", catalog.Offerings)
	}
	call(offering, "PUT", catalogPath, operatorHeaders, map[string]any{"offerings": updates}, 200, nil)
	var participation struct {
		Status  string `json:"status"`
		Enabled bool   `json:"enabled"`
	}
	call(offering, "POST", "/api/provider/v1/offering/operator-offerings/"+slug+"/request", providerHeaders,
		map[string]string{"provider_id": business.ID}, 201, &participation)
	if participation.Status != "approved" || !participation.Enabled {
		t.Fatalf("expected default approval and enablement: %+v", participation)
	}
	coverage := map[string]any{"provider_id": business.ID, "offering_slug": slug, "zonity_id": zone, "enabled": true}
	call(offering, "PUT", "/api/provider/v1/offering/zonity-coverage", providerHeaders, coverage, 204, nil)
	call(offering, "POST", "/api/provider/v1/offering/menu-products", providerHeaders, map[string]any{
		"provider_id": business.ID, "offering_slug": slug, "name": "Water can refill", "creation_id": strings.Repeat("a", 32),
		"variants": []map[string]any{{"name": "20 L", "price_minor": 4000, "currency": "INR"}},
	}, 200, nil)
	const menuPath = "/api/offering/v1/menus?offering_slug=" + slug + "&geo_zone_id="
	var menu struct {
		Items []struct {
			ID      string `json:"id"`
			Variant string `json:"variant"`
		} `json:"items"`
	}
	call(offering, "GET", menuPath+"other-zone", customerHeaders, nil, 403, nil)
	call(offering, "GET", menuPath+zone, customerHeaders, nil, 200, &menu)
	if len(menu.Items) != 1 || menu.Items[0].Variant != "20 L" || menu.Items[0].ID == "" {
		t.Fatalf("published Water Can variant was not discoverable: %+v", menu)
	}
	const cartPath, purchasesPath = "/api/offering/v1/cart", "/api/offering/v1/purchases"
	call(offering, "PUT", cartPath, customerHeaders, map[string]any{
		"geo_zone_id": zone, "item_id": menu.Items[0].ID, "quantity": 2, "version": 0,
	}, 204, nil)
	var cart struct {
		Groups []struct {
			Quote string `json:"quote"`
			Total int    `json:"total_minor"`
		} `json:"groups"`
	}
	call(offering, "GET", cartPath+"?geo_zone_id="+zone, customerHeaders, nil, 200, &cart)
	if len(cart.Groups) != 1 || cart.Groups[0].Quote == "" || cart.Groups[0].Total != 8000 {
		t.Fatalf("unexpected Water Can quote: %+v", cart)
	}
	checkout := map[string]string{"geo_zone_id": zone, "provider_id": business.ID, "currency": "INR",
		"quote": cart.Groups[0].Quote, "fulfillment_details": "Leave at the gate"}
	checkoutHeaders := customerHeaders.Clone()
	checkoutHeaders.Set("Idempotency-Key", "water-can-checkout")
	var receipt, replay struct{ ID string }
	call(offering, "POST", purchasesPath, checkoutHeaders, checkout, 201, &receipt)
	call(offering, "POST", purchasesPath, checkoutHeaders, checkout, 201, &replay)
	if receipt.ID == "" || receipt != replay {
		t.Fatalf("checkout retry did not return the same receipt: %+v / %+v", receipt, replay)
	}
	const workPath = "/api/provider/v1/offering/work"
	var page struct {
		Orders []struct {
			ID       string `json:"id"`
			Purchase string `json:"purchase_id"`
			Status   string `json:"status"`
			Details  string `json:"fulfillment_details"`
		} `json:"orders"`
	}
	call(offering, "GET", workPath+"?provider_id="+business.ID+"&offering_slug="+slug, providerHeaders, nil, 200, &page)
	if len(page.Orders) != 1 || page.Orders[0].Purchase != receipt.ID || page.Orders[0].Details != checkout["fulfillment_details"] || page.Orders[0].Status != "submitted" {
		t.Fatalf("checkout did not create exactly one Water Can work item: %+v", page)
	}
	orderID := page.Orders[0].ID
	call(offering, "PATCH", workPath, providerHeaders, map[string]string{
		"provider_id": business.ID, "order_id": orderID, "status": "submitted", "next_status": "accepted",
	}, 204, nil)
	call(offering, "PATCH", workPath, providerHeaders, map[string]any{
		"provider_id": business.ID, "order_id": orderID, "status": "accepted", "next_status": "fulfilled",
		"delivered_lines": []map[string]int{{"line_number": 1, "quantity": 1}},
	}, 204, nil)
	coverage["enabled"] = false
	call(offering, "PUT", "/api/provider/v1/offering/zonity-coverage", providerHeaders, coverage, 204, nil)
	call(offering, "GET", menuPath+zone, customerHeaders, nil, 200, &menu)
	if len(menu.Items) != 0 {
		t.Fatalf("Water Can remained orderable after its coverage was paused: %+v", menu)
	}
	call(offering, "GET", purchasesPath, customerHeaders, nil, 200, &page)
	if len(page.Orders) != 1 || page.Orders[0].ID != orderID || page.Orders[0].Status != "fulfilled" {
		t.Fatalf("customer lost fulfilled order history after coverage was paused: %+v", page)
	}
	call(offering, "GET", purchasesPath, headers("customer", neighbor), nil, 200, &page)
	if len(page.Orders) != 0 {
		t.Fatalf("another member could see the Water Can purchase: %+v", page)
	}
	const customerKhata, providerKhata = "/api/offering/v1/water-khata", "/api/provider/v1/offering/water-khata"
	paymentHeaders := providerHeaders.Clone()
	paymentHeaders.Set("Idempotency-Key", "water-can-khata-payment")
	payment := map[string]any{"provider_id": business.ID, "order_id": orderID, "amount_minor": 1500}
	call(offering, "POST", providerKhata, paymentHeaders, payment, 204, nil)
	call(offering, "POST", providerKhata, paymentHeaders, payment, 204, nil)
	type khataAccount struct {
		Cans     int `json:"cans"`
		Charges  int `json:"charges_minor"`
		Payments int `json:"payments_minor"`
		Balance  int `json:"balance_minor"`
	}
	var khata struct {
		Accounts []khataAccount `json:"accounts"`
	}
	want := khataAccount{Cans: 1, Charges: 4000, Payments: 1500, Balance: 2500}
	call(offering, "GET", providerKhata+"?provider_id="+business.ID+"&order_id="+orderID, providerHeaders, nil, 200, &khata)
	if len(khata.Accounts) != 1 || khata.Accounts[0] != want {
		t.Fatalf("provider khata = %+v, want %+v", khata, want)
	}
	call(offering, "GET", customerKhata, customerHeaders, nil, 200, &khata)
	if len(khata.Accounts) != 1 || khata.Accounts[0] != want {
		t.Fatalf("customer khata = %+v, want %+v", khata, want)
	}
	call(offering, "GET", customerKhata, headers("customer", neighbor), nil, 200, &khata)
	if len(khata.Accounts) != 0 {
		t.Fatalf("another member could see the Water Can khata: %+v", khata)
	}
	// The fallback 404 proves billing is unmounted. Keep the probe out of the
	// active API contract trace, which validates responses from mounted handlers.
	offering.TraceFile = ""
	call(offering, "GET", "/api/customer/v1/applications/bills/bills", customerHeaders, nil, 404, nil)
}
