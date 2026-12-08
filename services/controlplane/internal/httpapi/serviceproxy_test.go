package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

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
