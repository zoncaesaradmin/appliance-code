package identity

import (
	"context"
	"strings"
)

// ChannelOutreachRequest is the provider-neutral request to start a
// company-initiated onboarding conversation. Consent is supplied by the
// trusted caller that owns the outreach audience; Identity still enforces it
// at this boundary so an unconsented number cannot be sent downstream.
type ChannelOutreachRequest struct {
	OperatorScopeID string `json:"operator_scope_id"`
	ChannelID       string `json:"channel_id"`
	Phone           string `json:"phone"`
	OptInConfirmed  bool   `json:"opt_in_confirmed"`
}

type ChannelOutreachResult struct {
	Eligible  bool   `json:"eligible"`
	UserState string `json:"user_state"`
	Reason    string `json:"reason,omitempty"`
}

func (s *Service) PrepareChannelOnboarding(ctx context.Context, request ChannelOutreachRequest) (ChannelOutreachResult, error) {
	request.OperatorScopeID = strings.TrimSpace(request.OperatorScopeID)
	request.ChannelID = strings.TrimSpace(request.ChannelID)
	request.Phone = strings.TrimSpace(request.Phone)
	if !request.OptInConfirmed {
		return ChannelOutreachResult{}, ErrChannelOutreachOptInRequired
	}
	if !phonePattern.MatchString(request.Phone) {
		return ChannelOutreachResult{}, ErrInvalidPhone
	}
	if request.OperatorScopeID == "" {
		request.OperatorScopeID = DefaultOperatorScopeID
	}
	if request.ChannelID == "" {
		return ChannelOutreachResult{}, ErrUnknownChannel
	}

	// WhatsApp's provider subject is the digits-only phone identifier. Using
	// the same canonical subject here as the inbound webhook lets proactive
	// outreach and later replies resolve to one channel subject.
	subjectID := strings.TrimPrefix(request.Phone, "+")
	_, principal, err := s.ResolveChannelSession(ctx, ChannelSessionRequest{
		OperatorScopeID: request.OperatorScopeID,
		ChannelID:       request.ChannelID,
		SubjectID:       subjectID,
		Phone:           request.Phone,
	})
	if err != nil {
		return ChannelOutreachResult{}, err
	}
	store, ok := s.store.(interface {
		ListActiveMemberships(context.Context, string, string) ([]ActiveMembership, error)
		GetOnboardingState(context.Context, string) (string, error)
	})
	if !ok {
		return ChannelOutreachResult{}, ErrChannelInteractionUnavailable
	}
	memberships, err := store.ListActiveMemberships(ctx, principal.ApplicationUserID, principal.OperatorScopeID)
	if err != nil {
		return ChannelOutreachResult{}, err
	}
	if len(memberships) > 0 {
		return ChannelOutreachResult{UserState: "member", Reason: "already_member"}, nil
	}
	state, err := store.GetOnboardingState(ctx, principal.ApplicationUserID)
	if err != nil {
		return ChannelOutreachResult{}, err
	}
	switch state {
	case "join_pending":
		return ChannelOutreachResult{UserState: state, Reason: "join_pending"}, nil
	case "suspended":
		return ChannelOutreachResult{UserState: state, Reason: "suspended"}, nil
	default:
		if state == "" {
			state = "identified"
		}
		return ChannelOutreachResult{Eligible: true, UserState: state}, nil
	}
}
