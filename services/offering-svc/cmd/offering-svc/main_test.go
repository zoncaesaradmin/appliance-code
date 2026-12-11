package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/geoclient"
	"appliance-code/services/offering-svc/internal/httpapi"
	"appliance-code/services/offering-svc/internal/identityclient"
	"appliance-code/services/offering-svc/internal/providerclient"
	"encoding/base64"
)

func TestRunRequiresLogger(t *testing.T) {
	if err := run(context.Background(), nil); err == nil {
		t.Fatal("missing logger accepted")
	}
}

func TestHandlerReadinessRequiresSchemaAndDatabase(t *testing.T) {
	db, err := sql.Open("pgx", "postgres://unused")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	directory, err := providerclient.New("http://provider-svc:8080", strings.Repeat("s", 48))
	if err != nil {
		t.Fatal(err)
	}
	var _ foundation.ProviderDirectory = directory
	if _, err := foundation.NewPostgresStore(db, nil, nil); err == nil {
		t.Fatal("missing directory accepted")
	}
	base, err := foundation.NewPostgresStore(db, directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	zones, err := geoclient.New("http://geo.test", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("g", 32))))
	if err != nil {
		t.Fatal(err)
	}
	store, err := commerce.NewPostgresStore(db, base, zones)
	if err != nil {
		t.Fatal(err)
	}
	var initialized atomic.Bool
	var pingErr error
	pings := 0
	ready := servicehealth.SchemaReadiness(&initialized, func(context.Context) error { pings++; return pingErr })
	access, err := identityclient.New("http://identity.test", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32))))
	if err != nil {
		t.Fatal(err)
	}
	var _ httpapi.CustomerAccessChecker = access
	handler, err := httpapi.New(httpapi.Handler{CustomerAccess: access, Catalog: base, Listings: store, Orders: store, Participation: base, ChannelID: "offering-web", Ready: ready})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name        string
		initialized bool
		pingErr     error
		want        int
		wantPings   int
	}{
		{"schema pending", false, nil, 503, 0},
		{"schema ready", true, nil, 200, 1},
		{"database lost", true, errors.New("database unavailable"), 503, 1},
		{"schema reset", false, nil, 503, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pings = 0
			initialized.Store(tt.initialized)
			pingErr = tt.pingErr
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
			if w.Code != tt.want {
				t.Fatalf("status=%d, want %d", w.Code, tt.want)
			}
			if pings != tt.wantPings {
				t.Fatalf("pings=%d, want %d", pings, tt.wantPings)
			}
		})
	}
}

func TestCustomerAccessComposition(t *testing.T) {
	for _, tt := range []struct {
		name, origin, key  string
		valid, unavailable bool
	}{
		{"provider-only", "", "", true, true},
		{"customer runtime", "http://identity.test", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32))), true, false},
		{"missing key", "http://identity.test", "", false, false},
		{"missing origin", "", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32))), false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			access, err := customerAccessChecker(tt.origin, tt.key)
			if (err == nil) != tt.valid {
				t.Fatal(err)
			}
			if tt.valid && access == nil {
				t.Fatal("missing explicit dependency")
			}
			if tt.unavailable {
				if !errors.Is(access.Check(t.Context(), "customer-1", "operator-1", "zone-1"), identityclient.ErrUnavailable) {
					t.Fatal("provider-only adapter permitted admission")
				}
				if _, err := access.BillingRoster(t.Context(), "operator-1", "zone-1"); !errors.Is(err, identityclient.ErrUnavailable) {
					t.Fatal("provider-only adapter returned a billing roster")
				}
			}
		})
	}
}

func TestCommerceEnabledFromEnv(t *testing.T) {
	original, present := os.LookupEnv("OFFERING_SVC_COMMERCE_ENABLED")
	t.Cleanup(func() {
		if present {
			_ = os.Setenv("OFFERING_SVC_COMMERCE_ENABLED", original)
		} else {
			_ = os.Unsetenv("OFFERING_SVC_COMMERCE_ENABLED")
		}
	})
	_ = os.Unsetenv("OFFERING_SVC_COMMERCE_ENABLED")
	if enabled, err := commerceEnabledFromEnv(); err != nil || !enabled {
		t.Fatal("raw default must retain commerce")
	}
	for _, tt := range []struct {
		name, value    string
		enabled, valid bool
	}{{"disabled", "false", false, true}, {"enabled", "true", true, true}, {"invalid", "garbage", false, false}, {"empty", "", false, false}} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OFFERING_SVC_COMMERCE_ENABLED", tt.value)
			enabled, err := commerceEnabledFromEnv()
			if enabled != tt.enabled || (err == nil) != tt.valid {
				t.Fatalf("enabled=%v err=%v", enabled, err)
			}
		})
	}
}
