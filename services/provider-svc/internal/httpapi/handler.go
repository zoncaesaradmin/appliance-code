package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"appliance-code/services/provider-svc/internal/provider"
)

type Handler struct {
	Store provider.Store
	Ready func(context.Context) error
}

func New(h Handler) (http.Handler, error) {
	if h.Store == nil {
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
	mux.HandleFunc("/api/provider/v1/providers", h.providers)
	mux.HandleFunc("/api/provider/v1/providers/", h.providerResource)
	return mux, nil
}

func (h Handler) providers(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.List(r.Context(), actor, isOperator(r))
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "providers unavailable"})
			return
		}
		status(w, http.StatusOK, map[string]any{"providers": items})
	case http.MethodPost:
		if !isOperator(r) {
			status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
			return
		}
		var input provider.CreateInput
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.Create(r.Context(), actor, input)
		if err != nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider"})
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h Handler) providerResource(w http.ResponseWriter, r *http.Request) {
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/provider/v1/providers/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	providerID := parts[0]
	operator := isOperator(r)
	if len(parts) == 1 && r.Method == http.MethodGet {
		item, err := h.Store.Get(r.Context(), actor, providerID, operator)
		if errors.Is(err, provider.ErrNotFound) || errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider unavailable"})
			return
		}
		status(w, http.StatusOK, item)
		return
	}
	if len(parts) != 2 || parts[1] != "members" {
		status(w, http.StatusNotFound, map[string]string{"error": "provider resource not found"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.ListMembers(r.Context(), actor, providerID, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider members unavailable"})
			return
		}
		status(w, http.StatusOK, map[string]any{"members": items})
	case http.MethodPost:
		var input provider.AddMemberInput
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.AddMember(r.Context(), actor, providerID, input, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider admin access required"})
			return
		}
		if err != nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider member"})
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func actorID(r *http.Request) (string, bool) {
	return strings.TrimSpace(r.Header.Get("X-Appliance-User-Id")), r.Header.Get("X-Appliance-User-Id") != ""
}
func isOperator(r *http.Request) bool {
	return strings.Contains(","+r.Header.Get("X-Appliance-Scopes")+",", ",providers.manage,") || strings.Contains(","+r.Header.Get("X-Appliance-Roles")+",", ",administrator,")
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
