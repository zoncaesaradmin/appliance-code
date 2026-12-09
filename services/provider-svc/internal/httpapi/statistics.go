package httpapi

import (
	"crypto/subtle"
	"net/http"

	"appliance-code/sdk/golang/servicehealth"
)

func (h Handler) providerStatistics(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Appliance-Internal-Auth")), []byte(h.InternalAuth)) != 1 {
		servicehealth.WriteHTTPProblem(w, r, 403, "forbidden")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, 405, "method not allowed")
		return
	}
	account := r.URL.Query().Get("operator_account_id")
	// Reject ambiguous/repeated account parameters instead of selecting one.
	if len(r.URL.Query()["operator_account_id"]) != 1 {
		servicehealth.WriteHTTPProblem(w, r, 400, "operator_account_id is required")
		return
	}
	result, err := h.Store.Statistics(r.Context(), account)
	if !writeProviderError(w, r, err) {
		status(w, 200, result)
	}
}
