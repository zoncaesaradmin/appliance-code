package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrZonityClaimed            = errors.New("Zonity already has an active internal provider")
	ErrInternalProviderName     = errors.New("the internal provider name is set from the Zonity name")
	ErrZonityMembershipRequired = errors.New("an active membership in this Zonity is required")
	ErrInternalAdminLimit       = errors.New("internal provider administrator limit reached")
	zonityIDPattern             = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

const MaxInternalProviderAdmins = 3

type zonityMembershipValidator func(ctx context.Context, accountID, userID, zonityID string) (ManagedZonity, error)

type AddMemberInput struct {
	EnrollWork               func(context.Context, string) error `json:"-"`
	UserID                   string                              `json:"user_id"`
	Role                     string                              `json:"role"`
	ValidateZonityMembership zonityMembershipValidator           `json:"-"`
}

type ManagedZonity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type InternalProviderInput struct {
	ZonityID     string `json:"zonity_id"`
	ExistingOnly bool   `json:"-"`
}

func (in InternalProviderInput) Valid(actorID, accountID string) bool {
	return ValidInternalProviderScope(actorID, accountID) && zonityIDPattern.MatchString(in.ZonityID)
}

func ValidInternalProviderScope(actorID, accountID string) bool {
	return idPattern.MatchString(actorID) && operatorAccountIDPattern.MatchString(accountID)
}

