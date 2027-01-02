package approval

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestWorkflowLifecycle(t *testing.T) {
	now := time.Now()
	rule, err := (Policy{}).Resolve("claim", "1", ModeAutoIfNoOwner, ModeAutoIfNoOwner)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorkflow("request", "applicant", "applicant", Scope{AccountID: "account", Kind: "unit", ID: "unit", ParentID: "zone"}, rule, json.RawMessage(`{"claim":true}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := w.Activate(w.Version); !errors.Is(err, ErrConflict) {
		t.Fatalf("pending granted: %v", err)
	}
	contested, changed, err := w.RequireReview()
	if err != nil || !changed || !contested.ReviewRequired {
		t.Fatalf("review: %+v %v", contested, err)
	}
	if result, err := Evaluate(contested.Policy.Mode, Facts{PrerequisitesMet: true, RequiresReview: contested.ReviewRequired}); result != HumanReview || err != nil {
		t.Fatalf("lost required review: %v %v", result, err)
	}
	approved, changed, err := contested.Review("reviewer", Decision{Status: Approved, Version: contested.Version}, now)
	if err != nil || !changed || approved.Activation != ActivationWaiting {
		t.Fatalf("review: %+v %v", approved, err)
	}
	effective, changed, err := approved.Activate(approved.Version)
	if err != nil || !changed || effective.Activation != ActivationEffective {
		t.Fatalf("activation: %+v %v", effective, err)
	}
	if _, _, err := effective.Review("reviewer", Decision{Status: Rejected, Version: effective.Version}, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("terminal changed: %v", err)
	}
	withdrawn, changed, err := w.ClosePending("applicant", Withdrawn, "withdrawn by applicant", w.Version, now)
	if err != nil || !changed || withdrawn.Activation != ActivationClosed {
		t.Fatalf("withdrawal: %+v %v", withdrawn, err)
	}
	if _, _, err := withdrawn.Activate(withdrawn.Version); !errors.Is(err, ErrConflict) {
		t.Fatalf("withdrawn granted: %v", err)
	}
}
