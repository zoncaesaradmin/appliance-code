package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestSessionTokenHashEncodesAsPostgresBytea(t *testing.T) {
	token := "test-session-token"
	want := sha256.Sum256([]byte(token))
	encoded, err := pgtype.NewMap().Encode(pgtype.ByteaOID, pgtype.BinaryFormatCode, sessionTokenHash(token), nil)
	if err != nil {
		t.Fatalf("encode session token hash as bytea: %v", err)
	}
	if !bytes.Equal(encoded, want[:]) {
		t.Fatal("encoded session token hash differs from SHA-256 digest")
	}
}

func handler() http.Handler {
	ready := &atomic.Bool{}
	ready.Store(true)
	return authHandler{ready: ready}
}

func TestHandlerHealthAndCapabilities(t *testing.T) {
	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "live", path: "/health/live", want: http.StatusOK},
		{name: "ready", path: "/health/ready", want: http.StatusOK},
		{name: "capabilities", path: "/api/app/v1/auth/capabilities", want: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			res := httptest.NewRecorder()
			handler().ServeHTTP(res, req)
			if res.Code != tt.want {
				t.Fatalf("status = %d, want %d", res.Code, tt.want)
			}
		})
	}
}

func TestHandlerReadinessChecksCurrentDependencies(t *testing.T) {
	ready := &atomic.Bool{}
	ready.Store(true)
	dependencyReady := func(context.Context) error { return errors.New("database unavailable") }
	h := authHandler{ready: ready, dependencyReady: dependencyReady}
	request := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("dependency failure status = %d, want %d", recorder.Code, http.StatusServiceUnavailable)
	}
	h.dependencyReady = func(context.Context) error { return nil }
	recorder = httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("dependency recovery status = %d, want %d", recorder.Code, http.StatusOK)
	}
}

func TestLoadConfigDefaultsAddress(t *testing.T) {
	get := func(name string) string {
		switch name {
		case "AUTH_SERVICE_DATABASE_URL":
			return "postgres://example"
		case "AUTH_SERVICE_ORIGIN":
			return "https://app.example.com"
		case "AUTH_SERVICE_OTP_KEY", "AUTH_SERVICE_RATE_KEY":
			return "a2tra2tra2tra2tra2tra2tra2tra2tra2tra2tra2t="
		default:
			return ""
		}
	}
	config, err := loadConfig(get)
	if err != nil {
		t.Fatal(err)
	}
	if got := config.address; got != ":8080" {
		t.Fatalf("address = %q, want :8080", got)
	}
}
