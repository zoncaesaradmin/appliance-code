package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	channelInputText                   = "text"
	channelInputLocation               = "location"
	channelInputReply                  = "reply"
	channelInputListSelection          = "list_selection"
	channelStateIdle                   = "idle"
	channelStateAwaitingLocation       = "awaiting_location"
	channelStateAwaitingZone           = "awaiting_zone_selection"
	channelStateAwaitingMembershipType = "awaiting_membership_type"
	channelStateJoinPending            = "join_pending"
	channelStateMember                 = "member"
	channelStateTTL                    = 30 * time.Minute
)

type ChannelInteractionRequest struct {
	OperatorAccountID string   `json:"operator_account_id"`
	ChannelID         string   `json:"channel_id"`
	SubjectID         string   `json:"subject_id"`
	Phone             string   `json:"phone,omitempty"`
	EventID           string   `json:"event_id,omitempty"`
	Kind              string   `json:"kind"`
	Text              string   `json:"text,omitempty"`
	ActionID          string   `json:"action_id,omitempty"`
	Latitude          *float64 `json:"latitude,omitempty"`
	Longitude         *float64 `json:"longitude,omitempty"`
}

type ChannelInteractionResult struct {
	UserState    string          `json:"user_state"`
	ContextState string          `json:"context_state"`
	Actions      []ChannelAction `json:"actions"`
}

type ChannelAction struct {
	Kind    string           `json:"kind"`
	Text    string           `json:"text,omitempty"`
	Buttons []ChannelButton  `json:"buttons,omitempty"`
	Rows    []ChannelListRow `json:"rows,omitempty"`
}

type ChannelButton struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ChannelListRow struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type channelContext struct {
	State            string
	Latitude         *float64
	Longitude        *float64
	CandidateZoneIDs []string
	SelectedZoneID   string
	ExpiresAt        time.Time
}

type channelInteractionStore interface {
	LoadChannelContext(context.Context, string, string, string, time.Time) (channelContext, error)
	SaveChannelContext(context.Context, string, string, string, string, channelContext, string, time.Time) error
	ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error)
	GetOnboardingState(context.Context, string) (string, error)
	LookupChannelInteraction(context.Context, string, string) ([]byte, error)
	SaveChannelInteraction(context.Context, string, string, []byte, time.Time) error
}

