package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
)

func TestOperatorUnitDirectoryForwarding(t *testing.T) {
	const zone = "c6caf001-d28a-43bd-83d4-c2cc55318492"
	const patch = `{"revision":0,"layout":"apartment","premises":[{"code":"","units":[{"portion":"001"}]}]}`
	key := strings.Repeat("p", 48)
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/internal/v1/provider-zonities/unit-directory" || q.Get("zonity_id") != zone ||
			q.Get("actor_id") != "operator" || q.Get("operator_account_id") != "own-account" ||
			r.Header.Get("X-Appliance-Internal-Auth") != key {
			t.Errorf("incorrect trusted forwarding: %s", r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPatch {
			body, err := io.ReadAll(r.Body)
			if err != nil || string(body) != patch || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("incorrect directory patch: %q %v", body, err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"revision":1,"layout":"apartment","premises":[{"id":"premise","code":"SB","units":[{"id":"unit","portion":"001"}]}]}`)
	}))
	defer identity.Close()
	catalog, err := NewHTTPProviderZonityCatalog(identity.URL, key)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Handler{Store: problemStore{}, InternalAuth: key, ZonityCatalog: catalog})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, audience, body string
		status                 int
	}{
		{"GET", "provider", "", 403}, {"PATCH", "provider", patch, 403},
		{"GET", "operator", "", 200}, {"PATCH", "operator", patch, 200},
	} {
		r := httptest.NewRequest(tc.method, "/api/operator/v1/providers/unit-directory?zonity_id="+zone+"&operator_account_id=forged&actor_id=forged", strings.NewReader(tc.body))
		r.Header.Set("X-Appliance-Auth-Audience", tc.audience)
		r.Header.Set("X-Appliance-Scopes", "providers.manage")
		r.Header.Set("X-Appliance-Operator-Account-ID", "own-account")
		r.Header.Set("X-Appliance-Operator-User-ID", "operator")
		if tc.body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := testdb.TraceHTTP(t, handler, r)
		if w.Code != tc.status || (w.Code == 200 && !strings.Contains(w.Body.String(), `"code":"SB"`)) {
			t.Fatalf("%s %s: %d %s", tc.audience, tc.method, w.Code, w.Body)
		}
	}
}
