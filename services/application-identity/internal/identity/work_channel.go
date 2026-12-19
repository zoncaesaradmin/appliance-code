package identity

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type workChannelStore interface {
	workChannelSender(context.Context, string, string, string, string) (string, bool, error)
}

func (s *PostgresStore) workChannelSender(ctx context.Context, account, channel, subject, phone string) (string, bool, error) {
	var audience string
	err := s.db.QueryRowContext(ctx, `
		SELECT c.audience FROM identity_channels c
		JOIN identity_operator_accounts a ON a.id=c.operator_account_id AND a.status='active'
		WHERE c.id=$1 AND c.operator_account_id=$2 AND c.enabled`, channel, account).Scan(&audience)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrUnknownChannel
	}
	if err != nil || audience != "provider" {
		return "", false, err
	}
	if !phonePattern.MatchString(phone) {
		return "", true, ErrInvalidPhone
	}
	var workType string
	err = s.db.QueryRowContext(ctx, `
		SELECT w.work_type FROM identity_work_enrollments w
		JOIN identity_users u ON u.id=w.user_id
		WHERE u.phone=$1 AND u.onboarding_state <> 'suspended'
		  AND NOT EXISTS (SELECT 1 FROM identity_channel_subjects
		                  WHERE channel_id=$2 AND external_subject_key=$3 AND status='blocked')`,
		phone, channel, s.rateDigest("channel-subject:"+channel, subject)).Scan(&workType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", true, nil
	}
	return workType, true, err
}

// Work WhatsApp provides a signed-in handoff. Work mutations and scope
// selection happen in the corresponding browser workspace after OTP.
func workChannelResult(workType, origin string) ChannelInteractionResult {
	path := "/provider/login"
	message := "Sign in to choose a work type or accept your invitation."
	switch workType {
	case WorkOffice:
		path = "/provider/office"
		message = "Open Zonity Admin Team and choose your Zonity."
	case WorkProvider:
		path = "/provider"
		message = "Open Service Provider and choose your business."
	}
	if origin != "" {
		message += " " + strings.TrimRight(origin, "/") + path
	}
	return ChannelInteractionResult{
		UserState: "work", ContextState: "work-sign-in",
		Actions: []ChannelAction{{Kind: "text", Text: message}},
	}
}
