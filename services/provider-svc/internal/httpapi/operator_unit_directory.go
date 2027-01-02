package httpapi

import (
	"io"
	"net/http"
	"net/url"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
)

// Full names can repeat the same long prefix across a published directory.
const maxUnitDirectoryResponse = 4 << 20

func (h Handler) operatorUnitDirectory(w http.ResponseWriter, r *http.Request) {
	h.proxyOperatorZonity(w, r, "/internal/v1/provider-zonities/unit-directory", http.MethodPatch, 2<<20, maxUnitDirectoryResponse)
}

func (h Handler) operatorZoneCreation(w http.ResponseWriter, r *http.Request) {
	h.proxyOperatorZonity(w, r, "/internal/v1/provider-zonities/zone-creation-requests", http.MethodPatch, 8192, 4<<20)
}

func (h Handler) operatorOfficeTeam(w http.ResponseWriter, r *http.Request) {
	h.proxyOperatorZonity(w, r, "/internal/v1/provider-zonities/operator-office", http.MethodPost, 8192, 4<<20)
}

func (h Handler) proxyOperatorZonity(w http.ResponseWriter, r *http.Request, target, writeMethod string, bodyLimit, responseLimit int64) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	catalog, ok := h.ZonityCatalog.(*HTTPProviderZonityCatalog)
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	if !ok || account == "" {
		servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Zonity management is unavailable.")
		return
	}
	if r.Method != http.MethodGet && r.Method != writeMethod {
		w.Header().Set("Allow", "GET, "+writeMethod)
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}

	query := url.Values{"operator_account_id": {account}, "actor_id": {actor}, "zonity_id": {r.URL.Query().Get("zonity_id")}}
	upstream := catalog.origin + target + "?" + query.Encode()
	var body io.Reader
	if r.Method == writeMethod {
		body = http.MaxBytesReader(w, r.Body, bodyLimit)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, upstream, body)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Zonity management is unavailable.")
		return
	}
	req.Header.Set("X-Appliance-Internal-Auth", catalog.key)
	req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
	response, err := catalog.client.Do(req)
	if err != nil {
		servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Zonity management is unavailable.")
		return
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, responseLimit+1))
	if err != nil || int64(len(payload)) > responseLimit {
		servicehealth.WriteHTTPProblem(w, r, http.StatusServiceUnavailable, "Zonity management is unavailable.")
		return
	}
	w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(payload)
}
