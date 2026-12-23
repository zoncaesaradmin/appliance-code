package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zoncaesaradmin/platformkit/ctxutil"

	"appliance-code/services/controlplane/internal/logging"
)

const requestIDHeader = "X-Request-Id"

// TraceID assigns or propagates the per-flow trace ID so every request log,
// API exchange record, and downstream client call can be correlated across
// UI and control-plane boundaries.
func TraceID(next http.Handler) http.Handler {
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

// requestIDFromRequest reads the request ID stashed on the request context
// by the RequestID middleware, used by problem responses so every error
// carries a correlation ID.
func requestIDFromRequest(r *http.Request) string {
	id, _ := ctxutil.GetRequestID(r.Context())
	return id
}

// RequestID assigns a UUIDv7 request ID to every request that doesn't
// already carry a trusted one, propagates it on the response header, and
// stores it via platformkit/ctxutil so downstream logger.WithContext calls
// pick it up automatically, matching the convention used across all sibling
// repos.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(requestIDHeader)
		if id == "" {
			id = uuid.Must(uuid.NewV7()).String()
		}
		w.Header().Set(requestIDHeader, id)

		ctx := ctxutil.WithRequestID(r.Context(), id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Recover converts a panic in any downstream handler into a 500
// application/problem+json response instead of crashing the process or
// leaking a stack trace to the client.
func Recover(logger logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					logger.WithContext(r.Context()).Errorw("panic recovered",
						"panic", rec,
						"method", r.Method,
						"path", r.URL.Path,
					)
					WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// statusRecorder captures the status code written by downstream handlers so
// the access-log middleware can report it after the handler returns.
type statusRecorder struct {
	http.ResponseWriter
	status    int
	body      bytes.Buffer
	truncated bool
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	if !s.truncated {
		remaining := traceBodyLimit - s.body.Len()
		if remaining > 0 {
			if len(p) > remaining {
				_, _ = s.body.Write(p[:remaining])
				s.truncated = true
			} else {
				_, _ = s.body.Write(p)
			}
		} else {
			s.truncated = true
		}
	}
	return s.ResponseWriter.Write(p)
}

func (s *statusRecorder) Flush() {
	if flusher, ok := s.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (s *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := s.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}

func (s *statusRecorder) Push(target string, opts *http.PushOptions) error {
	pusher, ok := s.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, opts)
}

// Unwrap lets http.ResponseController see the real connection writer so
// handlers can extend read/write deadlines (large /api/v1/files uploads).
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// AccessLog logs one line per request with method, path, status, duration,
// and request ID at info level so operators can confirm that the control
// plane received and answered a request without needing a debug-only build or
// log-level override.
func AccessLog(logger logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			if shouldSuppressAccessLog(r.URL.Path) {
				return
			}
			logger.WithContext(r.Context()).Infow("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration", time.Since(start).String(),
			)
		})
	}
}

func shouldSuppressAccessLog(path string) bool {
	if shouldTraceAPIExchange(path) {
		return true
	}
	switch path {
	case "/health/live", "/health/ready", "/version":
		return true
	default:
		return false
	}
}

const traceBodyLimit = 4 * 1024

// APIExchangeLog records the redacted request and response summary for public
// REST API calls so operators can confirm exactly what reached the control
// plane and what it returned, without relying on browser-visible UI redirects.
func APIExchangeLog(logger logging.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !shouldTraceAPIExchange(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}

			logBodies := r.URL.Path != "/api/v1/system-backups/configuration" &&
				!strings.HasPrefix(r.URL.Path, "/api/v1/system-backups/configuration/") &&
				!strings.HasPrefix(r.URL.Path, "/api/v1/configuration/")
			var requestSummary, responseSummary any
			if logBodies {
				requestSummary = peekRequestBodyForLog(r)
			}
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			if logBodies {
				responseSummary = summarizeBodyForLog(rec.body.Bytes())
			}

			logger.WithContext(r.Context()).Infow("http api exchange",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration", time.Since(start).String(),
				"request", requestSummary,
				"response", responseSummary,
				"responseTruncated", rec.truncated,
			)
		})
	}
}

func shouldTraceAPIExchange(path string) bool {
	return strings.HasPrefix(path, "/api/v1/")
}

// peekRequestBodyForLog returns a redacted request summary for exchange logs
// without buffering large bodies into memory. Full io.ReadAll here OOMs the
// control-plane pod (512Mi limit) on appliance_files bundle publishes.
func peekRequestBodyForLog(r *http.Request) any {
	if r.Body == nil {
		return nil
	}
	if r.ContentLength > int64(traceBodyLimit) {
		return map[string]any{
			"size":      r.ContentLength,
			"truncated": true,
		}
	}

	limited := io.LimitReader(r.Body, int64(traceBodyLimit)+1)
	buf, err := io.ReadAll(limited)
	if err != nil {
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), r.Body))
		return nil
	}
	if len(buf) > traceBodyLimit {
		// Body continues past the peek window; restore bytes and stream the rest.
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(buf), r.Body))
		size := r.ContentLength
		if size < 0 {
			size = int64(len(buf))
		}
		return map[string]any{
			"size":      size,
			"truncated": true,
		}
	}

	r.Body = io.NopCloser(bytes.NewReader(buf))
	return summarizeBodyForLog(buf)
}

func summarizeBodyForLog(body []byte) any {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil
	}
	if len(body) > traceBodyLimit {
		return map[string]any{
			"size":      len(body),
			"truncated": true,
		}
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err == nil {
		return redactJSONValue(decoded)
	}

	limited := limitBytes(body, 1024)
	return map[string]any{
		"raw":       string(limited),
		"truncated": len(limited) < len(body),
	}
}

func redactJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, child := range typed {
			if isSensitiveTraceKey(key) {
				out[key] = "[REDACTED]"
				continue
			}
			out[key] = redactJSONValue(child)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, child := range typed {
			out[i] = redactJSONValue(child)
		}
		return out
	default:
		return value
	}
}

func isSensitiveTraceKey(key string) bool {
	normalized := strings.ToLower(strings.TrimSpace(key))
	for _, fragment := range []string{"password", "token", "authorization", "secret", "privatekey", "private_key", "credential", "refresh", "cookie"} {
		if strings.Contains(normalized, fragment) {
			return true
		}
	}
	return false
}

func limitBytes(body []byte, max int) []byte {
	if len(body) <= max {
		return body
	}
	return body[:max]
}

// Chain composes middleware in the order given, so Chain(a, b)(handler) runs
// a, then b, then handler.
func Chain(mw ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(final http.Handler) http.Handler {
		for i := len(mw) - 1; i >= 0; i-- {
			final = mw[i](final)
		}
		return final
	}
}
