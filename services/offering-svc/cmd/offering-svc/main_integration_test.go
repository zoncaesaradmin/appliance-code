//go:build integration

package main

import (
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
	for _, commerceEnabled := range []bool{false, true} {
		name := "foundation"
		if commerceEnabled {
			name = "commerce"
		}
		t.Run(name, func(t *testing.T) {
			db := cluster.Open(t, "")
			t.Setenv("OFFERING_SVC_GEO_URL", "http://geo.invalid")
			t.Setenv("OFFERING_SVC_GEO_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("g", 32))))
			t.Setenv("OFFERING_SVC_IDENTITY_URL", "")
			t.Setenv("OFFERING_SVC_IDENTITY_KEY", "")
			if !commerceEnabled {
				t.Setenv("OFFERING_SVC_GEO_URL", "")
				t.Setenv("OFFERING_SVC_GEO_KEY", "")
			}
			var initialized atomic.Bool
			var runtime *application.Runtime
			ready := servicehealth.SchemaReadiness(&initialized, func(ctx context.Context) error {
				if err := db.PingContext(ctx); err != nil {
					return err
				}
				return runtime.Ready(ctx)
			})
			var err error
			runtime, err = composeRuntime(db, compositionDirectory{}, approval.Policy{}, commerceEnabled, ready)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(runtime.Manifest(), application.CompiledManifest(commerceEnabled)) {
				t.Fatal("production runtime differs from exported compiled manifest")
			}
			if len(runtime.CatalogModules()) != 0 {
				t.Fatal("generic infrastructure registered as offering implementation")
			}
			handler := httpapi.Scoped(runtime)
			request := func(path string) *httptest.ResponseRecorder {
				r := httptest.NewRequest("GET", path, nil)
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
			if w := request("/health/ready"); w.Code != 503 {
				t.Fatal("runtime ready before initialization", w)
			}
			for i := 0; i < 2; i++ {
				if err := runtime.Initialize(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
			initialized.Store(true)
			if w := request("/health/ready"); w.Code != 200 {
				t.Fatal("initialized runtime unavailable", w)
			}
			w := request("/api/operator/v1/offerings")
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
				if item.Runnable || item.Enabled {
					t.Fatalf("catalog alone enabled implementation: %+v", item)
				}
			}
			var commerceTables bool
			if err := db.QueryRowContext(t.Context(), `SELECT to_regclass('offering_orders') IS NOT NULL AND to_regclass('offering_offerings') IS NOT NULL`).Scan(&commerceTables); err != nil {
				t.Fatal(err)
			}
			if commerceTables != commerceEnabled {
				t.Fatal("commerce schema capability mismatch")
			}
			if !commerceEnabled {
				if w := request("/api/offering/v1/orders"); w.Code != 404 {
					t.Fatal("commerce route leaked", w)
				}
			}
		})
	}
}
