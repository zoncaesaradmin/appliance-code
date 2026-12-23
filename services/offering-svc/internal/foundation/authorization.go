package foundation

import (
	"context"
	"database/sql"
	"errors"
)

// AccessPolicy is the application-facing foundation contract. It exposes no
// tables, repositories, or database handles.
type AccessPolicy interface {
	AuthorizeProvider(context.Context, string, string, bool, bool) error
	Check(context.Context, string, string) error
}

type operatorKey struct{}

// WithOperatorAccount carries a scope established by authentication, never a
// browser preference. Provider operations also verify it against provider ownership.
func WithOperatorAccount(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, operatorKey{}, id)
}
func OperatorAccount(ctx context.Context) string {
	id, _ := ctx.Value(operatorKey{}).(string)
	return id
}

const (
	ExternalProvider = "external"
	InternalProvider = "internal"
)

func validProviderType(value string) bool {
	return value == ExternalProvider || value == InternalProvider
}

type ManagedZonity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ProviderAccess struct {
	ProviderID        string            `json:"provider_id"`
	OperatorAccountID string            `json:"operator_account_id"`
	Name              string            `json:"name"`
	ProviderType      string            `json:"provider_type"`
	ManagedZonities   []ManagedZonity   `json:"managed_zonities"`
	Role              string            `json:"role,omitempty"`
	Active            bool              `json:"active"`
	Settings          *ProviderSettings `json:"settings,omitempty"`
}

func (a ProviderAccess) Type() string {
	if a.ProviderType == "" {
		return ExternalProvider
	}
	return a.ProviderType
}

func (a ProviderAccess) CanManage() bool {
	return a.Role == "provider-admin"
}

func (a ProviderAccess) CanFulfill() bool {
	return a.CanManage() || a.Role == "provider-operator"
}

type ProviderSettings struct {
	Zonities *ProviderZonitySettings   `json:"zonities"`
	Business *ProviderBusinessSettings `json:"business"`
}

type ProviderBusinessSettings struct {
	TimeZone string `json:"time_zone"`
}

type ProviderZonitySettings struct {
	Search *ZonitySearch `json:"search"`
}

type ZonitySearch struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	RadiusKM  float64  `json:"radius_km"`
}

func (s *PostgresStore) ResolveProviderZonitySearch(ctx context.Context, actor, provider string) (string, *ZonitySearch, error) {
	access, err := s.providerAccess(ctx, actor, provider, false, true)
	if err != nil {
		return "", nil, err
	}
	if access.Settings == nil || access.Settings.Zonities == nil {
		return access.OperatorAccountID, nil, nil
	}
	return access.OperatorAccountID, access.Settings.Zonities.Search, nil
}

// ProviderDirectory is the consumer-owned contract; there is no offering-owned
// membership table and no direct access to the provider database.
type ProviderDirectory interface {
	Resolve(context.Context, string, string) (ProviderAccess, error)
}

func (s *PostgresStore) AuthorizeProvider(ctx context.Context, actor, provider string, operator, write bool) error {
	_, err := s.providerAccess(ctx, actor, provider, operator, write)
	return err
}

func (s *PostgresStore) ResolveProviderAccount(ctx context.Context, actor, provider string) (string, error) {
	access, err := s.ResolveProviderAccess(ctx, actor, provider)
	return access.OperatorAccountID, err
}

// ResolveProviderAccess establishes active membership and verifies operator ownership.
func (s *PostgresStore) ResolveProviderAccess(ctx context.Context, actor, provider string) (ProviderAccess, error) {
	return s.providerAccess(ctx, actor, provider, false, false)
}

func (s *PostgresStore) providerAccess(ctx context.Context, actor, provider string, operator, write bool) (ProviderAccess, error) {
	if !actorIDPattern.MatchString(actor) || !idPattern.MatchString(provider) || (operator && OperatorAccount(ctx) == "") {
		return ProviderAccess{}, ErrForbidden
	}
	member := actor
	if operator {
		member = ""
	}
	a, err := s.providers.Resolve(ctx, member, provider)
	if err != nil {
		return a, err
	}
	if a.ProviderID != provider || !validProviderType(a.Type()) || !a.Active || a.OperatorAccountID == "" || (OperatorAccount(ctx) != "" && a.OperatorAccountID != OperatorAccount(ctx)) {
		return a, ErrForbidden
	}
	if !operator && write && !a.CanManage() {
		return a, ErrForbidden
	}
	return a, nil
}

func (s *PostgresStore) Check(ctx context.Context, provider, slug string) error {
	return s.CheckTx(ctx, nil, provider, slug)
}

func (s *PostgresStore) CheckTx(ctx context.Context, tx *sql.Tx, provider, slug string) error {
	return s.checkParticipation(ctx, tx, provider, slug, false)
}

// CheckCommerce adds the catalog's generic commerce capability to participation admission.
func (s *PostgresStore) CheckCommerce(ctx context.Context, tx *sql.Tx, provider, slug string) error {
	return s.checkParticipation(ctx, tx, provider, slug, true)
}

func (s *PostgresStore) checkParticipation(ctx context.Context, tx *sql.Tx, provider, slug string, requireMenu bool) error {
	access, err := s.activeProvider(ctx, provider)
	if err != nil {
		return err
	}
	var q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	} = s.db
	if tx != nil {
		q = tx
	}
	var ok bool
	err = q.QueryRowContext(ctx, `SELECT true
		FROM offering_participations p
		JOIN offering_access_requests r ON r.id=p.current_request_id AND r.status='approved'
		JOIN offering_operator_catalog c ON c.operator_account_id=p.operator_account_id
			AND c.catalog_slug=p.catalog_slug AND c.enabled AND c.provider_type=$4
		JOIN offering_catalog d ON d.slug=p.catalog_slug AND $4=ANY(d.provider_types)
		WHERE p.provider_id=$1 AND p.catalog_slug=$2 AND p.operator_account_id=$3
			AND p.enabled AND NOT p.suspended AND (NOT $5::boolean OR d.menu_enabled)
		FOR SHARE OF p,r,c,d`, provider, slug, OperatorAccount(ctx), access.Type(), requireMenu).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

func (s *PostgresStore) CheckProvider(ctx context.Context, provider string) error {
	_, err := s.activeProvider(ctx, provider)
	return err
}

func (s *PostgresStore) activeProvider(ctx context.Context, provider string) (ProviderAccess, error) {
	if OperatorAccount(ctx) == "" {
		return ProviderAccess{}, ErrForbidden
	}
	a, err := s.providers.Resolve(ctx, "", provider)
	if err != nil {
		return a, err
	}
	if a.ProviderID != provider || !validProviderType(a.Type()) || !a.Active || a.OperatorAccountID != OperatorAccount(ctx) {
		return a, ErrForbidden
	}
	return a, nil
}

var ErrForbidden = errors.New("offering access forbidden")

func (s *PostgresStore) ProviderDisplayName(ctx context.Context, id string) (string, error) {
	a, err := s.providers.Resolve(ctx, "", id)
	if err != nil {
		return "", err
	}
	if a.ProviderID != id || !a.Active || a.OperatorAccountID != OperatorAccount(ctx) || a.Name == "" {
		return "", ErrForbidden
	}
	return a.Name, nil
}

func (s *PostgresStore) AuthorizeFulfillment(ctx context.Context, actor, provider string) error {
	a, err := s.ResolveProviderAccess(ctx, actor, provider)
	if err != nil {
		return err
	}
	if !a.CanFulfill() {
		return ErrForbidden
	}
	return nil
}
