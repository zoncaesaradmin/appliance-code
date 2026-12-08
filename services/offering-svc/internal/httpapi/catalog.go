package httpapi

import (
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"net/http"
	"strings"
)

type CatalogStore interface {
	ListCatalog(context.Context, string, bool) ([]foundation.CatalogOffering, error)
	SetCatalogEnabledBulk(context.Context, string, []foundation.CatalogUpdate, bool) ([]foundation.CatalogOffering, error)
	ListProviderCatalog(context.Context, string, string, foundation.PageQuery) (foundation.CatalogPage, error)
	ListCatalogPage(context.Context, string, bool, foundation.PageQuery) (foundation.CatalogPage, error)
}

func (h Handler) providerOperatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider") {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	provider := strings.TrimSpace(r.URL.Query().Get("provider_id"))
	if provider == "" {
		status(w, 400, map[string]string{"error": "provider_id is required"})
		return
	}
	q, ok := pageQuery(w, r)
	if !ok {
		return
	}
	items, err := h.Catalog.ListProviderCatalog(r.Context(), actor, provider, q)
	if writeOfferingError(w, err) {
		return
	}
	status(w, http.StatusOK, items)
}

func (h Handler) operatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, err := userID(r)
	if err != nil {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method == http.MethodGet {
		q, ok := pageQuery(w, r)
		if !ok {
			return
		}
		items, err := h.Catalog.ListCatalogPage(r.Context(), actor, true, q)
		if writeOfferingError(w, err) {
			return
		}
		status(w, http.StatusOK, items)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Offerings []struct {
			Slug    string `json:"slug"`
			Enabled *bool  `json:"enabled"`
			Version *int64 `json:"version"`
		} `json:"offerings"`
	}
	if err := decodeJSON(w, r, &input, 64<<10); err != nil {
		return
	}
	if len(input.Offerings) == 0 {
		status(w, http.StatusBadRequest, map[string]string{"error": "offerings are required"})
		return
	}
	updates := make([]foundation.CatalogUpdate, 0, len(input.Offerings))
	for _, item := range input.Offerings {
		if item.Enabled == nil || item.Version == nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "each offering enabled state and version are required"})
			return
		}
		updates = append(updates, foundation.CatalogUpdate{Slug: strings.TrimSpace(item.Slug), Enabled: *item.Enabled, Version: *item.Version})
	}
	items, err := h.Catalog.SetCatalogEnabledBulk(r.Context(), actor, updates, true)
	if writeOfferingError(w, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}
