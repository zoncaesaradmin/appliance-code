package application_test

import (
	"testing"

	"appliance-code/services/offering-svc/application"
)

func TestSelectedApplications(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, selection string
		count           int
		invalid         bool
	}{
		{name: "unconfigured"},
		{name: "omitted", selection: `[]`},
		{name: "selected", selection: `["monthly-fee"]`, count: 1},
		{name: "unknown", selection: `["water-can"]`, invalid: true},
		{name: "duplicate", selection: `["monthly-fee","monthly-fee"]`, invalid: true},
		{name: "null", selection: `null`, invalid: true},
		{name: "malformed", selection: `monthly-fee`, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			apps, err := application.SelectedApplications(test.selection)
			if (err != nil) != test.invalid || len(apps) != test.count {
				t.Fatalf("selection = %v, %v; want count %d and invalid=%v", apps, err, test.count, test.invalid)
			}
			if test.count == 1 && apps[0].Name != "monthly-fee" {
				t.Fatalf("unexpected application: %v", apps[0])
			}
		})
	}
}
