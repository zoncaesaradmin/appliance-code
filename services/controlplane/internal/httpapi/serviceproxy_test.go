package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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
	req := httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?order=name.asc", nil)
	req.Header.Set("X-Appliance-Operator-Account-ID", "attacker-scope")
	req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{OperatorMember: true, OperatorUserID: "u1", OperatorAccountID: "default-operator-account", Permissions: map[string]bool{"geo.read": true}}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || gotPath != "/api/v1/geo/zones" || gotQuery != "order=name.asc" {
		t.Fatalf("status=%d path=%q query=%q", rec.Code, gotPath, gotQuery)
	}
	if gotScope != "default-operator-account" {
		t.Fatalf("browser scope header was not replaced: %q", gotScope)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/geo/zones?order=name.asc", nil)
	req.Header.Set("X-Appliance-Operator-Account-ID", "attacker-scope")
	req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{OperatorMember: true, OperatorUserID: "u1", OperatorAccountID: "operator-a", Permissions: map[string]bool{"geo.read": true}}))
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

func TestOperatorAdvertisementProxyBindsResourceIDs(t *testing.T) {
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	const advertisement = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, tc := range []struct{ method, template, path string }{
		{http.MethodGet, "/advertisements/{advertisementID}/image", "/advertisements/" + advertisement + "/image"},
		{http.MethodPut, "/advertisements/{advertisementID}/image", "/advertisements/" + advertisement + "/image"},
		{http.MethodPatch, "/advertisements/{advertisementID}", "/advertisements/" + advertisement},
		{http.MethodDelete, "/advertisements/{advertisementID}", "/advertisements/" + advertisement},
		{http.MethodGet, "/zonities/{zonityID}/advertisements", "/zonities/greenwood/advertisements"},
		{http.MethodPut, "/zonities/{zonityID}/advertisements", "/zonities/greenwood/advertisements"},
	} {
		t.Run(tc.method+tc.template, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.method || r.URL.Path != "/api/operator/v1"+tc.path {
					t.Errorf("forwarded %s %q", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			defer upstream.Close()
			route := ServiceProxyRoute{Method: tc.method, ExternalPath: "/api/v1/operator" + tc.template,
				UpstreamPath: "/api/operator/v1" + tc.template, Permission: "providers.manage"}
			handler, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{Name: "offering-svc", BaseURL: upstream.URL}, route)
			if err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			mux.Handle(proxyPattern(route), handler)
			r := httptest.NewRequest(tc.method, "/api/v1/operator"+tc.path, nil)
			actor := Principal{OperatorUserID: "staff", OperatorAccountID: "operator-a", OperatorMember: true, Permissions: map[string]bool{"providers.manage": true}}
			r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, actor))
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != http.StatusNoContent {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
		})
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

func TestGeoWriteProxyUsesTrustedPrincipalAndCredential(t *testing.T) {
	const body = `{"name":"Terrace Commons"}`
	key := strings.Repeat("s", 48)
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/v1/geo/zones" ||
			r.Header.Get("X-Appliance-Internal-Auth") != key ||
			r.Header.Get("X-Appliance-Operator-Account-ID") != "default-operator-account" ||
			r.Header.Get("X-Appliance-Operator-User-ID") != "operator-staff" ||
			r.Header.Get("X-Appliance-Auth-Audience") != "operator" ||
			r.Header.Get("X-Appliance-Scopes") != "geo.write" ||
			r.Header.Get("X-Appliance-Roles") != "operator-member" {
			t.Error("Geo write proxy did not pass its trusted credential and actor scope")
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
		Method: http.MethodPost, ExternalPath: "/api/v1/geo/zones",
		UpstreamPath: "/api/v1/geo/zones", Permission: "geo.write",
	}
	handler, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{
		Name: "geo-data-api", BaseURL: upstream.URL, InternalToken: key,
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
			OperatorUserID: "operator-staff", OperatorAccountID: "default-operator-account",
			OperatorMember: true, RoleNames: []string{"operator-member"}, Permissions: map[string]bool{"geo.write": true},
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
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("Geo write proxy status %d, expected %d: %s", w.Code, tc.status, w.Body)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("Geo write reached upstream %d times, expected once", got)
	}
}

func TestHostProxyKeepsOperationsOnSelectedNode(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusAccepted) }))
	defer primary.Close()
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("node") {
			t.Error("node routing parameter leaked to host")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	route := ServiceProxyRoute{Method: "PUT", ExternalPath: "/api/v1/host/wifi", UpstreamPath: "/internal/v1/host/wifi", Permission: "host.write"}
	handler, err := newServiceProxyHandler(logger, nil, ServiceProxyRegistration{Name: "host-agent", BaseURL: primary.URL, NodeTargets: map[string]string{"first": primary.URL, "peer": peer.URL}}, route)
	if err != nil {
		t.Fatal(err)
	}
	call := func(query string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, route.ExternalPath+query, nil)
		req = req.WithContext(context.WithValue(req.Context(), principalCtxKey{}, Principal{Permissions: map[string]bool{"host.write": true}}))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("query %q: got %d want %d", query, rec.Code, want)
		}
	}
	call("", http.StatusAccepted)
	call("?node=peer", http.StatusNoContent)
	call("?node=missing", http.StatusBadRequest)
	call("?node=peer&node=first", http.StatusBadRequest)
	peer.Close()
	call("?node=peer", http.StatusBadGateway)
	call("", http.StatusAccepted)
}
