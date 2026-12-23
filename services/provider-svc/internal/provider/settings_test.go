package provider

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSettingsSchemaValidatesJSONValues(t *testing.T) {
	schema, err := compileSettingsSchema()
	if err != nil {
		t.Fatal(err)
	}
	valid := `{"zonities":{"search":{"latitude":0,"longitude":77.71,"radius_km":20}}}`
	for _, tc := range []struct {
		name string
		body string
		want error
	}{
		{"valid values", valid, nil},
		{"business time zone", `{"business":{"time_zone":"America/New_York"}}`, nil},
		{"device time zone default", `{"business":{"time_zone":""}}`, nil},
		{"unknown business time zone", `{"business":{"time_zone":"America/Unknown"}}`, ErrInvalid},
		{"equivalent integer JSON number", strings.Replace(valid, `:20`, `:20.0`, 1), nil},
		{"empty document", `{}`, ErrInvalid},
		{"null document", `null`, ErrInvalid},
		{"string instead of number", strings.Replace(valid, `:20`, `:"20"`, 1), ErrInvalid},
		{"fractional range", strings.Replace(valid, `:20`, `:20.5`, 1), ErrInvalid},
		{"above range", strings.Replace(valid, `:20`, `:101`, 1), ErrInvalid},
		{"unexpected field", strings.Replace(valid, `"latitude":0`, `"latitude":0,"extra":true`, 1), ErrInvalid},
		{"missing coordinate", strings.Replace(valid, `"latitude":0,`, "", 1), ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var settings Settings
			if err := json.Unmarshal([]byte(tc.body), &settings); err != nil {
				t.Fatal(err)
			}
			if _, err := encodeSettings(schema, settings); !errors.Is(err, tc.want) {
				t.Fatalf("validate settings: got %v, want %v", err, tc.want)
			}
		})
	}
}
