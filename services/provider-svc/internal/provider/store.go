package provider

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var (
	ErrInvalid               = errors.New("invalid provider input")
	ErrForbidden             = errors.New("provider access forbidden")
	ErrNotFound              = errors.New("provider not found")
	ErrWorkTypeConflict      = errors.New("this phone is registered for Zonity Admin Team")
	ErrConflict              = errors.New("provider already exists")
	ErrLastAdministrator     = errors.New("provider must retain an active administrator")
	ErrUnavailable           = errors.New("provider store unavailable")
	idPattern                = regexp.MustCompile(`^[0-9a-f]{32}$`)
	actorIDPattern           = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	operatorAccountIDPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)
)

type Provider struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	OperatorAccountID string          `json:"operator_account_id"`
	Description       string          `json:"description"`
	Active            bool            `json:"active"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	Settings          Settings        `json:"settings"`
	ProviderType      string          `json:"provider_type"`
	ManagedZonities   []ManagedZonity `json:"managed_zonities"`
}

type Membership struct {
	ProviderID string    `json:"provider_id"`
	UserID     string    `json:"user_id"`
	Role       string    `json:"role"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateInput struct {
	Name              string                              `json:"name"`
	Description       string                              `json:"description"`
	OperatorAccountID string                              `json:"-"`
	EnrollWork        func(context.Context, string) error `json:"-"`
}

type UpdateInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Settings    *Settings
}

type Context struct {
	UserID             string     `json:"user_id"`
	Role               string     `json:"role,omitempty"`
	Providers          []Provider `json:"providers"`
	SelectedProviderID string     `json:"selected_provider_id,omitempty"`
}

type Tool struct {
	ProviderID    string         `json:"provider_id"`
	ToolID        string         `json:"tool_id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Category      string         `json:"category"`
	Enabled       bool           `json:"enabled"`
	Configuration map[string]any `json:"configuration"`
	UpdatedAt     *time.Time     `json:"updated_at,omitempty"`
}

type ToolInput struct {
	Enabled       bool           `json:"enabled"`
	Configuration map[string]any `json:"configuration"`
}

type PostgresStore struct {
	db              *sql.DB
	toolCatalog     []ToolDefinition
	toolDefinitions map[string]ToolDefinition
	settingsSchema  *jsonschema.Schema
}

func NewPostgresStore(db *sql.DB) (*PostgresStore, error) {
	if db == nil {
		return nil, errors.New("missing provider database")
	}
	settingsSchema, err := compileSettingsSchema()
	if err != nil {
		return nil, err
	}
	toolCatalog, err := loadToolDefinitions()
	if err != nil {
		return nil, err
	}
	toolDefinitions := make(map[string]ToolDefinition, len(toolCatalog))
	for _, definition := range toolCatalog {
		toolDefinitions[definition.ToolID] = definition
	}
	return &PostgresStore{db: db, toolCatalog: toolCatalog, toolDefinitions: toolDefinitions, settingsSchema: settingsSchema}, nil
}

func (s *PostgresStore) List(ctx context.Context, actorID string) ([]Provider, error) {
	if !actorIDPattern.MatchString(actorID) {
		return nil, fmt.Errorf("%w: actor", ErrInvalid)
	}
	query := `SELECT p.id,p.operator_account_id,p.name,p.description,p.active,p.created_at,p.updated_at,p.settings,p.provider_type,p.managed_zonities FROM provider_providers p`
	args := []any{}
	query += ` JOIN provider_memberships m ON m.provider_id=p.id AND m.user_id=$1 AND m.active`
	args = append(args, actorID)
	query += ` WHERE p.active ORDER BY p.created_at,p.id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list providers: %w", err)
	}
	defer rows.Close()
	providers := make([]Provider, 0)
	for rows.Next() {
		var item Provider
		if err := scanProvider(rows, &item); err != nil {
			return nil, fmt.Errorf("scan provider: %w", err)
		}
		item.CreatedAt = item.CreatedAt.UTC()
		item.UpdatedAt = item.UpdatedAt.UTC()
		providers = append(providers, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read providers: %w", err)
	}
	return providers, nil
}

