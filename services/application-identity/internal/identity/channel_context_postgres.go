package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

func (s *PostgresStore) LoadChannelContext(ctx context.Context, operatorAccountID, channelID, subjectID string, now time.Time) (channelContext, error) {
	var state, selectedZoneID string
	var latitude, longitude sql.NullFloat64
	var candidateJSON []byte
	var expiresAt time.Time
	err := s.db.QueryRowContext(ctx, `SELECT state, latitude, longitude, candidate_zone_ids, expires_at, COALESCE(selected_zone_id, '') FROM identity_channel_contexts WHERE operator_account_id=$1 AND channel_id=$2 AND subject_id=$3`, operatorAccountID, channelID, subjectID).Scan(&state, &latitude, &longitude, &candidateJSON, &expiresAt, &selectedZoneID)
	if errors.Is(err, sql.ErrNoRows) {
		return channelContext{}, nil
	}
	if err != nil {
		return channelContext{}, fmt.Errorf("load channel context: %w", err)
	}
	if !expiresAt.After(now) {
		return channelContext{}, nil
	}
	var candidateZoneIDs []string
	if err := json.Unmarshal(candidateJSON, &candidateZoneIDs); err != nil {
		return channelContext{}, fmt.Errorf("decode channel context zones: %w", err)
	}
	result := channelContext{State: state, CandidateZoneIDs: candidateZoneIDs, SelectedZoneID: selectedZoneID, ExpiresAt: expiresAt}
	if latitude.Valid {
		result.Latitude = &latitude.Float64
	}
	if longitude.Valid {
		result.Longitude = &longitude.Float64
	}
	return result, nil
}

func (s *PostgresStore) SaveChannelContext(ctx context.Context, operatorAccountID, channelID, subjectID, userID string, value channelContext, eventID string, expiresAt time.Time) error {
	candidateJSON, err := json.Marshal(value.CandidateZoneIDs)
	if err != nil {
		return fmt.Errorf("encode channel context zones: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO identity_channel_contexts (operator_account_id, channel_id, subject_id, user_id, state, latitude, longitude, candidate_zone_ids, expires_at, last_event_id, selected_zone_id, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10,NULLIF($11,''),clock_timestamp(),clock_timestamp())
		ON CONFLICT (operator_account_id, channel_id, subject_id) DO UPDATE SET user_id=EXCLUDED.user_id, state=EXCLUDED.state, latitude=EXCLUDED.latitude, longitude=EXCLUDED.longitude,
			candidate_zone_ids=EXCLUDED.candidate_zone_ids, expires_at=EXCLUDED.expires_at, last_event_id=EXCLUDED.last_event_id, selected_zone_id=EXCLUDED.selected_zone_id, updated_at=clock_timestamp()`,
		operatorAccountID, channelID, subjectID, userID, value.State, nullableFloat(value.Latitude), nullableFloat(value.Longitude), candidateJSON, expiresAt, eventID, value.SelectedZoneID,
	)
	if err != nil {
		return fmt.Errorf("save channel context: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetOnboardingState(ctx context.Context, userID string) (string, error) {
	var state string
	err := s.db.QueryRowContext(ctx, `SELECT onboarding_state FROM identity_users WHERE id=$1`, userID).Scan(&state)
	if err != nil {
		return "", fmt.Errorf("load onboarding state: %w", err)
	}
	return state, nil
}

func (s *PostgresStore) LookupChannelInteraction(ctx context.Context, channelID, eventID string) ([]byte, error) {
	var response []byte
	err := s.db.QueryRowContext(ctx, `SELECT response FROM identity_channel_interactions WHERE channel_id=$1 AND event_id=$2`, channelID, eventID).Scan(&response)
	return response, err
}

func (s *PostgresStore) SaveChannelInteraction(ctx context.Context, channelID, eventID string, response []byte, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO identity_channel_interactions (channel_id, event_id, response, created_at) VALUES ($1,$2,$3::jsonb,$4) ON CONFLICT (channel_id,event_id) DO NOTHING`, channelID, eventID, response, now)
	if err != nil {
		return fmt.Errorf("save channel interaction: %w", err)
	}
	return nil
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}
