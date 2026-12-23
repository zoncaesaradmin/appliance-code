package provider

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed settings-schema.generated.json
var settingsSchemaJSON []byte

type Settings map[string]json.RawMessage

func compileSettingsSchema() (*jsonschema.Schema, error) {
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(settingsSchemaJSON))
	if err != nil {
		return nil, fmt.Errorf("decode provider settings schema: %w", err)
	}
	const schemaID = "provider-settings.json"
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	if err := compiler.AddResource(schemaID, document); err != nil {
		return nil, fmt.Errorf("register provider settings schema: %w", err)
	}
	schema, err := compiler.Compile(schemaID)
	if err != nil {
		return nil, fmt.Errorf("compile provider settings schema: %w", err)
	}
	return schema, nil
}

func encodeSettings(schema *jsonschema.Schema, settings Settings) ([]byte, error) {
	encoded, err := json.Marshal(settings)
	if err != nil {
		return nil, fmt.Errorf("encode provider settings: %w", err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("decode provider settings: %w", err)
	}
	if err := schema.Validate(document); err != nil {
		return nil, fmt.Errorf("%w: provider settings do not match the schema", ErrInvalid)
	}
	if business := settings["business"]; len(business) > 0 {
		var values struct {
			TimeZone string `json:"time_zone"`
		}
		if err := json.Unmarshal(business, &values); err != nil {
			return nil, fmt.Errorf("%w: business time zone", ErrInvalid)
		}
		// Exclude duplicate system zone trees and non-IANA file names.
		if strings.HasPrefix(values.TimeZone, "right/") || strings.HasPrefix(values.TimeZone, "posix/") {
			return nil, fmt.Errorf("%w: business time zone", ErrInvalid)
		}
		if values.TimeZone != "" {
			if _, err := time.LoadLocation(values.TimeZone); err != nil {
				return nil, fmt.Errorf("%w: business time zone", ErrInvalid)
			}
		}
	}
	return encoded, nil
}

func scanProvider(row interface{ Scan(...any) error }, item *Provider) error {
	var settings, managedZonities []byte
	if err := row.Scan(&item.ID, &item.OperatorAccountID, &item.Name, &item.Description,
		&item.Active, &item.CreatedAt, &item.UpdatedAt, &settings, &item.ProviderType, &managedZonities); err != nil {
		return err
	}
	if err := json.Unmarshal(settings, &item.Settings); err != nil {
		return fmt.Errorf("decode provider settings: %w", err)
	}
	if err := json.Unmarshal(managedZonities, &item.ManagedZonities); err != nil {
		return fmt.Errorf("decode managed Zonities: %w", err)
	}
	return nil
}
