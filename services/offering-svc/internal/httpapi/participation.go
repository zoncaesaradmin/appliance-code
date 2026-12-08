package httpapi

import (
	"appliance-code/sdk/golang/approval"
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"errors"
	"net/http"
	"strings"
)

type ParticipationStore interface {
	ListOfferingAccess(context.Context, string, string, foundation.PageQuery) (foundation.RequestPage, error)
	RequestOfferingAccess(context.Context, string, string, string, string) (foundation.AccessRequest, error)
	SetOfferingAccess(context.Context, string, string, string, bool) (foundation.AccessRequest, error)
	ListAccessRequests(context.Context, string, foundation.PageQuery) (foundation.RequestPage, error)
	ReviewOfferingAccess(context.Context, string, string, approval.Decision) (foundation.AccessRequest, error)
}

func providerActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Header.Get("X-Appliance-Auth-Audience") != "provider" {
		status(w, 403, map[string]string{"error": "provider audience required"})
		return "", false
	}
	actor, err := userID(r)
	if err != nil {
		status(w, 401, map[string]string{"error": "sign in required"})
		return "", false
	}
	return actor, true
}
func operatorActor(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !operatorAudience(r) || !isOperator(r) {
		status(w, 403, map[string]string{"error": "operator access required"})
		return "", false
	}
	actor, err := userID(r)
	if err != nil {
		status(w, 401, map[string]string{"error": "sign in required"})
		return "", false
	}
	return actor, true
}
func (h Handler) providerAccess(w http.ResponseWriter, r *http.Request) {
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering/offering-access/"), "/"), "/")
	if len(parts) == 1 && r.Method == http.MethodGet {
		q, ok := pageQuery(w, r)
		if !ok {
			return
		}
		items, err := h.Participation.ListOfferingAccess(r.Context(), actor, parts[0], q)
		if !writeOfferingError(w, err) {
			status(w, 200, items)
		}
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPatch {
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if decodeJSON(w, r, &input, 1024) != nil {
			return
		}
		if input.Enabled == nil {
			status(w, 400, map[string]string{"error": "enabled is required"})
			return
		}
		item, err := h.Participation.SetOfferingAccess(r.Context(), actor, parts[0], parts[1], *input.Enabled)
		if !writeOfferingError(w, err) {
			status(w, 200, item)
		}
		return
	}
	status(w, 404, map[string]string{"error": "offering access route not found"})
}
func (h Handler) participationRequest(w http.ResponseWriter, r *http.Request) {
	actor, ok := providerActor(w, r)
	if !ok {
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/provider/v1/offering/operator-offerings/"), "/"), "/")
	if len(parts) != 2 || parts[1] != "request" {
		status(w, 404, map[string]string{"error": "request route not found"})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		status(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var input struct {
		ProviderID string `json:"provider_id"`
		Reason     string `json:"reason"`
	}
	if decodeJSON(w, r, &input, 16<<10) != nil {
		return
	}
	item, err := h.Participation.RequestOfferingAccess(r.Context(), actor, input.ProviderID, parts[0], input.Reason)
	if !writeOfferingError(w, err) {
		status(w, 201, item)
	}
}
func (h Handler) operatorAccessRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := operatorActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		status(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	q, ok := pageQuery(w, r)
	if !ok {
		return
	}
	items, err := h.Participation.ListAccessRequests(r.Context(), actor, q)
	if !writeOfferingError(w, err) {
		status(w, 200, items)
	}
}
func (h Handler) operatorAccessDecision(w http.ResponseWriter, r *http.Request) {
	actor, ok := operatorActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		status(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var input approval.Decision
	if decodeJSON(w, r, &input, 16<<10) != nil {
		return
	}
	item, err := h.Participation.ReviewOfferingAccess(r.Context(), actor, strings.TrimPrefix(r.URL.Path, "/api/operator/v1/offering-access-requests/"), input)
	if errors.Is(err, approval.ErrConflict) {
		status(w, 409, map[string]string{"error": "approval decision conflict"})
		return
	}
	if errors.Is(err, approval.ErrInvalid) {
		status(w, 400, map[string]string{"error": "invalid approval decision"})
		return
	}
	if !writeOfferingError(w, err) {
		status(w, 200, item)
	}
}
