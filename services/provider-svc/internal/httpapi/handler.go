package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"appliance-code/services/provider-svc/internal/provider"
)

type Handler struct {
	Store        provider.Store
	Ready        func(context.Context) error
	InternalAuth string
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
	mux.HandleFunc("/api/provider/v1/me", h.me)
	mux.HandleFunc("/api/provider/v1/tools", h.toolCatalog)
	mux.HandleFunc("/api/provider/v1/onboarding/application", h.providerApplication)
	mux.HandleFunc("/api/provider/v1/operator-offerings/", h.providerOperatorOfferingRequest)
	mux.HandleFunc("/api/provider/v1/offering-access/", h.providerOfferingAccess)
	mux.HandleFunc("/api/provider/v1/providers", h.providers)
	mux.HandleFunc("/api/provider/v1/providers/", h.providerResource)
	mux.HandleFunc("/api/operator/v1/provider-applications", h.operatorApplications)
	mux.HandleFunc("/api/operator/v1/provider-applications/", h.operatorApplication)
	mux.HandleFunc("/api/operator/v1/offering-access-requests", h.operatorOfferingAccessRequests)
	mux.HandleFunc("/api/operator/v1/offering-access-requests/", h.operatorOfferingAccessRequest)
	mux.HandleFunc("/api/operator/v1/providers", h.operatorProviders)
	mux.HandleFunc("/internal/v1/provider-channel/events", h.providerChannelEvent)
	return mux, nil
}

func (h Handler) providerChannelEvent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || len(h.InternalAuth) < 32 || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(r.Header.Get("X-Appliance-Internal-Auth"))), []byte(h.InternalAuth)) != 1 {
		status(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	var input struct {
		ChannelID string                `json:"channel_id"`
		Event     provider.ChannelEvent `json:"event"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if err := h.Store.RecordChannelEvent(r.Context(), input.ChannelID, input.Event); err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider channel event"})
		return
	}
	status(w, http.StatusAccepted, map[string]string{"status": "accepted"})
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
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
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
	if len(parts) == 1 && r.Method == http.MethodPatch {
		var input provider.UpdateInput
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.Update(r.Context(), actor, providerID, input, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider admin access required"})
			return
		}
		if errors.Is(err, provider.ErrNotFound) {
			status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
			return
		}
		if err != nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider"})
			return
		}
		status(w, http.StatusOK, item)
		return
	}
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
	if len(parts) >= 2 && (parts[1] == "users" || parts[1] == "members") {
		if len(parts) != 2 {
			status(w, http.StatusNotFound, map[string]string{"error": "provider users not found"})
			return
		}
		h.members(w, r, actor, providerID, operator)
		return
	}
	if len(parts) >= 2 && parts[1] == "tools" {
		h.tools(w, r, actor, providerID, operator, parts[2:])
		return
	}
	if len(parts) >= 2 && parts[1] == "channels" {
		h.channels(w, r, actor, providerID, operator, parts[2:])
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
	item, err := h.Store.Context(r.Context(), actor, isOperator(r))
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
		return
	}
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider context unavailable"})
		return
	}
	status(w, http.StatusOK, item)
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
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "business tool catalog unavailable"})
		return
	}
	status(w, http.StatusOK, map[string]any{"tools": items})
}

func (h Handler) providerApplication(w http.ResponseWriter, r *http.Request) {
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
		item, err := h.Store.GetApplication(r.Context(), actor)
		if errors.Is(err, provider.ErrNotFound) {
			status(w, http.StatusNotFound, map[string]string{"error": "provider application not found"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider application unavailable"})
			return
		}
		status(w, http.StatusOK, item)
	case http.MethodPost:
		var input provider.ApplicationInput
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.SubmitApplication(r.Context(), actor, input)
		if err != nil {
			status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider application"})
			return
		}
		status(w, http.StatusOK, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h Handler) providerOfferingAccess(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	providerID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering-access/"), "/")
	if !idLike(providerID) {
		status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if r.Method == http.MethodGet {
		items, err := h.Store.ListOfferingAccess(r.Context(), actor, providerID, false)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "offering access unavailable"})
			return
		}
		status(w, http.StatusOK, map[string]any{"requests": items})
		return
	}
	w.Header().Set("Allow", "GET")
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func (h Handler) providerOperatorOfferingRequest(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider audience required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/operator-offerings/"), "/")
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != "request" || parts[0] == "" || r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		ProviderID string `json:"provider_id"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.Store.RequestOfferingAccess(r.Context(), actor, strings.TrimSpace(input.ProviderID), parts[0])
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider admin access required"})
		return
	}
	if errors.Is(err, provider.ErrNotFound) {
		status(w, http.StatusNotFound, map[string]string{"error": "provider not found"})
		return
	}
	if errors.Is(err, provider.ErrConflict) {
		status(w, http.StatusConflict, map[string]string{"error": "offering access request already exists"})
		return
	}
	if err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid offering access request"})
		return
	}
	status(w, http.StatusCreated, item)
}

