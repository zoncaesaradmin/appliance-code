package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"appliance-code/sdk/golang/testdb"

	"appliance-code/services/controlplane/internal/logging"
)

func TestGeoWildcardProxyPreservesPathAndAuthorization(t *testing.T) {
	var gotPath, gotQuery, gotScope string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		gotScope = r.Header.Get("X-Appliance-Operator-Account-ID")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	route := ServiceProxyRoute{Method: "GET", ExternalPath: "/api/v1/geo/{path...}", UpstreamPath: "/api/v1/geo/{path...}", Permission: "geo.read"}
	handler, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{Name: "geo-data-api", BaseURL: upstream.URL}, route)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(proxyPattern(route), handler)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/editor/rpc/save_zone?order=name.asc", nil)
	req.Header.Set("X-Appliance-Operator-Account-ID", "attacker-scope")
	req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{OperatorUserID: "u1", Permissions: map[string]bool{"geo.read": true}}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || gotPath != "/api/v1/geo/editor/rpc/save_zone" || gotQuery != "order=name.asc" {
		t.Fatalf("status=%d path=%q query=%q", rec.Code, gotPath, gotQuery)
	}
	if gotScope != "" {
		t.Fatalf("browser scope header was not replaced: %q", gotScope)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/geo/editor/rpc/save_zone?order=name.asc", nil)
	req.Header.Set("X-Appliance-Operator-Account-ID", "attacker-scope")
	req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{OperatorUserID: "u1", OperatorAccountID: "operator-a", Permissions: map[string]bool{"geo.read": true}}))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || gotScope != "operator-a" {
		t.Fatalf("status=%d trusted scope=%q, want operator-a", rec.Code, gotScope)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones", nil)
	req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{OperatorUserID: "u2", Permissions: map[string]bool{}}))
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unauthorized permission status=%d, want 403", rec.Code)
	}
}

func TestStripProxyPrefix(t *testing.T) {
	cases := []struct {
		path, prefix, want string
	}{
		{"/inference/v1/responses", "/inference", "/v1/responses"},
		{"/inference/v1/models", "/inference", "/v1/models"},
		{"/inference/v1/chat/completions", "/inference", "/v1/chat/completions"},
		{"/inference", "/inference", "/"},
		{"/inference/", "/inference", "/"},
		{"/other/v1/models", "/inference", "/other/v1/models"},
	}
	for _, tc := range cases {
		if got := stripProxyPrefix(tc.path, tc.prefix); got != tc.want {
			t.Fatalf("stripProxyPrefix(%q, %q) = %q, want %q", tc.path, tc.prefix, got, tc.want)
		}
	}
}

func TestOperatorProxyRequiresPersistedMembership(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Header.Get("X-Appliance-Auth-Audience") != "operator" || r.Header.Get("X-Appliance-Operator-Account-ID") != "operator-a" {
			t.Error("untrusted operator context")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	route := ServiceProxyRoute{Method: "GET", ExternalPath: "/api/v1/operator/offerings", UpstreamPath: "/api/operator/v1/offerings", Permission: "providers.manage"}
	h, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{Name: "offering-svc", BaseURL: upstream.URL}, route)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []bool{false, true} {
		called = false
		r := httptest.NewRequest("GET", route.ExternalPath, nil)
		r.Header.Set("X-Appliance-Auth-Audience", "operator")
		r.Header.Set("X-Appliance-Operator-Account-ID", "forged")
		p := Principal{OperatorUserID: "staff", OperatorAccountID: "operator-a", OperatorMember: member, RoleNames: []string{"administrator"}, Permissions: map[string]bool{"providers.manage": true}}
		r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, p))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if member && (w.Code != 204 || !called) {
			t.Fatal(w.Code, called)
		}
		if !member && (w.Code != 403 || called) {
			t.Fatal("appliance privilege became operator authority", w.Code, called)
		}
	}
}

