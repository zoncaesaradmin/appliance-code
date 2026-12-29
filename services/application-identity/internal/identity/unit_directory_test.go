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

func TestUnitNumberingRangesAndExclusions(t *testing.T) {
	draft := unitDirectory{Layout: "plotted", SuffixFormat: "numeric", Preview: true, Generate: &unitGeneration{PrefixRanges: []unitRange{{From: "1", To: "300"}}, SuffixRanges: []unitRange{{From: "001", To: "001"}}}}
	preview, err := prepareUnitDirectory(unitDirectory{}, draft)
	if err != nil || len(preview.Premises) != 300 {
		t.Fatalf("plot generation: %d %v", len(preview.Premises), err)
	}
	preview = preview.previewFrom(unitDirectory{})
	if preview.Revision != 0 || preview.Premises[0].ID != "" || preview.Premises[0].Units[0].ID != "" {
		t.Fatal("preview issued persistent identifiers")
	}
	if preview.Premises[9].Code != "10" || preview.Premises[294].Code != "295" {
		t.Fatal("prefixes must be naturally ordered")
	}
	preview.Premises[294].Units = nil
	preview.Excluded = []unitPair{{Prefix: "295", Suffix: "1"}}
	preview.ExcludedPrefixes = []string{"100"}
	preview.Premises = append(preview.Premises[:99], preview.Premises[100:]...)
	preview.Preview = true
	preview.Generate = &unitGeneration{PrefixRanges: []unitRange{{From: "1", To: "300"}}, SuffixRanges: []unitRange{{From: "001", To: "002"}}}
	// The server canonicalizes the exclusion before regenerating.
	next, err := prepareUnitDirectory(unitDirectory{}, preview)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Premises) != 299 {
		t.Fatalf("excluded plot was restored: %d", len(next.Premises))
	}
	for _, p := range next.Premises {
		if p.Code == "295" && (len(p.Units) != 1 || p.Units[0].Portion != "002") {
			t.Fatalf("excluded unit was restored: %+v", p)
		}
	}
	for _, test := range []struct {
		start, end string
		want       string
	}{{"1", "1", "001"}, {"901", "901", "901"}, {"1001", "1001", "1001"}, {"1203", "1203", "1203"}} {
		got, e := expandRange(unitRange{From: test.start, To: test.end}, true)
		if e != nil || len(got) != 1 || got[0] != test.want {
			t.Fatalf("%s: %v %v", test.start, got, e)
		}
	}
	for _, r := range []unitRange{{From: "0", To: "1"}, {From: "9", To: "1"}, {From: "1", To: "900000000000000000000"}, {From: "1A", To: "2"}} {
		if _, e := expandRange(r, true); e == nil {
			t.Fatalf("accepted invalid interval %+v", r)
		}
	}
}

