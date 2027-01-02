package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"appliance-code/sdk/golang/approval"
)

type zoneCreationView struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Status      approval.Status `json:"status"`
	Version     int64           `json:"version"`
	RequestedAt time.Time       `json:"requested_at"`
}

func zoneCreationWorkflowView(w approval.Workflow) (zoneCreationView, error) {
	var p zoneCreationPayload
	if err := json.Unmarshal(w.Payload, &p); err != nil {
		return zoneCreationView{}, err
	}
	return zoneCreationView{ID: w.ID, Name: p.RequestedName, Status: w.Status, Version: w.Version, RequestedAt: w.CreatedAt}, nil
}

// Operator scope is supplied only by the trusted provider-service boundary.
func (h HTTPHandler) operatorZoneCreation(w http.ResponseWriter, r *http.Request) {
	if !h.providerZonityServiceAuthorized(w, r) {
		return
	}
	account, actor := r.URL.Query().Get("operator_account_id"), r.URL.Query().Get("actor_id")
	if !operatorAccountIDPattern.MatchString(account) || actor == "" || len(actor) > 128 {
		authError(w, r, http.StatusBadRequest, "Invalid operator scope.")
		return
	}
	if h.Service == nil {
		authError(w, r, http.StatusServiceUnavailable, "Zonity requests are unavailable.")
		return
	}
	store, ok := h.Service.store.(interface {
		ListZoneCreationWorkflows(context.Context, string) ([]approval.Workflow, error)
		ReviewZoneCreationWorkflow(context.Context, string, string, string, approval.Decision) (approval.Workflow, error)
	})
	if !ok {
		authError(w, r, http.StatusServiceUnavailable, "Zonity requests are unavailable.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := store.ListZoneCreationWorkflows(r.Context(), account)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		result := make([]zoneCreationView, 0, len(items))
		for _, item := range items {
			view, err := zoneCreationWorkflowView(item)
			if err != nil {
				approvalWorkflowError(w, r, err)
				return
			}
			result = append(result, view)
		}
		writeAuthJSON(w, http.StatusOK, map[string]any{"requests": result})
	case http.MethodPatch:
		var input struct {
			RequestID string            `json:"request_id"`
			Decision  approval.Decision `json:"decision"`
		}
		if !readUnitJSON(w, r, &input, 8192) {
			return
		}
		if input.RequestID == "" || len(input.RequestID) > 128 {
			approvalWorkflowError(w, r, approval.ErrInvalid)
			return
		}
		result, err := store.ReviewZoneCreationWorkflow(r.Context(), account, actor, input.RequestID, input.Decision)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		view, err := zoneCreationWorkflowView(result)
		if err != nil {
			approvalWorkflowError(w, r, err)
			return
		}
		writeAuthJSON(w, http.StatusOK, view)
	default:
		w.Header().Set("Allow", "GET, PATCH")
		authError(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
	}
}
