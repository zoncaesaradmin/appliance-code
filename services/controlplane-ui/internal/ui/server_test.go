package ui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"appliance-code/services/controlplane-ui/internal/controlplane"
	uilogging "appliance-code/services/controlplane-ui/internal/logging"
)

type fakeControlPlane struct {
	readyErr   error
	versionErr error
	version    controlplane.Version
}

func TestConfiguredWorkspaceHostsAndMetadata(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "console-document")
	mustWriteFile(t, filepath.Join(root, "app.html"), "customer-document")
	mustWriteFile(t, filepath.Join(root, "provider.html"), "provider-document")
	mustWriteFile(t, filepath.Join(root, "host-metadata.js"), "/* shared metadata */")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root, ProviderHost: "partners.example.test", OperatorHost: "desk.example.test"}, fakeControlPlane{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ host, path, want string }{
		{"partners.example.test", "/", "provider-document"},
		{"partners.example.test", "/console", "provider-document"},
		{"partners.example.test", "/console/login", "provider-document"},
		{"partners.example.test", "/home", "provider-document"},
		{"partners.example.test", "/login", "provider-document"},
		{"partners.example.test", "/console/admin/system-status", "console-document"},
		{"partners.example.test", "/console/manage/files", "console-document"},
		{"partners.example.test", "/console/account/password", "console-document"},
		{"partners.example.test", "/home/details", "console-document"},
		{"partners.example.test", "/admin/system-status", "console-document"},
		{"partners.example.test", "/operator/login", "console-document"},
		{"partners.example.test", "/app/login", "customer-document"},
		{"desk.example.test", "/", "console-document"},
		{"desk.example.test", "/console/admin/system-status", "console-document"},
		{"desk.example.test", "/provider/login", "provider-document"},
		{"desk.example.test", "/app/login", "customer-document"},
		{"192.168.1.101", "/", "customer-document"},
		{"192.168.1.101", "/provider/login", "provider-document"},
		{"192.168.1.101", "/operator/login", "console-document"},
		{"192.168.1.101", "/app/login", "customer-document"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+tc.host+tc.path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.want) {
			t.Fatalf("%s%s: %d %s", tc.host, tc.path, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/host-metadata.js", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"provider":"partners.example.test"`) || !strings.Contains(w.Body.String(), "/* shared metadata */") {
		t.Fatalf("metadata: %d %s", w.Code, w.Body.String())
	}
	for _, method := range []string{http.MethodHead, http.MethodPost} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, "/host-metadata.js", nil))
		if method == http.MethodHead && (w.Code != 200 || w.Body.Len() != 0) {
			t.Fatalf("HEAD: %d %s", w.Code, w.Body.String())
		}
		if method == http.MethodPost && w.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST: %d", w.Code)
		}
	}
}

func TestSharedHostDoesNotReactivateLegacyAudiencePrefix(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "console-document")
	mustWriteFile(t, filepath.Join(root, "app.html"), "customer-document")
	mustWriteFile(t, filepath.Join(root, "provider.html"), "provider-document")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"provider.example.test", "operator.example.test", "192.0.2.10"} {
		handler, err := New(Config{StaticDir: root, WorkspaceHostsConfigured: true}, fakeControlPlane{}, logger)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+host+"/", nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), "customer-document") {
			t.Fatalf("%s root: %d %s", host, w.Code, w.Body.String())
		}
	}
}

func TestCompiledApplicationSelectionMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "host-metadata.js"), "/* shared metadata */")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, selection string
		invalid         bool
	}{
		{"included", `["synthetic-app"]`, false},
		{"omitted", `[]`, false},
		{"malformed", `null`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := New(Config{StaticDir: root, CompiledApplications: tc.selection}, fakeControlPlane{}, logger)
			if tc.invalid {
				if err == nil {
					t.Fatal("invalid application selection accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/host-metadata.js", nil))
			if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "window.ZON_COMPILED_APPLICATIONS="+tc.selection+";") {
				t.Fatalf("application metadata: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestMiniAppNavigationMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "host-metadata.js"), "/* shared metadata */")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, config, want string }{
		{"included", `[{"id":"fixture","title":"Notes","audiences":["customer"]}]`, `window.ZON_MINI_APPS=[{"id":"fixture","title":"Notes","audiences":["customer"]}];`},
		{"omitted", `[]`, ``},
		{"invalid", `null`, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := New(Config{StaticDir: root, MiniAppNavigation: tc.config}, fakeControlPlane{}, logger)
			if tc.name == "invalid" {
				if err == nil {
					t.Fatal("invalid mini-app navigation accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/host-metadata.js", nil))
			if w.Code != 200 || !strings.Contains(w.Body.String(), tc.want) || (tc.want == "" && strings.Contains(w.Body.String(), "ZON_MINI_APPS")) {
				t.Fatalf("unexpected mini-app metadata: %d %s", w.Code, w.Body.String())
			}
		})
	}
}

func (f fakeControlPlane) Ready(_ context.Context) (controlplane.Health, error) {
	if f.readyErr != nil {
		return controlplane.Health{}, f.readyErr
	}
	return controlplane.Health{Status: "ready"}, nil
}

func (f fakeControlPlane) Version(_ context.Context) (controlplane.Version, error) {
	if f.versionErr != nil {
		return controlplane.Version{}, f.versionErr
	}
	if f.version.Version != "" {
		return f.version, nil
	}
	return controlplane.Version{Version: "1.2.3", Commit: "abc", BuildTime: "2026-01-01T00:00:00Z", GoVersion: "go1.26"}, nil
}

func TestSPARoutesServeIndexAndAssets(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "<!doctype html><html><body>controlplane-ui</body></html>")
	mustWriteFile(t, filepath.Join(root, "app.html"), "<!doctype html><html><body>zonited-app</body></html>")
	mustWriteFile(t, filepath.Join(root, "geo.html"), "<!doctype html><html><body>geo-zone-ui</body></html>")
	mustWriteFile(t, filepath.Join(root, "provider.html"), "<!doctype html><html><body>zonited-provider</body></html>")
	mustWriteFile(t, filepath.Join(root, "assets", "app.js"), "console.log('ok');")

	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root}, fakeControlPlane{}, logger)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("application paths serve the application document", func(t *testing.T) {
		for _, path := range []string{"/", "/app", "/app/login", "/app/discover"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got status %d, want 200", path, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "zonited-app") {
				t.Fatalf("%s expected application document, got %q", path, rec.Body.String())
			}
		}
	})

	t.Run("provider roots serve the provider document", func(t *testing.T) {
		for _, path := range []string{"/", "/provider/login", "/home", "/console", "/console/login", "/login"} {
			req := httptest.NewRequest(http.MethodGet, "https://provider.tenant.example.test"+path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got status %d, want 200", path, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "zonited-provider") {
				t.Fatalf("%s expected provider document, got %q", path, rec.Body.String())
			}
		}
	})

	t.Run("provider hosts retain explicit console documents", func(t *testing.T) {
		for _, path := range []string{"/console/admin/system-status", "/console/manage/files", "/console/account/password", "/home/details"} {
			req := httptest.NewRequest(http.MethodGet, "https://provider.tenant.example.test"+path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "controlplane-ui") {
				t.Fatalf("%s expected console document, got %d %q", path, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("explicit provider paths serve the provider document on other hosts", func(t *testing.T) {
		for _, path := range []string{"/provider", "/provider/login"} {
			req := httptest.NewRequest(http.MethodGet, "https://192.168.1.101"+path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got status %d, want 200", path, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "zonited-provider") {
				t.Fatalf("%s expected provider document, got %q", path, rec.Body.String())
			}
		}
	})

	t.Run("operator root serves the control-plane document", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "https://operator.other.example.test/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("operator root got status %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "controlplane-ui") {
			t.Fatalf("operator root expected control-plane document, got %q", rec.Body.String())
		}
	})

	t.Run("console paths serve index", func(t *testing.T) {
		for _, path := range []string{"/console/login", "/home"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got status %d, want 200", path, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "controlplane-ui") {
				t.Fatalf("%s expected index body, got %q", path, rec.Body.String())
			}
		}
	})

	t.Run("spa path serves index", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/lan-services", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "controlplane-ui") {
			t.Fatalf("expected index body, got %q", rec.Body.String())
		}
	})

	t.Run("Geo paths serve the Geo entrypoint", func(t *testing.T) {
		for _, path := range []string{"/geo", "/geo/login"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s got status %d, want 200", path, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), "geo-zone-ui") {
				t.Fatalf("%s expected Geo entrypoint, got %q", path, rec.Body.String())
			}
		}
	})

	t.Run("asset path serves file", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "console.log('ok');") {
			t.Fatalf("expected asset body, got %q", rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
			t.Fatalf("asset Cache-Control = %q, want immutable cache header", got)
		}
	})

	t.Run("api path is not handled by spa fallback", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("got status %d, want 404", rec.Code)
		}
	})

	t.Run("non-get methods are rejected for spa routes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/admin/lan-services", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("got status %d, want 405", rec.Code)
		}
	})

	t.Run("security headers are applied", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "connect-src 'self'") {
			t.Fatalf("Content-Security-Policy = %q, want self connect-src", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "connect-src 'self' https://tiles.openfreemap.org") {
			t.Fatalf("Content-Security-Policy = %q, want OpenFreeMap connect-src", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-src 'self' blob:") {
			t.Fatalf("Content-Security-Policy = %q, want frame-src blob for document preview", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "worker-src 'self' blob:") {
			t.Fatalf("Content-Security-Policy = %q, want local MapLibre workers", got)
		}
	})
}

