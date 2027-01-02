package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
)

type Store interface {
	profileStore
	membershipStore
	toolStore
	directoryStore
	Statistics(context.Context, string) (provider.Statistics, error)
}

type Handler struct {
	Store         Store
	Ready         func(context.Context) error
	InternalAuth  string
	ZonityCatalog providerZonityCatalog
	EnrollWork    func(context.Context, string) error
}

func New(h Handler) (http.Handler, error) {
	if h.Store == nil || len(h.InternalAuth) < 32 {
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
			servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		status(w, http.StatusOK, map[string]string{"service": "provider-svc", "public_api_version": "v1"})
	})
	mux.HandleFunc("/api/provider/v1/provider/me", h.me)
	mux.HandleFunc("/api/provider/v1/provider/tools", h.toolCatalog)
	mux.HandleFunc("/api/provider/v1/provider/eligible-zonities", h.eligibleZonities)
	mux.HandleFunc("/api/provider/v1/provider/providers", h.providers)
	mux.HandleFunc("/api/provider/v1/provider/providers/", h.providerResource)
	mux.HandleFunc("/api/operator/v1/providers", h.operatorProviders)
	mux.HandleFunc("/api/operator/v1/providers/zonity-administrators", h.operatorZonityAdministrators)
	mux.HandleFunc("/api/operator/v1/providers/unit-directory", h.operatorUnitDirectory)
	mux.HandleFunc("/api/operator/v1/providers/zone-creation-requests", h.operatorZoneCreation)
	mux.HandleFunc("/api/operator/v1/providers/zonity-office", h.operatorOfficeTeam)
	mux.HandleFunc("/internal/v1/operator-office-app-auth", h.operatorOfficeAppAuth)
	mux.HandleFunc("/internal/v1/providers/", h.providerAccess)
	mux.HandleFunc("/internal/v1/provider-statistics", h.providerStatistics)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "provider route not found")
	})
	return mux, nil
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
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	if r.Body == nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "JSON body is required")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "invalid JSON")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "invalid JSON")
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

func writeProviderError(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	code, message := http.StatusServiceUnavailable, "provider service unavailable"
	problemCode := "service_unavailable"
	switch {
	case errors.Is(err, provider.ErrInvalid):
		code, message = http.StatusBadRequest, "invalid provider input"
		problemCode = "validation_error"
	case errors.Is(err, provider.ErrForbidden):
		code, message = http.StatusForbidden, "provider access forbidden"
		problemCode = "forbidden"
	case errors.Is(err, provider.ErrZonityMembershipRequired):
		code, message = http.StatusForbidden, "The administrator must be an active member of this Zonity."
		problemCode = "zonity_membership_required"
	case errors.Is(err, provider.ErrNotFound):
		code, message = http.StatusNotFound, "provider not found"
		problemCode = "not_found"
	case errors.Is(err, provider.ErrZonityAdministratorChanged):
		code, message = http.StatusConflict, "The Zonity administrator changed. Review the latest assignment and try again."
		problemCode = "zonity_administrator_changed"
	case errors.Is(err, provider.ErrPrimaryProviderAdmin):
		code, message = http.StatusConflict, "The operator manages the primary administrator for this Zonity."
		problemCode = "primary_provider_administrator"
	case errors.Is(err, provider.ErrInternalProviderName):
		code, message = http.StatusConflict, "The internal provider name is set from the Zonity name."
		problemCode = "internal_provider_name"
	case errors.Is(err, provider.ErrZonityClaimed):
		code, message = http.StatusConflict, "Zonity already has an active internal provider"
		problemCode = "zonity_already_claimed"
	case errors.Is(err, provider.ErrWorkTypeConflict):
		code, message = http.StatusConflict, "This phone is registered for Zonity Admin Team. Sign in with a different number."
		problemCode = "work_type_conflict"
	case errors.Is(err, provider.ErrConflict):
		code, message = http.StatusConflict, "provider profile already exists"
		problemCode = "provider_exists"
	case errors.Is(err, provider.ErrLastAdministrator):
		code, message = http.StatusConflict, "provider must retain an active administrator"
		problemCode = "last_administrator"
	case errors.Is(err, provider.ErrInternalAdminLimit):
		code = http.StatusConflict
		message = fmt.Sprintf("This Zonity can have up to %d active administrators.", provider.MaxInternalProviderAdmins)
		problemCode = "internal_admin_limit"
	}
	servicehealth.WriteProblem(w, r, code, problemCode, http.StatusText(code), message)
	return true
}
