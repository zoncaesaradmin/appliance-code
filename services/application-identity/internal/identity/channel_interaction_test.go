package identity

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type channelInteractionTestStore struct {
	*principalTestStore
	context        channelContext
	onboarding     string
	savedEventID   string
	savedResponses map[string][]byte
	membershipType MembershipType
}

func (s *channelInteractionTestStore) CreateZoneJoinRequest(_ context.Context, _, _, zoneID string, membershipType MembershipType, _, _ float64, _ time.Time) (JoinRequest, error) {
	s.membershipType = membershipType
	return JoinRequest{ZoneID: zoneID, Status: "pending", MembershipType: membershipType}, nil
}

func (s *channelInteractionTestStore) LoadChannelContext(context.Context, string, string, string, time.Time) (channelContext, error) {
	return s.context, nil
}

func (s *channelInteractionTestStore) SaveChannelContext(_ context.Context, _, _, _, _ string, value channelContext, eventID string, _ time.Time) error {
	s.context = value
	s.savedEventID = eventID
	return nil
}

func (s *channelInteractionTestStore) GetOnboardingState(context.Context, string) (string, error) {
	return s.onboarding, nil
}

func (s *channelInteractionTestStore) LookupChannelInteraction(_ context.Context, _, eventID string) ([]byte, error) {
	return s.savedResponses[eventID], nil
}

func (s *channelInteractionTestStore) SaveChannelInteraction(_ context.Context, _, eventID string, response []byte, _ time.Time) error {
	if s.savedResponses == nil {
		s.savedResponses = map[string][]byte{}
	}
	s.savedResponses[eventID] = append([]byte(nil), response...)
	return nil
}

type channelInteractionGeoReader struct {
	zones []Zone
	err   error
}

func (r channelInteractionGeoReader) NearbyZones(context.Context, string, float64, float64, float64, int, int) ([]Zone, error) {
	return r.zones, r.err
}

func (r channelInteractionGeoReader) GetZone(_ context.Context, _, zoneID string) (Zone, error) {
	for _, zone := range r.zones {
		if zone.ID == zoneID {
			return zone, nil
		}
	}
	return Zone{}, ErrGeoZoneNotFound
}

