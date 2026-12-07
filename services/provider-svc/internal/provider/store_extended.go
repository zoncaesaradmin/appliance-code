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
)

var toolPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{2,128}$`)

func (s *PostgresStore) Update(ctx context.Context, actorID, providerID string, input UpdateInput, operator bool) (Provider, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, true); err != nil {
		return Provider{}, err
	}
	name := ""
	description := ""
	active := true
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 160 {
			return Provider{}, errors.New("invalid provider name")
		}
	}
	if input.Description != nil {
		description = strings.TrimSpace(*input.Description)
		if len(description) > 2000 {
			return Provider{}, errors.New("invalid provider description")
		}
	}
	if input.Active != nil {
		active = *input.Active
	}
	var item Provider
	err := s.db.QueryRowContext(ctx, `
		UPDATE provider_providers
		SET name=COALESCE(NULLIF($2,''), name), description=CASE WHEN $3 THEN $4 ELSE description END,
		    active=CASE WHEN $5 THEN $6 ELSE active END, updated_at=now()
		WHERE id=$1
		RETURNING id,name,description,active,created_at,updated_at`, providerID, name, input.Description != nil, description, input.Active != nil, active).
		Scan(&item.ID, &item.Name, &item.Description, &item.Active, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Provider{}, ErrNotFound
	}
	if err != nil {
		return Provider{}, fmt.Errorf("update provider: %w", err)
	}
	item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
	_ = s.audit(ctx, actorID, providerID, "provider.updated", "provider", providerID, "")
	return item, nil
}

func (s *PostgresStore) Context(ctx context.Context, actorID string, operator bool) (Context, error) {
	if !actorIDPattern.MatchString(actorID) {
		return Context{}, ErrForbidden
	}
	items, err := s.List(ctx, actorID, operator)
	if err != nil {
		return Context{}, err
	}
	result := Context{UserID: actorID, Operator: operator, Providers: items}
	if !operator {
		if application, err := s.GetApplication(ctx, actorID); err == nil {
			result.Application = &application
		} else if !errors.Is(err, ErrNotFound) {
			return Context{}, err
		}
	}
	if !operator && len(items) > 0 {
		var role string
		if err := s.db.QueryRowContext(ctx, `SELECT role FROM provider_memberships WHERE user_id=$1 AND provider_id=$2 AND active ORDER BY created_at LIMIT 1`, actorID, items[0].ID).Scan(&role); err != nil {
			return Context{}, fmt.Errorf("provider context: %w", err)
		}
		result.Role = canonicalRole(role)
	}
	return result, nil
}

func (s *PostgresStore) ListToolCatalog(context.Context) ([]ToolDefinition, error) {
	return append([]ToolDefinition(nil), s.toolCatalog...), nil
}

func (s *PostgresStore) ListTools(ctx context.Context, actorID, providerID string, operator bool) ([]Tool, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, false); err != nil {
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

func (s *PostgresStore) SetTool(ctx context.Context, actorID, providerID, toolID string, input ToolInput, operator bool) (Tool, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, true); err != nil {
		return Tool{}, err
	}
	definition, ok := s.toolDefinitions[toolID]
	if !ok {
		return Tool{}, errors.New("unsupported provider tool")
	}
	toolConfiguration := input.Configuration
	if toolConfiguration == nil {
		toolConfiguration = map[string]any{}
	}
	configuration, err := json.Marshal(toolConfiguration)
	if err != nil || len(configuration) > 32<<10 {
		return Tool{}, errors.New("invalid provider tool configuration")
	}
	var item Tool
	var raw []byte
	var updatedAt time.Time
	err = s.db.QueryRowContext(ctx, `INSERT INTO provider_tools(provider_id,tool_id,enabled,configuration,updated_at) VALUES($1,$2,$3,$4,now()) ON CONFLICT(provider_id,tool_id) DO UPDATE SET enabled=excluded.enabled,configuration=excluded.configuration,updated_at=now() RETURNING provider_id,tool_id,enabled,configuration,updated_at`, providerID, toolID, input.Enabled, configuration).Scan(&item.ProviderID, &item.ToolID, &item.Enabled, &raw, &updatedAt)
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
	_ = s.audit(ctx, actorID, providerID, "provider.tool.updated", "tool", toolID, "")
	return item, nil
}

func (s *PostgresStore) ListChannels(ctx context.Context, actorID, providerID string, operator bool) ([]ChannelBinding, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, false); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT provider_id,channel_id,audience,secret_ref,enabled,created_at,updated_at FROM provider_channel_bindings WHERE provider_id=$1 ORDER BY channel_id`, providerID)
	if err != nil {
		return nil, fmt.Errorf("list provider channels: %w", err)
	}
	defer rows.Close()
	items := make([]ChannelBinding, 0)
	for rows.Next() {
		var item ChannelBinding
		if err := rows.Scan(&item.ProviderID, &item.ChannelID, &item.Audience, &item.SecretRef, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan provider channel: %w", err)
		}
		item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) SetChannel(ctx context.Context, actorID, providerID string, input ChannelBindingInput, operator bool) (ChannelBinding, error) {
	if _, err := s.authorize(ctx, actorID, providerID, operator, true); err != nil {
		return ChannelBinding{}, err
	}
	if !toolPattern.MatchString(input.ChannelID) || strings.TrimSpace(input.SecretRef) == "" || len(input.SecretRef) > 256 {
		return ChannelBinding{}, errors.New("invalid provider channel")
	}
	var item ChannelBinding
	err := s.db.QueryRowContext(ctx, `INSERT INTO provider_channel_bindings(provider_id,channel_id,audience,secret_ref,enabled,updated_at) VALUES($1,$2,'provider',$3,$4,now()) ON CONFLICT(channel_id) DO UPDATE SET provider_id=excluded.provider_id,secret_ref=excluded.secret_ref,enabled=excluded.enabled,updated_at=now() RETURNING provider_id,channel_id,audience,secret_ref,enabled,created_at,updated_at`, providerID, input.ChannelID, input.SecretRef, input.Enabled).Scan(&item.ProviderID, &item.ChannelID, &item.Audience, &item.SecretRef, &item.Enabled, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return ChannelBinding{}, fmt.Errorf("set provider channel: %w", err)
	}
	item.CreatedAt, item.UpdatedAt = item.CreatedAt.UTC(), item.UpdatedAt.UTC()
	_ = s.audit(ctx, actorID, providerID, "provider.channel.updated", "channel", input.ChannelID, "")
	return item, nil
}

