package identity

import "testing"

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
				Premises: []unitPremise{{Code: tc.code, Label: tc.label, Units: []directoryUnit{{Portion: "001", Name: "draft text"}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			view, err := directory.memberView("")
			if err != nil || len(view.Units) != 1 || view.Units[0].Name != tc.want {
				t.Fatalf("member choices %+v, want unit %q (%v)", view.Units, tc.want, err)
			}
			if directory.Premises[0].Units[0].Name != "" {
				t.Fatal("the input name must not be stored")
			}
			if err := directory.includePublishedNames(); err != nil || directory.Premises[0].Units[0].Name != tc.want {
				t.Fatalf("published unit %+v, want %q (%v)", directory.Premises[0].Units[0], tc.want, err)
			}
		})
	}
}
