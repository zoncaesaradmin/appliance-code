package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

func (s *PostgresStore) GetApplication(ctx context.Context, applicantUserID string) (Application, error) {
	if !actorIDPattern.MatchString(applicantUserID) {
		return Application{}, ErrNotFound
	}
	return scanApplication(s.db.QueryRowContext(ctx, applicationSelect+` WHERE applicant_user_id=$1`, applicantUserID))
}

func (s *PostgresStore) SubmitApplication(ctx context.Context, applicantUserID string, input ApplicationInput) (Application, error) {
	if !actorIDPattern.MatchString(applicantUserID) || !validApplicationInput(input) {
		return Application{}, errors.New("invalid provider application")
	}
	id, err := newID()
	if err != nil {
		return Application{}, err
	}
	var item Application
	item, err = scanApplication(s.db.QueryRowContext(ctx, `
		INSERT INTO provider_applications(id,applicant_user_id,business_name,description,contact_notes)
		VALUES($1,$2,$3,$4,$5)
		ON CONFLICT(applicant_user_id) DO UPDATE SET
			business_name=CASE WHEN provider_applications.status IN ('pending','needs-info') THEN excluded.business_name ELSE provider_applications.business_name END,
			description=CASE WHEN provider_applications.status IN ('pending','needs-info') THEN excluded.description ELSE provider_applications.description END,
			contact_notes=CASE WHEN provider_applications.status IN ('pending','needs-info') THEN excluded.contact_notes ELSE provider_applications.contact_notes END,
			status=CASE WHEN provider_applications.status='needs-info' THEN 'pending' ELSE provider_applications.status END,
			updated_at=now()
		RETURNING `+applicationColumns, id, applicantUserID, strings.TrimSpace(input.BusinessName), strings.TrimSpace(input.Description), strings.TrimSpace(input.ContactNotes)))
	if err != nil {
		return Application{}, fmt.Errorf("submit provider application: %w", err)
	}
	return item, nil
}

func (s *PostgresStore) ListApplications(ctx context.Context, actorID string, operator bool) ([]Application, error) {
	if !operator || !actorIDPattern.MatchString(actorID) {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, applicationSelect+` ORDER BY requested_at,id`)
	if err != nil {
		return nil, fmt.Errorf("list provider applications: %w", err)
	}
	defer rows.Close()
	items := make([]Application, 0)
	for rows.Next() {
		item, err := scanApplication(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) ReviewApplication(ctx context.Context, actorID, operatorAccountID, applicationID, status, reason string) (Application, error) {
	if !actorIDPattern.MatchString(actorID) || !idPattern.MatchString(applicationID) || !operatorAccountIDPattern.MatchString(strings.TrimSpace(operatorAccountID)) {
		return Application{}, ErrForbidden
	}
	if status != "approved" && status != "rejected" && status != "needs-info" {
		return Application{}, errors.New("invalid provider application decision")
	}
	if len(reason) > 2000 {
		return Application{}, errors.New("invalid provider application reason")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Application{}, fmt.Errorf("begin provider application review: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var applicantID, businessName, description string
	var currentStatus, providerID string
	err = tx.QueryRowContext(ctx, `SELECT applicant_user_id,business_name,description,status,COALESCE(provider_id,'') FROM provider_applications WHERE id=$1 FOR UPDATE`, applicationID).Scan(&applicantID, &businessName, &description, &currentStatus, &providerID)
	if errors.Is(err, sql.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	if err != nil {
		return Application{}, fmt.Errorf("read provider application: %w", err)
	}
	if currentStatus == "approved" && status != "approved" {
		return Application{}, errors.New("approved provider application cannot be changed")
	}
	if status == "approved" && providerID == "" {
		providerID, err = newID()
		if err != nil {
			return Application{}, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO provider_providers(id,operator_account_id,name,description) VALUES($1,$2,$3,$4)`, providerID, strings.TrimSpace(operatorAccountID), businessName, description); err != nil {
			return Application{}, fmt.Errorf("create approved provider: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO provider_memberships(provider_id,user_id,role) VALUES($1,$2,'provider-admin') ON CONFLICT(provider_id,user_id) DO UPDATE SET role='provider-admin',active=true`, providerID, applicantID); err != nil {
			return Application{}, fmt.Errorf("create approved provider membership: %w", err)
		}
	}
	var item Application
	item, err = scanApplication(tx.QueryRowContext(ctx, `UPDATE provider_applications SET provider_id=NULLIF($2,''),status=$3,review_reason=$4,updated_at=now(),reviewed_at=now(),reviewed_by=$5 WHERE id=$1 RETURNING `+applicationColumns, applicationID, providerID, status, strings.TrimSpace(reason), actorID))
	if err != nil {
		return Application{}, fmt.Errorf("update provider application: %w", err)
	}
	metadata, err := json.Marshal(map[string]string{"status": status})
	if err != nil {
		return Application{}, fmt.Errorf("encode provider application audit: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,metadata) VALUES($1,NULLIF($2,''),$3,'provider_application',$4,$5)`, actorID, providerID, "provider.application."+status, applicationID, metadata); err != nil {
		return Application{}, fmt.Errorf("audit provider application review: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Application{}, fmt.Errorf("commit provider application review: %w", err)
	}
	return item, nil
}

const applicationColumns = `id,applicant_user_id,COALESCE(provider_id,''),business_name,description,contact_notes,status,review_reason,requested_at,updated_at,reviewed_at,COALESCE(reviewed_by,'')`
const applicationSelect = `SELECT ` + applicationColumns + ` FROM provider_applications`

type applicationScanner interface{ Scan(...any) error }

func scanApplication(row applicationScanner) (Application, error) {
	var item Application
	if err := row.Scan(&item.ID, &item.ApplicantUserID, &item.ProviderID, &item.BusinessName, &item.Description, &item.ContactNotes, &item.Status, &item.ReviewReason, &item.RequestedAt, &item.UpdatedAt, &item.ReviewedAt, &item.ReviewedBy); errors.Is(err, sql.ErrNoRows) {
		return Application{}, ErrNotFound
	} else if err != nil {
		return Application{}, fmt.Errorf("scan provider application: %w", err)
	}
	item.RequestedAt = item.RequestedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	if item.ReviewedAt != nil {
		value := item.ReviewedAt.UTC()
		item.ReviewedAt = &value
	}
	return item, nil
}

func validApplicationInput(input ApplicationInput) bool {
	return strings.TrimSpace(input.BusinessName) != "" && len(strings.TrimSpace(input.BusinessName)) <= 160 && len(input.Description) <= 2000 && len(input.ContactNotes) <= 2000
}
