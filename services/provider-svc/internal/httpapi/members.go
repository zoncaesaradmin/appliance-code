package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"net/http"
)

type membershipStore interface {
	ListMembers(context.Context, string, string) ([]provider.Membership, error)
	AddMember(context.Context, string, string, provider.AddMemberInput) (provider.Membership, error)
}

func (h Handler) members(w http.ResponseWriter, r *http.Request, actor, providerID string) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Store.ListMembers(r.Context(), actor, providerID)
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusOK, map[string]any{"members": items})
	case http.MethodPost:
		var input struct {
			UserID string `json:"user_id"`
			Role   string `json:"role"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		item, err := h.Store.AddMember(r.Context(), actor, providerID, provider.AddMemberInput{UserID: input.UserID, Role: input.Role})
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusCreated, item)
	default:
		w.Header().Set("Allow", "GET, POST")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}
