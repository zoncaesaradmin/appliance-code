package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

type directoryStore interface {
	ResolveAccess(context.Context, string, string) (provider.Access, error)
}

func (h Handler) providerAccess(w http.ResponseWriter, r *http.Request) {
	if len(h.InternalAuth) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Appliance-Internal-Auth")), []byte(h.InternalAuth)) != 1 {
		servicehealth.WriteHTTPProblem(w, r, 403, "forbidden")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/internal/v1/providers/")
	item, err := h.Store.ResolveAccess(r.Context(), id, r.URL.Query().Get("actor_id"))
	switch {
	case errors.Is(err, provider.ErrForbidden):
		servicehealth.WriteHTTPProblem(w, r, 403, "provider access forbidden")
	case errors.Is(err, provider.ErrNotFound):
		servicehealth.WriteHTTPProblem(w, r, 404, "provider not found")
	case err != nil:
		servicehealth.WriteHTTPProblem(w, r, 503, "provider unavailable")
	default:
		status(w, 200, item)
	}
}
