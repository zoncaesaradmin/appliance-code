package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const offeringAccessColumns = `r.id,r.provider_id,p.name,r.operator_account_id,r.catalog_slug,r.requested_by,r.status,r.enabled,r.review_reason,r.requested_at,r.updated_at,r.reviewed_at,COALESCE(r.reviewed_by,'')`

const offeringAccessSelect = `SELECT ` + offeringAccessColumns + ` FROM provider_offering_access_requests r JOIN provider_providers p ON p.id=r.provider_id`

func (s *PostgresStore) ListOfferingAccess(ctx context.Context, actorID, providerID string, operator bool) ([]OfferingAccessRequest, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, false); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, offeringAccessSelect+` WHERE r.provider_id=$1 ORDER BY r.requested_at,r.id`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list offering access: %w", err)
	}
	defer rows.Close()
	items := make([]OfferingAccessRequest, 0)
	for rows.Next() {
		item, err := scanOfferingAccess(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) RequestOfferingAccess(ctx context.Context, actorID, providerID, catalogSlug string) (OfferingAccessRequest, error) {
	if _, err := s.authorize(ctx, actorID, providerID, false, true); err != nil {
		return OfferingAccessRequest{}, err
	}
	if !catalogSlugPattern.MatchString(strings.TrimSpace(catalogSlug)) {
		return OfferingAccessRequest{}, errors.New("invalid offering catalog slug")
	}
	var role string
	if err := s.db.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE provider_id=$1 AND user_id=$2 AND active`, providerID, actorID).Scan(&role); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("read offering access requester role: %w", err)
	}
	if canonicalRole(role) != "provider-admin" {
		return OfferingAccessRequest{}, ErrForbidden
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("begin offering access request: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var operatorAccountID string
	if err := tx.QueryRowContext(ctx, `SELECT operator_account_id FROM provider_providers WHERE id=$1 AND active FOR UPDATE`, providerID).Scan(&operatorAccountID); errors.Is(err, sql.ErrNoRows) {
		return OfferingAccessRequest{}, ErrNotFound
	} else if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("read provider offering owner: %w", err)
	}
	slug := strings.TrimSpace(catalogSlug)
	var item OfferingAccessRequest
	existing, lookupErr := scanOfferingAccess(tx.QueryRowContext(ctx, offeringAccessSelect+` WHERE r.provider_id=$1 AND r.catalog_slug=$2 FOR UPDATE`, providerID, slug))
	if lookupErr == nil {
		if existing.Status == "approved" {
			return existing, nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE provider_offering_access_requests SET operator_account_id=$2,requested_by=$3,status='pending',enabled=false,review_reason='',reviewed_at=NULL,reviewed_by=NULL,updated_at=now() WHERE id=$1`, existing.ID, operatorAccountID, actorID); err != nil {
			return OfferingAccessRequest{}, fmt.Errorf("reopen offering access request: %w", err)
		}
	} else if !errors.Is(lookupErr, ErrNotFound) {
		return OfferingAccessRequest{}, lookupErr
	} else {
		id, idErr := newID()
		if idErr != nil {
			return OfferingAccessRequest{}, idErr
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO provider_offering_access_requests(id,provider_id,operator_account_id,catalog_slug,requested_by,enabled) VALUES($1,$2,$3,$4,$5,false)`, id, providerID, operatorAccountID, slug, actorID); err != nil {
			return OfferingAccessRequest{}, fmt.Errorf("create offering access request: %w", err)
		}
	}
	item, err = scanOfferingAccess(tx.QueryRowContext(ctx, offeringAccessSelect+` WHERE r.provider_id=$1 AND r.catalog_slug=$2`, providerID, slug))
	if err != nil {
		return OfferingAccessRequest{}, err
	}
	metadata, err := json.Marshal(map[string]string{"catalog_slug": slug, "status": "pending"})
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("encode offering access request audit: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,metadata) VALUES($1,$2,'provider.offering_access.requested','offering_access_request',$3,$4::jsonb)`, actorID, providerID, item.ID, metadata); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("audit offering access request: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("commit offering access request: %w", err)
	}
	return item, nil
}

