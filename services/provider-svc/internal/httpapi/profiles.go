package httpapi

import (
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"net/http"
	"strings"
)

type profileStore interface {
	List(context.Context, string) ([]provider.Provider, error)
	Create(context.Context, string, provider.CreateInput) (provider.Provider, error)
	Get(context.Context, string, string) (provider.Provider, error)
	Update(context.Context, string, string, provider.UpdateInput) (provider.Provider, error)
	Context(context.Context, string, string) (provider.Context, error)
	ListOperator(context.Context, string) ([]provider.Provider, error)
}

func (h Handler) providers(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.List(r.Context(), actor)
		if writeProviderError(w, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"providers": items})
	case http.MethodPost:
		var input provider.CreateInput
		if !decodeJSON(w, r, &input) {
			return
		}
		input.OperatorAccountID = strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
		item, err := h.Store.Create(r.Context(), actor, input)
		if writeProviderError(w, err) {
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h Handler) providerResource(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/provider/v1/provider/providers/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	providerID := parts[0]
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var input provider.UpdateInput
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.Update(r.Context(), actor, providerID, input)
		if writeProviderError(w, err) {
			return
		}
		status(w, http.StatusOK, item)
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		item, err := h.Store.Get(r.Context(), actor, providerID)
		if writeProviderError(w, err) {
			return
		}
		status(w, http.StatusOK, item)
		return
	}
	if len(parts) >= 2 && parts[1] == "users" {
		if len(parts) != 2 {
			status(w, http.StatusNotFound, map[string]string{"error": "provider users not found"})
			return
		}
		h.members(w, r, actor, providerID)
		return
	}
	if len(parts) >= 2 && parts[1] == "tools" {
		h.tools(w, r, actor, providerID, parts[2:])
		return
	}
	status(w, http.StatusNotFound, map[string]string{"error": "provider resource not found"})
}

func (h Handler) me(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	item, err := h.Store.Context(r.Context(), actor, r.URL.Query().Get("provider_id"))
	if writeProviderError(w, err) {
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) operatorProviders(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	_, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.Store.ListOperator(r.Context(), strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID")))
	if writeProviderError(w, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"providers": items})
}