func TestUnitNumberingFloorRangesAndLegacyIDs(t *testing.T) {
	original, err := prepareUnitDirectory(unitDirectory{}, unitDirectory{Layout: "apartment", Premises: []unitPremise{{Code: "A", Units: []directoryUnit{{Portion: "03A"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	id := original.Premises[0].Units[0].ID
	next := original
	next.SuffixFormat = "numeric"
	next.Preview = true
	next.Generate = &unitGeneration{Prefixes: []string{"A", "B", "C"}, SuffixRanges: []unitRange{{From: "901", To: "904"}, {From: "1001", To: "1004"}}}
	// Preserve the original snapshot because prepare normalizes the supplied draft.
	next.Premises = append([]unitPremise{}, original.Premises...)
	next.Premises[0].Units = append([]directoryUnit{}, original.Premises[0].Units...)
	generated, err := prepareUnitDirectory(original, next)
	if err != nil {
		t.Fatal(err)
	}
	view, err := generated.memberView(id)
	if err != nil || view.Selected == nil || view.Selected.ID != id || view.Selected.Name != "A-03A" || len(view.Units) != 25 {
		t.Fatalf("legacy selection or count changed: %+v %v", view, err)
	}
	for _, u := range view.Units {
		if u.Name == "A-905" {
			t.Fatal("generated nonexistent intermediate flat")
		}
	}
	if naturalCompare("A-901", "A-1001") >= 0 || naturalCompare("2-001", "10-001") >= 0 {
		t.Fatal("wrong natural order")
	}
	_, err = prepareUnitDirectory(unitDirectory{}, unitDirectory{Layout: "plotted", SuffixFormat: "numeric", Premises: []unitPremise{{Code: "295", Units: []directoryUnit{{Portion: "1"}, {Portion: "001"}}}}})
	if err == nil {
		t.Fatal("canonical duplicate accepted")
	}
}

func TestCompletePrefixRanges(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input unitRange
		want  []string
	}{
		{"single plot", unitRange{From: "295", To: "295"}, []string{"295"}},
		{"single building", unitRange{From: "SB", To: "SB"}, []string{"SB"}},
		{"named building", unitRange{From: "Maple", To: "Maple"}, []string{"Maple"}},
		{"plot ranges", unitRange{From: "1", To: "3"}, []string{"1", "2", "3"}},
		{"block letters", unitRange{From: "A", To: "C"}, []string{"A", "B", "C"}},
		{"lowercase letters", unitRange{From: "a", To: "c"}, []string{"a", "b", "c"}},
		{"tower numbering", unitRange{From: "T01", To: "T03"}, []string{"T01", "T02", "T03"}},
		{"phase and tower", unitRange{From: "Phase 2 T9", To: "Phase 2 T10"}, []string{"Phase 2 T9", "Phase 2 T10"}},
		{"legacy range", unitRange{Text: "T", From: "01", To: "03"}, []string{"T01", "T02", "T03"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := unitGeneration{PrefixRanges: []unitRange{tc.input}, SuffixRanges: []unitRange{{From: "001", To: "001"}}}
			draft, err := prepareUnitDirectory(unitDirectory{}, unitDirectory{Layout: "apartment", SuffixFormat: "numeric", Preview: true, Generate: &rule})
			if err != nil {
				t.Fatal(err)
			}
			if len(draft.Premises) != len(tc.want) {
				t.Fatalf("prefix count got %d want %d", len(draft.Premises), len(tc.want))
			}
			for i, p := range draft.Premises {
				if p.Code != tc.want[i] || len(p.Units) != 1 || p.Units[0].Portion != "001" {
					t.Fatalf("invalid generated unit: %+v", p)
				}
			}
		})
	}
	for _, invalid := range []unitRange{
		{From: "C", To: "A"}, {From: "T1", To: "U2"}, {From: "T2", To: "T1"}, {From: "A", To: "c"},
		{From: "T1", To: ""}, {From: "A-1", To: "A-1"}, {From: "1", To: "10001"}, {From: "Maple", To: "Oak"},
	} {
		if _, err := prefixRange(invalid, false); err == nil {
			t.Errorf("accepted invalid range: %+v", invalid)
		}
	}
}

func TestNumericGenerationPreservesLegacySuffixes(t *testing.T) {
	current, err := prepareUnitDirectory(unitDirectory{}, unitDirectory{Layout: "apartment", SuffixFormat: "local",
		Premises: []unitPremise{{Code: "SB", Units: []directoryUnit{{Portion: "01"}, {Portion: "G02"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	next := current
	next.Premises = append([]unitPremise{}, current.Premises...)
	next.Premises[0].Units = append([]directoryUnit{}, current.Premises[0].Units...)
	next.Preview = true
	next.Generate = &unitGeneration{PrefixRanges: []unitRange{{From: "SB", To: "SB"}}, SuffixRanges: []unitRange{{From: "001", To: "003"}}}
	next.Excluded = []unitPair{{Prefix: "SB", Suffix: "03"}}
	preview, err := prepareUnitDirectory(current, next)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"01", "002", "G02"}
	if len(preview.Premises[0].Units) != len(want) {
		t.Fatalf("unexpected units: %+v", preview.Premises[0].Units)
	}
	for i, u := range preview.Premises[0].Units {
		if u.Portion != want[i] {
			t.Fatalf("expected %s, got %s", want[i], u.Portion)
		}
	}
}
