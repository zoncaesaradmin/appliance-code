package httpapi

import (
	"appliance-code/sdk/golang/servicehealth"
	"net/http"
)

func (h Handler) operatorOverview(w http.ResponseWriter, r *http.Request) {
	actor, ok := operatorActor(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	result, err := h.Catalog.Overview(r.Context(), actor)
	if !writeOfferingError(w, r, err) {
		status(w, http.StatusOK, result)
	}
}
