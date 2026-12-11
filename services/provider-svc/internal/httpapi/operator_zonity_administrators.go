package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
)

const identityOperatorZonitiesPath = "/internal/v1/provider-zonities/operator"

var administratorPhonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

type zonityAdministratorStore interface {
	ZonityAdministrators(context.Context, string, []provider.ManagedZonity) ([]provider.ZonityAdministrator, error)
	AssignZonityAdministrator(context.Context, string, string, string, string, provider.ManagedZonity) (provider.ZonityAdministrator, error)
}

type operatorZonityCatalog interface {
	ListOperatorZonities(context.Context, url.Values) (eligibleZonityPage, int, error)
	ResolveOperatorZonityAdministrator(context.Context, string, string, string) (resolvedZonityAdministrator, int, error)
}

type resolvedZonityAdministrator struct {
	Zonity provider.ManagedZonity `json:"zonity"`
	UserID string                 `json:"application_user_id"`
}

func (v *HTTPProviderZonityCatalog) ListOperatorZonities(ctx context.Context, query url.Values) (eligibleZonityPage, int, error) {
	var page eligibleZonityPage
	code, err := v.readIdentity(ctx, identityOperatorZonitiesPath, query, &page)
	if err == nil && page.Zonities == nil {
		err = provider.ErrUnavailable
	}
	return page, code, err
}

func (v *HTTPProviderZonityCatalog) ResolveOperatorZonityAdministrator(ctx context.Context, account, zonityID, phone string) (resolvedZonityAdministrator, int, error) {
	body, err := json.Marshal(map[string]string{"operator_account_id": account, "zonity_id": zonityID, "phone": phone})
	if err != nil {
		return resolvedZonityAdministrator{}, 0, err
	}
	var resolved resolvedZonityAdministrator
	code, err := v.requestIdentity(ctx, http.MethodPost, identityOperatorZonitiesPath, body, &resolved)
	if err == nil && (resolved.Zonity.ID != zonityID || strings.TrimSpace(resolved.Zonity.Name) == "" || !idLike(resolved.UserID)) {
		err = provider.ErrUnavailable
	}
	return resolved, code, err
}

func (h Handler) operatorZonityAdministrators(w http.ResponseWriter, r *http.Request) {
	if !operatorAudience(r) || !isOperator(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "operator access required")
		return
	}
	operator, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	if account == "" {
		writeProviderError(w, r, provider.ErrForbidden)
		return
	}
	store, storeOK := h.Store.(zonityAdministratorStore)
	catalog, catalogOK := h.ZonityCatalog.(operatorZonityCatalog)
	if !storeOK || !catalogOK {
		writeProviderError(w, r, provider.ErrUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		query := url.Values{"operator_account_id": {account}}
		values := r.URL.Query()
		for _, field := range []string{"q", "offset"} {
			if values.Has(field) {
				query.Set(field, values.Get(field))
			}
		}
		page, code, err := catalog.ListOperatorZonities(r.Context(), query)
		if code == http.StatusBadRequest {
			writeProviderError(w, r, provider.ErrInvalid)
			return
		}
		if writeProviderError(w, r, err) {
			return
		}
		zones, err := store.ZonityAdministrators(r.Context(), account, page.Zonities)
		if writeProviderError(w, r, err) {
			return
		}
		status(w, http.StatusOK, struct {
			Zonities       []provider.ZonityAdministrator `json:"zonities"`
			NextOffset     *int                           `json:"next_offset,omitempty"`
			PreviousOffset *int                           `json:"previous_offset,omitempty"`
		}{zones, page.NextOffset, page.PreviousOffset})
	case http.MethodPut:
		h.assignOperatorZonityAdministrator(w, r, store, catalog, operator, account)
	default:
		w.Header().Set("Allow", "GET, PUT")
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h Handler) assignOperatorZonityAdministrator(w http.ResponseWriter, r *http.Request, store zonityAdministratorStore, catalog operatorZonityCatalog, operator, account string) {
	var input struct {
		ZonityID string `json:"zonity_id"`
		Phone    string `json:"phone"`
		Revision string `json:"revision"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if !administratorPhonePattern.MatchString(phone) || input.Revision == "" || len(input.Revision) > 64 {
		servicehealth.WriteHTTPProblem(w, r, http.StatusBadRequest, "Enter a mobile number with its country code and select a Zonity.")
		return
	}
	// Reject a stale edit before looking up the phone. The store
	// checks again while holding the provider lock to cover concurrent writes.
	current, err := store.ZonityAdministrators(r.Context(), account, []provider.ManagedZonity{{ID: input.ZonityID}})
	if writeProviderError(w, r, err) {
		return
	}
	if len(current) != 1 || current[0].Revision != input.Revision {
		writeProviderError(w, r, provider.ErrZonityAdministratorChanged)
		return
	}
	resolved, code, err := catalog.ResolveOperatorZonityAdministrator(r.Context(), account, input.ZonityID, phone)
	switch code {
	case http.StatusBadRequest:
		writeProviderError(w, r, provider.ErrInvalid)
		return
	case http.StatusNotFound:
		servicehealth.WriteHTTPProblem(w, r, http.StatusNotFound, "This Zonity is unavailable for administrator assignment.")
		return
	case http.StatusConflict:
		servicehealth.WriteHTTPProblem(w, r, http.StatusConflict, "This account is suspended.")
		return
	case http.StatusUnprocessableEntity:
		writeProviderError(w, r, provider.ErrZonityMembershipRequired)
		return
	}
	if writeProviderError(w, r, err) {
		return
	}
	assignment, err := store.AssignZonityAdministrator(r.Context(), operator, account, resolved.UserID, input.Revision, resolved.Zonity)
	if !writeProviderError(w, r, err) {
		status(w, http.StatusOK, assignment)
	}
}
