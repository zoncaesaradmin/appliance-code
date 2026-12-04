package identity

import "testing"

func TestValidChannelAudience(t *testing.T) {
	tests := []struct {
		audience string
		valid    bool
	}{
		{audience: "customer", valid: true},
		{audience: "provider", valid: true},
		{audience: "zone-admin", valid: true},
		{audience: "operator-admin", valid: true},
		{audience: "vendor", valid: false},
		{audience: "", valid: false},
	}

	for _, test := range tests {
		t.Run(test.audience, func(t *testing.T) {
			if got := validChannelAudience(test.audience); got != test.valid {
				t.Fatalf("validChannelAudience(%q) = %v, want %v", test.audience, got, test.valid)
			}
		})
	}
}
