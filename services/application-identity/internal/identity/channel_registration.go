package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrInvalidChannelRegistration  = errors.New("invalid channel registration")
	ErrChannelRegistrationConflict = errors.New("channel registration conflicts with an existing channel")
)

// ChannelRegistrationRequest is the provider-neutral declaration of a
// channel adapter. The adapter supplies its stable channel ID at startup;
// Identity owns the durable policy used by all later channel requests.
type ChannelRegistrationRequest struct {
	OperatorAccountID string `json:"operator_account_id"`
	ChannelID         string `json:"channel_id"`
	Audience          string `json:"audience"`
	AutoRegister      bool   `json:"auto_register"`
	Enabled           bool   `json:"enabled"`
}

// ChannelRegistrationStore persists channel declarations. It is separate
// from the onboarding store so startup registration does not add provider
// lifecycle concerns to the user-facing onboarding contract.
type ChannelRegistrationStore interface {
	EnsureChannel(context.Context, ChannelRegistrationRequest) error
}

func (s *Service) EnsureChannelRegistration(ctx context.Context, request ChannelRegistrationRequest) error {
	request, err := normalizeChannelRegistration(request)
	if err != nil {
		return ErrInvalidChannelRegistration
	}
	store, ok := s.store.(ChannelRegistrationStore)
	if !ok {
		return errors.New("channel registration is unavailable")
	}
	return store.EnsureChannel(ctx, request)
}

func normalizeChannelRegistration(request ChannelRegistrationRequest) (ChannelRegistrationRequest, error) {
	request.OperatorAccountID = strings.TrimSpace(request.OperatorAccountID)
	if request.OperatorAccountID == "" {
		request.OperatorAccountID = DefaultOperatorAccountID
	}
	request.ChannelID = strings.TrimSpace(request.ChannelID)
	request.Audience = strings.TrimSpace(request.Audience)
	if !operatorAccountIDPattern.MatchString(request.OperatorAccountID) || !channelIDPattern.MatchString(request.ChannelID) || !validChannelAudience(request.Audience) {
		return ChannelRegistrationRequest{}, ErrInvalidChannelRegistration
	}
	return request, nil
}

func validChannelAudience(audience string) bool {
	switch audience {
	case "customer", "provider", "zone-admin", "operator-admin":
		return true
	default:
		return false
	}
}

func (s *PostgresStore) EnsureChannel(ctx context.Context, request ChannelRegistrationRequest) error {
	var registeredID string
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO identity_channels (id, operator_account_id, audience, auto_register, enabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, clock_timestamp(), clock_timestamp())
		ON CONFLICT (id) DO UPDATE SET
			auto_register = EXCLUDED.auto_register,
			enabled = EXCLUDED.enabled,
			updated_at = clock_timestamp()
		WHERE identity_channels.operator_account_id = EXCLUDED.operator_account_id
		  AND identity_channels.audience = EXCLUDED.audience
		RETURNING id`, request.ChannelID, request.OperatorAccountID, request.Audience, request.AutoRegister, request.Enabled).Scan(&registeredID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrChannelRegistrationConflict
	}
	if err != nil {
		return fmt.Errorf("ensure identity channel: %w", err)
	}
	return nil
}
