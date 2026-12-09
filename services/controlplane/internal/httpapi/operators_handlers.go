package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
)

// OperatorHandlers implements the operator-user management HTTP surface.
type OperatorHandlers struct {
	Operators *operators.Service
	Roles     *roles.Service
}

type operatorResponse struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"displayName"`
	State       string    `json:"state"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func toOperatorResponse(u storage.OperatorUser) operatorResponse {
	return operatorResponse{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, State: string(u.State),
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

type createOperatorRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *OperatorHandlers) Create(w http.ResponseWriter, r *http.Request) {
	var req createOperatorRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}

	principal, ok := operatorAccountPrincipal(w, r)
	if !ok {
		return
	}
	user, err := h.Operators.CreateOperatorUser(
		r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr),
		principal.OperatorAccountID, req.Username, req.Username, req.Password,
	)
	if err != nil {
		WriteValidationProblem(w, r, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, toOperatorResponse(user))
}

// CreateUser preserves the administrator's general control-plane user
// workflow. Unlike Create, it deliberately does not create an operator
// account membership or grant the operator-member role.
func (h *OperatorHandlers) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createOperatorRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	user, err := h.Operators.Create(
		r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), req.Username, req.Username, req.Password,
	)
	if err != nil {
		WriteValidationProblem(w, r, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, toOperatorResponse(user))
}

func (h *OperatorHandlers) List(w http.ResponseWriter, r *http.Request) {
	principal, ok := operatorAccountPrincipal(w, r)
	if !ok {
		return
	}
	list, err := h.Operators.ListOperatorUsers(r.Context(), principal.OperatorAccountID)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	items := make([]operatorResponse, len(list))
	for i, u := range list {
		items[i] = toOperatorResponse(u)
	}
	writeJSON(w, http.StatusOK, struct {
		Items []operatorResponse `json:"items"`
	}{Items: items})
}

// Provisioning requires the account resolved by authentication even for an
// appliance administrator. A browser header cannot supply this context.
func operatorAccountPrincipal(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok || strings.TrimSpace(principal.OperatorAccountID) == "" {
		WriteProblem(w, r, http.StatusForbidden, "forbidden", "Forbidden", "operator account scope required")
		return Principal{}, false
	}
	return principal, true
}

func (h *OperatorHandlers) ListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := h.Operators.List(r.Context())
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	items := make([]operatorResponse, len(list))
	for i, u := range list {
		items[i] = toOperatorResponse(u)
	}
	writeJSON(w, http.StatusOK, struct {
		Items []operatorResponse `json:"items"`
	}{Items: items})
}

func (h *OperatorHandlers) Get(w http.ResponseWriter, r *http.Request) {
	user, err := h.Operators.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Operator not found", "")
		return
	}
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(user))
}

type patchOperatorRequest struct {
	DisplayName *string `json:"displayName"`
}

func (h *OperatorHandlers) Patch(w http.ResponseWriter, r *http.Request) {
	var req patchOperatorRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	if req.DisplayName == nil {
		WriteValidationProblem(w, r, "displayName is the only mutable field", nil)
		return
	}

	principal, _ := PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if _, err := h.Operators.Get(r.Context(), id); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	if err := h.Operators.UpdateDisplayName(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), id, *req.DisplayName); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	user, err := h.Operators.Get(r.Context(), id)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	writeJSON(w, http.StatusOK, toOperatorResponse(user))
}

func (h *OperatorHandlers) Disable(w http.ResponseWriter, r *http.Request) {
	principal, _ := PrincipalFromContext(r.Context())
	if _, err := h.Operators.Get(r.Context(), r.PathValue("id")); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	err := h.Operators.Disable(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), r.PathValue("id"))
	if errors.Is(err, operators.ErrLastAdministrator) {
		WriteProblem(w, r, http.StatusConflict, "last_administrator", "Cannot disable the last enabled administrator", "")
		return
	}
	if err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *OperatorHandlers) Enable(w http.ResponseWriter, r *http.Request) {
	principal, _ := PrincipalFromContext(r.Context())
	if _, err := h.Operators.Get(r.Context(), r.PathValue("id")); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	if err := h.Operators.Enable(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), r.PathValue("id")); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type passwordResetResponse struct {
	ResetCredential string `json:"resetCredential"`
}

func (h *OperatorHandlers) PasswordReset(w http.ResponseWriter, r *http.Request) {
	principal, _ := PrincipalFromContext(r.Context())
	if _, err := h.Operators.Get(r.Context(), r.PathValue("id")); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	raw, err := h.Operators.InitiatePasswordReset(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), r.PathValue("id"))
	if err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, passwordResetResponse{ResetCredential: raw})
}

func (h *OperatorHandlers) Unlock(w http.ResponseWriter, r *http.Request) {
	principal, _ := PrincipalFromContext(r.Context())
	user, err := h.Operators.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Operator not found", "")
		return
	}
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	if err := h.Operators.Unlock(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), user.Username); err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type setUserRolesRequest struct {
	RoleIDs []string `json:"roleIds"`
}

func (h *OperatorHandlers) SetRoles(w http.ResponseWriter, r *http.Request) {
	var req setUserRolesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	if _, err := h.Operators.Get(r.Context(), r.PathValue("id")); err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	err := h.Roles.SetOperatorRoles(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), r.PathValue("id"), req.RoleIDs)
	if errors.Is(err, roles.ErrLastAdministrator) {
		WriteProblem(w, r, http.StatusConflict, "last_administrator", "Cannot remove the last enabled administrator", "")
		return
	}
	if err != nil {
		writeUserMutationError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeUserMutationError maps the known sentinel errors these handlers can
// see to their HTTP status; anything else is an unexpected internal
// failure rather than a validation error, since these mutation paths don't
// return plain validation errors the way Create does.
func writeUserMutationError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Operator not found", "")
	case errors.Is(err, operators.ErrInvalidResetCredential):
		WriteProblem(w, r, http.StatusBadRequest, "invalid_reset_credential", err.Error(), "")
	default:
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
	}
}
