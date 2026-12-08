package servicehealth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func logPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0755|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "application.log")
}

func TestOpenApplicationLogRequiresPreparedDirectory(t *testing.T) {
	t.Parallel()
	if f, err := OpenApplicationLog("relative.log"); err == nil {
		f.Close()
		t.Fatal("relative path accepted")
	}
	path := filepath.Join(t.TempDir(), "application.log")
	if f, err := OpenApplicationLog(path); err == nil {
		f.Close()
		t.Fatal("private/unprepared directory accepted")
	}
}

func TestObserveRequestsDurableRedactedDecisions(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		status   int
		decision string
	}{
		{"accepted", 201, "accepted"}, {"forbidden", 403, "rejected"}, {"conflict", 409, "rejected"}, {"dependency unavailable", 503, "unavailable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := logPath(t)
			file, err := OpenApplicationLog(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			logger := slog.New(slog.NewJSONHandler(file, nil))
			h, err := ObserveRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				deadline, bounded := r.Context().Deadline()
				if !bounded || time.Until(deadline) > 20*time.Second {
					t.Error("request dependency fan-out has no overall deadline")
				}
				if r.Header.Get("X-Request-ID") != "request-123" {
					t.Error("correlation lost")
				}
				if RequestID(r.Context()) != "request-123" {
					t.Error("request context correlation lost")
				}
				w.WriteHeader(tt.status)
				w.Write([]byte("response-private"))
			}), logger)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", "/api/test?token=query-private", strings.NewReader("body-private"))
			r.Header.Set("X-Request-ID", "request-123")
			r.Header.Set("Authorization", "Bearer bearer-private")
			r.Header.Set("Cookie", "session=cookie-private")
			r.Header.Set("X-Appliance-Internal-Auth", "internal-private")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tt.status || w.Header().Get("X-Request-ID") != "request-123" {
				t.Fatal("response contract changed")
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "private") {
				t.Fatalf("private data in log: %s", data)
			}
			dec := json.NewDecoder(bytes.NewReader(data))
			var received, completed map[string]any
			if err := dec.Decode(&received); err != nil {
				t.Fatal(err)
			}
			if err := dec.Decode(&completed); err != nil {
				t.Fatal(err)
			}
			if received["msg"] != "request_received" || completed["msg"] != "request_completed" || completed["decision"] != tt.decision || completed["request_id"] != "request-123" || completed["status"] != float64(tt.status) {
				t.Fatalf("missing request/decision log: %s", data)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0644 {
				t.Fatalf("log mode=%v", info.Mode())
			}
		})
	}
}

func TestObserveRequestsRequiresLogger(t *testing.T) {
	t.Parallel()
	if _, err := ObserveRequests(http.NotFoundHandler(), nil); err == nil {
		t.Fatal("nil logger accepted")
	}
	if _, err := ObserveRequests(nil, slog.Default()); err == nil {
		t.Fatal("nil handler accepted")
	}
}

func TestServeCancelsInitializationAndClearsReadiness(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var initialized atomic.Bool
	started := make(chan struct{})
	stopped := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, "127.0.0.1:0", "test-version", http.NotFoundHandler(), &initialized, func(ctx context.Context) error {
			close(started)
			<-ctx.Done()
			close(stopped)
			return ctx.Err()
		}, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)))
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("initialization did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not finish")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("initialization still running")
	}
	if initialized.Load() {
		t.Fatal("ready after shutdown")
	}
}

func TestServeRequiresInitialization(t *testing.T) {
	t.Parallel()
	if err := Serve(context.Background(), "127.0.0.1:0", "test-version", http.NotFoundHandler(), nil, func(context.Context) error { return errors.New("unused") }, slog.Default()); err == nil {
		t.Fatal("nil readiness accepted")
	}
}