// CreateInternalProvider automatically approves a claim for a verified Zonity. The
// partial unique index arbitrates concurrent claims and allows a replacement
// when an earlier organization is inactive.
func (s *PostgresStore) CreateInternalProvider(ctx context.Context, actorID, accountID string, in InternalProviderInput, zonity ManagedZonity) (Provider, bool, error) {
	zonityName := strings.TrimSpace(zonity.Name)
	if !in.Valid(actorID, accountID) || zonity.ID != in.ZonityID || zonityName == "" {
		return Provider{}, false, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, false, fmt.Errorf("begin internal provider: %w", err)
	}
	defer tx.Rollback()

	if in.ExistingOnly {
		return s.existingInternalProvider(ctx, tx, actorID, accountID, zonity.ID)
	}
	item, err := s.insertInternalProvider(ctx, tx, accountID, actorID, zonity, zonityName)
	if errors.Is(err, sql.ErrNoRows) {
		return s.existingInternalProvider(ctx, tx, actorID, accountID, zonity.ID)
	}
	if err != nil {
		return Provider{}, false, fmt.Errorf("create internal provider: %w", err)
	}
	if err := s.recordProviderCreation(ctx, tx, actorID, actorID, item.ID); err != nil {
		return Provider{}, false, err
	}
	if err := s.audit(ctx, tx, actorID, item.ID, "provider.internal-claim.approved", "zonity", zonity.ID); err != nil {
		return Provider{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, false, fmt.Errorf("commit internal provider: %w", err)
	}
	item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
	return item, true, nil
}

func checkInternalAdminGrant(ctx context.Context, tx *sql.Tx, providerID string, input AddMemberInput) error {
	var accountID, zonityID string
	err := tx.QueryRowContext(ctx, `
		SELECT operator_account_id, COALESCE(managed_zonities->0->>'id', '')
		FROM provider_providers WHERE id=$1 AND provider_type='internal'
	`, providerID).Scan(&accountID, &zonityID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read internal provider scope: %w", err)
	}
	if !idPattern.MatchString(input.UserID) {
		return ErrZonityMembershipRequired
	}
	if err := checkInternalAdminLimit(ctx, tx, providerID, input.UserID, ""); err != nil {
		return err
	}
	if input.ValidateZonityMembership == nil || zonityID == "" {
		return ErrUnavailable
	}
	zone, err := input.ValidateZonityMembership(ctx, accountID, input.UserID, zonityID)
	if err != nil {
		return err
	}
	if zone.ID != zonityID {
		return ErrUnavailable
	}
	return nil
}

// The caller holds the provider lock. Count the admins who will remain alongside
// the incoming admin, excluding the outgoing admin on a primary transfer.
func checkInternalAdminLimit(ctx context.Context, tx *sql.Tx, providerID, incomingID, outgoingID string) error {
	var remaining int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM provider_memberships
		WHERE provider_id=$1 AND active AND role='provider-admin' AND user_id<>$2 AND user_id<>$3
	`, providerID, incomingID, outgoingID).Scan(&remaining); err != nil {
		return fmt.Errorf("count internal provider administrators: %w", err)
	}
	if remaining >= MaxInternalProviderAdmins {
		return ErrInternalAdminLimit
	}
	return nil
}

func (s *PostgresStore) insertInternalProvider(ctx context.Context, tx *sql.Tx, accountID, adminID string, zonity ManagedZonity, zonityName string) (Provider, error) {
	id, err := newID()
	if err != nil {
		return Provider{}, err
	}
	links, err := json.Marshal([]ManagedZonity{zonity})
	if err != nil {
		return Provider{}, fmt.Errorf("encode managed Zonity: %w", err)
	}
	var item Provider
	err = scanProvider(tx.QueryRowContext(ctx, `
		INSERT INTO provider_providers(id,operator_account_id,name,description,provider_type,managed_zonities,primary_admin_user_id,primary_admin_version)
		VALUES($1,$2,$3,'','internal',$4,$5,1)
		ON CONFLICT ((managed_zonities->0->>'id')) WHERE active AND provider_type='internal' DO NOTHING
		RETURNING id,operator_account_id,name,description,active,created_at,updated_at,settings,provider_type,managed_zonities`,
		id, accountID, zonityName+" Administration", links, adminID), &item)
	return item, err
}

func (s *PostgresStore) existingInternalProvider(ctx context.Context, tx *sql.Tx, actorID, accountID, zonityID string) (Provider, bool, error) {
	var item Provider
	err := scanProvider(tx.QueryRowContext(ctx, `
		SELECT p.id,p.operator_account_id,p.name,p.description,p.active,p.created_at,p.updated_at,p.settings,p.provider_type,p.managed_zonities
		FROM provider_providers p
		JOIN provider_memberships m ON m.provider_id=p.id AND m.active AND m.role='provider-admin'
		WHERE p.managed_zonities->0->>'id'=$1 AND p.operator_account_id=$2 AND m.user_id=$3
		  AND p.active AND p.provider_type='internal'`, zonityID, accountID, actorID), &item)
	if errors.Is(err, sql.ErrNoRows) {
		return Provider{}, false, ErrZonityClaimed
	}
	if err != nil {
		return Provider{}, false, fmt.Errorf("read claimed Zonity provider: %w", err)
	}
	item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
	return item, false, nil
}

func (s *PostgresStore) recordProviderCreation(ctx context.Context, tx *sql.Tx, actorID, adminID, providerID string) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,'provider-admin')`,
		providerID, adminID); err != nil {
		return fmt.Errorf("create provider membership: %w", err)
	}
	return s.audit(ctx, tx, actorID, providerID, "provider.created", "provider", providerID)
}

func (s *PostgresStore) UnclaimedZonities(ctx context.Context, zones []ManagedZonity) ([]ManagedZonity, error) {
	if len(zones) == 0 {
		return []ManagedZonity{}, nil
	}
	ids := make([]string, 0, len(zones))
	for _, zone := range zones {
		if !zonityIDPattern.MatchString(zone.ID) || strings.TrimSpace(zone.Name) == "" {
			return nil, errors.New("invalid Zonity in membership list")
		}
		ids = append(ids, zone.ID)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT managed_zonities->0->>'id' FROM provider_providers
		WHERE active AND provider_type='internal' AND managed_zonities->0->>'id'=ANY($1::text[])`, ids)
	if err != nil {
		return nil, fmt.Errorf("find claimed Zonities: %w", err)
	}
	defer rows.Close()
	claimed := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read claimed Zonity: %w", err)
		}
		claimed[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read claimed Zonities: %w", err)
	}
	eligible := make([]ManagedZonity, 0, len(zones))
	for _, zone := range zones {
		if !claimed[zone.ID] {
			eligible = append(eligible, zone)
		}
	}
	return eligible, nil
}
