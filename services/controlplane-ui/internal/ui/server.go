package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"appliance-code/services/controlplane-ui/internal/controlplane"
	uilogging "appliance-code/services/controlplane-ui/internal/logging"
	"github.com/zoncaesaradmin/platformkit/ctxutil"
)

type Config struct {
	StaticDir                string
	ProviderHost             string
	OperatorHost             string
	CustomerHost             string
	WorkspaceHostsConfigured bool
	CompiledApplications     string
	MiniAppNavigation        string
}

type miniAppNavigation struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Audiences []string `json:"audiences"`
}

type controlPlane interface {
	Ready(ctx context.Context) (controlplane.Health, error)
	Version(ctx context.Context) (controlplane.Version, error)
}

type Server struct {
	cfg               Config
	cp                controlPlane
	logger            uilogging.Logger
	indexPath         string
	appIndexPath      string
	geoIndexPath      string
	providerIndexPath string
	assetsRoot        string
	assets            http.Handler
	applications      []string
	miniApps          []miniAppNavigation
}

func New(cfg Config, cp controlPlane, logger uilogging.Logger) (http.Handler, error) {
	if cp == nil {
		return nil, errors.New("control plane client is required")
	}
	if logger == nil {
		return nil, errors.New("ui logger is required")
	}
	if strings.TrimSpace(cfg.StaticDir) == "" {
		cfg.StaticDir = "dist"
	}
	staticDir := filepath.Clean(cfg.StaticDir)
	var applications []string
	if cfg.CompiledApplications != "" {
		if err := json.Unmarshal([]byte(cfg.CompiledApplications), &applications); err != nil || applications == nil {
			return nil, errors.New("APPLIANCE_UI_COMPILED_APPLICATIONS must be a JSON array of IDs")
		}
	}
	var miniApps []miniAppNavigation
	if cfg.MiniAppNavigation != "" {
		if err := json.Unmarshal([]byte(cfg.MiniAppNavigation), &miniApps); err != nil || miniApps == nil {
			return nil, errors.New("APPLIANCE_UI_MINI_APPS must be a JSON array of app navigation entries")
		}
	}
	cfg.WorkspaceHostsConfigured = cfg.WorkspaceHostsConfigured || cfg.CustomerHost != "" || cfg.ProviderHost != "" || cfg.OperatorHost != ""
	server := &Server{
		cfg:               cfg,
		cp:                cp,
		logger:            logger,
		indexPath:         filepath.Join(staticDir, "index.html"),
		appIndexPath:      filepath.Join(staticDir, "app.html"),
		geoIndexPath:      filepath.Join(staticDir, "geo.html"),
		providerIndexPath: filepath.Join(staticDir, "provider.html"),
		assetsRoot:        staticDir,
		assets:            http.FileServer(http.Dir(staticDir)),
		applications:      applications,
		miniApps:          miniApps,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", server.live)
	mux.HandleFunc("/health/ready", server.ready)
	mux.HandleFunc("/version", server.version)
	mux.HandleFunc("/host-metadata.js", server.hostMetadata)
	mux.HandleFunc("/", server.spa)
	return withTraceContext(chainMiddleware(securityHeaders(mux), logger)), nil
}

func (s *Server) live(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if _, err := s.cp.Ready(r.Context()); err != nil {
		s.logger.WithContext(r.Context()).Warnw("UI readiness check failed", "error", err.Error())
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ready\n"))
}

// version returns the control-plane product version as JSON. Traefik routes
// /version to the UI catch-all (not /api/v1), so the UI host must serve it
// instead of falling through to index.html.
func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	info, err := s.cp.Version(r.Context())
	if err != nil {
		s.logger.WithContext(r.Context()).Warnw("UI version lookup failed", "error", err.Error())
		http.Error(w, "version unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_ = json.NewEncoder(w).Encode(info)
}

func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
	if path == "." {
		path = ""
	}
	// The application bundle owns the application hostname's root. Provider
	// and operator hostnames use the control-plane bundle at root so their
	// host-aware React router can select the correct login surface.
	if matchesWorkspaceHost(r.Host, s.cfg.ProviderHost, "provider.", s.cfg.WorkspaceHostsConfigured) && isProviderHostPath(path) {
		s.serveProviderIndex(w, r)
		return
	}
	if matchesWorkspaceHost(r.Host, s.cfg.OperatorHost, "operator.", s.cfg.WorkspaceHostsConfigured) && path == "" {
		s.serveIndex(w, r)
		return
	}
	if isProviderDocument(path) {
		s.serveProviderIndex(w, r)
		return
	}
	if path == "geo" || strings.HasPrefix(path, "geo/") {
		s.serveGeoIndex(w, r)
		return
	}
	if isApplicationDocument(path) {
		s.serveAppIndex(w, r)
		return
	}
	if path != "" && hasFileExtension(path) {
		s.serveStatic(w, r)
		return
	}
	s.serveIndex(w, r)
}

func normalizedHost(host string) string {
	normalized := strings.ToLower(strings.TrimSpace(host))
	if colon := strings.IndexByte(normalized, ':'); colon >= 0 {
		normalized = normalized[:colon]
	}
	return normalized
}

func matchesWorkspaceHost(host, configured, prefix string, policyConfigured bool) bool {
	if policyConfigured {
		return configured != "" && normalizedHost(host) == normalizedHost(configured)
	}
	return strings.HasPrefix(normalizedHost(host), prefix)
}

// Reuse the existing bootstrap script so all documents receive the same
// install-time host policy without rebuilding target-specific UI assets.
func (s *Server) hostMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	script, err := os.ReadFile(filepath.Join(s.assetsRoot, "host-metadata.js"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var hosts map[string]string
	if s.cfg.WorkspaceHostsConfigured {
		hosts = map[string]string{"provider": s.cfg.ProviderHost, "operator": s.cfg.OperatorHost, "customer": s.cfg.CustomerHost}
	}
	// A map of strings cannot contain an unsupported JSON value. Null preserves
	// conventional host prefixes only for standalone, unconfigured development.
	policy, _ := json.Marshal(hosts)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(append(append([]byte("window.ZON_WORKSPACE_HOSTS="), policy...), []byte(";\n")...))
	if s.applications != nil {
		selection, _ := json.Marshal(s.applications)
		_, _ = w.Write(append(append([]byte("window.ZON_COMPILED_APPLICATIONS="), selection...), []byte(";\n")...))
	}
	if len(s.miniApps) != 0 {
		navigation, _ := json.Marshal(s.miniApps)
		_, _ = w.Write(append(append([]byte("window.ZON_MINI_APPS="), navigation...), []byte(";\n")...))
	}
	_, _ = w.Write(script)
}

func isApplicationDocument(path string) bool {
	return path == "" || path == "app" || strings.HasPrefix(path, "app/")
}

func isProviderDocument(path string) bool {
	return path == "provider" || strings.HasPrefix(path, "provider/")
}

func isProviderHostPath(path string) bool {
	return path == "" || path == "login" || path == "home" || path == "console" || path == "console/login" || isProviderDocument(path)
}

func (s *Server) serveAppIndex(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.appIndexPath); err != nil {
		s.logger.WithContext(r.Context()).Warnw("Application UI static bundle missing", "indexPath", s.appIndexPath, "error", err)
		http.Error(w, "application UI bundle is not available", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, s.appIndexPath)
}

func (s *Server) serveGeoIndex(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.geoIndexPath); err != nil {
		s.logger.WithContext(r.Context()).Warnw("Geo UI static bundle missing", "indexPath", s.geoIndexPath, "error", err)
		http.Error(w, "Geo UI bundle is not available", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, s.geoIndexPath)
}

func (s *Server) serveProviderIndex(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.providerIndexPath); err != nil {
		s.logger.WithContext(r.Context()).Warnw("Provider UI static bundle missing", "indexPath", s.providerIndexPath, "error", err)
		http.Error(w, "provider UI bundle is not available", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, s.providerIndexPath)
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	fullPath := filepath.Join(s.assetsRoot, filepath.Clean(strings.TrimPrefix(r.URL.Path, "/")))
	info, err := os.Stat(fullPath)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if r.URL.Path == "/manifest.webmanifest" || r.URL.Path == "/provider-manifest.webmanifest" || r.URL.Path == "/sw.js" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	s.assets.ServeHTTP(w, r)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	if _, err := os.Stat(s.indexPath); err != nil {
		s.logger.WithContext(r.Context()).Warnw("UI static bundle missing", "indexPath", s.indexPath, "error", err)
		http.Error(w, "ui bundle is not available", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, s.indexPath)
}

func hasFileExtension(path string) bool {
	base := filepath.Base(path)
	return strings.Contains(base, ".")
}

func withTraceContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := strings.TrimSpace(r.Header.Get(ctxutil.TraceIDHeader))
		if traceID == "" {
			var ctx context.Context
			ctx, traceID = ctxutil.EnsureTraceID(r.Context())
			r = r.WithContext(ctx)
		} else {
			r = r.WithContext(ctxutil.WithTraceID(r.Context(), traceID))
		}
		w.Header().Set(ctxutil.TraceIDHeader, traceID)
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		// frame-src/object-src blob: allow in-app PDF and document previews from object URLs.
		// The default Geo-Zone style is hosted by OpenFreeMap. Keep the
		// allow-list narrow so MapLibre can fetch only that provider's style,
		// tiles, glyphs and sprites; VITE_MAP_STYLE can still point at a local
		// appliance style served from 'self'.
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob: https://tiles.openfreemap.org; connect-src 'self' https://tiles.openfreemap.org; font-src 'self'; worker-src 'self' blob:; frame-src 'self' blob:; object-src 'self' blob:; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func chainMiddleware(next http.Handler, logger uilogging.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if shouldSuppressUILog(r.URL.Path) {
			return
		}
		logger.WithContext(r.Context()).Infow("ui request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).String(),
		)
	})
}

func shouldSuppressUILog(path string) bool {
	switch path {
	case "/health/live", "/health/ready", "/version":
		return true
	default:
		return false
	}
}
