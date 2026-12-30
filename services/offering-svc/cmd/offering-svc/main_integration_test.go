//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/application"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/httpapi"
)

type compositionDirectory struct{}

func (compositionDirectory) Resolve(context.Context, string, string) (foundation.ProviderAccess, error) {
	return foundation.ProviderAccess{}, foundation.ErrUnavailable
}

func TestProductionCompositionAgreement(t *testing.T) {
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("required Postgres tool %s: %v", name, err)
		}
	}
	cluster := testdb.Start(t)
	for _, tt := range []struct {
		name                             string
		commerce, geo, identity, billing bool
	}{
		{"billing without Geo", false, false, true, true},
		{"commerce without identity", true, true, false, false},
		{"commerce and identity without billing", true, true, true, false},
		{"billing without commerce", false, true, true, true},
		{"commerce and billing", true, true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := cluster.Open(t, "")
			t.Setenv("OFFERING_SVC_APP_CONTEXT_ADDR", "")
			t.Setenv("ZONAPP_PROVIDER_BINDINGS", fmt.Sprintf(`{"bills":{"offering":"bills","providerType":"internal","memberRoster":true,"audiences":["customer","provider"],"installed":%t}}`, tt.billing))
			if tt.billing {
				t.Setenv("OFFERING_SVC_APP_CONTEXT_ADDR", ":8081")
			}
			geoOrigin, geoKey, identityOrigin, identityKey := "", "", "", ""
			if tt.geo {
				geoOrigin, geoKey = "http://geo.invalid", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("g", 32)))
			}
			if tt.identity {
				identityOrigin, identityKey = "http://identity.invalid", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32)))
			}
			t.Setenv("OFFERING_SVC_GEO_URL", geoOrigin)
			t.Setenv("OFFERING_SVC_GEO_KEY", geoKey)
			t.Setenv("OFFERING_SVC_IDENTITY_URL", identityOrigin)
			t.Setenv("OFFERING_SVC_IDENTITY_KEY", identityKey)
			var initialized atomic.Bool
			var runtime *application.Runtime
			ready := servicehealth.SchemaReadiness(&initialized, func(ctx context.Context) error {
				if err := db.PingContext(ctx); err != nil {
					return err
				}
				return runtime.Ready(ctx)
			})
			var err error
			var billing http.Handler
			runtime, billing, err = composeRuntime(db, compositionDirectory{}, approval.Policy{}, tt.commerce, ready)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(runtime.Manifest(), application.CoreManifest(tt.commerce)) {
				t.Fatal("production runtime differs from the foundation and commerce manifest")
			}
			if (billing != nil) != tt.billing {
				t.Fatal("billing context did not follow the standalone selection")
			}
			if billing != nil {
				w := httptest.NewRecorder()
				billing.ServeHTTP(w, httptest.NewRequest("GET", "/internal/v1/zonapps/provider-context", nil))
				if w.Code != 403 {
					t.Fatal("private context accepted an unauthenticated request")
				}
			}
			handler := httpapi.Scoped(runtime)
			request := func(method, path string, body []byte) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, path, bytes.NewReader(body))
				if body != nil {
					r.Header.Set("Content-Type", "application/json")
				}
				r.Header.Set("X-Appliance-Auth-Audience", "operator")
				r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
				r.Header.Set("X-Appliance-Operator-User-ID", "11111111111111111111111111111111")
				r.Header.Set("X-Appliance-Scopes", "providers.manage")
				// Absence tests exercise the fallback router for a composition
				// without billing. Its 404 is not an exchange with the bill API.
				if strings.HasPrefix(path, "/health/") || strings.Contains(path, "/applications/bills/") {
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					return w
				}
				return testdb.TraceHTTP(t, handler, r)
			}
			if w := request("GET", "/health/ready", nil); w.Code != 503 {
				t.Fatal("runtime ready before initialization", w)
			}
			peer, _, err := composeRuntime(db, compositionDirectory{}, approval.Policy{}, tt.commerce, ready)
			if err != nil {
				t.Fatal(err)
			}
			startup := make(chan error, 2)
			go func() { startup <- runtime.Initialize(t.Context()) }()
			go func() { startup <- peer.Initialize(t.Context()) }()
			for i := 0; i < 2; i++ {
				if err := <-startup; err != nil {
					t.Fatal(err)
				}
			}
			runtime = peer
			handler = httpapi.Scoped(peer)
			initialized.Store(true)
			if w := request("GET", "/health/ready", nil); w.Code != 200 {
				t.Fatal("initialized runtime unavailable", w)
			}
			w := request("GET", "/api/operator/v1/offerings", nil)
			if w.Code != 200 {
				t.Fatal(w)
			}
			var catalog foundation.CatalogPage
			if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil {
				t.Fatal(err)
			}
			definitions, err := foundation.CatalogSlugs()
			if err != nil {
				t.Fatal(err)
			}
			wantCatalogCount := len(definitions)
			if !tt.billing {
				wantCatalogCount--
			}
			if len(catalog.Offerings) != wantCatalogCount {
				t.Fatalf("catalog does not reflect the fresh selection: %+v", catalog.Offerings)
			}
			for _, item := range catalog.Offerings {
				if !tt.billing && item.Slug == "bills" {
					t.Fatalf("unselected billing left an operator catalog entry: %+v", item)
				}
				if item.Runnable != (tt.billing && item.Slug == "bills") || item.Enabled {
					t.Fatalf("catalog alone enabled implementation: %+v", item)
				}
			}
			if tt.billing && !tt.geo {
				updates := make([]map[string]any, 0, len(catalog.Offerings))
				for _, item := range catalog.Offerings {
					updates = append(updates, map[string]any{"slug": item.Slug, "enabled": item.Slug == "bills", "version": item.Version})
				}
				body, err := json.Marshal(map[string]any{"offerings": updates})
				if err != nil {
					t.Fatal(err)
				}
				w := request("PUT", "/api/operator/v1/offerings", body)
				if w.Code != 200 {
					t.Fatalf("could not enable Bills without Geo: %s", w.Body.String())
				}
				var saved foundation.CatalogPage
				if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
					t.Fatal(err)
				}
				for _, item := range saved.Offerings {
					if item.Slug == "bills" && (!item.Enabled || !item.Runnable) {
						t.Fatalf("Bills did not retain its enablement: %+v", item)
					}
				}
			}
			var commerceTables bool
			if err := db.QueryRowContext(t.Context(), `SELECT to_regclass('offering_orders') IS NOT NULL AND to_regclass('offering_offerings') IS NOT NULL`).Scan(&commerceTables); err != nil {
				t.Fatal(err)
			}
			if commerceTables != tt.commerce {
				t.Fatal("commerce schema capability mismatch")
			}
			var billingTables bool
			if err := db.QueryRowContext(t.Context(), `SELECT to_regclass('bills') IS NOT NULL OR to_regclass('bills_batches') IS NOT NULL`).Scan(&billingTables); err != nil {
				t.Fatal(err)
			}
			if billingTables {
				t.Fatal("billing schema loaded into the offering database")
			}
			for _, path := range []string{"/api/customer/v1/applications/bills/bills", "/api/provider/v1/applications/bills/bills"} {
				want := 404
				if w := request("GET", path, nil); w.Code != want {
					t.Fatalf("%s returned %d, want %d: %s", path, w.Code, want, w.Body)
				}
			}
			if !tt.commerce {
				if w := request("GET", "/api/offering/v1/orders", nil); w.Code != 404 {
					t.Fatal("commerce route leaked", w)
				}
			}
		})
	}
}