func TestReadinessRoutes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "ok")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root}, fakeControlPlane{}, logger)
	if err != nil {
		t.Fatal(err)
	}

	liveReq := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	liveRec := httptest.NewRecorder()
	handler.ServeHTTP(liveRec, liveReq)
	if liveRec.Code != http.StatusOK {
		t.Fatalf("live got %d, want 200", liveRec.Code)
	}

	readyReq := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	readyRec := httptest.NewRecorder()
	handler.ServeHTTP(readyRec, readyReq)
	if readyRec.Code != http.StatusOK {
		t.Fatalf("ready got %d, want 200", readyRec.Code)
	}
}

func TestReadinessFailure(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "ok")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root}, fakeControlPlane{readyErr: errors.New("down")}, logger)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("ready got %d, want 503", rec.Code)
	}
}

func TestVersionRoute(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "index.html"), "ok")
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root}, fakeControlPlane{
		version: controlplane.Version{Version: "1.4.2", Commit: "deadbeef", BuildTime: "2026-08-01T00:00:00Z", GoVersion: "go1.26"},
	}, logger)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("version got %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if !strings.Contains(rec.Body.String(), `"version":"1.4.2"`) {
		t.Fatalf("version body = %q, want product version JSON", rec.Body.String())
	}

	failHandler, err := New(Config{StaticDir: root}, fakeControlPlane{versionErr: errors.New("cp down")}, logger)
	if err != nil {
		t.Fatal(err)
	}
	failRec := httptest.NewRecorder()
	failHandler.ServeHTTP(failRec, httptest.NewRequest(http.MethodGet, "/version", nil))
	if failRec.Code != http.StatusBadGateway {
		t.Fatalf("version failure got %d, want 502", failRec.Code)
	}
}

func TestMissingBundleFailsClosed(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := New(Config{StaticDir: root}, fakeControlPlane{}, logger)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/home", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got status %d, want 503", rec.Code)
	}
}

func TestNewRejectsMissingDependencies(t *testing.T) {
	t.Parallel()

	logger, err := uilogging.NewWithWriter("debug", os.Stdout)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{StaticDir: t.TempDir()}, nil, logger); err == nil {
		t.Fatal("New with nil control plane should fail")
	}
	if _, err := New(Config{StaticDir: t.TempDir()}, fakeControlPlane{}, nil); err == nil {
		t.Fatal("New with nil logger should fail")
	}
}

func mustWriteFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
