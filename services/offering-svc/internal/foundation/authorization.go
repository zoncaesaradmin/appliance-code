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

// TransactionEligibility is an optional same-database adapter for applications
// that need admission checks to share their write transaction.
type TransactionEligibility interface {
	CheckTx(context.Context, *sql.Tx, string, string) error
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

type ProviderAccess struct {
	ProviderID        string            `json:"provider_id"`
	OperatorAccountID string            `json:"operator_account_id"`
	Name              string            `json:"name"`
	Role              string            `json:"role,omitempty"`
	Active            bool              `json:"active"`
	Settings          *ProviderSettings `json:"settings,omitempty"`
}

type ProviderSettings struct {
	Zonities *ProviderZonitySettings `json:"zonities"`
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
	access, err := s.providerAccess(ctx, actor, provider, false, false)
	return access.OperatorAccountID, err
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
	if a.ProviderID != provider || !a.Active || a.OperatorAccountID == "" || (OperatorAccount(ctx) != "" && a.OperatorAccountID != OperatorAccount(ctx)) {
		return a, ErrForbidden
	}
	if !operator && write && a.Role != "provider-admin" {
		return a, ErrForbidden
	}
	return a, nil
}

func (s *PostgresStore) Check(ctx context.Context, provider, slug string) error {
	return s.CheckTx(ctx, nil, provider, slug)
}

func (s *PostgresStore) CheckTx(ctx context.Context, tx *sql.Tx, provider, slug string) error {
	if err := s.CheckProvider(ctx, provider); err != nil {
		return err
	}
	var q interface {
		QueryRowContext(context.Context, string, ...any) *sql.Row
	} = s.db
	if tx != nil {
		q = tx
	}
	var ok bool
	err := q.QueryRowContext(ctx, `SELECT true FROM offering_participations p JOIN offering_access_requests r ON r.id=p.current_request_id AND r.status='approved' JOIN offering_operator_catalog c ON c.operator_account_id=p.operator_account_id AND c.catalog_slug=p.catalog_slug AND c.enabled WHERE p.provider_id=$1 AND p.catalog_slug=$2 AND p.operator_account_id=$3 AND p.enabled AND NOT p.suspended FOR SHARE OF p,r,c`, provider, slug, OperatorAccount(ctx)).Scan(&ok)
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
	if OperatorAccount(ctx) == "" {
		return ErrForbidden
	}
	a, err := s.providers.Resolve(ctx, "", provider)
	if err != nil {
		return err
	}
	if a.ProviderID != provider || !a.Active || a.OperatorAccountID != OperatorAccount(ctx) {
		return ErrForbidden
	}
	return nil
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
	a, err := s.providerAccess(ctx, actor, provider, false, false)
	if err != nil {
		return err
	}
	if a.Role != "provider-admin" && a.Role != "provider-operator" {
		return ErrForbidden
	}
	return nil
}
