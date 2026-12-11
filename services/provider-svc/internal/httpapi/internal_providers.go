package httpapi

import (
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

type zonityAdminVerifier interface {
	VerifyZonityAdmin(context.Context, string, string, string) (provider.ManagedZonity, error)
	ListVerifiedZonities(context.Context, string, string, url.Values) ([]provider.ManagedZonity, error)
}

type HTTPZonityAdminVerifier struct {
	origin string
	key    string
	client http.Client
}

func NewHTTPZonityAdminVerifier(origin, key string) (*HTTPZonityAdminVerifier, error) {
	target, err := url.Parse(origin)
	if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" ||
		target.User != nil || (target.Path != "" && target.Path != "/") || target.RawQuery != "" ||
		target.Fragment != "" || len(key) < 32 {
		return nil, errors.New("invalid application identity dependency configuration")
	}
	return &HTTPZonityAdminVerifier{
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

func (v *HTTPZonityAdminVerifier) VerifyZonityAdmin(ctx context.Context, account, actor, zonityID string) (provider.ManagedZonity, error) {
	query := url.Values{"operator_account_id": {account}, "application_user_id": {actor}, "zonity_id": {zonityID}}
	var zonity provider.ManagedZonity
	code, err := v.readIdentity(ctx, "/internal/v1/zonity-admin-access", query, &zonity)
	// 404 is identity's denial. A rejected service credential is a dependency failure.
	if code == http.StatusNotFound {
		return provider.ManagedZonity{}, provider.ErrForbidden
	}
	if err != nil {
		return provider.ManagedZonity{}, err
	}
	if zonity.ID != zonityID || strings.TrimSpace(zonity.Name) == "" {
		return provider.ManagedZonity{}, errors.New("identity returned an invalid verified Zonity")
	}
	return zonity, nil
}

func (v *HTTPZonityAdminVerifier) ListVerifiedZonities(ctx context.Context, account, actor string, filters url.Values) ([]provider.ManagedZonity, error) {
	query := url.Values{"operator_account_id": {account}, "application_user_id": {actor}}
	for _, field := range []string{"latitude", "longitude"} {
		if filters.Has(field) {
			query[field] = filters[field]
		}
	}
	var response struct {
		Zonities []provider.ManagedZonity `json:"zonities"`
	}
	if code, err := v.readIdentity(ctx, "/internal/v1/zonity-admin-access/eligible-zonities", query, &response); code == http.StatusBadRequest {
		return nil, provider.ErrInvalid
	} else if err != nil {
		return nil, err
	}
	if response.Zonities == nil {
		return nil, errors.New("identity did not return a verified Zonity list")
	}
	return response.Zonities, nil
}

func (v *HTTPZonityAdminVerifier) readIdentity(ctx context.Context, path string, query url.Values, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.origin+path+"?"+query.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Appliance-Internal-Auth", v.key)
	resp, err := v.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("Zonity administrator lookup returned HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return resp.StatusCode, fmt.Errorf("decode identity Zonity response: %w", err)
	}
	return resp.StatusCode, nil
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
	if !ok || h.ZonityAdmin == nil {
		writeProviderError(w, r, provider.ErrUnavailable)
		return
	}
	zonity, err := h.ZonityAdmin.VerifyZonityAdmin(r.Context(), account, actor, input.ZonityID)
	if errors.Is(err, provider.ErrForbidden) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusForbidden, "active Zonity administrator assignment required")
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
	if !ok || h.ZonityAdmin == nil {
		writeProviderError(w, r, provider.ErrUnavailable)
		return
	}
	zones, err := h.ZonityAdmin.ListVerifiedZonities(r.Context(), account, actor, r.URL.Query())
	if writeProviderError(w, r, err) {
		return
	}
	zones, err = store.UnclaimedZonities(r.Context(), zones)
	if writeProviderError(w, r, err) {
		return
	}
	status(w, http.StatusOK, map[string][]provider.ManagedZonity{"zonities": zones})
}
