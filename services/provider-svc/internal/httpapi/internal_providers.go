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
	ValidateZonityMembership(context.Context, string, string, string) (provider.ManagedZonity, error)
	ListMemberZonities(context.Context, string, string) (eligibleZonityResult, error)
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
	return v.validateZonityMembership(ctx, account, actor, zonityID, "resident")
}

func (v *HTTPProviderZonityCatalog) ValidateZonityMembership(ctx context.Context, account, actor, zonityID string) (provider.ManagedZonity, error) {
	return v.validateZonityMembership(ctx, account, actor, zonityID, "")
}

func (v *HTTPProviderZonityCatalog) validateZonityMembership(ctx context.Context, account, actor, zonityID, requiredType string) (provider.ManagedZonity, error) {
	query := url.Values{"operator_account_id": {account}, "zonity_id": {zonityID}, "application_user_id": {actor}}
	if requiredType != "" {
		query.Set("membership_type", requiredType)
	}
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

func (v *HTTPProviderZonityCatalog) ListMemberZonities(ctx context.Context, account, actor string) (eligibleZonityResult, error) {
	query := url.Values{"operator_account_id": {account}, "application_user_id": {actor}}
	var response eligibleZonityResult
	code, err := v.readIdentity(ctx, "/internal/v1/provider-zonities/memberships", query, &response)
	if code == http.StatusBadRequest {
		return eligibleZonityResult{}, provider.ErrInvalid
	}
	if code == http.StatusNotFound {
		return eligibleZonityResult{}, provider.ErrForbidden
	}
	if err != nil {
		return eligibleZonityResult{}, err
	}
	if response.Zonities == nil || response.HasActiveMembership == nil || (!*response.HasActiveMembership && len(response.Zonities) != 0) {
		return eligibleZonityResult{}, errors.New("identity returned an invalid Zonity membership result")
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

type eligibleZonityResult struct {
	Zonities            []provider.ManagedZonity `json:"zonities"`
	HasActiveMembership *bool                    `json:"has_active_membership"`
}

type internalProviderStore interface {
	CreateInternalProvider(context.Context, string, string, provider.InternalProviderInput, provider.ManagedZonity) (provider.Provider, bool, error)
	UnclaimedZonities(context.Context, []provider.ManagedZonity) ([]provider.ManagedZonity, error)
}

func (h Handler) createInternalProvider(w http.ResponseWriter, r *http.Request, actor, account string, input provider.InternalProviderInput) {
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
	if errors.Is(err, provider.ErrZonityMembershipRequired) {
		servicehealth.WriteProblem(w, r, http.StatusForbidden, "zonity_membership_required", http.StatusText(http.StatusForbidden),
			"You must be an active resident of this Zonity to request to manage it.")
		return
	}
	if writeProviderError(w, r, err) {
		return
	}
	// The legacy endpoint can resolve an existing profile. New Zonity
	// appointments go through the operator-controlled Admin Team workflow.
	input.ExistingOnly = true
	item, created, err := store.CreateInternalProvider(r.Context(), actor, account, input, zonity)
	if errors.Is(err, provider.ErrZonityClaimed) {
		servicehealth.WriteHTTPProblem(w, r, http.StatusConflict, "New Zonity Admin appointments require operator approval. Use Zonity Admin Team.")
		return
	}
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
	result, err := h.ZonityCatalog.ListMemberZonities(r.Context(), account, actor)
	if writeProviderError(w, r, err) {
		return
	}
	result.Zonities, err = store.UnclaimedZonities(r.Context(), result.Zonities)
	if writeProviderError(w, r, err) {
		return
	}
	status(w, http.StatusOK, result)
}
