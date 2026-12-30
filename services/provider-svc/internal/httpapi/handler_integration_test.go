//go:build integration

package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/provider-svc/internal/provider"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestProviderRoutesWithPersistence(t *testing.T) {
	db := testdb.Start(t).Open(t, "")
	startup := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { startup <- provider.EnsureSchema(t.Context(), db) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-startup; err != nil {
			t.Fatal(err)
		}
	}
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		t.Fatal(err)
	}
	h, err := New(Handler{Store: store, InternalAuth: strings.Repeat("s", 48)})
	if err != nil {
		t.Fatal(err)
	}
	const actor = "11111111111111111111111111111111"
	request := func(method, path, body, audience string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Appliance-Operator-User-ID", actor)
		r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
		r.Header.Set("X-Appliance-Auth-Audience", audience)
		// A forged appliance role never replaces provider membership/audience.
		r.Header.Set("X-Appliance-Roles", "administrator")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const root = "/api/provider/v1/provider"
	w := request("POST", root+"/providers", `{"name":"Example"}`, "appliance")
	if w.Code != 403 {
		t.Fatal(w.Code, w.Body)
	}
	w = request("POST", root+"/providers", `{"name":"Example"}`, "provider")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	var created provider.Provider
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	p := root + "/providers/" + created.ID
	// The next replica must authorize and read the first replica's writes.
	store, err = provider.NewPostgresStore(db)
	if err != nil {
		t.Fatal(err)
	}
	h, err = New(Handler{Store: store, InternalAuth: strings.Repeat("s", 48)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", p + "/users", `{"user_id":"11111111111111111111111111111111","role":"provider-viewer"}`, 409},
		{"GET", root + "/me", "", 200},
		{"GET", p, "", 200},
		{"GET", p + "/users", "", 200},
		{"GET", p + "/members", "", 404},
		{"GET", p + "/users/extra", "", 404},
		{"PATCH", p + "/tools/service-planning", `{}`, 400},
		{"PATCH", p + "/tools/service-planning", `{"enabled":true}`, 200},
		{"PATCH", p + "/tools/unknown", `{"enabled":true}`, 400},
		{"PATCH", p, `{"name":""}`, 400},
		{"PATCH", p, `{"active":false}`, 400},
		{"GET", root + "/providers/22222222222222222222222222222222", "", 404},
	} {
		t.Run(tt.method+tt.path+tt.body, func(t *testing.T) {
			w := request(tt.method, tt.path, tt.body, "provider")
			if w.Code != tt.want {
				t.Fatal(w.Code, w.Body)
			}
		})
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	w = request("PATCH", p, `{"name":"Changed"}`, "provider")
	if w.Code != 503 {
		t.Fatalf("dependency failure classified as %d: %s", w.Code, w.Body)
	}
}
