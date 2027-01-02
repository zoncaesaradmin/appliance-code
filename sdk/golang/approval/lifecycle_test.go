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

func TestAcceptanceEvidenceRevisionAndTerminalReplay(t *testing.T) {
	now := time.Now()
	rule := Rule{Key: "appointment", Mode: ModeManual, Revision: "r1"}
	scope := Scope{AccountID: "account", Kind: "unit", ID: "unit"}
	payload := json.RawMessage(`{"role":"admin"}`)
	if _, err := NewWorkflow("", "requester", "target", scope, rule, payload, now); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	invalidRule := rule
	invalidRule.Mode = "invalid"
	if _, err := NewWorkflow("id", "requester", "target", scope, invalidRule, payload, now); err == nil {
		t.Fatal("unsupported policy")
	}
	w, err := NewWorkflow("id", "requester", "target", scope, rule, payload, now)
	if err != nil {
		t.Fatal(err)
	}
	expectError := func(got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if _, _, err = w.Accept("target", w.Version, now); err == nil {
		t.Fatal("unrequested acceptance")
	}
	w.AcceptanceRequired = true
	_, _, err = w.Accept("requester", w.Version, now)
	expectError(err, ErrInvalid)
	_, _, err = w.Accept("target", w.Version+1, now)
	expectError(err, ErrConflict)
	_, _, err = w.RecordEvidence("owner", "invalid", "test", w.Version, now)
	expectError(err, ErrInvalid)
	_, _, err = w.RecordEvidence("owner", "endorsement", "supported", w.Version+1, now)
	expectError(err, ErrConflict)
	evidence, changed, err := w.RecordEvidence("owner", "endorsement", " supported ", w.Version, now)
	if err != nil || !changed || evidence.ReviewRequired || len(evidence.Evidence) != 1 || len(w.Evidence) != 0 {
		t.Fatalf("evidence: %+v %v", evidence, err)
	}
	if _, changed, err = evidence.RecordEvidence("owner", "endorsement", "supported", evidence.Version, now); err != nil || changed {
		t.Fatal("evidence retry")
	}
	contested, changed, err := evidence.RecordEvidence("owner", "contention", "disputed", evidence.Version, now)
	if err != nil || !changed || !contested.ReviewRequired || len(contested.Evidence) != 2 {
		t.Fatalf("contention: %+v %v", contested, err)
	}
	if _, changed, err = contested.RequireReview(); err != nil || changed {
		t.Fatal("review already required")
	}
	_, _, err = contested.Reevaluate(rule, "", "reason", contested.Version, now)
	expectError(err, ErrInvalid)
	_, _, err = contested.Reevaluate(invalidRule, "admin", "reason", contested.Version, now)
	if err == nil {
		t.Fatal("invalid replacement")
	}
	_, _, err = contested.Reevaluate(rule, "admin", "reason", contested.Version+1, now)
	expectError(err, ErrConflict)
	if _, changed, err = contested.Reevaluate(rule, "admin", "reason", contested.Version, now); err != nil || changed {
		t.Fatal("same policy should be idempotent")
	}
	newRule := rule
	newRule.Revision = "r2"
	newRule.Mode = ModeAuto
	revised, changed, err := contested.Reevaluate(newRule, "admin", "reason", contested.Version, now)
	if err != nil || !changed || !revised.ReviewRequired || len(revised.PolicyChanges) != 1 || revised.PolicyChanges[0].Previous != rule {
		t.Fatalf("revision: %+v %v", revised, err)
	}
	decision := Decision{Version: revised.Version, Status: Approved, Reason: "approved by reviewer"}
	approved, _, err := revised.Review("admin", decision, now)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = approved.Activate(approved.Version)
	expectError(err, ErrConflict)
	_, _, err = approved.RequireReview()
	expectError(err, ErrConflict)
	if _, changed, err = approved.Review("admin", decision, now); err != nil || changed {
		t.Fatal("review replay")
	}
	_, _, err = approved.CloseActivation("", approved.Version)
	expectError(err, ErrInvalid)
	_, _, err = approved.CloseActivation("cancel", approved.Version-1)
	expectError(err, ErrConflict)
	closed, changed, err := approved.CloseActivation("cancel", approved.Version)
	if err != nil || !changed || closed.Activation != ActivationClosed || closed.ReviewedBy != "admin" || closed.Reason != decision.Reason {
		t.Fatalf("activation close: %+v %v", closed, err)
	}
	_, _, err = closed.Accept("target", closed.Version, now)
	expectError(err, ErrInvalid)
	accepted, changed, err := approved.Accept("target", approved.Version, now)
	if err != nil || !changed || accepted.AcceptedAt == nil || approved.AcceptedAt != nil {
		t.Fatalf("accept: %+v %v", accepted, err)
	}
	if _, changed, err = accepted.Accept("target", approved.Version, now); err != nil || changed {
		t.Fatal("acceptance replay")
	}
	_, _, err = accepted.Accept("target", accepted.Version+1, now)
	expectError(err, ErrConflict)
	_, _, err = accepted.Activate(accepted.Version - 1)
	expectError(err, ErrConflict)
	effective, changed, err := accepted.Activate(accepted.Version)
	if err != nil || !changed || effective.Activation != ActivationEffective {
		t.Fatalf("activate: %+v %v", effective, err)
	}
	if _, changed, err = effective.Activate(effective.Version); err != nil || changed {
		t.Fatal("activation replay")
	}
	rejected, _, err := w.Review("admin", Decision{Status: Rejected, Version: w.Version}, now)
	if err != nil || rejected.Activation != ActivationClosed {
		t.Fatal("rejection did not close")
	}
	_, _, err = w.ClosePending("target", Approved, "cancel", w.Version, now)
	expectError(err, ErrInvalid)
	withdrawn, _, err := w.ClosePending("target", Withdrawn, "cancel", w.Version, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, changed, err = withdrawn.ClosePending("target", Withdrawn, "cancel", w.Version, now); err != nil || changed {
		t.Fatal("withdraw replay")
	}
	_, _, err = withdrawn.ClosePending("target", Superseded, "replace", withdrawn.Version, now)
	expectError(err, ErrConflict)
}
