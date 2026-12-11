package provider

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrZonityAdministratorChanged = errors.New("Zonity administrator already changed")
	ErrPrimaryProviderAdmin       = errors.New("the operator manages the primary administrator")
)

const unassignedAdministratorRevision = "unassigned"

type ZonityAdministrator struct {
	ManagedZonity
	ProviderName string `json:"provider_name,omitempty"`
	Revision     string `json:"revision"`
}

type zonityAdministratorState struct {
	providerID string
	name       string
	userID     string
	version    int64
}

func (s zonityAdministratorState) revision() string {
	if s.providerID == "" {
		return unassignedAdministratorRevision
	}
	return s.providerID + ":" + strconv.FormatInt(s.version, 10)
}

func (s *PostgresStore) ZonityAdministrators(ctx context.Context, accountID string, zones []ManagedZonity) ([]ZonityAdministrator, error) {
	result := make([]ZonityAdministrator, 0, len(zones))
	if len(zones) == 0 {
		return result, nil
	}
	ids := make([]string, 0, len(zones))
	for _, zone := range zones {
		ids = append(ids, zone.ID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT managed_zonities->0->>'id', id, name, primary_admin_version
		FROM provider_providers WHERE operator_account_id=$1 AND active AND provider_type='internal'
		  AND managed_zonities->0->>'id'=ANY($2::text[])`, accountID, ids)
	if err != nil {
		return nil, fmt.Errorf("list Zonity administrators: %w", err)
	}
	defer rows.Close()
	states := make(map[string]zonityAdministratorState, len(zones))
	for rows.Next() {
		var zonityID string
		var state zonityAdministratorState
		if err := rows.Scan(&zonityID, &state.providerID, &state.name, &state.version); err != nil {
			return nil, fmt.Errorf("read Zonity administrator: %w", err)
		}
		states[zonityID] = state
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read Zonity administrators: %w", err)
	}
	for _, zone := range zones {
		state := states[zone.ID]
		result = append(result, ZonityAdministrator{ManagedZonity: zone, ProviderName: state.name, Revision: state.revision()})
	}
	return result, nil
}

func (s *PostgresStore) AssignZonityAdministrator(ctx context.Context, operatorID, accountID, adminID, expectedRevision string, zone ManagedZonity) (ZonityAdministrator, error) {
	name := strings.TrimSpace(zone.Name)
	if !actorIDPattern.MatchString(operatorID) || !ValidInternalProviderScope(adminID, accountID) ||
		!zonityIDPattern.MatchString(zone.ID) || name == "" || expectedRevision == "" {
		return ZonityAdministrator{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ZonityAdministrator{}, fmt.Errorf("begin Zonity administrator assignment: %w", err)
	}
	defer tx.Rollback()

	var state zonityAdministratorState
	err = tx.QueryRowContext(ctx, `
		SELECT p.id, p.name, p.primary_admin_version, COALESCE(p.primary_admin_user_id, (
			SELECT m.user_id FROM provider_memberships m
			WHERE m.provider_id=p.id AND m.active AND m.role='provider-admin'
			ORDER BY (m.user_id=(SELECT a.actor_user_id FROM provider_audit_events a
				WHERE a.provider_id=p.id AND a.action='provider.created' ORDER BY a.id LIMIT 1)) DESC NULLS LAST,
				m.created_at, m.user_id LIMIT 1), '')
		FROM provider_providers p
		WHERE p.operator_account_id=$1 AND p.active AND p.provider_type='internal' AND p.managed_zonities->0->>'id'=$2
		FOR UPDATE OF p`, accountID, zone.ID).Scan(&state.providerID, &state.name, &state.version, &state.userID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ZonityAdministrator{}, fmt.Errorf("lock Zonity administrator: %w", err)
	}
	if state.revision() != expectedRevision {
		return ZonityAdministrator{}, ErrZonityAdministratorChanged
	}

	if state.providerID == "" {
		item, err := s.insertInternalProvider(ctx, tx, accountID, adminID, zone, name)
		if errors.Is(err, sql.ErrNoRows) {
			return ZonityAdministrator{}, ErrZonityAdministratorChanged
		}
		if err != nil {
			return ZonityAdministrator{}, fmt.Errorf("create managed provider: %w", err)
		}
		if err := s.recordProviderCreation(ctx, tx, operatorID, adminID, item.ID); err != nil {
			return ZonityAdministrator{}, err
		}
		state = zonityAdministratorState{providerID: item.ID, name: item.Name, userID: adminID, version: 1}
	} else {
		if state.userID == adminID && state.version > 0 {
			return ZonityAdministrator{ManagedZonity: zone, ProviderName: state.name, Revision: state.revision()}, nil
		}
		if err := checkInternalAdminLimit(ctx, tx, state.providerID, adminID, state.userID); err != nil {
			return ZonityAdministrator{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,'provider-admin')
			ON CONFLICT(provider_id,user_id) DO UPDATE SET role='provider-admin', active=true`, state.providerID, adminID); err != nil {
			return ZonityAdministrator{}, fmt.Errorf("grant provider administrator: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE provider_memberships SET active=false
			WHERE provider_id=$1 AND user_id=$2 AND user_id<>$3 AND role='provider-admin'`, state.providerID, state.userID, adminID); err != nil {
			return ZonityAdministrator{}, fmt.Errorf("revoke previous provider administrator: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE provider_providers SET primary_admin_user_id=$2, primary_admin_version=primary_admin_version+1, updated_at=now()
			WHERE id=$1`, state.providerID, adminID); err != nil {
			return ZonityAdministrator{}, fmt.Errorf("save primary provider administrator: %w", err)
		}
		state.version++
	}
	if err := s.audit(ctx, tx, operatorID, state.providerID, "provider.zonity-administrator.assigned", "provider-member", adminID); err != nil {
		return ZonityAdministrator{}, err
	}
	if err := tx.Commit(); err != nil {
		return ZonityAdministrator{}, fmt.Errorf("commit Zonity administrator assignment: %w", err)
	}
	return ZonityAdministrator{ManagedZonity: zone, ProviderName: state.name, Revision: state.revision()}, nil
}
