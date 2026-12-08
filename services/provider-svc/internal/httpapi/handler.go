package httpapi

import (
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

type Store interface {
	profileStore
	membershipStore
	toolStore
	directoryStore
}

type Handler struct {
	Store        Store
	Ready        func(context.Context) error
	InternalAuth string
}

func New(h Handler) (http.Handler, error) {
	if h.Store == nil || len(h.InternalAuth) < 32 {
		return nil, errors.New("invalid provider HTTP handler")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health/live", func(w http.ResponseWriter, r *http.Request) {
		status(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
		if h.Ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if err := h.Ready(ctx); err != nil {
				status(w, http.StatusServiceUnavailable, map[string]string{"status": "unready"})
				return
			}
		}
		status(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	mux.HandleFunc("/api/provider/v1/release", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		status(w, http.StatusOK, map[string]string{"service": "provider-svc", "public_api_version": "v1"})
	})
	mux.HandleFunc("/api/provider/v1/provider/me", h.me)
	mux.HandleFunc("/api/provider/v1/provider/tools", h.toolCatalog)
	mux.HandleFunc("/api/provider/v1/provider/providers", h.providers)
	mux.HandleFunc("/api/provider/v1/provider/providers/", h.providerResource)
	mux.HandleFunc("/api/operator/v1/providers", h.operatorProviders)
	mux.HandleFunc("/internal/v1/providers/", h.providerAccess)
	return mux, nil
}

func actorID(r *http.Request) (string, bool) {
	actor := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-User-ID"))
	return actor, actor != ""
}
func isOperator(r *http.Request) bool {
	return strings.Contains(","+r.Header.Get("X-Appliance-Scopes")+",", ",providers.manage,") || strings.Contains(","+r.Header.Get("X-Appliance-Roles")+",", ",administrator,")
}

func providerAudience(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider")
}

func operatorAudience(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "operator")
}

func idLike(value string) bool {
	return len(value) == 32 && strings.Trim(value, "0123456789abcdef") == ""
}
func decodeJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return false
	}
	return true
}
func status(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProviderError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code, message := http.StatusServiceUnavailable, "provider service unavailable"
	switch {
	case errors.Is(err, provider.ErrInvalid):
		code, message = http.StatusBadRequest, "invalid provider input"
	case errors.Is(err, provider.ErrForbidden):
		code, message = http.StatusForbidden, "provider access forbidden"
	case errors.Is(err, provider.ErrNotFound):
		code, message = http.StatusNotFound, "provider not found"
	case errors.Is(err, provider.ErrConflict):
		code, message = http.StatusConflict, "provider profile already exists"
	case errors.Is(err, provider.ErrLastAdministrator):
		code, message = http.StatusConflict, "provider must retain an active administrator"
	}
	status(w, code, map[string]string{"error": message})
	return true
}
