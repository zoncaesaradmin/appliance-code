package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"net/http"
	"strings"
)

type CatalogStore interface {
	ResolveProviderAccount(context.Context, string, string) (string, error)
	Overview(context.Context, string) (foundation.OperatorOverview, error)
	ListCatalog(context.Context, string, bool) ([]foundation.CatalogOffering, error)
	SetCatalogEnabledBulk(context.Context, string, []foundation.CatalogUpdate, bool) ([]foundation.CatalogOffering, error)
	ListProviderCatalog(context.Context, string, string, foundation.PageQuery) (foundation.CatalogPage, error)
	ListCatalogPage(context.Context, string, bool, foundation.PageQuery) (foundation.CatalogPage, error)
}

func (h Handler) providerOperatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Appliance-Auth-Audience")), "provider") {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, err := userID(r)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	provider := strings.TrimSpace(r.URL.Query().Get("provider_id"))
	if provider == "" {
		servicehealth.WriteHTTPProblem(w, r, 400, "provider_id is required")
		return
	}
	q, ok := pageQuery(w, r)
	if !ok {
		return
	}
	items, err := h.Catalog.ListProviderCatalog(r.Context(), actor, provider, q)
	if writeOfferingError(w, r, err) {
		return
	}
	status(w, http.StatusOK, items)
}

func (h Handler) operatorOfferings(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	actor, err := userID(r)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if r.Method == http.MethodGet {
		q, ok := pageQuery(w, r)
		if !ok {
			return
		}
		items, err := h.Catalog.ListCatalogPage(r.Context(), actor, true, q)
		if writeOfferingError(w, r, err) {
			return
		}
		status(w, http.StatusOK, items)
		return
	}
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "GET, PUT")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input struct {
		Offerings []struct {
			Slug         string `json:"slug"`
			ProviderType string `json:"provider_type"`
			Enabled      *bool  `json:"enabled"`
			Version      *int64 `json:"version"`
		} `json:"offerings"`
	}
	if err := decodeJSON(w, r, &input, 64<<10); err != nil {
		return
	}
	if len(input.Offerings) == 0 {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "offerings are required")
		return
	}
	updates := make([]foundation.CatalogUpdate, 0, len(input.Offerings))
	for _, item := range input.Offerings {
		if item.Enabled == nil || item.Version == nil {
			servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "each offering enabled state and version are required")
			return
		}
		updates = append(updates, foundation.CatalogUpdate{Slug: strings.TrimSpace(item.Slug), ProviderType: item.ProviderType, Enabled: *item.Enabled, Version: *item.Version})
	}
	items, err := h.Catalog.SetCatalogEnabledBulk(r.Context(), actor, updates, true)
	if writeOfferingError(w, r, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"offerings": items})
}