func (s *PostgresStore) RecordChannelEvent(ctx context.Context, channelID string, event ChannelEvent) error {
	if !toolPattern.MatchString(channelID) || event.MessageID == "" || len(event.MessageID) > 256 || len(event.Sender) > 64 {
		return errors.New("invalid provider channel event")
	}
	body, err := json.Marshal(event.Message)
	if err != nil {
		return fmt.Errorf("marshal provider channel event: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO provider_channel_events(channel_id,message_id,sender,event) VALUES($1,$2,$3,$4) ON CONFLICT(channel_id,message_id) DO NOTHING`, channelID, event.MessageID, event.Sender, body)
	if err != nil {
		return fmt.Errorf("record provider channel event: %w", err)
	}
	return nil
}

func (s *PostgresStore) audit(ctx context.Context, actorID, providerID, action, objectType, objectID, correlationID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO provider_audit_events(actor_user_id,provider_id,action,object_type,object_id,correlation_id) VALUES($1,NULLIF($2,''),$3,$4,$5,$6)`, actorID, providerID, action, objectType, objectID, correlationID)
	return err
}

func canonicalRole(role string) string {
	switch role {
	case "admin":
		return "provider-admin"
	case "operator":
		return "provider-operator"
	default:
		return role
	}
}

var _ = time.Time{}
