package foundation

import (
	"appliance-code/sdk/golang/approval"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	offeringParticipationKind = "offering-participation"
	autoApprovalActor         = "system:approval-policy"
	autoApprovalReason        = "auto-approved by policy"
)

// AccessRequest is the offering-owned current participation projection. Decision
// history remains in separate requests; provider preferences never live on them.
type AccessRequest struct {
	ID                string          `json:"id"`
	ProviderID        string          `json:"provider_id"`
	ProviderName      string          `json:"provider_name,omitempty"`
	OperatorAccountID string          `json:"operator_account_id"`
	CatalogSlug       string          `json:"catalog_slug"`
	RequestedBy       string          `json:"requested_by"`
	RequestReason     string          `json:"request_reason"`
	Suspended         bool            `json:"suspended"`
	Current           bool            `json:"current"`
	AuthorizedActions []string        `json:"authorized_actions"`
	Status            approval.Status `json:"status"`
	Version           int64           `json:"version"`
	Enabled           bool            `json:"enabled"`
	ReviewReason      string          `json:"review_reason,omitempty"`
	RequestedAt       time.Time       `json:"requested_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
	ReviewedAt        *time.Time      `json:"reviewed_at,omitempty"`
	ReviewedBy        string          `json:"reviewed_by,omitempty"`
}

const accessSelect = `SELECT r.id,r.provider_id,r.operator_account_id,r.catalog_slug,r.requested_by,r.status,r.version,(p.enabled AND p.current_request_id=r.id),r.review_reason,r.requested_at,r.updated_at,r.reviewed_at,COALESCE(r.reviewed_by,''),r.request_reason,p.suspended,(p.current_request_id=r.id) FROM offering_access_requests r JOIN offering_participations p ON p.provider_id=r.provider_id AND p.catalog_slug=r.catalog_slug AND p.operator_account_id=r.operator_account_id`

func scanAccess(row scanner) (AccessRequest, error) {
	var r AccessRequest
	err := row.Scan(&r.ID, &r.ProviderID, &r.OperatorAccountID, &r.CatalogSlug, &r.RequestedBy, &r.Status, &r.Version, &r.Enabled, &r.ReviewReason, &r.RequestedAt, &r.UpdatedAt, &r.ReviewedAt, &r.ReviewedBy, &r.RequestReason, &r.Suspended, &r.Current)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func (s *PostgresStore) listAccess(ctx context.Context, where string, args ...any) ([]AccessRequest, error) {
	rows, err := s.db.QueryContext(ctx, accessSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AccessRequest, 0)
	for rows.Next() {
		r, err := scanAccess(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func (s *PostgresStore) RequestOfferingAccess(ctx context.Context, actor, provider, slug, reason string) (AccessRequest, error) {
	access, err := s.providerAccess(ctx, actor, provider, false, true)
	if err != nil {
		return AccessRequest{}, err
	}
	ctx = WithOperatorAccount(ctx, access.OperatorAccountID)
	if !ValidCatalogSlug(slug) {
		return AccessRequest{}, ErrInvalid
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 2000 {
		return AccessRequest{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AccessRequest{}, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, provider+":"+slug); err != nil {
		return AccessRequest{}, err
	}
	if err := s.requireEnabledCatalogTx(ctx, tx, slug, access.Type()); err != nil {
		return AccessRequest{}, err
	}
	current, err := scanAccess(tx.QueryRowContext(ctx, accessSelect+` WHERE r.provider_id=$1 AND r.catalog_slug=$2 AND r.operator_account_id=$3 AND p.current_request_id=r.id FOR UPDATE OF r,p`, provider, slug, OperatorAccount(ctx)))
	previous := ""
	if err == nil {
		if current.Status != approval.Rejected {
			if current.RequestReason != reason {
				return AccessRequest{}, ErrConflict
			}
			if err := tx.Rollback(); err != nil {
				return current, err
			}
			return s.accessResult(ctx, actor, false, current)
		}
		previous = current.ID
	} else if !errors.Is(err, ErrNotFound) {
		return AccessRequest{}, err
	}
	id, err := newID()
	if err != nil {
		return AccessRequest{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO offering_access_requests(id,provider_id,operator_account_id,catalog_slug,requested_by,previous_request_id,request_reason) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),$7)`, id, provider, OperatorAccount(ctx), slug, actor, previous, reason); err != nil {
		return AccessRequest{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO offering_participations(provider_id,operator_account_id,catalog_slug,current_request_id) VALUES($1,$2,$3,$4) ON CONFLICT(provider_id,catalog_slug) DO UPDATE SET current_request_id=EXCLUDED.current_request_id,enabled=false`, provider, OperatorAccount(ctx), slug, id); err != nil {
		return AccessRequest{}, err
	}
	if err = auditAccess(ctx, tx, actor, OperatorAccount(ctx), "participation.requested", id, map[string]string{"catalog_slug": slug}); err != nil {
		return AccessRequest{}, err
	}
	item, err := scanAccess(tx.QueryRowContext(ctx, accessSelect+` WHERE r.id=$1`, id))
	if err != nil {
		return item, err
	}
	outcome, err := approval.Evaluate(s.approvalMode, approval.Facts{PrerequisitesMet: true})
	if err != nil {
		return AccessRequest{}, err
	}
	if outcome == approval.Automatic {
		next, changed, err := approval.Decide(toApprovalRequest(item), autoApprovalActor, approval.Decision{Status: approval.Approved, Reason: autoApprovalReason, Version: item.Version}, time.Now())
		if err != nil {
			return AccessRequest{}, err
		}
		if !changed {
			return AccessRequest{}, errors.New("auto approval did not change pending request")
		}
		if _, err = tx.ExecContext(ctx, `UPDATE offering_access_requests SET status=$2,version=$3,review_reason=$4,reviewed_at=$5,reviewed_by=$6,updated_at=now() WHERE id=$1`, id, next.Status, next.Version, next.Reason, next.ReviewedAt, autoApprovalActor); err != nil {
			return AccessRequest{}, err
		}
		if err = auditAccess(ctx, tx, autoApprovalActor, item.OperatorAccountID, "participation.decided", id, map[string]string{"mode": string(s.approvalMode), "reason": next.Reason}); err != nil {
			return AccessRequest{}, err
		}
		item.Status = next.Status
		item.Version = next.Version
		item.ReviewReason = next.Reason
		item.ReviewedAt = next.ReviewedAt
		item.ReviewedBy = autoApprovalActor
		result, err := tx.ExecContext(ctx, `UPDATE offering_participations SET enabled=true WHERE provider_id=$1 AND catalog_slug=$2 AND operator_account_id=$3 AND current_request_id=$4 AND NOT suspended`, item.ProviderID, item.CatalogSlug, item.OperatorAccountID, item.ID)
		if err != nil {
			return AccessRequest{}, err
		}
		if enabled, err := result.RowsAffected(); err != nil {
			return AccessRequest{}, err
		} else if enabled == 1 {
			item.Enabled = true
			if err = auditAccess(ctx, tx, autoApprovalActor, item.OperatorAccountID, "participation.enabled", item.ID, map[string]bool{"enabled": true}); err != nil {
				return AccessRequest{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return s.accessResult(ctx, actor, false, item)
}

func (s *PostgresStore) SetOfferingAccess(ctx context.Context, actor, provider, slug string, enabled bool) (AccessRequest, error) {
	access, err := s.providerAccess(ctx, actor, provider, false, true)
	if err != nil {
		return AccessRequest{}, err
	}
	ctx = WithOperatorAccount(ctx, access.OperatorAccountID)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AccessRequest{}, err
	}
	defer tx.Rollback()
	if enabled {
		if err := s.requireEnabledCatalogTx(ctx, tx, slug, access.Type()); err != nil {
			return AccessRequest{}, err
		}
	}
	item, err := scanAccess(tx.QueryRowContext(ctx, accessSelect+` WHERE r.provider_id=$1 AND r.catalog_slug=$2 AND r.operator_account_id=$3 AND p.current_request_id=r.id FOR UPDATE OF r,p`, provider, slug, OperatorAccount(ctx)))
	if err != nil {
		return item, err
	}
	if item.Status != approval.Approved {
		return item, ErrForbidden
	}
	if enabled && item.Suspended {
		return item, ErrForbidden
	}
	if item.Enabled == enabled {
		if err := tx.Rollback(); err != nil {
			return item, err
		}
		return s.accessResult(ctx, actor, false, item)
	}
	result, err := tx.ExecContext(ctx, `UPDATE offering_participations SET enabled=$3 WHERE provider_id=$1 AND catalog_slug=$2 AND (NOT $3 OR NOT suspended)`, provider, slug, enabled)
	if err != nil {
		return item, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return item, err
	}
	if n != 1 {
		return item, ErrForbidden
	}
	if err = auditAccess(ctx, tx, actor, item.OperatorAccountID, "participation.enabled", item.ID, map[string]bool{"enabled": enabled}); err != nil {
		return item, err
	}
	item.Enabled = enabled
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return s.accessResult(ctx, actor, false, item)
}

func (s *PostgresStore) ReviewOfferingAccess(ctx context.Context, actor, id string, d approval.Decision) (AccessRequest, error) {
	if !actorIDPattern.MatchString(actor) || !idPattern.MatchString(id) || OperatorAccount(ctx) == "" {
		return AccessRequest{}, ErrForbidden
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AccessRequest{}, err
	}
	defer tx.Rollback()
	item, err := scanAccess(tx.QueryRowContext(ctx, accessSelect+` WHERE r.id=$1 AND r.operator_account_id=$2`, id, OperatorAccount(ctx)))
	if err != nil {
		return item, err
	}
	intent := toApprovalRequest
	_, changed, err := approval.Decide(intent(item), actor, d, time.Now())
	if err != nil {
		return item, err
	}
	if changed && d.Status == approval.Approved {
		access, err := s.activeProvider(ctx, item.ProviderID)
		if err != nil {
			return item, err
		}
		if err := s.requireEnabledCatalogTx(ctx, tx, item.CatalogSlug, access.Type()); err != nil {
			return item, err
		}
	}
	item, err = scanAccess(tx.QueryRowContext(ctx, accessSelect+` WHERE r.id=$1 AND r.operator_account_id=$2 FOR UPDATE OF r,p`, id, OperatorAccount(ctx)))
	if err != nil {
		return item, err
	}
	next, changed, err := approval.Decide(intent(item), actor, d, time.Now())
	if err != nil {
		return item, err
	}
	if !changed {
		if err := tx.Rollback(); err != nil {
			return item, err
		}
		return s.accessResult(ctx, actor, true, item)
	}
	if !item.Current {
		return item, ErrConflict
	}
	a, err := s.providers.Resolve(ctx, "", item.ProviderID)
	if err != nil {
		return item, err
	}
	if a.ProviderID != item.ProviderID || !a.Active || a.OperatorAccountID != item.OperatorAccountID {
		return item, ErrForbidden
	}
	if _, err = tx.ExecContext(ctx, `UPDATE offering_access_requests SET status=$2,version=$3,review_reason=$4,reviewed_at=$5,reviewed_by=$6,updated_at=now() WHERE id=$1`, id, next.Status, next.Version, next.Reason, next.ReviewedAt, actor); err != nil {
		return item, err
	}
	if err = auditAccess(ctx, tx, actor, item.OperatorAccountID, "participation.decided", id, d); err != nil {
		return item, err
	}
	item.Status = next.Status
	item.Version = next.Version
	item.ReviewReason = next.Reason
	item.ReviewedAt = next.ReviewedAt
	item.ReviewedBy = actor
	if err := tx.Commit(); err != nil {
		return item, err
	}
	return s.accessResult(ctx, actor, true, item)
}

func toApprovalRequest(i AccessRequest) approval.Request {
	return approval.Request{ID: i.ID, Kind: offeringParticipationKind, TargetID: i.ProviderID + ":" + i.CatalogSlug, ScopeID: i.OperatorAccountID, RequestedBy: i.RequestedBy, Status: i.Status, Version: i.Version, ReviewedBy: i.ReviewedBy, Reason: i.ReviewReason, ReviewedAt: i.ReviewedAt}
}

func auditAccess(ctx context.Context, tx *sql.Tx, actor, account, action, id string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO offering_audit_events(actor_id,operator_account_id,action,target_id,metadata) VALUES($1,$2,$3,$4,$5::jsonb)`, actor, account, action, id, b)
	if err != nil {
		return fmt.Errorf("audit offering action: %w", err)
	}
	return nil
}
