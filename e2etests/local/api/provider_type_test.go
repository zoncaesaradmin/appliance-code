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
		if r.URL.Path == "/internal/v1/provider-zonities/operator" && r.Method == http.MethodPost {
			var in map[string]string
			if r.Header.Get("X-Appliance-Internal-Auth") != providerKey || json.NewDecoder(r.Body).Decode(&in) != nil || in["operator_account_id"] != account || in["zonity_id"] != zone || in["phone"] != "+12025550101" {
				w.WriteHeader(403)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"zonity": map[string]string{"id": zone, "name": "Terrace Commons"}, "application_user_id": admin})
			return
		}
		if r.URL.Path == "/internal/v1/work/enroll-service-provider" {
			if r.Method != http.MethodPost || r.Header.Get("X-Appliance-Internal-Auth") != providerKey {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			var input struct {
				User string `json:"application_user_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if input.User == member {
				w.WriteHeader(http.StatusConflict)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"work_type": "service-provider"})
			return
		}
		query := r.URL.Query()
		if query.Get("operator_account_id") != account || (query.Has("zonity_id") && query.Get("zonity_id") != zone) {
			http.Error(w, "unexpected identity scope", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/internal/v1/provider-zonities/memberships":
			if r.Header.Get("X-Appliance-Internal-Auth") != providerKey {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			zones := []map[string]string{{"id": zone, "name": "Terrace Commons"}}
			_ = json.NewEncoder(w).Encode(map[string]any{"zonities": zones, "has_active_membership": true})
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
		"ZONAPP_PROVIDER_BINDINGS":      `{"bills":{"offering":"bills","providerType":"internal","memberRoster":true,"audiences":["customer","provider"],"installed":true}}`,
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
	external := call(provider, "POST", root+"/providers", ph, map[string]string{"name": "Delivery business"}, 201)
	claim := map[string]string{"provider_type": "internal", "zonity_id": zone}
	other := headers("provider", member)
	other.Set("Origin", ph.Get("Origin"))
	call(provider, "POST", root+"/providers", other, map[string]string{"name": "Conflicting work identity"}, 409)
	if out := call(provider, "GET", root+"/providers", other, nil, 200); len(out["providers"].([]any)) != 0 {
		t.Fatalf("rejected work enrollment left a provider grant: %+v", out)
	}
	call(provider, "POST", root+"/providers/"+external["id"].(string)+"/users", ph,
		map[string]string{"user_id": member, "role": "provider-operator"}, 409)
	eligible := call(provider, "GET", root+"/eligible-zonities", ph, nil, 200)
	if len(eligible["zonities"].([]any)) != 1 || eligible["has_active_membership"] != true {
		t.Fatalf("expected an eligible Zonity from the active membership: %+v", eligible)
	}
	call(provider, "POST", root+"/providers", ph, claim, 409)
	// Explicit operator authorization preserves the legacy profile scenario.
	call(provider, "PUT", "/api/operator/v1/providers/zonity-administrators", oh, map[string]string{"zonity_id": zone, "phone": "+12025550101", "revision": "unassigned"}, 200)
	internal := call(provider, "POST", root+"/providers", ph, claim, 200)
	call(provider, "POST", root+"/providers", other, claim, 409)
	eligible = call(provider, "GET", root+"/eligible-zonities", ph, nil, 200)
	if len(eligible["zonities"].([]any)) != 0 || eligible["has_active_membership"] != true {
		t.Fatalf("claim should leave an active membership but no eligible Zonity: %+v", eligible)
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
	monthlyRequest := "/api/provider/v1/offering/operator-offerings/bills/request"
	call(offering, "POST", monthlyRequest, ph, map[string]any{"provider_id": external["id"]}, 403)
	call(offering, "POST", monthlyRequest, ph, map[string]any{"provider_id": internal["id"]}, 201)
	billing, err := apiverify.New("http://" + billingAddr)
	if err != nil {
		t.Fatal(err)
	}
	path := zonappgrant.ContextPath
	token := func(account, actor, provider, method string) http.Header {
		grant := zonappgrant.Provider{App: "bills", Account: account, User: actor, Provider: provider, Method: method}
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
			"version": item["version"], "enabled": item["slug"] != "bills"})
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
