package approval

import "testing"

func TestEvaluate(t *testing.T) {
	cases := []struct {
		name  string
		mode  Mode
		facts Facts
		want  Outcome
	}{
		{"manual with empty team", ModeManual, Facts{PrerequisitesMet: true}, HumanReview},
		{"manual before activation", ModeManual, Facts{}, HumanReview},
		{"auto with admin", ModeAuto, Facts{ActiveAdmins: 2, PrerequisitesMet: true}, Automatic},
		{"auto waits for prerequisites", ModeAuto, Facts{ActiveAdmins: 2}, Waiting},
		{"first admin", ModeAutoIfNoAdmin, Facts{PrerequisitesMet: true}, Automatic},
		{"additional admin", ModeAutoIfNoAdmin, Facts{ActiveAdmins: 1, PrerequisitesMet: true}, HumanReview},
		{"admin without ownership", ModeAutoIfNoAdmin, Facts{}, Waiting},
		{"first owner", ModeAutoIfNoOwner, Facts{ActiveAdmins: 2, PrerequisitesMet: true}, Automatic},
		{"additional owner", ModeAutoIfNoOwner, Facts{ActiveOwners: 1, PrerequisitesMet: true}, HumanReview},
		{"contested unowned unit", ModeAutoIfNoOwner, Facts{RequiresReview: true, PrerequisitesMet: true}, HumanReview},
		{"mandatory review under auto", ModeAuto, Facts{RequiresReview: true, PrerequisitesMet: true}, HumanReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Evaluate(tc.mode, tc.facts)
			if err != nil || got != tc.want {
				t.Fatalf("got (%q, %v), want %q", got, err, tc.want)
			}
		})
	}
	for _, facts := range []Facts{{ActiveAdmins: -1}, {ActiveOwners: -1}} {
		if _, err := Evaluate(ModeAuto, facts); err == nil {
			t.Fatal("negative fact count accepted")
		}
	}
	if _, err := Evaluate(ModeUnknown, Facts{}); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

func TestResolvePolicyRevision(t *testing.T) {
	policy := Policy{Workflows: map[string]Mode{"claim": ModeAutoIfNoOwner}}
	rule, err := policy.Resolve("claim", "1", ModeManual, ModeManual, ModeAutoIfNoOwner)
	if err != nil || rule.Mode != ModeAutoIfNoOwner || len(rule.Revision) != 64 {
		t.Fatalf("resolved %+v %v", rule, err)
	}
	same, err := policy.Resolve("claim", "1", ModeManual, ModeManual, ModeAutoIfNoOwner)
	if err != nil || same.Revision != rule.Revision {
		t.Fatal("unstable revision")
	}
	next, err := policy.Resolve("claim", "2", ModeManual, ModeManual, ModeAutoIfNoOwner)
	if err != nil || next.Revision == rule.Revision {
		t.Fatal("definition revision was not included")
	}
	if _, err := policy.Resolve("claim", "1", ModeManual, ModeManual); err == nil {
		t.Fatal("unsupported domain mode accepted")
	}
	fallback, err := (Policy{}).Resolve("document", "1", ModeAuto, ModeAuto)
	if err != nil || fallback.Mode != ModeAuto {
		t.Fatal("fallback not resolved")
	}
}
