package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/provider"
)

type providerZonityCatalog interface {
	ValidateZonityClaim(context.Context, string, string, string) (provider.ManagedZonity, error)
	ListNearbyOwnedZonities(context.Context, string, string, url.Values) (eligibleZonityPage, error)
}

type HTTPProviderZonityCatalog struct {
	origin string
	key    string
	client http.Client
}

func NewHTTPProviderZonityCatalog(origin, key string) (*HTTPProviderZonityCatalog, error) {
	target, err := url.Parse(origin)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" ||
		target.User != nil || (target.Path != "" && target.Path != "/") || target.RawQuery != "" ||
		target.Fragment != "" || len(key) < 32 {
		return nil, errors.New("invalid application identity dependency configuration")
	}
	return &HTTPProviderZonityCatalog{
		origin: strings.TrimRight(origin, "/"),
		key:    key,
		client: http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (v *HTTPProviderZonityCatalog) ValidateZonityClaim(ctx context.Context, account, actor, zonityID string) (provider.ManagedZonity, error) {
	query := url.Values{"operator_account_id": {account}, "zonity_id": {zonityID}, "application_user_id": {actor}}
	var zonity provider.ManagedZonity
	code, err := v.readIdentity(ctx, "/internal/v1/provider-zonities", query, &zonity)
	// A rejected service credential is a dependency failure.
	switch code {
	case http.StatusNotFound:
		return provider.ManagedZonity{}, provider.ErrForbidden
	case http.StatusUnprocessableEntity:
		return provider.ManagedZonity{}, provider.ErrZonityMembershipRequired
	}
	if err != nil {
		return provider.ManagedZonity{}, err
	}
	if zonity.ID != zonityID || strings.TrimSpace(zonity.Name) == "" {
		return provider.ManagedZonity{}, errors.New("identity returned an invalid owned Zonity")
	}
	return zonity, nil
}

func (v *HTTPProviderZonityCatalog) ListNearbyOwnedZonities(ctx context.Context, account, actor string, filters url.Values) (eligibleZonityPage, error) {
	query := url.Values{"operator_account_id": {account}, "application_user_id": {actor}}
	for _, field := range []string{"latitude", "longitude", "offset"} {
		if filters.Has(field) {
			query[field] = filters[field]
		}
	}
	var response eligibleZonityPage
	code, err := v.readIdentity(ctx, "/internal/v1/provider-zonities/nearby", query, &response)
	if code == http.StatusBadRequest {
		return eligibleZonityPage{}, provider.ErrInvalid
	}
	if code == http.StatusNotFound {
		return eligibleZonityPage{}, provider.ErrForbidden
	}
	if err != nil {
		return eligibleZonityPage{}, err
	}
	if response.Zonities == nil {
		return eligibleZonityPage{}, errors.New("identity did not return a nearby Zonity list")
	}
	return response, nil
}

func (v *HTTPProviderZonityCatalog) readIdentity(ctx context.Context, path string, query url.Values, out any) (int, error) {
	return v.requestIdentity(ctx, http.MethodGet, path+"?"+query.Encode(), nil, out)
}

func (v *HTTPProviderZonityCatalog) requestIdentity(ctx context.Context, method, path string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, v.origin+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Appliance-Internal-Auth", v.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("provider Zonity lookup returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("decode identity Zonity response: %w", err)
	}
	return resp.StatusCode, nil
}

type eligibleZonityPage struct {
	Zonities       []provider.ManagedZonity `json:"zonities"`
	NextOffset     *int                     `json:"next_offset,omitempty"`
	PreviousOffset *int                     `json:"previous_offset,omitempty"`
}

type internalProviderStore interface {
	CreateInternalProvider(context.Context, string, string, provider.InternalProviderInput, provider.ManagedZonity) (provider.Provider, bool, error)
	UnclaimedZonities(context.Context, []provider.ManagedZonity) ([]provider.ManagedZonity, error)
}

func (h Handler) internalProviders(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var input provider.InternalProviderInput
	if !decodeJSON(w, r, &input) {
		return
	}
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	if !input.Valid(actor, account) {
		writeProviderError(w, r, provider.ErrInvalid)
		return
	}
	store, ok := h.Store.(internalProviderStore)
	if !ok || h.ZonityCatalog == nil {
		writeProviderError(w, r, provider.ErrUnavailable)
		return
	}
	zonity, err := h.ZonityCatalog.ValidateZonityClaim(r.Context(), account, actor, input.ZonityID)
	if errors.Is(err, provider.ErrForbidden) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "This Zonity is unavailable for internal provider setup.")
		return
	}
	if writeProviderError(w, r, err) {
		return
	}
	item, created, err := store.CreateInternalProvider(r.Context(), actor, account, input, zonity)
	if writeProviderError(w, r, err) {
		return
	}
	if created {
		status(w, http.StatusCreated, item)
		return
	}
	status(w, http.StatusOK, item)
}

func (h Handler) eligibleZonities(w http.ResponseWriter, r *http.Request) {
	if !providerAudience(r) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "provider audience required")
		return
	}
	actor, ok := actorID(r)
	if !ok {
		servicehealth.WriteHTTPProblem(w, r, http.StatusUnauthorized, "sign in required")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		servicehealth.WriteHTTPProblem(w, r, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	account := strings.TrimSpace(r.Header.Get("X-Appliance-Operator-Account-ID"))
	if !provider.ValidInternalProviderScope(actor, account) {
		writeProviderError(w, r, provider.ErrInvalid)
		return
	}
	store, ok := h.Store.(internalProviderStore)
	if !ok || h.ZonityCatalog == nil {
		writeProviderError(w, r, provider.ErrUnavailable)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeProviderError(w, r, provider.ErrInvalid)
		return
	}
	if !query.Has("latitude") && !query.Has("longitude") && !query.Has("offset") {
		status(w, http.StatusOK, eligibleZonityPage{Zonities: []provider.ManagedZonity{}})
		return
	}
	page, err := h.ZonityCatalog.ListNearbyOwnedZonities(r.Context(), account, actor, query)
	if writeProviderError(w, r, err) {
		return
	}
	page.Zonities, err = store.UnclaimedZonities(r.Context(), page.Zonities)
	if writeProviderError(w, r, err) {
		return
	}
	status(w, http.StatusOK, page)
}
