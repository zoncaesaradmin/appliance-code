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
)

var (
	ErrForbidden             = errors.New("provider access forbidden")
	ErrNotFound              = errors.New("provider not found")
	ErrConflict              = errors.New("provider already exists")
	ErrUnavailable           = errors.New("provider store unavailable")
	idPattern                = regexp.MustCompile(`^[0-9a-f]{32}$`)
	actorIDPattern           = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	operatorAccountIDPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)
	catalogSlugPattern       = regexp.MustCompile(`^[a-z0-9-]{2,64}$`)
)

type Provider struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Membership struct {
	ProviderID string    `json:"provider_id"`
	UserID     string    `json:"user_id"`
	Role       string    `json:"role"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	AdminUserID string `json:"admin_user_id"`
}

type AddMemberInput struct {
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

type UpdateInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Active      *bool   `json:"active"`
}

type Context struct {
	UserID      string       `json:"user_id"`
	Role        string       `json:"role,omitempty"`
	Operator    bool         `json:"operator"`
	Providers   []Provider   `json:"providers"`
	Application *Application `json:"application,omitempty"`
}

type Application struct {
	ID              string     `json:"id"`
	ApplicantUserID string     `json:"applicant_user_id"`
	ProviderID      string     `json:"provider_id,omitempty"`
	BusinessName    string     `json:"business_name"`
	Description     string     `json:"description"`
	ContactNotes    string     `json:"contact_notes,omitempty"`
	Status          string     `json:"status"`
	ReviewReason    string     `json:"review_reason,omitempty"`
	RequestedAt     time.Time  `json:"requested_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	ReviewedBy      string     `json:"reviewed_by,omitempty"`
}

type ApplicationInput struct {
	BusinessName string `json:"business_name"`
	Description  string `json:"description"`
	ContactNotes string `json:"contact_notes"`
}

