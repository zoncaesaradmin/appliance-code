package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
)

// Called only by the ingress chain after operator ForwardAuth, which removes
// incoming identity headers and authenticates the operator on the original URI.
// The identity service validates Zonity ownership and the installed app binding.
func (h Handler) operatorOfficeAppAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, 403, "Operator app access denied.")
		return
	}
	actor, ok := actorID(r)
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	catalog, catalogOK := h.ZonityCatalog.(*HTTPProviderZonityCatalog)
	if !ok || account == "" || !catalogOK {
		servicehealth.WriteHTTPProblem(w, r, 403, "Operator app access denied.")
		return
	}
	uri, err := url.ParseRequestURI(r.Header.Get("X-Forwarded-Uri"))
	if err != nil || uri.IsAbs() || uri.Host != "" || !strings.HasPrefix(uri.Path, "/api/v1/operator/zonity-apps/") {
		servicehealth.WriteHTTPProblem(w, r, 403, "Operator app access denied.")
		return
	}
	app, tail, has := strings.Cut(strings.TrimPrefix(uri.Path, "/api/v1/operator/zonity-apps/"), "/")
	zones := uri.Query()["zonity_id"]
	if !has || app == "" || tail == "" || len(zones) != 1 || len(uri.Query()["provider_id"]) != 0 {
		servicehealth.WriteHTTPProblem(w, r, 403, "Choose an owned Zonity.")
		return
	}
	body, _ := json.Marshal(map[string]string{"account": account, "actor": actor, "zonity_id": zones[0], "app": app, "method": r.Header.Get("X-Forwarded-Method")})
	var result struct {
		Grant string `json:"grant"`
	}
	status, err := catalog.requestIdentity(r.Context(), http.MethodPost, "/internal/v1/provider-zonities/operator-app-grant", body, &result)
	if err != nil || status != 200 || result.Grant == "" {
		servicehealth.WriteHTTPProblem(w, r, 403, "Operator app access denied.")
		return
	}
	w.Header().Set(zonappgrant.Header, result.Grant)
	w.WriteHeader(200)
}
