package identity

import (
	"testing"

	"appliance-code/sdk/golang/unitlocator"
)

func TestSingleBuildingDirectoryPrefix(t *testing.T) {
	for _, tc := range []struct{ name, layout, code, label, want string }{
		{"unnamed building", "apartment", "", "", "SB-001"},
		{"existing building name", "apartment", "", "Maple", "Maple-001"},
		{"existing block code", "apartment", "B", "Block B", "B-001"},
		{"combined block and tower", "apartment", "A T2", "Block A · Tower 2", "A T2-001"},
		{"existing plot number", "plotted", "295", "", "295-001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory, err := prepareUnitDirectory(unitDirectory{}, unitDirectory{
				Layout:   tc.layout,
				Premises: []unitPremise{{Code: tc.code, Label: tc.label, Units: []directoryUnit{{Portion: "001"}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			premise := directory.Premises[0]
			unit := premise.Units[0]
			actual, err := unitlocator.Format(premise.Code, unit.Portion)
			if err != nil || actual != tc.want {
				t.Fatalf("code %q, want %q (%v)", actual, tc.want, err)
			}
			if view := directory.memberView(""); view.Premises[0].Units[0].Portion != "001" {
				t.Fatalf("member choices leaked the directory prefix: %+v", view)
			}
		})
	}
}
