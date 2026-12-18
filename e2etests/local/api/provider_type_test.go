//go:build integration

package api_test

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"appliance-code/e2etests/apiverify"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/sdk/golang/testdb"
)

func TestProviderAppContextProtectsMemberRoster(t *testing.T) {
	const (
		account = "operator-fixture"
		admin   = "11111111111111111111111111111111"
		staff   = "22222222222222222222222222222222"
		member  = "33333333333333333333333333333333"
		zone    = "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae"
	)
	providerKey := strings.Repeat("p", 48)
	billingKeyRaw := []byte(strings.Repeat("i", 32))
	billingKey := base64.StdEncoding.EncodeToString(billingKeyRaw)
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("operator_account_id") != account || (query.Has("zonity_id") && query.Get("zonity_id") != zone) {
			http.Error(w, "unexpected identity scope", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/provider-zonities/nearby":
			if r.Header.Get("X-Appliance-Internal-Auth") != providerKey {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			zones := []map[string]string{{"id": zone, "name": "Terrace Commons"}}
			_ = json.NewEncoder(w).Encode(map[string]any{"zonities": zones})
		case "/internal/v1/provider-zonities":
			if r.Header.Get("X-Appliance-Internal-Auth") != providerKey {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"id": zone, "name": "Terrace Commons"})
		case "/internal/v1/member-roster":
			if r.Header.Get("X-Application-Identity-Key") != billingKey {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"zonity_name": "Terrace Commons East",
				"members":     []map[string]string{{"id": member, "phone_suffix": "1234"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer identity.Close()
	cluster := testdb.Start(t)
	providerURL := startService(t, "provider-svc", "PROVIDER_SVC", cluster.Open(t, ""), map[string]string{
		"PROVIDER_SVC_INTERNAL_AUTH": providerKey, "PROVIDER_SVC_IDENTITY_URL": identity.URL,
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	billingAddr := listener.Addr().String()
	_ = listener.Close()
	offeringURL := startService(t, "offering-svc", "OFFERING_SVC", cluster.Open(t, ""), map[string]string{
		"OFFERING_SVC_PROVIDER_URL": providerURL, "OFFERING_SVC_INTERNAL_AUTH": providerKey,
		"OFFERING_SVC_IDENTITY_URL": identity.URL, "OFFERING_SVC_IDENTITY_KEY": billingKey, "OFFERING_SVC_COMMERCE_ENABLED": "false",
		"OFFERING_SVC_APP_CONTEXT_ADDR": billingAddr,
		"ZONAPP_PROVIDER_BINDINGS":      `{"monthly-fee":{"offering":"monthly-fee","providerType":"internal","memberRoster":true,"audiences":["customer","provider"],"installed":true}}`,
	})
	provider, _ := apiverify.New(providerURL)
	offering, _ := apiverify.New(offeringURL)
	headers := func(audience, user string) http.Header {
		return http.Header{"X-Appliance-Operator-User-Id": {user}, "X-Appliance-Operator-Account-Id": {account}, "X-Appliance-Auth-Audience": {audience}, "X-Appliance-Scopes": {"providers.manage"}}
	}
	call := func(client *apiverify.Client, method, path string, headers http.Header, body any, want int) map[string]any {
		t.Helper()
		result, err := client.Do(t.Context(), method, path, headers, body)
		if err != nil || result.Status != want {
			t.Fatalf("%s %s: expected %d, got %d %s (%v)", method, path, want, result.Status, result.Body, err)
		}
		var value map[string]any
		if len(result.Body) != 0 && want < 400 {
			if err := json.Unmarshal(result.Body, &value); err != nil {
				t.Fatal(err)
			}
		}
		return value
	}
	ph, oh := headers("provider", admin), headers("operator", staff)
	ph.Set("Origin", "https://provider.example.test")
	root := "/api/provider/v1/provider"
	initial := call(provider, "GET", root+"/eligible-zonities", ph, nil, 200)
	if zones, ok := initial["zonities"].([]any); !ok || len(zones) != 0 {
		t.Fatalf("setup without a location should return an empty list: %+v", initial)
	}
	external := call(provider, "POST", root+"/providers", ph, map[string]string{"name": "Delivery business"}, 201)
	claim := map[string]string{"provider_type": "internal", "zonity_id": zone}
	other := headers("provider", member)
	other.Set("Origin", ph.Get("Origin"))
	eligible := call(provider, "GET", root+"/eligible-zonities?latitude=12.9&longitude=77.6", ph, nil, 200)
	if len(eligible["zonities"].([]any)) != 1 {
		t.Fatalf("expected one eligible Zonity before setup: %+v", eligible)
	}
	internal := call(provider, "POST", root+"/providers", ph, claim, 201)
	call(provider, "POST", root+"/providers", other, claim, 409)
	eligible = call(provider, "GET", root+"/eligible-zonities?latitude=12.9&longitude=77.6", ph, nil, 200)
	if len(eligible["zonities"].([]any)) != 0 {
		t.Fatalf("already managed Zonity still appeared in setup: %+v", eligible)
	}
	if external["provider_type"] != "external" || internal["provider_type"] != "internal" ||
		internal["name"] != "Terrace Commons Administration" {
		t.Fatalf("unexpected provider profiles: %v %v", external, internal)
	}
	catalogPath := "/api/operator/v1/offerings"
	catalog := call(offering, "GET", catalogPath, oh, nil, 200)
	var updates []map[string]any
	for _, raw := range catalog["offerings"].([]any) {
		item := raw.(map[string]any)
		updates = append(updates, map[string]any{"slug": item["slug"], "provider_type": item["provider_type"], "version": item["version"], "enabled": true})
	}
	call(offering, "PUT", catalogPath, oh, map[string]any{"offerings": updates}, 200)
	monthlyRequest := "/api/provider/v1/offering/operator-offerings/monthly-fee/request"
	call(offering, "POST", monthlyRequest, ph, map[string]any{"provider_id": external["id"]}, 403)
	call(offering, "POST", monthlyRequest, ph, map[string]any{"provider_id": internal["id"]}, 201)
	billing, err := apiverify.New("http://" + billingAddr)
	if err != nil {
		t.Fatal(err)
	}
	path := zonappgrant.ContextPath
	token := func(account, actor, provider, method string) http.Header {
		grant := zonappgrant.Provider{App: "monthly-fee", Account: account, User: actor, Provider: provider, Method: method}
		return http.Header{"Authorization": {"Bearer " + grant.Sign(billingKeyRaw, time.Now())}}
	}
	internalID := internal["id"].(string)
	call(billing, "GET", path, nil, nil, 403)
	call(billing, "GET", path, token("other-account", admin, internalID, "GET"), nil, 403)
	call(billing, "GET", path, token(account, member, internalID, "GET"), nil, 403)
	call(billing, "GET", path, token(account, admin, external["id"].(string), "GET"), nil, 403)
	otherApp := zonappgrant.Provider{App: "other-app", Account: account, User: admin, Provider: internalID, Method: "GET"}
	call(billing, "GET", path, http.Header{"Authorization": {"Bearer " + otherApp.Sign(billingKeyRaw, time.Now())}}, nil, 403)
	access := call(billing, "GET", path, token(account, admin, internalID, "GET"), nil, 200)
	if access["roster"] != nil || access["role"] != "provider-admin" || access["participation"] != "allowed" {
		t.Fatalf("access-only context exposed roster data or did not resolve access: %+v", access)
	}
	rosterPath := path + "?roster_zonity_id=" + zone
	call(billing, "GET", path+"?roster_zonity_id=outside-zone", token(account, admin, internalID, "GET"), nil, 403)
	call(billing, "GET", rosterPath, token(account, admin, internalID, "PATCH"), nil, 403)
	view := call(billing, "GET", rosterPath, token(account, admin, internalID, "POST"), nil, 200)
	roster, ok := view["roster"].(map[string]any)
	if !ok || view["participation"] != "allowed" || view["role"] != "provider-admin" || roster["zonity_name"] != "Terrace Commons East" {
		t.Fatalf("expected approved provider and verified roster: %+v", view)
	}
	members := roster["members"].([]any)
	if len(members) != 1 || members[0].(map[string]any)["id"] != member {
		t.Fatalf("unexpected recipients: %+v", members)
	}
	payment := call(billing, "GET", path, token(account, admin, internalID, "PATCH"), nil, 200)
	if payment["role"] != "provider-admin" || payment["participation"] != "not_checked" || payment["roster"] != nil {
		t.Fatalf("payment grant unexpectedly admitted issuance: %+v", payment)
	}
	updates = nil
	for _, raw := range call(offering, "GET", catalogPath, oh, nil, 200)["offerings"].([]any) {
		item := raw.(map[string]any)
		updates = append(updates, map[string]any{"slug": item["slug"], "provider_type": item["provider_type"],
			"version": item["version"], "enabled": item["slug"] != "monthly-fee"})
	}
	call(offering, "PUT", catalogPath, oh, map[string]any{"offerings": updates}, 200)
	call(billing, "GET", rosterPath, token(account, admin, internalID, "POST"), nil, 403)
	retained := call(billing, "GET", path, token(account, admin, internalID, "PATCH"), nil, 200)
	if retained["role"] != "provider-admin" || retained["roster"] != nil {
		t.Fatalf("disabled offering exposed a roster or lost provider access: %+v", retained)
	}
	resp, err := http.Get(offeringURL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("private context reachable on the ordinary offering port: %d", resp.StatusCode)
	}
}