func (s *PostgresStore) Create(ctx context.Context, actorID string, input CreateInput) (Provider, error) {
	if !actorIDPattern.MatchString(actorID) || !operatorAccountIDPattern.MatchString(strings.TrimSpace(input.OperatorAccountID)) || strings.TrimSpace(input.Name) == "" || len(input.Name) > 160 || len(input.Description) > 2000 {
		return Provider{}, fmt.Errorf("%w: profile", ErrInvalid)
	}
	id, err := newID()
	if err != nil {
		return Provider{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, fmt.Errorf("begin provider: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "provider-profile:"+actorID); err != nil {
		return Provider{}, err
	}
	var existingID string
	if err := tx.QueryRowContext(ctx, `SELECT m.provider_id FROM provider_memberships m
		JOIN provider_providers p ON p.id=m.provider_id AND p.provider_type='external'
		WHERE m.user_id=$1 AND m.active ORDER BY m.created_at,m.provider_id LIMIT 1`, actorID).Scan(&existingID); err == nil {
		return Provider{}, ErrConflict
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Provider{}, fmt.Errorf("check provider membership: %w", err)
	}
	var item Provider
	err = scanProvider(tx.QueryRowContext(ctx, `INSERT INTO provider_providers(id,operator_account_id,name,description) VALUES($1,$2,$3,$4) RETURNING id,operator_account_id,name,description,active,created_at,updated_at,settings,provider_type,managed_zonities`, id, strings.TrimSpace(input.OperatorAccountID), strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)), &item)
	if err != nil {
		return Provider{}, fmt.Errorf("create provider: %w", err)
	}
	if err := s.recordProviderCreation(ctx, tx, actorID, actorID, item.ID); err != nil {
		return Provider{}, err
	}
	if input.EnrollWork != nil {
		if err := input.EnrollWork(ctx, actorID); err != nil {
			return Provider{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, fmt.Errorf("commit provider: %w", err)
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) Get(ctx context.Context, actorID, providerID string) (Provider, error) {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return Provider{}, ErrNotFound
	}
	query := `SELECT p.id,p.operator_account_id,p.name,p.description,p.active,p.created_at,p.updated_at,p.settings,p.provider_type,p.managed_zonities FROM provider_providers p`
	args := []any{providerID}
	query += ` JOIN provider_memberships m ON m.provider_id=p.id AND m.user_id=$2 AND m.active`
	args = append(args, actorID)
	query += ` WHERE p.id=$1 AND p.active`
	var item Provider
	if err := scanProvider(s.db.QueryRowContext(ctx, query, args...), &item); errors.Is(err, sql.ErrNoRows) {
		return Provider{}, ErrNotFound
	} else if err != nil {
		return Provider{}, fmt.Errorf("get provider: %w", err)
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) ListMembers(ctx context.Context, actorID, providerID string) ([]Membership, error) {
	if _, err := s.authorize(ctx, actorID, providerID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT provider_id,user_id,role,active,created_at FROM provider_memberships WHERE provider_id=$1 ORDER BY created_at,user_id`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list provider members: %w", err)
	}
	defer rows.Close()
	items := make([]Membership, 0)
	for rows.Next() {
		var item Membership
		if err := rows.Scan(&item.ProviderID, &item.UserID, &item.Role, &item.Active, &item.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan provider member: %w", err)
		}
		item.CreatedAt = item.CreatedAt.UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) AddMember(ctx context.Context, actorID, providerID string, input AddMemberInput) (Membership, error) {
	if !actorIDPattern.MatchString(input.UserID) || (input.Role != "provider-admin" && input.Role != "provider-operator" && input.Role != "provider-viewer") {
		return Membership{}, fmt.Errorf("%w: member", ErrInvalid)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Membership{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeMutation(ctx, tx, actorID, providerID); err != nil {
		return Membership{}, err
	}
	if input.Role == "provider-admin" {
		if err := checkInternalAdminGrant(ctx, tx, providerID, input); err != nil {
			return Membership{}, err
		}
	} else {
		var primaryAdmin, anotherAdmin bool
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(p.primary_admin_user_id=$2, false), EXISTS (
				SELECT 1 FROM provider_memberships m WHERE m.provider_id=p.id AND m.user_id<>$2 AND m.active AND m.role='provider-admin'
			) FROM provider_providers p WHERE p.id=$1`, providerID, input.UserID).Scan(&primaryAdmin, &anotherAdmin); err != nil {
			return Membership{}, fmt.Errorf("check provider administrators: %w", err)
		}
		if primaryAdmin {
			return Membership{}, ErrPrimaryProviderAdmin
		}
		if !anotherAdmin {
			return Membership{}, ErrLastAdministrator
		}
	}

	var item Membership
	err = tx.QueryRowContext(ctx, `INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(provider_id,user_id) DO UPDATE SET role=excluded.role,active=true RETURNING provider_id,user_id,role,active,created_at`, providerID, input.UserID, input.Role).Scan(&item.ProviderID, &item.UserID, &item.Role, &item.Active, &item.CreatedAt)
	if err != nil {
		return Membership{}, fmt.Errorf("add provider member: %w", err)
	}
	if err = s.audit(ctx, tx, actorID, providerID, "provider.member.updated", "membership", input.UserID); err != nil {
		return Membership{}, err
	}
	if input.EnrollWork != nil {
		var providerType string
		if err := tx.QueryRowContext(ctx, `SELECT provider_type FROM provider_providers WHERE id=$1`, providerID).Scan(&providerType); err != nil {
			return Membership{}, err
		}
		if providerType == "external" {
			if err := input.EnrollWork(ctx, input.UserID); err != nil {
				return Membership{}, err
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return Membership{}, err
	}
	item.CreatedAt = item.CreatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) authorize(ctx context.Context, actorID, providerID string) (string, error) {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return "", ErrForbidden
	}
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT m.role FROM provider_memberships m JOIN provider_providers p ON p.id=m.provider_id AND p.active WHERE m.provider_id=$1 AND m.user_id=$2 AND m.active`, providerID, actorID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	} else if err != nil {
		return "", fmt.Errorf("authorize provider member: %w", err)
	}
	return role, nil
}

// Mutations lock the provider before memberships. This serializes role changes,
// preserves the last-administrator invariant and avoids shared-lock upgrades
// when profile writes update the same provider. The caller owns the transaction.
func (s *PostgresStore) authorizeMutation(ctx context.Context, tx *sql.Tx, actorID, providerID string) error {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return ErrForbidden
	}
	var id string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM provider_providers WHERE id=$1 AND active FOR UPDATE`, providerID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	} else if err != nil {
		return fmt.Errorf("lock provider: %w", err)
	}
	var role string
	if err := tx.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE provider_id=$1 AND user_id=$2 AND active FOR SHARE`, providerID, actorID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	} else if err != nil {
		return fmt.Errorf("authorize provider mutation: %w", err)
	}
	if role != "provider-admin" {
		return ErrForbidden
	}
	return nil
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate provider ID: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
