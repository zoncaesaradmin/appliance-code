package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/unitlocator"
)

func (s *PostgresStore) CreateDiscoveryLink(ctx context.Context, tokenHash [32]byte, principal Principal, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO identity_discovery_links (token_hash, user_id, operator_account_id, channel_id, audience, expires_at, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`, tokenHash[:], principal.ApplicationUserID, principal.OperatorAccountID, principal.ChannelID, principal.Audience, expires, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("create discovery link: %w", err)
	}
	return nil
}

func (s *PostgresStore) LookupDiscoveryPrincipal(ctx context.Context, tokenHash [32]byte, now time.Time) (Principal, error) {
	var principal Principal
	err := s.db.QueryRowContext(ctx, `SELECT user_id, operator_account_id, channel_id, audience FROM identity_discovery_links WHERE token_hash = $1 AND expires_at > $2 AND used_at IS NULL`, tokenHash[:], now).Scan(&principal.ApplicationUserID, &principal.OperatorAccountID, &principal.ChannelID, &principal.Audience)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("lookup discovery link: %w", err)
	}
	principal.AuthMethod = "channel_link"
	principal.Roles = []string{}
	principal.Permissions = []string{}
	principal.ZoneScopes = []string{}
	return principal, nil
}

func (s *PostgresStore) EnsureZoneReference(ctx context.Context, zoneOperatorAccountID, zoneID, zoneType string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO identity_zones (id, operator_account_id, zone_type, created_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE SET zone_type = EXCLUDED.zone_type`,
		zoneID, zoneOperatorAccountID, zoneType)
	if err != nil {
		return fmt.Errorf("ensure zone reference: %w", err)
	}
	return nil
}

