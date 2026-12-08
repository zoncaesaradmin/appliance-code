package main

import (
	"appliance-code/sdk/golang/servicehealth"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"appliance-code/services/provider-svc/internal/httpapi"
	"appliance-code/services/provider-svc/internal/provider"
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
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		t.Fatal(err)
	}
	var initialized atomic.Bool
	var pingErr error
	pings := 0
	ready := servicehealth.SchemaReadiness(&initialized, func(context.Context) error { pings++; return pingErr })
	handler, err := httpapi.New(httpapi.Handler{Store: store, InternalAuth: strings.Repeat("s", 48), Ready: ready})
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
