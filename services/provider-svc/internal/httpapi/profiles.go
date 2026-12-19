package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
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
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.List(r.Context(), actor)
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"providers": items})
	case http.MethodPost:
		var input struct {
			Name         *string `json:"name"`
			Description  *string `json:"description"`
			ProviderType string  `json:"provider_type"`
			ZonityID     *string `json:"zonity_id"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
		switch input.ProviderType {
		case "internal":
			if input.ZonityID == nil || input.Name != nil || input.Description != nil {
				writeProviderError(w, r, provider.ErrInvalid)
				return
			}
			h.createInternalProvider(w, r, actor, account, provider.InternalProviderInput{ZonityID: *input.ZonityID})
			return
		case "", "external":
			if input.Name == nil || input.ZonityID != nil {
				writeProviderError(w, r, provider.ErrInvalid)
				return
			}
		default:
			writeProviderError(w, r, provider.ErrInvalid)
			return
		}
		var description string
		if input.Description != nil {
			description = *input.Description
		}
		item, err := h.Store.Create(r.Context(), actor, provider.CreateInput{Name: *input.Name, Description: description, OperatorAccountID: account, EnrollWork: h.EnrollWork})
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h Handler) providerResource(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/provider/v1/provider/providers/")
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 1 || parts[0] == "" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider not found")
		return
	}
	providerID := parts[0]
	if len(parts) == 1 && r.Method != http.MethodGet && r.Method != http.MethodPatch {
		w.Header().Set("Allow", "GET, PATCH")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var input struct {
			Name        *string `json:"name"`
			Description *string `json:"description"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.Update(r.Context(), actor, providerID, provider.UpdateInput{Name: input.Name, Description: input.Description})
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusOK, item)
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		item, err := h.Store.Get(r.Context(), actor, providerID)
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusOK, item)
		return
	}
	if len(parts) == 2 && parts[1] == "settings" {
		h.providerSettings(w, r, actor, providerID)
		return
	}
	if len(parts) >= 2 && parts[1] == "users" {
		if len(parts) != 2 {
			servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider users not found")
			return
		}
		h.members(w, r, actor, providerID)
		return
	}
	if len(parts) >= 2 && parts[1] == "tools" {
		h.tools(w, r, actor, providerID, parts[2:])
		return
	}
	servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider resource not found")
}

func (h Handler) providerSettings(w http.ResponseWriter, r *http.Request, actor, providerID string) {
	w.Header().Set("Cache-Control", "private, no-store")
	var item provider.Provider
	var err error
	switch r.Method {
	case http.MethodGet:
		item, err = h.Store.Get(r.Context(), actor, providerID)
	case http.MethodPatch:
		var settings provider.Settings
		if !decodeJSON(w, r, &settings) {
			return
		}
		item, err = h.Store.Update(r.Context(), actor, providerID, provider.UpdateInput{Settings: &settings})
	default:
		w.Header().Set("Allow", "GET, PATCH")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !writeProviderError(w, r, err) {
		status(w, http.StatusOK, item.Settings)
	}
}

func (h Handler) me(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	item, err := h.Store.Context(r.Context(), actor, r.URL.Query().Get("provider_id"))
	if writeProviderError(w, r, err) {
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) operatorProviders(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	_, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	items, err := h.Store.ListOperator(r.Context(), strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID")))
	if writeProviderError(w, r, err) {
		return
	}
	status(w, http.StatusOK, map[string]any{"providers": items})
}
