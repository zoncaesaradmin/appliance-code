package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/tenants"
)

// TenantHandlers implements the platform-administrator tenant and
// tenant-member management surface. Tenant IDs for member creation come from
// the trusted URL path, never from a browser-selected header or body field.
type TenantHandlers struct {
	Tenants *tenants.Service
}

type tenantResponse struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"displayName"`
	State       string    `json:"state"`
	IsDefault   bool      `json:"isDefault"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func toTenantResponse(tenant storage.Tenant) tenantResponse {
	return tenantResponse{
		ID: tenant.ID, DisplayName: tenant.DisplayName, State: tenant.State,
		IsDefault: tenant.ID == storage.DefaultTenantID,
		CreatedAt: tenant.CreatedAt, UpdatedAt: tenant.UpdatedAt,
	}
}

type createTenantRequest struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

type updateTenantRequest struct {
	DisplayName *string `json:"displayName"`
	State       *string `json:"state"`
}

type createTenantMemberRequest struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func (h *TenantHandlers) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.Tenants.List(r.Context())
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	response := make([]tenantResponse, 0, len(items))
	for _, item := range items {
		response = append(response, toTenantResponse(item))
	}
	writeJSON(w, http.StatusOK, struct {
		Items []tenantResponse `json:"items"`
	}{Items: response})
}

func (h *TenantHandlers) Create(w http.ResponseWriter, r *http.Request) {
	var req createTenantRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	tenant, err := h.Tenants.Create(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), req.ID, req.DisplayName)
	if err != nil {
		WriteValidationProblem(w, r, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, toTenantResponse(tenant))
}

func (h *TenantHandlers) Get(w http.ResponseWriter, r *http.Request) {
	tenant, err := h.Tenants.Get(r.Context(), strings.TrimSpace(r.PathValue("tenantID")))
	if errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Tenant not found", "")
		return
	}
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	writeJSON(w, http.StatusOK, toTenantResponse(tenant))
}

func (h *TenantHandlers) Update(w http.ResponseWriter, r *http.Request) {
	var req updateTenantRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	if req.DisplayName == nil && req.State == nil {
		WriteValidationProblem(w, r, "displayName or state is required", nil)
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	displayName, state := "", ""
	if req.DisplayName != nil {
		displayName = *req.DisplayName
	}
	if req.State != nil {
		state = *req.State
	}
	tenant, err := h.Tenants.Update(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), strings.TrimSpace(r.PathValue("tenantID")), displayName, state)
	if errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Tenant not found", "")
		return
	}
	if err != nil {
		WriteValidationProblem(w, r, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, toTenantResponse(tenant))
}

func (h *TenantHandlers) ListMembers(w http.ResponseWriter, r *http.Request) {
	tenantID := strings.TrimSpace(r.PathValue("tenantID"))
	if _, err := h.Tenants.Get(r.Context(), tenantID); errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Tenant not found", "")
		return
	}
	items, err := h.Tenants.ListMembers(r.Context(), tenantID)
	if err != nil {
		WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Internal server error", "")
		return
	}
	response := make([]operatorResponse, 0, len(items))
	for _, item := range items {
		response = append(response, toOperatorResponse(item))
	}
	writeJSON(w, http.StatusOK, struct {
		Items []operatorResponse `json:"items"`
	}{Items: response})
}

func (h *TenantHandlers) CreateMember(w http.ResponseWriter, r *http.Request) {
	var req createTenantMemberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		WriteValidationProblem(w, r, "invalid request body", nil)
		return
	}
	principal, _ := PrincipalFromContext(r.Context())
	tenantID := strings.TrimSpace(r.PathValue("tenantID"))
	member, err := h.Tenants.CreateMember(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), tenantID, req.Username, req.DisplayName, req.Password)
	if errors.Is(err, storage.ErrNotFound) {
		WriteProblem(w, r, http.StatusNotFound, "not_found", "Tenant not found", "")
		return
	}
	if err != nil {
		WriteValidationProblem(w, r, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, toOperatorResponse(member))
}
