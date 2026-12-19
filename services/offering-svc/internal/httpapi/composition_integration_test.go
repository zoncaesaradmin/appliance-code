//go:build integration

package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"

	"appliance-code/sdk/golang/testdb"
	"appliance-code/services/offering-svc/application"
	"appliance-code/services/offering-svc/internal/foundation"
)

// A non-commercial, test-only application owns its table and consumes only the
// narrow access contract. It has no order, price, payment, Geo or commerce store.
func syntheticComponent(db *sql.DB, access foundation.AccessPolicy, descriptor application.Descriptor) application.Component {
	prefixes := descriptor.RoutePrefixes
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audience := "provider"
		if strings.HasPrefix(r.URL.Path, "/api/customer/") {
			audience = "customer"
		}
		if r.Header.Get("X-Appliance-Auth-Audience") != audience || foundation.OperatorAccount(r.Context()) != "operator-a" {
			writeOfferingError(w, r, foundation.ErrForbidden)
			return
		}
		actor, err := userID(r)
		if err != nil || actor != contractActor {
			writeOfferingError(w, r, foundation.ErrForbidden)
			return
		}
		if audience == "provider" {
			if err := access.AuthorizeProvider(r.Context(), actor, contractProvider, false, false); err != nil {
				writeOfferingError(w, r, err)
				return
			}
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			w.WriteHeader(405)
			return
		}
		var note string
		if err := db.QueryRowContext(r.Context(), `SELECT note FROM synthetic_notes WHERE operator_account_id=$1`, foundation.OperatorAccount(r.Context())).Scan(&note); err != nil {
			writeOfferingError(w, r, err)
			return
		}
		status(w, 200, map[string]string{"note": note})
	})
	return application.Component{Descriptor: descriptor, Handlers: map[string]http.Handler{prefixes[0]: handler, prefixes[1]: handler}, Initialize: func(ctx context.Context) error {
		_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS synthetic_notes(operator_account_id text PRIMARY KEY,note text NOT NULL); INSERT INTO synthetic_notes VALUES('operator-a','fixture note') ON CONFLICT DO NOTHING`)
		return err
	}, Ready: func(ctx context.Context) error {
		var ok bool
		return db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM synthetic_notes)`).Scan(&ok)
	}}
}

