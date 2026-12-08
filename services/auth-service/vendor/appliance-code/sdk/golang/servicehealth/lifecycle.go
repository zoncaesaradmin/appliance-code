package servicehealth

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// OpenApplicationLog opens the durable service log after checking directory ownership.
// The installer prepares this service-owned directory (2755). Requiring it
// avoids creating root-owned host paths or writing into the container layer.
func OpenApplicationLog(path string) (*os.File, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("application log path must be absolute")
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	owner, ok := dir.Sys().(*syscall.Stat_t)
	if !ok || !dir.IsDir() || int(owner.Uid) != os.Geteuid() || int(owner.Gid) != os.Getegid() || dir.Mode().Perm() != 0755 || dir.Mode()&os.ModeSetgid == 0 {
		return nil, errors.New("application log directory must be service-owned with mode 2755")
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}
	if err := file.Chmod(0644); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// SchemaReadiness combines successful initialization with current database health.
func SchemaReadiness(initialized *atomic.Bool, ping func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if !initialized.Load() {
			return errors.New("schema initialization incomplete")
		}
		return ping(ctx)
	}
}

// Serve runs initialization alongside HTTP and drains both on bounded shutdown.
// Dependency errors are deliberately reduced to fixed messages for safe logging.
func Serve(ctx context.Context, address, buildVersion string, handler http.Handler, initialized *atomic.Bool, initialize func(context.Context) error, logger *slog.Logger) error {
	if initialized == nil || initialize == nil {
		return errors.New("missing schema initialization dependency")
	}
	handler, err := ObserveRequests(handler, logger)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return errors.New("cannot bind HTTP listener")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	initDone := make(chan struct{})
	go func() {
		defer close(initDone)
		if err := initialize(ctx); err == nil {
			initialized.Store(true)
			logger.Info("database_ready")
		} else if ctx.Err() == nil {
			logger.Error("database_initialization_stopped")
		}
	}()
	errs := make(chan error, 1)
	go func() { errs <- server.Serve(listener) }()
	logger.Info("service_started", "version", buildVersion, "address", address)
	var result error
	select {
	case <-ctx.Done():
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			result = errors.New("HTTP server failed")
		}
	}
	cancel()
	initialized.Store(false)
	shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		result = errors.New("HTTP shutdown deadline exceeded")
	}
	select {
	case <-initDone:
	case <-shutdownCtx.Done():
		result = errors.New("database initialization shutdown deadline exceeded")
	}
	initialized.Store(false)
	return result
}

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

type requestIDKey struct{}

// RequestID returns the validated correlation ID established by ObserveRequests.
// Internal HTTP clients forward this value as X-Request-ID across service hops.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// ObserveRequests requires a logger and records redacted request outcomes.
func ObserveRequests(next http.Handler, logger *slog.Logger) (http.Handler, error) {
	if logger == nil || next == nil {
		return nil, errors.New("missing HTTP handler or service logger")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/health/") {
			next.ServeHTTP(w, r)
			return
		}
		// Bound the whole operation, including multiple directory/API calls.
		// Leave time before Serve's write deadline to return a dependency error.
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		r = r.WithContext(ctx)
		requestID := r.Header.Get("X-Request-ID")
		if !requestIDPattern.MatchString(requestID) {
			requestID = rand.Text()
		}
		r.Header.Set("X-Request-ID", requestID)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, requestID))
		w.Header().Set("X-Request-ID", requestID)
		start := time.Now()
		response := &observedResponse{ResponseWriter: w, status: http.StatusOK}
		// Deliberately omit query strings, bodies, cookies and authentication
		// headers. They may contain credentials or private business data.
		logger.InfoContext(r.Context(), "request_received", "request_id", requestID, "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(response, r)
		decision := "accepted"
		if response.status >= 500 {
			decision = "unavailable"
		} else if response.status >= 400 {
			decision = "rejected"
		}
		logger.InfoContext(r.Context(), "request_completed", "request_id", requestID, "method", r.Method, "path", r.URL.Path, "status", response.status, "decision", decision, "duration_ms", time.Since(start).Milliseconds())
	}), nil
}

type observedResponse struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *observedResponse) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *observedResponse) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	if status >= 200 {
		w.status = status
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(status)
}
func (w *observedResponse) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}