func (s *Service) HandleChannelInteraction(ctx context.Context, input ChannelInteractionRequest) (ChannelInteractionResult, error) {
	input.OperatorAccountID = strings.TrimSpace(input.OperatorAccountID)
	input.ChannelID = strings.TrimSpace(input.ChannelID)
	input.SubjectID = strings.TrimSpace(input.SubjectID)
	input.Phone = strings.TrimSpace(input.Phone)
	input.EventID = strings.TrimSpace(input.EventID)
	input.Kind = strings.TrimSpace(input.Kind)
	input.Text = strings.TrimSpace(input.Text)
	input.ActionID = strings.TrimSpace(input.ActionID)
	if input.OperatorAccountID == "" || input.ChannelID == "" || input.SubjectID == "" || len(input.SubjectID) > 256 || len(input.EventID) > 256 {
		return ChannelInteractionResult{}, ErrSubjectNotLinked
	}
	if input.Kind != channelInputText && input.Kind != channelInputLocation && input.Kind != channelInputReply && input.Kind != channelInputListSelection {
		return ChannelInteractionResult{}, fmt.Errorf("%w: unsupported input kind", ErrInvalidChannelInteraction)
	}
	if input.Kind == channelInputLocation && (input.Latitude == nil || input.Longitude == nil || !validCoordinates(*input.Latitude, *input.Longitude)) {
		return ChannelInteractionResult{}, ErrInvalidLocation
	}

	if store, ok := s.store.(workChannelStore); ok {
		workType, isWork, err := store.workChannelSender(ctx, input.OperatorAccountID, input.ChannelID, input.SubjectID, input.Phone)
		if err != nil {
			return ChannelInteractionResult{}, err
		}
		if isWork {
			return workChannelResult(workType, s.workOrigin), nil
		}
	}
	store, ok := s.store.(channelInteractionStore)
	if !ok {
		return ChannelInteractionResult{}, errors.New("channel interaction state is unavailable")
	}
	if input.EventID != "" {
		cached, err := store.LookupChannelInteraction(ctx, input.ChannelID, input.EventID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return ChannelInteractionResult{}, err
		}
		if len(cached) > 0 {
			var result ChannelInteractionResult
			if err := json.Unmarshal(cached, &result); err != nil {
				return ChannelInteractionResult{}, fmt.Errorf("decode channel interaction response: %w", err)
			}
			return result, nil
		}
	}

	token, principal, err := s.ResolveChannelSession(ctx, ChannelSessionRequest{
		OperatorAccountID: input.OperatorAccountID, ChannelID: input.ChannelID, SubjectID: input.SubjectID, Phone: input.Phone,
	})
	if err != nil {
		return ChannelInteractionResult{}, err
	}
	contextState, err := store.LoadChannelContext(ctx, principal.OperatorAccountID, principal.ChannelID, principal.SubjectID, s.now())
	if err != nil {
		return ChannelInteractionResult{}, err
	}
	memberships, err := store.ListActiveMemberships(ctx, principal.ApplicationUserID, principal.OperatorAccountID)
	if err != nil {
		return ChannelInteractionResult{}, err
	}
	onboardingState, err := store.GetOnboardingState(ctx, principal.ApplicationUserID)
	if err != nil {
		return ChannelInteractionResult{}, err
	}
	userState := onboardingState
	if len(memberships) > 0 {
		userState = "member"
	}
	if userState == "" {
		userState = "identified"
	}

	result, next := s.handleChannelInput(ctx, token, input, userState, contextState)
	if err := store.SaveChannelContext(ctx, principal.OperatorAccountID, principal.ChannelID, principal.SubjectID, principal.ApplicationUserID, next, input.EventID, s.now().Add(channelStateTTL)); err != nil {
		return ChannelInteractionResult{}, err
	}
	result.UserState = userState
	result.ContextState = next.State
	encoded, err := json.Marshal(result)
	if err != nil {
		return ChannelInteractionResult{}, fmt.Errorf("encode channel interaction response: %w", err)
	}
	if input.EventID != "" {
		if err := store.SaveChannelInteraction(ctx, input.ChannelID, input.EventID, encoded, s.now()); err != nil {
			return ChannelInteractionResult{}, err
		}
	}
	return result, nil
}

