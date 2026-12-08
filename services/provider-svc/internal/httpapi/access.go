package httpapi

import (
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
		status(w, 403, map[string]string{"error": "forbidden"})
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		status(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/internal/v1/providers/")
	item, err := h.Store.ResolveAccess(r.Context(), id, r.URL.Query().Get("actor_id"))
	switch {
	case errors.Is(err, provider.ErrForbidden):
		status(w, 403, map[string]string{"error": "provider access forbidden"})
	case errors.Is(err, provider.ErrNotFound):
		status(w, 404, map[string]string{"error": "provider not found"})
	case err != nil:
		status(w, 503, map[string]string{"error": "provider unavailable"})
	default:
		status(w, 200, item)
	}
}
