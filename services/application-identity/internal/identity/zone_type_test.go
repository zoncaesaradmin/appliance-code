package identity

import "testing"

func TestZoneTypeValues(t *testing.T) {
	tests := []struct {
		name  string
		value ZoneType
		valid bool
	}{
		{name: "residential", value: ZoneTypeResidential, valid: true},
		{name: "commercial", value: ZoneTypeCommercial, valid: true},
		{name: "empty", value: "", valid: false},
		{name: "unsupported future type", value: "virtual", valid: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.value.Valid(); got != test.valid {
				t.Fatalf("ZoneType(%q).Valid() = %v, want %v", test.value, got, test.valid)
			}
		})
	}
	if DefaultZoneType != ZoneTypeResidential {
		t.Fatalf("DefaultZoneType = %q, want %q", DefaultZoneType, ZoneTypeResidential)
	}
}