func (s *Service) handleChannelInput(ctx context.Context, token string, input ChannelInteractionRequest, userState string, current channelContext) (ChannelInteractionResult, channelContext) {
	current.ExpiresAt = s.now().Add(channelStateTTL)
	membershipType := MembershipType(input.ActionID)
	selectingMembershipType := input.Kind == channelInputReply && current.State == channelStateAwaitingMembershipType && membershipType.Valid()
	if userState == "join_pending" && (input.Kind == channelInputText || input.Kind == channelInputReply) && input.ActionID != "join" && !selectingMembershipType {
		current.State = channelStateJoinPending
		return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "Your zonity join request is still waiting for approval."}, {Kind: "reply_buttons", Text: "What would you like to do?", Buttons: []ChannelButton{{ID: "services", Title: "Services"}, {ID: "join", Title: "Join another"}}}}}, current
	}
	if userState == "member" && (input.Kind == channelInputText || input.Kind == channelInputReply) && !selectingMembershipType && !strings.Contains(strings.ToLower(input.Text+" "+input.ActionID), "join") {
		current.State = channelStateMember
		return ChannelInteractionResult{Actions: serviceMenuActions()}, current
	}
	if input.Kind == channelInputLocation {
		current.SelectedZoneID = ""
		zones, _, err := s.Nearby(ctx, token, "", *input.Latitude, *input.Longitude, onboardingRadiusKM)
		if err != nil {
			current.State = channelStateAwaitingLocation
			current.Latitude, current.Longitude = input.Latitude, input.Longitude
			current.CandidateZoneIDs = nil
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "I couldn't check nearby zonities right now. Please try again."}, locationRequestAction()}}, current
		}
		if len(zones) == 0 {
			current.State = channelStateAwaitingLocation
			current.Latitude, current.Longitude = input.Latitude, input.Longitude
			current.CandidateZoneIDs = nil
			return ChannelInteractionResult{Actions: locationRetryActions()}, current
		}
		current.State = channelStateAwaitingZone
		current.Latitude, current.Longitude = input.Latitude, input.Longitude
		current.CandidateZoneIDs = make([]string, 0, len(zones))
		rows := make([]ChannelListRow, 0, len(zones))
		for _, zone := range zones {
			current.CandidateZoneIDs = append(current.CandidateZoneIDs, zone.ID)
			description := fmt.Sprintf("%.1f km from center", zone.Distance)
			if zone.InsideBoundary {
				description = "You're inside this zonity"
			}
			rows = append(rows, ChannelListRow{ID: zone.ID, Title: zone.Name, Description: description})
		}
		return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "list", Text: "Choose a zonity to join.", Rows: rows}}}, current
	}
	if input.Kind == channelInputListSelection {
		if current.State != channelStateAwaitingZone || !contains(current.CandidateZoneIDs, input.ActionID) || current.Latitude == nil || current.Longitude == nil {
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "Please choose a zonity from the current list."}}}, current
		}
		current.SelectedZoneID = input.ActionID
		current.State = channelStateAwaitingMembershipType
		return ChannelInteractionResult{Actions: []ChannelAction{membershipTypeAction()}}, current
	}
	if selectingMembershipType && current.SelectedZoneID != "" && current.Latitude != nil && current.Longitude != nil {
		request, _, err := s.RequestJoin(ctx, token, current.SelectedZoneID, membershipType, *current.Latitude, *current.Longitude)
		if errors.Is(err, ErrJoinTooFar) {
			current.State = channelStateAwaitingLocation
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: fmt.Sprintf("That location is more than %g km from the zonity center.", onboardingRadiusKM)}, locationRequestAction()}}, current
		}
		if errors.Is(err, ErrAlreadyMember) {
			current.State = channelStateMember
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "You are already a member of this Zonity."}, serviceMenuActions()[0]}}, current
		}
		if errors.Is(err, ErrJoinInactive) {
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "Your membership in this zonity is no longer active."}}}, current
		}
		if message := membershipConflictMessage(err); message != "" {
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: message}, membershipTypeAction()}}, current
		}
		if err != nil && !errors.Is(err, ErrJoinExists) {
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "I couldn't submit that join request. Please try again."}}}, current
		}
		if request.Status == "approved" {
			current.State = channelStateMember
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "You're in! Your zonity membership is active."}, serviceMenuActions()[0]}}, current
		}
		if request.Status == "rejected" {
			return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "Your request to join this zonity was declined."}}}, current
		}
		current.State = channelStateJoinPending
		return ChannelInteractionResult{Actions: []ChannelAction{{Kind: "text", Text: "Your request was sent to the zonity admin."}}}, current
	}
	if input.Kind == channelInputReply && input.ActionID == "services" {
		current.State = channelStateMember
		return ChannelInteractionResult{Actions: serviceMenuActions()}, current
	}
	current.State = channelStateAwaitingLocation
	return ChannelInteractionResult{Actions: onboardingActions()}, current
}

func onboardingActions() []ChannelAction {
	return []ChannelAction{locationRequestAction()}
}

func membershipTypeAction() ChannelAction {
	return ChannelAction{Kind: "reply_buttons", Text: "What’s your membership type for this zonity?", Buttons: []ChannelButton{
		{ID: string(MembershipTypeResident), Title: "Resident"},
		{ID: string(MembershipTypeNonResident), Title: "Non-resident"},
	}}
}

func locationRetryActions() []ChannelAction {
	return []ChannelAction{{Kind: "text", Text: "I couldn't find a zonity within 10 km of that location."}, locationRequestAction()}
}

func locationRequestAction() ChannelAction {
	return ChannelAction{Kind: "location_request", Text: "Tap Send location to find a zonity near you. You can also send a different location."}
}

func serviceMenuActions() []ChannelAction {
	return []ChannelAction{{Kind: "reply_buttons", Text: "What would you like to do?", Buttons: []ChannelButton{{ID: "services", Title: "Services"}, {ID: "join", Title: "Join another"}, {ID: "help", Title: "Help"}}}}
}

func contains(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}
