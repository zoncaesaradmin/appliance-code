package identity

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type principalTestStore struct {
	principal       Principal
	registered      ChannelRegistrationRequest
	registrationErr error
}

func (s *principalTestStore) CreateDiscoveryLink(context.Context, [32]byte, Principal, time.Time) error {
	return nil
}
func (s *principalTestStore) LookupDiscoveryPrincipal(context.Context, [32]byte, time.Time) (Principal, error) {
	return s.principal, nil
}
func (s *principalTestStore) ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error) {
	return nil, nil
}
func (s *principalTestStore) EnsureZoneReference(context.Context, string, string, string) error {
	return nil
}
func (s *principalTestStore) CreateZoneJoinRequest(context.Context, string, string, string, float64, float64, float64, float64, time.Time) (JoinRequest, error) {
	return JoinRequest{}, nil
}
func (s *principalTestStore) CreateZoneCreationRequest(context.Context, string, string, string, time.Time) (ZoneCreationRequest, error) {
	return ZoneCreationRequest{}, nil
}
func (s *principalTestStore) ResolveChannelSession(_ context.Context, req ChannelSessionRequest, _ [32]byte, sessionID string, _, expires time.Time) (Principal, error) {
	s.principal = Principal{ApplicationUserID: "user-1", OperatorAccountID: req.OperatorAccountID, ChannelID: req.ChannelID, Audience: CustomerAudience, SubjectID: "subject-1", SessionID: sessionID, AuthMethod: "channel_proof", ExpiresAt: expires, Permissions: []string{}}
	return s.principal, nil
}
func (s *principalTestStore) EnsureChannel(_ context.Context, request ChannelRegistrationRequest) error {
	s.registered = request
	return s.registrationErr
}

func TestInternalPrincipalResolutionRequiresTargetKey(t *testing.T) {
	store := &principalTestStore{principal: Principal{ApplicationUserID: "user-1"}}
	service := NewOnboardingService(store, "https://app.example", nil)
	key := []byte(strings.Repeat("i", 32))
	h := HTTPHandler{Service: service, InternalKey: key}
	request := func(header string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/internal/v1/application-principal/resolve", strings.NewReader(`{"channel_id":"customer-web","subject_id":"opaque","phone":"+919876543210"}`))
		r.Header.Set("Content-Type", "application/json")
		if header != "" {
			r.Header.Set("X-Application-Identity-Key", header)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if got := request(""); got.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d", got.Code)
	}
	if got := request(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))); got.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key status = %d", got.Code)
	}
	got := request(base64.StdEncoding.EncodeToString(key))
	if got.Code != http.StatusCreated || !strings.Contains(got.Body.String(), `"channel_id":"customer-web"`) || strings.Contains(got.Body.String(), "+919876543210") {
		t.Fatalf("principal resolution status = %d body = %s", got.Code, got.Body)
	}
}

func TestChannelPrincipalRequiresAuthResolverForWebSessions(t *testing.T) {
	store := &principalTestStore{}
	service := NewOnboardingService(store, "https://app.example", nil)
	if _, err := service.Principal(context.Background(), base64.RawURLEncoding.EncodeToString(make([]byte, 32))); err == nil {
		t.Fatal("web session resolved without auth service")
	}
}

func TestChannelRegistrationRequiresTargetKeyAndReconcilesPolicy(t *testing.T) {
	store := &principalTestStore{}
	service := NewOnboardingService(store, "https://app.example", nil)
	key := []byte(strings.Repeat("i", 32))
	h := HTTPHandler{Service: service, InternalKey: key}
	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/registrations", strings.NewReader(`{"channel_id":"customer-whatsapp-support","audience":"customer","auto_register":true,"enabled":true}`))
	request.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d", w.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/internal/v1/channel/registrations", strings.NewReader(`{"channel_id":"customer-whatsapp-support","audience":"customer","auto_register":true,"enabled":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString(key))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("registration status = %d body = %s", w.Code, w.Body.String())
	}
	if store.registered.OperatorAccountID != DefaultOperatorAccountID || store.registered.ChannelID != "customer-whatsapp-support" || !store.registered.AutoRegister || !store.registered.Enabled {
		t.Fatalf("registration = %+v", store.registered)
	}
}

func TestChannelRegistrationRejectsOwnershipConflict(t *testing.T) {
	store := &principalTestStore{registrationErr: ErrChannelRegistrationConflict}
	service := NewOnboardingService(store, "https://app.example", nil)
	key := []byte(strings.Repeat("i", 32))
	h := HTTPHandler{Service: service, InternalKey: key}
	request := httptest.NewRequest(http.MethodPost, "/internal/v1/channel/registrations", strings.NewReader(`{"channel_id":"customer-whatsapp","audience":"customer","auto_register":true,"enabled":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Application-Identity-Key", base64.StdEncoding.EncodeToString(key))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, request)
	if w.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d body = %s", w.Code, w.Body.String())
	}
}