func (s *PostgresStore) ListActiveMemberships(ctx context.Context, userID, operatorAccountID string) ([]ActiveMembership, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.operator_account_id, m.zone_id, z.zone_type, COALESCE(m.membership_type, ''),
		       d.zone_id IS NOT NULL, selected.premise_code, selected.portion_code
		FROM identity_zone_memberships m
		JOIN identity_zones z ON z.id = m.zone_id
		LEFT JOIN identity_unit_directories d ON d.operator_account_id = z.operator_account_id AND d.zone_id = z.id
		LEFT JOIN LATERAL (
		    SELECT premise ->> 'code' AS premise_code, unit ->> 'portion' AS portion_code
		    FROM jsonb_array_elements(d.directory -> 'premises') AS premise
		    CROSS JOIN LATERAL jsonb_array_elements(premise -> 'units') AS unit
		    JOIN identity_unit_associations a ON a.unit_id=unit->>'id' AND a.operator_account_id=m.operator_account_id AND a.zone_id=m.zone_id AND a.user_id=m.user_id AND a.relationship='occupancy' AND a.active
 WHERE unit ->> 'retired' IS DISTINCT FROM 'true'
 ORDER BY a.changed_at DESC,a.unit_id
		    LIMIT 1
		) selected ON true
		WHERE m.user_id = $1 AND m.operator_account_id = $2 AND m.status = 'active'
		ORDER BY m.joined_at ASC, m.zone_id ASC`, userID, operatorAccountID)
	if err != nil {
		return nil, fmt.Errorf("list active memberships: %w", err)
	}
	defer rows.Close()
	memberships := make([]ActiveMembership, 0)
	for rows.Next() {
		var membership ActiveMembership
		var premise, portion sql.NullString
		if err := rows.Scan(&membership.OperatorAccountID, &membership.ZoneID, &membership.ZoneType, &membership.MembershipType,
			&membership.HasUnitDirectory, &premise, &portion); err != nil {
			return nil, fmt.Errorf("scan active membership: %w", err)
		}
		if premise.Valid || portion.Valid {
			membership.UnitName, err = unitlocator.Format(premise.String, portion.String)
			if err != nil {
				return nil, fmt.Errorf("format membership unit name: %w", err)
			}
		}
		memberships = append(memberships, membership)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list active memberships: %w", err)
	}
	return memberships, nil
}

const zoneMembershipKind = "zone-membership"

func (s *PostgresStore) activeMembershipOfType(ctx context.Context, userID string, membershipType MembershipType) (ActiveMembership, error) {
	membership := ActiveMembership{MembershipType: membershipType}
	err := s.db.QueryRowContext(ctx, `
		SELECT operator_account_id, zone_id FROM identity_zone_memberships
		WHERE user_id=$1 AND membership_type=$2 AND status='active'
	`, userID, membershipType).Scan(&membership.OperatorAccountID, &membership.ZoneID)
	if errors.Is(err, sql.ErrNoRows) {
		return ActiveMembership{}, nil
	}
	if err != nil {
		return ActiveMembership{}, fmt.Errorf("load active membership by type: %w", err)
	}
	return membership, nil
}

func (s *PostgresStore) revokeMissingMembership(ctx context.Context, userID string, membership ActiveMembership) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner string
	if err = tx.QueryRowContext(ctx, `SELECT operator_account_id FROM identity_zones WHERE id=$1 FOR UPDATE`, membership.ZoneID).Scan(&owner); err != nil {
		return err
	}
	// Recheck the exact membership before deactivating its dependent facts.
	var active bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM identity_zone_memberships WHERE user_id=$1 AND operator_account_id=$2 AND zone_id=$3 AND membership_type=$4 AND status='active')`, userID, membership.OperatorAccountID, membership.ZoneID, membership.MembershipType).Scan(&active); err != nil {
		return err
	}
	if active {
		if err = withdrawZoneMembership(ctx, tx, userID, membership.OperatorAccountID, membership.ZoneID); err != nil {
			return err
		}
		if err = s.closeUnitRequests(ctx, tx, owner, membership.ZoneID, userID, "system-policy", "Zonity removed", []string{}); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *PostgresStore) CreateZoneJoinRequest(ctx context.Context, userID, operatorAccountID, zoneID string, membershipType MembershipType, latitude, longitude float64, now time.Time) (JoinRequest, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return JoinRequest{}, fmt.Errorf("begin zone join request: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	request, err := s.createZoneJoinRequestTx(ctx, tx, userID, operatorAccountID, zoneID, membershipType, latitude, longitude, now)
	if err != nil {
		return request, err
	}
	return request, tx.Commit()
}

func (s *PostgresStore) createZoneJoinRequestTx(ctx context.Context, tx *sql.Tx, userID, operatorAccountID, zoneID string, membershipType MembershipType, latitude, longitude float64, now time.Time) (JoinRequest, error) {
	// Lock the same Zonity row as directory edits and Admin appointments
	// before the user-wide admission lock. This serializes bootstrap decisions.
	var zoneType ZoneType
	var ownerAccount string
	err := tx.QueryRowContext(ctx, `SELECT zone_type,operator_account_id FROM identity_zones WHERE id = $1 FOR UPDATE`, zoneID).Scan(&zoneType, &ownerAccount)
	if errors.Is(err, sql.ErrNoRows) {
		return JoinRequest{}, ErrInvalidZone
	}
	if err != nil {
		return JoinRequest{}, fmt.Errorf("load join zone: %w", err)
	}
	var lockedUserID string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM identity_users WHERE id = $1 AND onboarding_state<>'suspended' FOR NO KEY UPDATE`, userID).Scan(&lockedUserID); err != nil {
		return JoinRequest{}, fmt.Errorf("lock customer for zone join: %w", err)
	}
	var sameZone, sameType bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM identity_zone_memberships WHERE user_id = $1 AND status = 'active' AND zone_id = $2),
		       EXISTS (SELECT 1 FROM identity_zone_memberships WHERE user_id = $1 AND status = 'active' AND membership_type = $3)`,
		userID, zoneID, membershipType,
	).Scan(&sameZone, &sameType); err != nil {
		return JoinRequest{}, fmt.Errorf("check active customer memberships: %w", err)
	}
	if sameZone {
		return JoinRequest{}, ErrAlreadyMember
	}
	rule := s.approvalRules[zoneMembershipKind]
	previous, err := approval.ScanWorkflow(tx.QueryRowContext(ctx, `SELECT body FROM approval_workflows
 WHERE account_id=$1 AND scope_kind='zonity' AND scope_id=$2 AND workflow_key=$3 AND target_id=$4
 AND body->'payload'->>'member_account'=$5 ORDER BY created_at DESC,id DESC LIMIT 1 FOR UPDATE`, ownerAccount, zoneID, zoneMembershipKind, userID, operatorAccountID))
	if err == nil {
		var payload zoneJoinPayload
		if err = json.Unmarshal(previous.Payload, &payload); err != nil {
			return JoinRequest{}, err
		}
		request := joinResult(previous, zoneType, payload.MembershipType)
		if previous.Status == approval.Approved {
			var withdrawn bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM approval_workflows WHERE scope_kind='zonity' AND scope_id=$1 AND target_id=$2 AND workflow_key='zone-membership-withdrawal' AND activation='effective' AND created_at>$3)`, zoneID, userID, previous.CreatedAt).Scan(&withdrawn); err != nil {
				return JoinRequest{}, err
			}
			if !withdrawn {
				return JoinRequest{}, ErrJoinInactive
			}
		} else {
			if payload.MembershipType != membershipType {
				return JoinRequest{}, ErrMembershipLinked
			}
			return request, ErrJoinExists
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return JoinRequest{}, err
	}
	if sameType {
		return JoinRequest{}, ErrMembershipLimit
	}
	var hasAdmin bool
	if err := tx.QueryRowContext(ctx, activeOfficeAdminSQL, ownerAccount, zoneID).Scan(&hasAdmin); err != nil {
		return JoinRequest{}, fmt.Errorf("check Zonity Admin Team: %w", err)
	}
	facts := approval.Facts{PrerequisitesMet: true}
	if hasAdmin {
		facts.ActiveAdmins = 1
	}
	outcome, err := approval.Evaluate(rule.Mode, facts)
	if err != nil {
		return JoinRequest{}, err
	}
	payload, err := json.Marshal(zoneJoinPayload{MemberAccount: operatorAccountID, MembershipType: membershipType, Latitude: latitude, Longitude: longitude})
	if err != nil {
		return JoinRequest{}, err
	}
	w, err := approval.NewWorkflow(rand.Text(), userID, userID, approval.Scope{AccountID: ownerAccount, Kind: "zonity", ID: zoneID}, rule, payload, now)
	if err != nil {
		return JoinRequest{}, err
	}
	if err = s.approvalRepo.Insert(ctx, tx, w); err != nil {
		return JoinRequest{}, err
	}
	if outcome == approval.Automatic {
		before := w.Version
		w, _, err = w.Review("system-policy", approval.Decision{Status: approval.Approved, Version: before, Reason: string(rule.Mode)}, now)
		if err != nil {
			return JoinRequest{}, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return JoinRequest{}, err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO identity_zone_memberships(user_id,operator_account_id,zone_id,status,joined_at,membership_type) VALUES($1,$2,$3,'active',$4,$5) ON CONFLICT(user_id,operator_account_id,zone_id) DO UPDATE SET status='active',joined_at=EXCLUDED.joined_at,membership_type=EXCLUDED.membership_type WHERE identity_zone_memberships.status='revoked'`, userID, operatorAccountID, zoneID, now, membershipType); err != nil {
			return JoinRequest{}, err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE identity_users SET onboarding_state='onboarded' WHERE id=$1`, userID); err != nil {
			return JoinRequest{}, err
		}
		before = w.Version
		w, _, err = w.Activate(before)
		if err != nil {
			return JoinRequest{}, err
		}
		if err = s.approvalRepo.Save(ctx, tx, before, w); err != nil {
			return JoinRequest{}, err
		}
	} else if _, err = tx.ExecContext(ctx, `UPDATE identity_users SET onboarding_state=CASE WHEN onboarding_state='identified' THEN 'join_pending' ELSE onboarding_state END WHERE id=$1`, userID); err != nil {
		return JoinRequest{}, err
	}
	request := joinResult(w, zoneType, membershipType)

	return request, nil
}

type zoneJoinPayload struct {
	MemberAccount  string         `json:"member_account"`
	MembershipType MembershipType `json:"membership_type"`
	Latitude       float64        `json:"latitude"`
	Longitude      float64        `json:"longitude"`
}

func joinResult(w approval.Workflow, zoneType ZoneType, membershipType MembershipType) JoinRequest {
	mode := "admin_review"
	if w.Status == approval.Approved && w.ReviewedBy == "system-policy" {
		mode = "auto_no_admin"
	}
	return JoinRequest{ZoneID: w.Scope.ID, ZoneType: zoneType, Status: string(w.Status), ApprovalMode: mode, MembershipType: membershipType}
}

func (s *PostgresStore) CreateZoneCreationRequest(ctx context.Context, userID, operatorAccountID, name string, now time.Time) (ZoneCreationRequest, error) {
	var request ZoneCreationRequest
	err := s.db.QueryRowContext(ctx, `INSERT INTO identity_zone_creation_requests (user_id, operator_account_id, requested_name, status, requested_at) VALUES ($1, $2, $3, 'pending', $4) ON CONFLICT (user_id, operator_account_id, requested_name) DO UPDATE SET requested_at = identity_zone_creation_requests.requested_at RETURNING requested_name, status`, userID, operatorAccountID, name, now).Scan(&request.Name, &request.Status)
	if err != nil {
		return ZoneCreationRequest{}, fmt.Errorf("create zone creation request: %w", err)
	}
	return request, nil
}

func (s *PostgresStore) ResolveChannelSession(ctx context.Context, request ChannelSessionRequest, tokenHash [32]byte, sessionID string, now, expires time.Time) (Principal, error) {
	if request.OperatorAccountID == "" || request.ChannelID == "" || request.SubjectID == "" || sessionID == "" || !expires.After(now) {
		return Principal{}, ErrSubjectNotLinked
	}
	subjectKey := s.rateDigest("channel-subject:"+request.ChannelID, request.SubjectID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Principal{}, fmt.Errorf("begin channel resolution: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var audience string
	var autoRegister, enabled bool
	if err := tx.QueryRowContext(ctx, `SELECT audience, auto_register, enabled FROM identity_channels WHERE id = $1 AND operator_account_id = $2 FOR SHARE`, request.ChannelID, request.OperatorAccountID).Scan(&audience, &autoRegister, &enabled); errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnknownChannel
	} else if err != nil {
		return Principal{}, fmt.Errorf("load channel policy: %w", err)
	}
	if !enabled {
		return Principal{}, ErrUnknownChannel
	}
	var subjectID, userID, status string
	err = tx.QueryRowContext(ctx, `SELECT id, COALESCE(user_id, ''), status FROM identity_channel_subjects WHERE channel_id = $1 AND external_subject_key = $2 FOR UPDATE`, request.ChannelID, subjectKey).Scan(&subjectID, &userID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		if !autoRegister || request.Phone == "" {
			return Principal{}, ErrSubjectNotLinked
		}
		userID, err = findOrCreateUser(ctx, tx, request.Phone, now)
		if err != nil {
			return Principal{}, err
		}
		rawID := make([]byte, 16)
		if _, err := rand.Read(rawID); err != nil {
			return Principal{}, fmt.Errorf("generate channel subject id: %w", err)
		}
		subjectID = hex.EncodeToString(rawID)
		status = ChannelSubjectLinked
		if _, err := tx.ExecContext(ctx, `INSERT INTO identity_channel_subjects (id, channel_id, external_subject_key, user_id, status, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $6)`, subjectID, request.ChannelID, subjectKey, userID, status, now); err != nil {
			return Principal{}, fmt.Errorf("create channel subject: %w", err)
		}
	} else if err != nil {
		return Principal{}, fmt.Errorf("load channel subject: %w", err)
	}
	if status == ChannelSubjectBlocked {
		return Principal{}, ErrSubjectBlocked
	}
	if userID == "" {
		if request.Phone == "" || !autoRegister {
			return Principal{}, ErrSubjectNotLinked
		}
		userID, err = findOrCreateUser(ctx, tx, request.Phone, now)
		if err != nil {
			return Principal{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE identity_channel_subjects SET user_id = $2, status = $3, updated_at = $4 WHERE id = $1`, subjectID, userID, ChannelSubjectLinked, now); err != nil {
			return Principal{}, fmt.Errorf("link channel subject: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO identity_sessions (token_hash, session_id, user_id, operator_account_id, channel_id, subject_id, audience, auth_method, expires_at, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, tokenHash[:], sessionID, userID, request.OperatorAccountID, request.ChannelID, subjectID, audience, "channel_proof", expires, now); err != nil {
		return Principal{}, fmt.Errorf("create channel session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Principal{}, fmt.Errorf("commit channel session: %w", err)
	}
	return Principal{ApplicationUserID: userID, OperatorAccountID: request.OperatorAccountID, ChannelID: request.ChannelID, Audience: audience, SubjectID: subjectID, SessionID: sessionID, AuthMethod: "channel_proof", ExpiresAt: expires, Roles: []string{}, Permissions: []string{}, ZoneScopes: []string{}}, nil
}

func findOrCreateUser(ctx context.Context, tx *sql.Tx, phone string, now time.Time) (string, error) {
	rawID := make([]byte, 16)
	if _, err := rand.Read(rawID); err != nil {
		return "", fmt.Errorf("generate user id: %w", err)
	}
	var userID string
	if err := tx.QueryRowContext(ctx, `INSERT INTO identity_users (id, phone, created_at) VALUES ($1, $2, $3) ON CONFLICT (phone) DO UPDATE SET phone = EXCLUDED.phone RETURNING id`, hex.EncodeToString(rawID), phone, now).Scan(&userID); err != nil {
		return "", fmt.Errorf("find or create user: %w", err)
	}
	return userID, nil
}