func TestHandleChannelInteractionUsesSharedOnboardingStates(t *testing.T) {
	store := &channelInteractionTestStore{
		principalTestStore: &principalTestStore{},
		onboarding:         "identified",
		savedResponses:     map[string][]byte{},
	}
	service := NewOnboardingService(store, "", fixedPrincipalResolver{principal: Principal{
		ApplicationUserID: "user-1",
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		Audience:          CustomerAudience,
	}})
	service.SetGeoZoneReader(channelInteractionGeoReader{zones: []Zone{{
		ID:             "zone-1",
		Name:           "Local zonity",
		Latitude:       12.7,
		Longitude:      77.7,
		Distance:       0.2,
		InsideBoundary: true,
	}}})

	result, err := service.HandleChannelInteraction(context.Background(), ChannelInteractionRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		SubjectID:         "subject-1",
		Phone:             "+919876543210",
		EventID:           "event-1",
		Kind:              channelInputText,
		Text:              "hi",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ContextState != channelStateAwaitingLocation || len(result.Actions) != 1 || result.Actions[0].Kind != "location_request" {
		t.Fatalf("initial interaction = %#v", result)
	}

	result, err = service.HandleChannelInteraction(context.Background(), ChannelInteractionRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		SubjectID:         "subject-1",
		Phone:             "+919876543210",
		EventID:           "event-2",
		Kind:              channelInputLocation,
		Latitude:          float64Ptr(12.7),
		Longitude:         float64Ptr(77.7),
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ContextState != channelStateAwaitingZone || len(result.Actions) != 1 || result.Actions[0].Kind != "list" {
		t.Fatalf("location interaction = %#v", result)
	}
	if got := result.Actions[0].Rows[0].Description; got != "You're inside this zonity" {
		t.Fatalf("zone description = %q", got)
	}

	result, err = service.HandleChannelInteraction(context.Background(), ChannelInteractionRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		SubjectID:         "subject-1",
		Phone:             "+919876543210",
		EventID:           "event-3",
		Kind:              channelInputListSelection,
		ActionID:          "zone-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ContextState != channelStateAwaitingMembershipType || result.Actions[0].Kind != "reply_buttons" || len(result.Actions[0].Buttons) != 2 || store.membershipType != "" {
		t.Fatalf("membership type prompt = %#v", result)
	}
	chooseType := ChannelInteractionRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		SubjectID:         "subject-1",
		Phone:             "+919876543210",
		EventID:           "event-4",
		Kind:              channelInputReply,
		ActionID:          string(MembershipTypeNonResident),
	}
	// A member can complete another join without being sent to the Services menu.
	store.onboarding = "member"
	result, err = service.HandleChannelInteraction(t.Context(), chooseType)
	if err != nil {
		t.Fatal(err)
	}
	if result.ContextState != channelStateJoinPending || result.Actions[0].Text != "Your request was sent to the zonity admin." {
		t.Fatalf("selection interaction = %#v", result)
	}
	if store.savedEventID != chooseType.EventID || store.membershipType != MembershipTypeNonResident {
		t.Fatalf("saved event ID = %q, type = %q", store.savedEventID, store.membershipType)
	}

	cached, err := service.HandleChannelInteraction(t.Context(), chooseType)
	if err != nil {
		t.Fatal(err)
	}
	if encoded, _ := json.Marshal(result); string(encoded) != string(mustJSON(cached)) {
		t.Fatalf("cached response changed: fresh=%s cached=%s", encoded, mustJSON(cached))
	}
}

func TestHandleChannelInteractionDistinguishesGeoDataFailureFromEmptyResults(t *testing.T) {
	store := &channelInteractionTestStore{
		principalTestStore: &principalTestStore{},
		onboarding:         "identified",
		savedResponses:     map[string][]byte{},
	}
	service := NewOnboardingService(store, "", fixedPrincipalResolver{principal: Principal{
		ApplicationUserID: "user-1",
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		Audience:          CustomerAudience,
	}})
	service.SetGeoZoneReader(channelInteractionGeoReader{err: ErrGeoZoneNotFound})

	result, err := service.HandleChannelInteraction(context.Background(), ChannelInteractionRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		SubjectID:         "subject-1",
		Phone:             "+919876543210",
		EventID:           "geo-error-1",
		Kind:              channelInputLocation,
		Latitude:          float64Ptr(12.7),
		Longitude:         float64Ptr(77.7),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Actions) != 2 || result.Actions[0].Text != "I couldn't check nearby zonities right now. Please try again." || result.Actions[1].Kind != "location_request" {
		t.Fatalf("GeoData failure result = %#v", result)
	}
}

func TestPrepareChannelOnboardingRequiresOptInAndSkipsMembers(t *testing.T) {
	store := &channelInteractionTestStore{
		principalTestStore: &principalTestStore{},
		onboarding:         "identified",
		savedResponses:     map[string][]byte{},
	}
	service := NewOnboardingService(store, "", fixedPrincipalResolver{})

	if _, err := service.PrepareChannelOnboarding(context.Background(), ChannelOutreachRequest{Phone: "+919876543210"}); err != ErrChannelOutreachOptInRequired {
		t.Fatalf("missing opt-in error = %v", err)
	}

	result, err := service.PrepareChannelOnboarding(context.Background(), ChannelOutreachRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		Phone:             "+919876543210",
		OptInConfirmed:    true,
	})
	if err != nil || !result.Eligible || result.UserState != "identified" {
		t.Fatalf("eligible outreach = %+v, error = %v", result, err)
	}

	store.principalTestStore.principal = Principal{ApplicationUserID: "user-1", OperatorAccountID: "operator-1", ChannelID: "customer-whatsapp"}
	store.onboarding = "join_pending"
	result, err = service.PrepareChannelOnboarding(context.Background(), ChannelOutreachRequest{
		OperatorAccountID: "operator-1",
		ChannelID:         "customer-whatsapp",
		Phone:             "+919876543210",
		OptInConfirmed:    true,
	})
	if err != nil || result.Eligible || result.Reason != "join_pending" {
		t.Fatalf("pending outreach = %+v, error = %v", result, err)
	}
}

func float64Ptr(value float64) *float64 { return &value }

func mustJSON(value ChannelInteractionResult) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return encoded
}
