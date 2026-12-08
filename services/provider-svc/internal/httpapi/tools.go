package httpapi

import (
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"net/http"
)

type toolStore interface {
	ListToolCatalog(context.Context) ([]provider.ToolDefinition, error)
	ListTools(context.Context, string, string) ([]provider.Tool, error)
	SetTool(context.Context, string, string, string, provider.ToolInput) (provider.Tool, error)
}

func (h Handler) toolCatalog(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	if _, ok := actorID(r); !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.Store.ListToolCatalog(r.Context())
	if writeProviderError(w, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"tools": items})
}

func (h Handler) tools(w http.ResponseWriter, r *http.Request, actor, providerID string, parts []string) {
	if len(parts) == 0 && r.Method == http.MethodGet {
		items, err := h.Store.ListTools(r.Context(), actor, providerID)
		if writeProviderError(w, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"tools": items})
		return
	}
	if len(parts) != 1 || r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Enabled       *bool          `json:"enabled"`
		Configuration map[string]any `json:"configuration"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Enabled == nil {
		status(w, 400, map[string]string{"error": "enabled is required"})
		return
	}
	item, err := h.Store.SetTool(r.Context(), actor, providerID, parts[0], provider.ToolInput{Enabled: *input.Enabled, Configuration: input.Configuration})
	if writeProviderError(w, err) {
		return
	}
	status(w, http.StatusOK, item)
}