func TestFoundationAndSyntheticComposition(t *testing.T) {
	for _, name := range []string{"initdb", "pg_ctl"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatalf("required Postgres tool %s: %v", name, err)
		}
	}
	db := testdb.Start(t).Open(t, "")
	// Borrow a real definition only within this fixture: its implementation is
	// notes, with no product business behavior. This exercises the production
	// registry validation and catalog seeding without adding a product entry.
	descriptor := application.Descriptor{Name: "synthetic-notes", CatalogSlug: "common-fund", Audiences: []string{"provider", "customer"}, Dependencies: []string{"foundation"}, RoutePrefixes: []string{
		"/api/provider/v1/applications/common-fund/", "/api/customer/v1/applications/common-fund/",
	}}
	definitions, err := foundation.CatalogSlugs()
	if err != nil {
		t.Fatal(err)
	}
	registry, err := foundation.NewModuleRegistry(definitions, application.CatalogModules([]application.Descriptor{descriptor}))
	if err != nil {
		t.Fatal(err)
	}
	base, err := foundation.NewPostgresStore(db, contractDirectory{}, registry)
	if err != nil {
		t.Fatal(err)
	}
	h := Handler{Catalog: base, Participation: base}
	components, err := Components(h, false)
	if err != nil {
		t.Fatal(err)
	}
	components[0].Initialize = func(ctx context.Context) error { return foundation.EnsureSchema(ctx, db) }
	fixture := syntheticComponent(db, base, descriptor)
	runtime, err := application.New(definitions, append(components, fixture))
	if err != nil {
		t.Fatal(err)
	}
	modules := application.CatalogModules(runtime.Manifest())
	if len(modules) != 1 || modules[0].CatalogSlug() != descriptor.CatalogSlug {
		t.Fatal("mounted implementation differs from foundation registration")
	}
	if err = runtime.Ready(t.Context()); err == nil {
		t.Fatal("uninitialized module ready")
	}
	for i := 0; i < 2; i++ {
		if err = runtime.Initialize(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if err = runtime.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	handler := Scoped(runtime)
	for _, audience := range []string{"operator", "provider"} {
		t.Run(audience+"/catalog", func(t *testing.T) {
			path := "/api/operator/v1/offerings"
			if audience == "provider" {
				path = "/api/provider/v1/offering/operator-offerings?provider_id=" + contractProvider
			}
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Header.Set("X-Appliance-Auth-Audience", audience)
			r.Header.Set("X-Appliance-Operator-Account-ID", "operator-a")
			r.Header.Set("X-Appliance-Operator-User-ID", contractActor)
			if audience == "operator" {
				r.Header.Set("X-Appliance-Scopes", "providers.manage")
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("catalog status %d: %s", w.Code, w.Body)
			}
			var page foundation.CatalogPage
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			wantDefinitions := len(definitions)
			if audience == "provider" {
				wantDefinitions-- // The fixture is external. Monthly fee is internal.
			}
			if len(page.Offerings) != wantDefinitions || page.NextCursor != "" {
				t.Fatalf("catalog definitions missing: %+v", page)
			}
			seen := map[string]bool{}
			for _, item := range page.Offerings {
				seen[item.Slug] = true
				if item.Runnable != (item.Slug == descriptor.CatalogSlug) || item.Enabled {
					t.Fatalf("implementation and availability conflated: %+v", item)
				}
			}
			if !seen[descriptor.CatalogSlug] || seen["monthly-fee"] != (audience == "operator") {
				t.Fatalf("missing implemented or definition-only offering: %+v", page)
			}
		})
	}
	for _, audience := range []string{"customer", "provider"} {
		otherAudience := "provider"
		if audience == "provider" {
			otherAudience = "customer"
		}
		for _, tt := range []struct {
			name, headerAudience, account, actor string
			want                                 int
		}{{"authorized", audience, "operator-a", contractActor, 200}, {"wrong audience", "appliance", "operator-a", contractActor, 403}, {"other application audience", otherAudience, "operator-a", contractActor, 403}, {"wrong account", audience, "operator-b", contractActor, 403}, {"missing account", audience, "", contractActor, 403}, {"missing actor", audience, "operator-a", "", 403}, {"wrong actor", audience, "operator-a", "99999999999999999999999999999999", 403}} {
			t.Run(audience+"/"+tt.name, func(t *testing.T) {
				r := httptest.NewRequest("GET", "/api/"+audience+"/v1/applications/"+descriptor.CatalogSlug+"/records", nil)
				r.Header.Set("X-Appliance-Auth-Audience", tt.headerAudience)
				r.Header.Set("X-Appliance-Operator-Account-ID", tt.account)
				r.Header.Set("X-Appliance-Operator-User-ID", tt.actor)
				r.Header.Set("X-Appliance-Auth-Domain", "application")
				r.Header.Set("X-Appliance-Auth-Method", "mobile_otp")
				r.Header.Set("X-Appliance-Channel-Id", audience+"-web")
				r.Header.Set("X-Appliance-Scopes", "")
				r.Header.Set("X-Appliance-Roles", "")
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != tt.want {
					t.Fatalf("status %d: %s", w.Code, w.Body)
				}
				if tt.want == 200 && !strings.Contains(w.Body.String(), "fixture note") {
					t.Fatal(w.Body)
				}
			})
		}
	}
	var commerceTable sql.NullString
	if err = db.QueryRowContext(t.Context(), `SELECT to_regclass('offering_orders')::text`).Scan(&commerceTable); err != nil || commerceTable.Valid {
		t.Fatalf("foundation created commerce schema: %v %v", commerceTable, err)
	}
	foundationOnly, err := NewFoundation(h)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/api/provider/v1/offering/order-statistics?provider_id="+contractProvider, nil)
	request.Header.Set("X-Appliance-Auth-Audience", "provider")
	request.Header.Set("X-Appliance-Operator-User-ID", contractActor)
	response := httptest.NewRecorder()
	foundationOnly.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"commerce_enabled":false`) {
		t.Fatalf("foundation order statistics should report disabled commerce: %d %s", response.Code, response.Body)
	}
	for _, path := range []string{"/api/offering/v1/orders", "/api/offering/v1/offerings", "/api/provider/v1/offering/offerings/any", "/api/operator/v1/offering-coverage/any", descriptor.RoutePrefixes[0] + "records"} {
		w := httptest.NewRecorder()
		foundationOnly.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatalf("optional route %s leaked: %d", path, w.Code)
		}
	}
	if _, err = New(Handler{Catalog: base, Participation: base}); err == nil {
		t.Fatal("commerce accepted missing dependencies")
	}
	components[0].Initialize = func(context.Context) error { return errors.New("fixture init failure") }
	called := false
	fixture.Initialize = func(context.Context) error { called = true; return nil }
	runtime, err = application.New(definitions, append(components, fixture))
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.Initialize(t.Context()); err == nil || called {
		t.Fatal("initialization failure did not stop dependent")
	}
	t.Log(fmt.Sprintf("synthetic module: %d audience routes, isolated storage; commerce absent", len(fixture.Descriptor.Audiences)))
}