func TestProxyPattern(t *testing.T) {
	if got := proxyPattern(ServiceProxyRoute{Method: "ANY", ExternalPath: "/inference/{path...}"}); got != "/inference/{path...}" {
		t.Fatalf("ANY pattern = %q", got)
	}
	if got := proxyPattern(ServiceProxyRoute{Method: "GET", ExternalPath: "/api/v1/host/info"}); got != "GET /api/v1/host/info" {
		t.Fatalf("GET pattern = %q", got)
	}
}

func TestOperatorOutreachRequiresMembership(t *testing.T) {
	called := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }))
	defer upstream.Close()
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	route := ServiceProxyRoute{Method: "POST", ExternalPath: "/api/v1/outreach/zonity-onboarding", UpstreamPath: "/internal/v1/channel/outreach/operator", Permission: "outreach.send"}
	h, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{Name: "channel-integration", BaseURL: upstream.URL}, route)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []bool{false, true} {
		called = false
		r := httptest.NewRequest("POST", route.ExternalPath, nil)
		p := Principal{OperatorUserID: "staff", OperatorAccountID: "operator-a", OperatorMember: member, Permissions: map[string]bool{"outreach.send": true}}
		r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, p))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if member && (w.Code != 204 || !called) {
			t.Fatal(w.Code, called)
		}
		if !member && (w.Code != 403 || called) {
			t.Fatal(w.Code, called)
		}
	}
}

func TestZonitySetupProxyRequiresGeoWrite(t *testing.T) {
	const body = `{"zonity_id":"53efcd7e-c95b-4c5a-a94b-6f7df0b937ae","application_user_id":"22222222222222222222222222222222"}`
	key := strings.Repeat("s", 48)
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/internal/v1/zonity-setup/initial-admin" ||
			r.Header.Get("X-Appliance-Internal-Auth") != key ||
			r.Header.Get("X-Appliance-Operator-Account-ID") != "default-operator-account" ||
			r.Header.Get("X-Appliance-Operator-User-ID") != "bootstrap-admin" ||
			r.Header.Get("X-Appliance-Auth-Audience") != "console" ||
			r.Header.Get("X-Appliance-Scopes") != "geo.write" ||
			r.Header.Get("X-Appliance-Roles") != "administrator" {
			t.Error("Zonity setup proxy did not pass its trusted credential and actor scope")
		}
		requestBody, err := io.ReadAll(r.Body)
		if err != nil || string(requestBody) != body {
			t.Errorf("forwarded request changed: %s %v", requestBody, err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	defer upstream.Close()
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	route := ServiceProxyRoute{
		Method: http.MethodPost, ExternalPath: "/api/v1/zonity-setup/initial-admin",
		UpstreamPath: "/internal/v1/zonity-setup/initial-admin", Permission: "geo.write",
	}
	handler, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{
		Name: "zonity-setup", BaseURL: upstream.URL, InternalToken: key,
	}, route)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status    int
		principal *Principal
	}{
		{status: http.StatusUnauthorized},
		{status: http.StatusForbidden, principal: &Principal{Permissions: map[string]bool{"geo.read": true}}},
		{status: http.StatusOK, principal: &Principal{
			OperatorUserID: "bootstrap-admin", OperatorAccountID: "default-operator-account",
			RoleNames: []string{"administrator"}, Permissions: map[string]bool{"geo.write": true},
		}},
	} {
		r := httptest.NewRequest(http.MethodPost, route.ExternalPath, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Internal-Auth", "forged")
		r.Header.Set("X-Appliance-Operator-User-ID", "forged")
		r.Header.Set("X-Appliance-Operator-Account-ID", "forged")
		r.Header.Set("X-Appliance-Auth-Audience", "provider")
		r.Header.Set("X-Appliance-Roles", "forged")
		if tc.principal != nil {
			r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, *tc.principal))
		}
		w := testdb.TraceHTTP(t, handler, r)
		if w.Code != tc.status {
			t.Fatalf("Zonity setup proxy status %d, expected %d: %s", w.Code, tc.status, w.Body)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Zonity setup reached upstream %d times, expected once", got)
	}
}
