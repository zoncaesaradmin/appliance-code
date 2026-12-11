package provider

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
)

var toolPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,128}$`)

func (s *PostgresStore) Update(ctx context.Context, actorID, providerID string, input UpdateInput) (Provider, error) {
	name := ""
	description := ""
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 160 {
			return Provider{}, fmt.Errorf("%w: name", ErrInvalid)
		}
	}
	if input.Description != nil {
		description = strings.TrimSpace(*input.Description)
		if len(description) > 2000 {
			return Provider{}, fmt.Errorf("%w: description", ErrInvalid)
		}
	}
	var settings []byte
	if input.Settings != nil {
		var err error
		settings, err = encodeSettings(s.settingsSchema, *input.Settings)
		if err != nil {
			return Provider{}, err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeMutation(ctx, tx, actorID, providerID); err != nil {
		return Provider{}, err
	}

	var item Provider
	err = scanProvider(tx.QueryRowContext(ctx, `
		UPDATE provider_providers
		SET name=COALESCE(NULLIF($2,''), name), description=CASE WHEN $3 THEN $4 ELSE description END,
		    settings=settings || COALESCE($5::jsonb, '{}'::jsonb),
		    updated_at=now()
		WHERE id=$1 AND (provider_type <> 'internal' OR $2 = '' OR name = $2)
		RETURNING id,operator_account_id,name,description,active,created_at,updated_at,settings,provider_type,managed_zonities`,
		providerID, name, input.Description != nil, description, settings), &item)
	// authorizeMutation already locked the active provider, so a rejected
	// update here means a different name was supplied for an internal provider.
	if errors.Is(err, sql.ErrNoRows) {
		return Provider{}, ErrInternalProviderName
	}
	if err != nil {
		return Provider{}, fmt.Errorf("update provider: %w", err)
	}
	item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
	if err = s.audit(ctx, tx, actorID, providerID, "provider.updated", "provider", providerID); err != nil {
		return Provider{}, err
	}
	if err = tx.Commit(); err != nil {
		return Provider{}, err
	}
	return item, nil
}

func (s *PostgresStore) Context(ctx context.Context, actorID string, selectedID string) (Context, error) {
	if !actorIDPattern.MatchString(actorID) {
		return Context{}, ErrForbidden
	}
	items, err := s.List(ctx, actorID)
	if err != nil {
		return Context{}, err
	}
	result := Context{UserID: actorID, Providers: items}
	if selectedID == "" && len(items) == 1 {
		selectedID = items[0].ID
	}
	if selectedID != "" {
		found := false
		for _, p := range items {
			if p.ID == selectedID {
				found = true
				break
			}
		}
		if !found {
			return Context{}, ErrForbidden
		}
	}
	result.SelectedProviderID = selectedID
	if selectedID != "" {
		var role string
		if err := s.db.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE user_id=$1 AND provider_id=$2 AND active ORDER BY created_at LIMIT 1`, actorID, selectedID).Scan(&role); err != nil {
			return Context{}, fmt.Errorf("provider context: %w", err)
		}
		result.Role = role
	}
	return result, nil
}

func (s *PostgresStore) ListToolCatalog(context.Context) ([]ToolDefinition, error) {
	return append([]ToolDefinition(nil), s.toolCatalog...), nil
}

func (s *PostgresStore) ListTools(ctx context.Context, actorID, providerID string) ([]Tool, error) {
	if _, err := s.authorize(ctx, actorID, providerID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT provider_id,tool_id,enabled,configuration,updated_at FROM provider_tools WHERE provider_id=$1 ORDER BY tool_id`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list provider tools: %w", err)
	}
	defer rows.Close()
	states := make(map[string]Tool)
	for rows.Next() {
		var item Tool
		var raw []byte
		var updatedAt time.Time
		if err := rows.Scan(&item.ProviderID, &item.ToolID, &item.Enabled, &raw, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan provider tool: %w", err)
		}
		if err := json.Unmarshal(raw, &item.Configuration); err != nil {
			return nil, fmt.Errorf("decode provider tool: %w", err)
		}
		updatedAt = updatedAt.UTC()
		item.UpdatedAt = &updatedAt
		states[item.ToolID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	items := make([]Tool, 0, len(s.toolCatalog))
	for _, definition := range s.toolCatalog {
		item := Tool{
			ProviderID:    providerID,
			ToolID:        definition.ToolID,
			Name:          definition.Name,
			Description:   definition.Description,
			Category:      definition.Category,
			Configuration: map[string]any{},
		}
		if state, ok := states[definition.ToolID]; ok {
			item.Enabled = state.Enabled
			item.Configuration = state.Configuration
			item.UpdatedAt = state.UpdatedAt
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *PostgresStore) SetTool(ctx context.Context, actorID, providerID, toolID string, input ToolInput) (Tool, error) {
	definition, ok := s.toolDefinitions[toolID]
	if !ok {
		return Tool{}, fmt.Errorf("%w: unsupported tool", ErrInvalid)
	}
	toolConfiguration := input.Configuration
	if toolConfiguration == nil {
		toolConfiguration = map[string]any{}
	}
	configuration, err := json.Marshal(toolConfiguration)
	if err != nil || len(configuration) > 32<<10 {
		return Tool{}, fmt.Errorf("%w: tool configuration", ErrInvalid)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Tool{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeMutation(ctx, tx, actorID, providerID); err != nil {
		return Tool{}, err
	}

	var item Tool
	var raw []byte
	var updatedAt time.Time
	err = tx.QueryRowContext(ctx, `INSERT INTO provider_tools(provider_id,tool_id,enabled,configuration,updated_at) VALUES($1,$2,$3,$4,now()) ON CONFLICT(provider_id,tool_id) DO UPDATE SET enabled=excluded.enabled,configuration=excluded.configuration,updated_at=now() RETURNING provider_id,tool_id,enabled,configuration,updated_at`, providerID, toolID, input.Enabled, configuration).Scan(&item.ProviderID, &item.ToolID, &item.Enabled, &raw, &updatedAt)
	if err != nil {
		return Tool{}, fmt.Errorf("set provider tool: %w", err)
	}
	if err := json.Unmarshal(raw, &item.Configuration); err != nil {
		return Tool{}, err
	}
	updatedAt = updatedAt.UTC()
	item.UpdatedAt = &updatedAt
	item.Name = definition.Name
	item.Description = definition.Description
	item.Category = definition.Category
	if err = s.audit(ctx, tx, actorID, providerID, "provider.tool.updated", "tool", toolID); err != nil {
		return Tool{}, err
	}
	if err = tx.Commit(); err != nil {
		return Tool{}, err
	}
	return item, nil
}

func (s *PostgresStore) audit(ctx context.Context, tx *sql.Tx, actorID, providerID, action, objectType, objectID string) error {
	correlationID := servicehealth.RequestID(ctx)
	_, err := tx.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,correlation_id) VALUES($1,NULLIF($2,''),$3,$4,$5,$6)`, actorID, providerID, action, objectType, objectID, correlationID)
	return err
}
