package application_test

import (
	"testing"

	"appliance-code/services/offering-svc/application"
)

func TestSelectedApplications(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, selection string
		invalid         bool
	}{
		{name: "unconfigured"},
		{name: "omitted", selection: `[]`},
		{name: "external app", selection: `["monthly-fee"]`, invalid: true},
		{name: "unknown", selection: `["water-can"]`, invalid: true},
		{name: "null", selection: `null`, invalid: true},
		{name: "malformed", selection: `monthly-fee`, invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			apps, err := application.SelectedApplications(test.selection)
			if (err != nil) != test.invalid || len(apps) != 0 {
				t.Fatalf("selection = %v, %v; want no compiled apps and invalid=%v", apps, err, test.invalid)
			}
		})
	}
}
