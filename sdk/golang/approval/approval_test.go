package approval

import (
	"errors"
	"testing"
	"time"
)

func TestDecisionReplayAndConflict(t *testing.T) {
	// A synthetic non-offering kind verifies that mechanics contain no provider,
	// order, zonity, or commercial data assumptions.
	r := Request{ID: "request", Kind: "document-publication", TargetID: "document", ScopeID: "workspace", RequestedBy: "author", Status: Pending, Version: 1}
	d := Decision{Status: Approved, Version: 1}
	decided, changed, err := Decide(r, "editor", d, time.Now())
	if err != nil || !changed || decided.Version != 2 {
		t.Fatalf("decision: %+v %v %v", decided, changed, err)
	}
	replay, changed, err := Decide(decided, "editor", d, time.Now())
	if err != nil || changed || replay.Version != 2 {
		t.Fatalf("replay: %+v %v %v", replay, changed, err)
	}
	if _, _, err = Decide(decided, "other", d, time.Now()); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, _, err = Decide(r, "editor", Decision{Status: Rejected, Version: 2}, time.Now()); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, _, err = Decide(r, "editor", Decision{Status: Pending, Version: 1}, time.Now()); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
