// Package tenants owns tenant lifecycle and tenant-member provisioning.
package tenants

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
)

const (
	ActiveState   = "active"
	DisabledState = "disabled"
)

var tenantIDPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)

var (
	ErrInvalidTenantID = errors.New("invalid tenant ID")
	ErrInvalidTenant   = errors.New("invalid tenant")
)

type Service struct {
	db        storage.DB
	tenant    storage.TenantStore
	operators *operators.Service
	roles     *roles.Service
	audit     *audit.Recorder
}

func NewService(db storage.DB, tenant storage.TenantStore, operators *operators.Service, roles *roles.Service, recorder *audit.Recorder) *Service {
	return &Service{db: db, tenant: tenant, operators: operators, roles: roles, audit: recorder}
}

func NormalizeTenantID(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "tenant-" + strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", ""), nil
	}
	if !tenantIDPattern.MatchString(value) {
		return "", ErrInvalidTenantID
	}
	return value, nil
}

func (s *Service) List(ctx context.Context) ([]storage.Tenant, error) {
	return s.tenant.List(ctx)
}

func (s *Service) Get(ctx context.Context, id string) (storage.Tenant, error) {
	return s.tenant.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, actor audit.Actor, id, displayName string) (storage.Tenant, error) {
	id, err := NormalizeTenantID(id)
	if err != nil {
		return storage.Tenant{}, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" || len(displayName) > 120 {
		return storage.Tenant{}, fmt.Errorf("%w: display name is required and must be at most 120 characters", ErrInvalidTenant)
	}
	tenant := storage.Tenant{ID: id, DisplayName: displayName, State: ActiveState, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.tenant.Create(ctx, tenant); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "tenants.create", TargetType: "tenant", TargetID: tenant.ID, Outcome: storage.AuditOutcomeSuccess,
			Details: map[string]any{"displayName": tenant.DisplayName},
		})
	})
	if errors.Is(err, storage.ErrConflict) {
		return storage.Tenant{}, fmt.Errorf("tenant %q already exists", id)
	}
	if err != nil {
		return storage.Tenant{}, err
	}
	return tenant, nil
}

func (s *Service) Update(ctx context.Context, actor audit.Actor, id, displayName, state string) (storage.Tenant, error) {
	tenant, err := s.tenant.Get(ctx, id)
	if err != nil {
		return storage.Tenant{}, err
	}
	if displayName != "" {
		tenant.DisplayName = strings.TrimSpace(displayName)
	}
	if tenant.DisplayName == "" || len(tenant.DisplayName) > 120 {
		return storage.Tenant{}, fmt.Errorf("%w: display name is required and must be at most 120 characters", ErrInvalidTenant)
	}
	if state != "" {
		if state != ActiveState && state != DisabledState {
			return storage.Tenant{}, fmt.Errorf("%w: state must be active or disabled", ErrInvalidTenant)
		}
		if id == storage.DefaultTenantID && state == DisabledState {
			return storage.Tenant{}, fmt.Errorf("%w: the default tenant cannot be disabled", ErrInvalidTenant)
		}
		tenant.State = state
	}
	tenant.UpdatedAt = time.Now().UTC()
	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		if err := s.tenant.Update(ctx, tenant); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{Action: "tenants.update", TargetType: "tenant", TargetID: id, Outcome: storage.AuditOutcomeSuccess})
	})
	return tenant, err
}

func (s *Service) ListMembers(ctx context.Context, tenantID string) ([]storage.Operator, error) {
	operatorsInTenant, err := s.operators.ListInTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	result := make([]storage.Operator, 0, len(operatorsInTenant))
	for _, operator := range operatorsInTenant {
		assigned, err := s.roles.ListOperatorRoles(ctx, operator.ID)
		if err != nil {
			return nil, err
		}
		for _, role := range assigned {
			if role.ID == roles.TenantMemberRoleID {
				result = append(result, operator)
				break
			}
		}
	}
	return result, nil
}

func (s *Service) CreateMember(ctx context.Context, actor audit.Actor, tenantID, username, password string) (storage.Operator, error) {
	if _, err := s.tenant.Get(ctx, tenantID); err != nil {
		return storage.Operator{}, err
	}
	normalizedUsername, err := authn.NormalizeUsername(username)
	if err != nil {
		return storage.Operator{}, err
	}
	var member storage.Operator
	err = s.db.WithTx(ctx, func(ctx context.Context) error {
		var err error
		member, err = s.operators.CreateInTenant(ctx, actor, tenantID, normalizedUsername, normalizedUsername, password)
		if err != nil {
			return err
		}
		if err := s.roles.SetOperatorRoles(ctx, actor, member.ID, []string{roles.TenantMemberRoleID}); err != nil {
			return err
		}
		return s.audit.Record(ctx, actor, audit.Event{
			Action: "tenants.members.create", TargetType: "operator", TargetID: member.ID, Outcome: storage.AuditOutcomeSuccess,
			Details: map[string]any{"tenantId": tenantID, "username": member.Username},
		})
	})
	return member, err
}