type OfferingAccessRequest struct {
	ID                string     `json:"id"`
	ProviderID        string     `json:"provider_id"`
	ProviderName      string     `json:"provider_name,omitempty"`
	OperatorAccountID string     `json:"operator_account_id"`
	CatalogSlug       string     `json:"catalog_slug"`
	RequestedBy       string     `json:"requested_by"`
	Status            string     `json:"status"`
	ReviewReason      string     `json:"review_reason,omitempty"`
	RequestedAt       time.Time  `json:"requested_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
	ReviewedBy        string     `json:"reviewed_by,omitempty"`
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

type ChannelBinding struct {
	ProviderID string    `json:"provider_id"`
	ChannelID  string    `json:"channel_id"`
	Audience   string    `json:"audience"`
	SecretRef  string    `json:"secret_ref"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type ChannelBindingInput struct {
	ChannelID string `json:"channel_id"`
	SecretRef string `json:"secret_ref"`
	Enabled   bool   `json:"enabled"`
}

type ChannelEvent struct {
	MessageID string         `json:"message_id"`
	Sender    string         `json:"sender"`
	Message   map[string]any `json:"message"`
}

type Store interface {
	List(ctx context.Context, actorID string, operator bool) ([]Provider, error)
	Create(ctx context.Context, actorID string, input CreateInput) (Provider, error)
	Get(ctx context.Context, actorID, providerID string, operator bool) (Provider, error)
	ListMembers(ctx context.Context, actorID, providerID string, operator bool) ([]Membership, error)
	AddMember(ctx context.Context, actorID, providerID string, input AddMemberInput, operator bool) (Membership, error)
	Update(ctx context.Context, actorID, providerID string, input UpdateInput, operator bool) (Provider, error)
	Context(ctx context.Context, actorID string, operator bool) (Context, error)
	ListToolCatalog(context.Context) ([]ToolDefinition, error)
	ListTools(ctx context.Context, actorID, providerID string, operator bool) ([]Tool, error)
	SetTool(ctx context.Context, actorID, providerID, toolID string, input ToolInput, operator bool) (Tool, error)
	ListChannels(ctx context.Context, actorID, providerID string, operator bool) ([]ChannelBinding, error)
	SetChannel(ctx context.Context, actorID, providerID string, input ChannelBindingInput, operator bool) (ChannelBinding, error)
	RecordChannelEvent(ctx context.Context, channelID string, event ChannelEvent) error
	GetApplication(ctx context.Context, applicantUserID string) (Application, error)
	SubmitApplication(ctx context.Context, applicantUserID string, input ApplicationInput) (Application, error)
	ListApplications(ctx context.Context, actorID string, operator bool) ([]Application, error)
	ReviewApplication(ctx context.Context, actorID, operatorAccountID, applicationID, status, reason string) (Application, error)
	ListOfferingAccess(ctx context.Context, actorID, providerID string, operator bool) ([]OfferingAccessRequest, error)
	RequestOfferingAccess(ctx context.Context, actorID, providerID, catalogSlug string) (OfferingAccessRequest, error)
	ListOfferingAccessRequests(ctx context.Context, actorID, operatorAccountID, status string) ([]OfferingAccessRequest, error)
	ReviewOfferingAccess(ctx context.Context, actorID, operatorAccountID, requestID, status, reason string) (OfferingAccessRequest, error)
}

type PostgresStore struct {
	db              *sql.DB
	toolCatalog     []ToolDefinition
	toolDefinitions map[string]ToolDefinition
}

func NewPostgresStore(db *sql.DB) (*PostgresStore, error) {
	if db == nil {
		return nil, errors.New("missing provider database")
	}
	toolCatalog, err := loadToolDefinitions()
	if err != nil {
		return nil, err
	}
	toolDefinitions := make(map[string]ToolDefinition, len(toolCatalog))
	for _, definition := range toolCatalog {
		toolDefinitions[definition.ToolID] = definition
	}
	return &PostgresStore{db: db, toolCatalog: toolCatalog, toolDefinitions: toolDefinitions}, nil
}

func (s *PostgresStore) List(ctx context.Context, actorID string, operator bool) ([]Provider, error) {
	if !actorIDPattern.MatchString(actorID) {
		return nil, errors.New("invalid provider actor")
	}
	query := `SELECT p.id,p.name,p.description,p.active,p.created_at,p.updated_at FROM provider_providers p`
	args := []any{}
	if !operator {
		query += ` JOIN provider_memberships m ON m.provider_id=p.id AND m.user_id=$1 AND m.active`
		args = append(args, actorID)
	}
	query += ` WHERE p.active ORDER BY p.created_at,p.id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list providers: %w", err)
	}
	defer rows.Close()
	providers := make([]Provider, 0)
	for rows.Next() {
		var item Provider
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Active, &item.CreatedAt, &item.UpdatedAt); err != nil {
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
	if !actorIDPattern.MatchString(actorID) || strings.TrimSpace(input.Name) == "" || len(input.Name) > 160 || len(input.Description) > 2000 {
		return Provider{}, errors.New("invalid provider")
	}
	adminID := strings.TrimSpace(input.AdminUserID)
	if adminID == "" {
		adminID = actorID
	}
	if !actorIDPattern.MatchString(adminID) {
		return Provider{}, errors.New("invalid provider admin")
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
	var item Provider
	err = tx.QueryRowContext(ctx, `INSERT INTO provider_providers(id,name,description) VALUES($1,$2,$3) RETURNING id,name,description,active,created_at,updated_at`, id, strings.TrimSpace(input.Name), strings.TrimSpace(input.Description)).Scan(&item.ID, &item.Name, &item.Description, &item.Active, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return Provider{}, fmt.Errorf("create provider: %w", err)
	}
	if strings.TrimSpace(input.AdminUserID) != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,'provider-admin')`, item.ID, adminID); err != nil {
			return Provider{}, fmt.Errorf("create provider membership: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, fmt.Errorf("commit provider: %w", err)
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) Get(ctx context.Context, actorID, providerID string, operator bool) (Provider, error) {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return Provider{}, ErrNotFound
	}
	query := `SELECT p.id,p.name,p.description,p.active,p.created_at,p.updated_at FROM provider_providers p`
	args := []any{providerID}
	if !operator {
		query += ` JOIN provider_memberships m ON m.provider_id=p.id AND m.user_id=$2 AND m.active`
		args = append(args, actorID)
	}
	query += ` WHERE p.id=$1`
	var item Provider
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&item.ID, &item.Name, &item.Description, &item.Active, &item.CreatedAt, &item.UpdatedAt); errors.Is(err, sql.ErrNoRows) {
		return Provider{}, ErrNotFound
	} else if err != nil {
		return Provider{}, fmt.Errorf("get provider: %w", err)
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) ListMembers(ctx context.Context, actorID, providerID string, operator bool) ([]Membership, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, false); err != nil {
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
		item.Role = canonicalRole(item.Role)
		item.CreatedAt = item.CreatedAt.UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) AddMember(ctx context.Context, actorID, providerID string, input AddMemberInput, operator bool) (Membership, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, true); err != nil {
		return Membership{}, err
	}
	if !actorIDPattern.MatchString(input.UserID) || (input.Role != "provider-admin" && input.Role != "provider-operator" && input.Role != "provider-viewer" && input.Role != "admin" && input.Role != "operator") {
		return Membership{}, errors.New("invalid provider member")
	}
	input.Role = canonicalRole(input.Role)
	var item Membership
	err := s.db.QueryRowContext(ctx, `INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(provider_id,user_id) DO UPDATE SET role=excluded.role,active=true RETURNING provider_id,user_id,role,active,created_at`, providerID, input.UserID, input.Role).Scan(&item.ProviderID, &item.UserID, &item.Role, &item.Active, &item.CreatedAt)
	if err != nil {
		return Membership{}, fmt.Errorf("add provider member: %w", err)
	}
	item.CreatedAt = item.CreatedAt.UTC()
	return item, nil
}

func (s *PostgresStore) authorize(ctx context.Context, actorID, providerID string, operator, write bool) (string, error) {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(providerID) {
		return "", ErrForbidden
	}
	if operator {
		return "operator", nil
	}
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE provider_id=$1 AND user_id=$2 AND active`, providerID, actorID).Scan(&role); errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	} else if err != nil {
		return "", fmt.Errorf("authorize provider member: %w", err)
	}
	if write && role != "provider-admin" && role != "admin" {
		return "", ErrForbidden
	}
	return role, nil
}

func newID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate provider ID: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