func (s *PostgresStore) SetOfferingAccess(ctx context.Context, actorID, providerID, catalogSlug string, enabled bool) (OfferingAccessRequest, error) {
	if _, err := s.authorize(ctx, actorID, providerID, false, true); err != nil {
		return OfferingAccessRequest{}, err
	}
	if !catalogSlugPattern.MatchString(strings.TrimSpace(catalogSlug)) {
		return OfferingAccessRequest{}, errors.New("invalid offering catalog slug")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("begin offering access update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	slug := strings.TrimSpace(catalogSlug)
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM provider_offering_access_requests WHERE provider_id=$1 AND catalog_slug=$2 FOR UPDATE`, providerID, slug).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return OfferingAccessRequest{}, ErrNotFound
	} else if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("read offering access state: %w", err)
	}
	if status != "approved" {
		return OfferingAccessRequest{}, errors.New("offering access is not approved")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE provider_offering_access_requests SET enabled=$3,updated_at=now() WHERE provider_id=$1 AND catalog_slug=$2`, providerID, slug, enabled); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("update offering access state: %w", err)
	}

	item, err := scanOfferingAccess(tx.QueryRowContext(ctx, offeringAccessSelect+` WHERE r.provider_id=$1 AND r.catalog_slug=$2`, providerID, slug))
	if err != nil {
		return OfferingAccessRequest{}, err
	}
	metadata, err := json.Marshal(map[string]any{"catalog_slug": slug, "enabled": enabled})
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("encode offering access state audit: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,metadata) VALUES($1,$2,'provider.offering_access.updated','offering_access_request',$3,$4::jsonb)`, actorID, providerID, item.ID, metadata); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("audit offering access state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("commit offering access state: %w", err)
	}
	return item, nil
}

func (s *PostgresStore) ListOfferingAccessRequests(ctx context.Context, actorID, operatorAccountID, status string) ([]OfferingAccessRequest, error) {
	if !actorIDPattern.MatchString(actorID) || !operatorAccountIDPattern.MatchString(strings.TrimSpace(operatorAccountID)) {
		return nil, ErrForbidden
	}
	status = strings.TrimSpace(status)
	if status != "" && status != "pending" && status != "approved" && status != "rejected" {
		return nil, errors.New("invalid offering access status filter")
	}
	query := offeringAccessSelect + ` WHERE r.operator_account_id=$1`
	args := []any{strings.TrimSpace(operatorAccountID)}
	if status != "" {
		query += ` AND r.status=$2`
		args = append(args, status)
	}
	query += ` ORDER BY CASE r.status WHEN 'pending' THEN 0 ELSE 1 END,r.requested_at,r.id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list operator offering access requests: %w", err)
	}
	defer rows.Close()
	items := make([]OfferingAccessRequest, 0)
	for rows.Next() {
		item, err := scanOfferingAccess(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) ReviewOfferingAccess(ctx context.Context, actorID, operatorAccountID, requestID, status, reason string) (OfferingAccessRequest, error) {
	if !actorIDPattern.MatchString(actorID) || !operatorAccountIDPattern.MatchString(strings.TrimSpace(operatorAccountID)) || !idPattern.MatchString(requestID) {
		return OfferingAccessRequest{}, ErrForbidden
	}
	if status != "approved" && status != "rejected" || len(reason) > 2000 {
		return OfferingAccessRequest{}, errors.New("invalid offering access decision")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("begin offering access review: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var currentStatus, providerID string
	if err := tx.QueryRowContext(ctx, `SELECT provider_id,status FROM provider_offering_access_requests WHERE id=$1 AND operator_account_id=$2 FOR UPDATE`, requestID, strings.TrimSpace(operatorAccountID)).Scan(&providerID, &currentStatus); errors.Is(err, sql.ErrNoRows) {
		return OfferingAccessRequest{}, ErrNotFound
	} else if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("read offering access request: %w", err)
	}
	if currentStatus == "approved" && status != "approved" {
		return OfferingAccessRequest{}, errors.New("approved offering access cannot be changed")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE provider_offering_access_requests SET status=$2,enabled=false,review_reason=$3,updated_at=now(),reviewed_at=now(),reviewed_by=$4 WHERE id=$1`, requestID, status, strings.TrimSpace(reason), actorID); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("update offering access request: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{"status": status})
	if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("encode offering access review audit: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,metadata) VALUES($1,$2,$3,'offering_access_request',$4,$5::jsonb)`, actorID, providerID, "provider.offering_access."+status, requestID, metadata); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("audit offering access review: %w", err)
	}
	var item OfferingAccessRequest
	item, err = scanOfferingAccess(tx.QueryRowContext(ctx, offeringAccessSelect+` WHERE r.id=$1`, requestID))
	if err != nil {
		return OfferingAccessRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("commit offering access review: %w", err)
	}
	return item, nil
}

type offeringAccessScanner interface{ Scan(...any) error }

func scanOfferingAccess(row offeringAccessScanner) (OfferingAccessRequest, error) {
	var item OfferingAccessRequest
	var reviewedAt *time.Time
	if err := row.Scan(&item.ID, &item.ProviderID, &item.ProviderName, &item.OperatorAccountID, &item.CatalogSlug, &item.RequestedBy, &item.Status, &item.Enabled, &item.ReviewReason, &item.RequestedAt, &item.UpdatedAt, &reviewedAt, &item.ReviewedBy); errors.Is(err, sql.ErrNoRows) {
		return OfferingAccessRequest{}, ErrNotFound
	} else if err != nil {
		return OfferingAccessRequest{}, fmt.Errorf("scan offering access request: %w", err)
	}
	item.RequestedAt = item.RequestedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	if reviewedAt != nil {
		value := reviewedAt.UTC()
		item.ReviewedAt = &value
	}
	return item, nil
}
