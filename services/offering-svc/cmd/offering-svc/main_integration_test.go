//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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
		name                    string
		commerce, geo, identity bool
	}{
		{"billing without Geo", false, false, true},
		{"commerce without billing", true, true, false},
		{"billing without commerce", false, true, true},
		{"commerce and billing", true, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := cluster.Open(t, "")
			billingEnabled := tt.identity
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
			runtime, err = composeRuntime(db, compositionDirectory{}, approval.Policy{}, tt.commerce, ready)
			if err != nil {
				t.Fatal(err)
			}
			want := application.CoreManifest(tt.commerce)
			if billingEnabled {
				want = application.CompiledManifest(tt.commerce)
			}
			if !reflect.DeepEqual(runtime.Manifest(), want) {
				t.Fatal("production runtime differs from the manifest for configured dependencies")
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
				if strings.HasPrefix(path, "/health/") {
					w := httptest.NewRecorder()
					handler.ServeHTTP(w, r)
					return w
				}
				return testdb.TraceHTTP(t, handler, r)
			}
			if w := request("GET", "/health/ready", nil); w.Code != 503 {
				t.Fatal("runtime ready before initialization", w)
			}
			for i := 0; i < 2; i++ {
				if err := runtime.Initialize(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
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
			if len(catalog.Offerings) != len(definitions) {
				t.Fatal("production definitions not seeded")
			}
			for _, item := range catalog.Offerings {
				if item.Runnable != (billingEnabled && item.Slug == "monthly-fee") || item.Enabled {
					t.Fatalf("catalog alone enabled implementation: %+v", item)
				}
			}
			if billingEnabled && !tt.geo {
				updates := make([]map[string]any, 0, len(catalog.Offerings))
				for _, item := range catalog.Offerings {
					updates = append(updates, map[string]any{"slug": item.Slug, "enabled": item.Slug == "monthly-fee", "version": item.Version})
				}
				body, err := json.Marshal(map[string]any{"offerings": updates})
				if err != nil {
					t.Fatal(err)
				}
				w := request("PUT", "/api/operator/v1/offerings", body)
				if w.Code != 200 {
					t.Fatalf("could not enable monthly fee without Geo: %s", w.Body.String())
				}
				var saved foundation.CatalogPage
				if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil {
					t.Fatal(err)
				}
				for _, item := range saved.Offerings {
					if item.Slug == "monthly-fee" && (!item.Enabled || !item.Runnable) {
						t.Fatalf("monthly fee did not retain its enablement: %+v", item)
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
			if !tt.commerce {
				if w := request("GET", "/api/offering/v1/orders", nil); w.Code != 404 {
					t.Fatal("commerce route leaked", w)
				}
			}
		})
	}
}