func (h Handler) operatorApplications(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.Store.ListApplications(r.Context(), actor, true)
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider applications unavailable"})
		return
	}
	status(w, http.StatusOK, map[string]any{"applications": items})
}

func (h Handler) operatorApplication(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	applicationID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/operator/v1/provider-applications/"), "/")
	if !idLike(applicationID) || r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.Store.ReviewApplication(r.Context(), actor, strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID")), applicationID, input.Status, input.Reason)
	if errors.Is(err, provider.ErrNotFound) {
		status(w, http.StatusNotFound, map[string]string{"error": "provider application not found"})
		return
	}
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	if err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider application review"})
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) operatorOfferingAccessRequests(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	operatorAccountID := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	filter := strings.TrimSpace(r.URL.Query().Get("status"))
	if filter != "" && filter != "pending" && filter != "approved" && filter != "rejected" {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid offering access status filter"})
		return
	}
	items, err := h.Store.ListOfferingAccessRequests(r.Context(), actor, operatorAccountID, filter)
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "offering access requests unavailable"})
		return
	}
	status(w, http.StatusOK, map[string]any{"requests": items})
}

func (h Handler) operatorOfferingAccessRequest(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	requestID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/operator/v1/offering-access-requests/"), "/")
	if !idLike(requestID) || r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.Store.ReviewOfferingAccess(r.Context(), actor, strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID")), requestID, input.Status, input.Reason)
	if errors.Is(err, provider.ErrNotFound) {
		status(w, http.StatusNotFound, map[string]string{"error": "offering access request not found"})
		return
	}
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	if err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid offering access review"})
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) operatorProviders(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, http.StatusForbidden, map[string]string{"error": "operator access required"})
		return
	}
	actor, ok := actorID(r)
	if !ok {
		status(w, http.StatusUnauthorized, map[string]string{"error": "sign in required"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := h.Store.List(r.Context(), actor, true)
	if err != nil {
		status(w, http.StatusServiceUnavailable, map[string]string{"error": "providers unavailable"})
		return
	}
	status(w, http.StatusOK, map[string]any{"providers": items})
}

func (h Handler) members(w http.ResponseWriter, r *http.Request, actor, providerID string, operator bool) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.ListMembers(r.Context(), actor, providerID, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider users unavailable"})
			return
		}
		status(w, http.StatusOK, map[string]any{"users": items, "members": items})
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
			status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider user"})
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h Handler) tools(w http.ResponseWriter, r *http.Request, actor, providerID string, operator bool, parts []string) {
	if len(parts) == 0 && r.Method == http.MethodGet {
		items, err := h.Store.ListTools(r.Context(), actor, providerID, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider tools unavailable"})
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
	var input provider.ToolInput
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.Store.SetTool(r.Context(), actor, providerID, parts[0], input, operator)
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider admin access required"})
		return
	}
	if err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider tool"})
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) channels(w http.ResponseWriter, r *http.Request, actor, providerID string, operator bool, parts []string) {
	if len(parts) == 0 && r.Method == http.MethodGet {
		items, err := h.Store.ListChannels(r.Context(), actor, providerID, operator)
		if errors.Is(err, provider.ErrForbidden) {
			status(w, http.StatusForbidden, map[string]string{"error": "provider access forbidden"})
			return
		}
		if err != nil {
			status(w, http.StatusServiceUnavailable, map[string]string{"error": "provider channels unavailable"})
			return
		}
		status(w, http.StatusOK, map[string]any{"channels": items})
		return
	}
	if len(parts) != 0 || r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input provider.ChannelBindingInput
	if !decodeJSON(w, r, &input) {
		return
	}
	item, err := h.Store.SetChannel(r.Context(), actor, providerID, input, operator)
	if errors.Is(err, provider.ErrForbidden) {
		status(w, http.StatusForbidden, map[string]string{"error": "provider admin access required"})
		return
	}
	if err != nil {
		status(w, http.StatusBadRequest, map[string]string{"error": "invalid provider channel"})
		return
	}
	status(w, http.StatusCreated, item)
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
