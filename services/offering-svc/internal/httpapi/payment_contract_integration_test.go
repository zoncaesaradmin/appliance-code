//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/payments"
)

type testPaymentOffice struct{}

func (testPaymentOffice) OfficePaymentAccess(context.Context, string) (bool, error) { return true, nil }

func TestDirectPaymentHTTPContract(t *testing.T) {
	db := testdb.Start(t).Open(t, "")
	ctx := t.Context()
	for _, initialize := range []func() error{func() error { return foundation.EnsureSchema(ctx, db) }, func() error { return commerce.EnsureSchema(ctx, db) }, func() error { return payments.EnsureSchema(ctx, db) }} {
		if e := initialize(); e != nil {
			t.Fatal(e)
		}
	}
	policy, e := foundation.NewPostgresStore(db, contractDirectory{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	commerceStore, e := commerce.NewPostgresStore(db, policy, &contractZones{})
	if e != nil {
		t.Fatal(e)
	}
	store, e := payments.New(db, map[string]payments.Effect{"water-can": commerceStore.ApplyWaterPayment})
	if e != nil {
		t.Fatal(e)
	}
	order := strings.Repeat("3", 32)
	item := strings.Repeat("4", 32)
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO offering_provider_refs(provider_id) VALUES($1)`, []any{contractProvider}},
		{`INSERT INTO offering_offerings(id,provider_id,catalog_slug,name,price_minor,currency) VALUES($1,$2,'water-can','Water',45000,'INR')`, []any{item, contractProvider}},
		{`INSERT INTO offering_orders(operator_account_id,id,user_id,provider_id,geo_zone_id,channel_id,correlation_id,status,currency,total_minor) VALUES('operator-a',$1,$2,$3,'zone-a','fixture','fixture','fulfilled','INR',45000)`, []any{order, contractActor, contractProvider}},
		{`INSERT INTO offering_order_lines(order_id,line_number,offering_id,offering_name,unit_price_minor,quantity,line_total_minor) VALUES($1,1,$2,'Water',45000,1,45000)`, []any{order, item}},
		{`INSERT INTO offering_water_khata_months(account_id,provider_id,user_id,currency,month,provider_name,cans,charges_minor,payments_minor) VALUES('operator-a',$1,$2,'INR',date_trunc('month',now() AT TIME ZONE 'Asia/Kolkata')::date,'Fixture',1,45000,0)`, []any{contractProvider, contractActor}},
	} {
		if _, e = db.ExecContext(ctx, statement.sql, statement.args...); e != nil {
			t.Fatal(e)
		}
	}
	h := Handler{Catalog: policy, Participation: policy, CustomerAccess: &contractCustomerAccess{}, Listings: commerceStore, Menus: commerceStore, Orders: commerceStore, Advertisements: commerceStore, ChannelID: "fixture", Payments: store, PaymentPolicy: policy, WaterPayments: commerceStore}
	public, e := New(h)
	if e != nil {
		t.Fatal(e)
	}
	key := []byte(strings.Repeat("k", 32))
	binding := zonappgrant.Bindings{"bills": {Offering: "bills", ProviderType: "internal", Office: true, OperatorOffice: true, Installed: true, Audiences: []string{"provider", "customer"}}}
	private := PaymentAppContext(store, policy, testPaymentOffice{}, key, binding, http.NotFoundHandler())
	httpCall := func(handler http.Handler, method, path string, body any, audience, grant string, want int) *httptest.ResponseRecorder {
		t.Helper()
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Appliance-Auth-Audience", audience)
		req.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		req.Header.Set("X-Appliance-Operator-User-ID", contractActor)
		if grant != "" {
			req.Header.Set("Authorization", "Bearer "+grant)
		}
		res := testdb.TraceHTTP(t, handler, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d expected %d: %s", method, path, res.Code, want, res.Body.String())
		}
		return res
	}
	pub := func(method, path string, body any, audience string) *httptest.ResponseRecorder {
		t.Helper()
		httpCall(public, method, path, body, "operator", "", 403)
		return httpCall(public, method, path, body, audience, "", 200)
	}
	priv := func(method, path string, body any, customer bool) *httptest.ResponseRecorder {
		t.Helper()
		httpCall(private, method, path, body, "", "", 403)
		g := zonappgrant.Provider{App: "bills", Account: "operator-a", User: contractActor, Provider: "zone-a", Method: method}
		token := g.SignOffice(key, time.Now())
		if customer {
			token = g.SignCustomer(key, time.Now())
		}
		return httpCall(private, method, path, body, "", token, 200)
	}
	decode := func(res *httptest.ResponseRecorder, value any) {
		t.Helper()
		if e := json.Unmarshal(res.Body.Bytes(), value); e != nil {
			t.Fatal(e)
		}
	}
	var publicOption payments.Option
	providerBase := "/api/provider/v1/offering/payments/"
	providerURL := func(path string) string {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		return providerBase + path + separator + "provider_id=" + contractProvider
	}
	decode(pub("POST", providerURL("options"), payments.Option{Label: "Water", Recipient: "Fixture", UPI: "water@upi", Apps: []string{"water-can"}, Enabled: true}, "provider"), &publicOption)
	pub("GET", providerURL("options"), nil, "provider")
	var water payments.Context
	decode(pub("POST", "/api/offering/v1/water-khata/payment-context", map[string]string{"provider_id": contractProvider, "currency": "INR"}, "customer"), &water)
	decode(pub("POST", "/api/provider/v1/offering/water-khata/payment-context", map[string]string{"provider_id": contractProvider, "order_id": order}, "provider"), &water)
	if water.Due != 45000 {
		t.Fatalf("water context: %+v", water)
	}
	customerURL := func(c payments.Context, path string) string { return "/api/offering/v1/payments/" + c.ID + path }
	exerciseCustomer := func(c payments.Context, o payments.Option, amount int64, ref string) payments.Receipt {
		t.Helper()
		pub("GET", customerURL(c, ""), nil, "customer")
		png := pub("GET", customerURL(c, "/qr?option_id="+o.ID), nil, "customer")
		var r payments.Receipt
		decode(pub("POST", customerURL(c, "/start"), payments.StartInput{Key: "start-" + ref, OptionID: o.ID, Amount: amount}, "customer"), &r)
		decode(pub("POST", customerURL(c, "/report"), map[string]any{"receipt_id": r.ID, "reference": ref, "image": png.Body.Bytes(), "image_type": "image/png"}, "customer"), &r)
		return r
	}
	exerciseProvider := func(c payments.Context, o payments.Option, amount int64, ref string, call func(string, string, any) *httptest.ResponseRecorder) {
		t.Helper()
		r := exerciseCustomer(c, o, amount, ref)
		path := "contexts/" + c.ID
		call("GET", "contexts", nil)
		call("GET", path, nil)
		call("GET", path+"/evidence?receipt_id="+r.ID, nil)
		call("GET", path+"/history?receipt_id="+r.ID, nil)
		call("POST", path+"/confirm", map[string]string{"receipt_id": r.ID})
		call("POST", path+"/reverse", map[string]string{"receipt_id": r.ID})
		var cash payments.Receipt
		decode(call("POST", path+"/record", payments.RecordInput{StartInput: payments.StartInput{Key: "cash-" + ref, Amount: amount}, Method: "cash"}), &cash)
		call("POST", path+"/reverse", map[string]string{"receipt_id": cash.ID})
		var manual payments.Receipt
		decode(call("POST", path+"/record", payments.RecordInput{StartInput: payments.StartInput{Key: "manual-" + ref, OptionID: o.ID, Amount: amount}, Method: "upi"}), &manual)
		var credits []payments.Credit
		decode(call("POST", "credits", map[string]string{"option_id": o.ID, "csv": fmt.Sprintf("reference,amount_minor,received_at\n%s9,%d,%s\n", ref, amount, time.Now().UTC().Truncate(time.Second).Format(time.RFC3339))}), &credits)
		if len(credits) != 1 || credits[0].ReceiptID != "" {
			t.Fatalf("unmatched credits: %+v", credits)
		}
		call("GET", "credits", nil)
		call("POST", path+"/match", map[string]string{"receipt_id": manual.ID, "credit_id": credits[0].ID})
		call("GET", path+"/history?receipt_id="+manual.ID, nil)
	}
	exerciseProvider(water, publicOption, 10000, "013456789012", func(method, path string, body any) *httptest.ResponseRecorder {
		return pub(method, providerURL(path), body, "provider")
	})
	var waterDue int64
	if e = db.QueryRow(`SELECT SUM(charges_minor-payments_minor) FROM offering_water_khata_months WHERE provider_id=$1 AND user_id=$2`, contractProvider, contractActor).Scan(&waterDue); e != nil || waterDue != 35000 {
		t.Fatalf("Water Can ledger balance: %d %v", waterDue, e)
	}
	privateBase := "/internal/v1/zonapps/payments/"
	var officeOption payments.Option
	decode(priv("POST", privateBase+"provider/options", payments.Option{Label: "Society", Recipient: "Community", UPI: "society@upi", Apps: []string{"bills"}, Enabled: true}, false), &officeOption)
	priv("GET", privateBase+"provider/options", nil, false)
	var bill payments.Context
	decode(priv("POST", privateBase+"open", payments.Payable{Scope: payments.Scope{Kind: "office", Payee: "zone-a"}, App: "bills", Reference: "42", Customer: contractActor, Purpose: "Maintenance bill", PayeeName: "Community", Due: 50000}, true), &bill)
	exerciseProvider(bill, officeOption, 50000, "023456789012", func(method, path string, body any) *httptest.ResponseRecorder {
		httpCall(private, method, privateBase+"provider/"+path, body, "", "", 403)
		g := zonappgrant.Provider{App: "bills", Account: "operator-a", User: "operator-fixture", Provider: "zone-a", Method: method}
		return httpCall(private, method, privateBase+"provider/"+path, body, "", g.SignOperatorOffice(key, time.Now()), 200)
	})
	priv("GET", privateBase+"resolve?payee_kind=office&payee_id=zone-a&business_ref=42", nil, true)
	var effects []payments.AppReceipt
	decode(priv("GET", privateBase+"effects?business_ref=42", nil, true), &effects)
	if len(effects) != 3 || effects[2].State != "confirmed" {
		t.Fatalf("Bills durable receipt feed: %+v", effects)
	}
	var legacy payments.Context
	decode(priv("PATCH", privateBase+"open", payments.Payable{Scope: payments.Scope{Kind: "office", Payee: "zone-a"}, App: "bills", Reference: "43", Customer: contractActor, Purpose: "Legacy bill", PayeeName: "Community", Due: 1000}, false), &legacy)
	priv("PATCH", privateBase+"provider/contexts/"+legacy.ID+"/record", payments.RecordInput{StartInput: payments.StartInput{Key: "legacy-bill-43", Amount: 1000}, Method: "external", Reference: "previous receipt"}, false)
	raw, _ := json.Marshal(map[string]any{"provider_id": contractProvider, "order_id": order, "amount_minor": 1000, "reference": "legacy receipt"})
	req := httptest.NewRequest("POST", "/api/provider/v1/offering/water-khata", strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Appliance-Auth-Audience", "provider")
	req.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
	req.Header.Set("X-Appliance-Operator-User-ID", contractActor)
	req.Header.Set("Idempotency-Key", "legacy-water-payment")
	if w := testdb.TraceHTTP(t, public, req); w.Code != 204 {
		t.Fatalf("legacy water receipt: %d %s", w.Code, w.Body.String())
	}

}
