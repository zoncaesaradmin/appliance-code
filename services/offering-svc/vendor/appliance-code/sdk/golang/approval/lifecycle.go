package approval

import (
	"encoding/json"
	"strings"
	"time"
)

type Activation string

const (
	ActivationWaiting   Activation = "waiting"
	ActivationEffective Activation = "effective"
	ActivationClosed    Activation = "closed"
)

const (
	Withdrawn  Status = "withdrawn"
	Superseded Status = "superseded"
)

// Scope identifies the owning account and exact resource. ParentID allows
// independently scoped resources (such as a unit within a Zonity).
type Scope struct {
	AccountID string `json:"account_id"`
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	ParentID  string `json:"parent_id,omitempty"`
}

// Workflow supplements the existing approval decision with the submitted
// policy, immutable change, and activation state. Domain services own scope
// resolution, authorization, dependencies and mutations.
type Workflow struct {
	Request
	Scope              Scope           `json:"scope"`
	Policy             Rule            `json:"policy"`
	Payload            json.RawMessage `json:"payload"`
	Activation         Activation      `json:"activation"`
	ActivationReason   string          `json:"activation_reason,omitempty"`
	DecisionVersion    int64           `json:"decision_version,omitempty"`
	ReviewRequired     bool            `json:"review_required"`
	AcceptanceRequired bool            `json:"acceptance_required,omitempty"`
	AcceptedAt         *time.Time      `json:"accepted_at,omitempty"`
	Evidence           []Evidence      `json:"evidence,omitempty"`
	PolicyChanges      []PolicyChange  `json:"policy_changes,omitempty"`
	CreatedAt          time.Time       `json:"created_at"`
}

func NewWorkflow(id, requester, target string, scope Scope, rule Rule, payload json.RawMessage, now time.Time) (Workflow, error) {
	if id == "" || requester == "" || target == "" || scope.AccountID == "" || scope.Kind == "" || scope.ID == "" ||
		rule.Key == "" || rule.Revision == "" || !json.Valid(payload) || now.IsZero() {
		return Workflow{}, ErrInvalid
	}
	if _, err := Evaluate(rule.Mode, Facts{}); err != nil {
		return Workflow{}, err
	}
	return Workflow{
		Request: Request{ID: id, Kind: rule.Key, TargetID: target, ScopeID: scope.ID, RequestedBy: requester, Status: Pending, Version: 1},
		Scope:   scope, Policy: rule, Payload: append(json.RawMessage(nil), payload...), Activation: ActivationWaiting, CreatedAt: now.UTC(),
	}, nil
}

// Review uses the original decision transition and closes rejected activations.
func (w Workflow) Review(actor string, decision Decision, now time.Time) (Workflow, bool, error) {
	if w.Status != Pending && w.DecisionVersion > 0 && w.Status == decision.Status &&
		w.ReviewedBy == actor && w.Reason == strings.TrimSpace(decision.Reason) &&
		(decision.Version == w.DecisionVersion || decision.Version == w.DecisionVersion+1) {
		return w, false, nil
	}
	next, changed, err := Decide(w.Request, actor, decision, now)
	if err != nil || !changed {
		return w, changed, err
	}
	w.Request = next
	w.DecisionVersion = decision.Version
	if next.Status == Rejected {
		w.Activation = ActivationClosed
	}
	return w, true, nil
}

// Activate records application of an approved change; the caller must perform
// the actual domain mutation in the same transaction.
func (w Workflow) Activate(version int64) (Workflow, bool, error) {
	if w.Status != Approved || w.Activation == ActivationClosed || (w.AcceptanceRequired && w.AcceptedAt == nil) {
		return w, false, ErrConflict
	}
	if w.Activation == ActivationEffective && (version == w.Version || version == w.Version-1) {
		return w, false, nil
	}
	if version != w.Version {
		return w, false, ErrConflict
	}
	w.Activation = ActivationEffective
	w.Version++
	return w, true, nil
}

// RequireReview pins a review requirement, such as an additional ownership
// claim. Later changes in the approver or owner roster cannot erase it.
func (w Workflow) RequireReview() (Workflow, bool, error) {
	if w.Status != Pending {
		return w, false, ErrConflict
	}
	if w.ReviewRequired {
		return w, false, nil
	}
	w.ReviewRequired = true
	w.Version++
	return w, true, nil
}

// ClosePending ends a pending request without rewriting a human decision.
func (w Workflow) ClosePending(actor string, status Status, reason string, version int64, now time.Time) (Workflow, bool, error) {
	if status != Withdrawn && status != Superseded || actor == "" || reason == "" || len(reason) > 2000 || now.IsZero() {
		return w, false, ErrInvalid
	}
	if w.Status == status && w.ReviewedBy == actor && w.Reason == reason && (version == w.Version || version == w.Version-1) {
		return w, false, nil
	}
	if w.Status != Pending || w.Version != version {
		return w, false, ErrConflict
	}
	w.Status, w.Activation = status, ActivationClosed
	w.DecisionVersion = version
	w.ReviewedBy, w.Reason = actor, reason
	at := now.UTC()
	w.ReviewedAt = &at
	w.Version++
	return w, true, nil
}

// CloseActivation terminates an approved but unapplied change without
// rewriting the original approval decision or reviewer.
func (w Workflow) CloseActivation(reason string, version int64) (Workflow, bool, error) {
	if reason == "" || len(reason) > 2000 {
		return w, false, ErrInvalid
	}
	if w.Status != Approved || w.Activation != ActivationWaiting || w.Version != version {
		return w, false, ErrConflict
	}
	w.Activation = ActivationClosed
	w.ActivationReason = reason
	w.Version++
	return w, true, nil
}

// Evidence is a scoped assertion recorded for reviewers, never a domain grant.
type Evidence struct {
	Actor  string    `json:"actor"`
	Kind   string    `json:"kind"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// Accept records the candidate's explicit acceptance. Approval and activation
// remain independent and the candidate cannot approve their own appointment.
func (w Workflow) Accept(actor string, version int64, at time.Time) (Workflow, bool, error) {
	if !w.AcceptanceRequired || w.TargetID != actor || actor == "" || at.IsZero() || w.Activation == ActivationClosed || (w.Status != Pending && w.Status != Approved) {
		return w, false, ErrInvalid
	}
	if w.AcceptedAt != nil {
		if version <= w.Version && version > 0 {
			return w, false, nil
		}
		return w, false, ErrConflict
	}
	if version != w.Version {
		return w, false, ErrConflict
	}
	t := at.UTC()
	w.AcceptedAt = &t
	w.Version++
	return w, true, nil
}

// RecordEvidence retains an endorsement or contention in the versioned
// history. A contention always requires review and cannot grant or revoke.
func (w Workflow) RecordEvidence(actor, kind, reason string, version int64, at time.Time) (Workflow, bool, error) {
	reason = strings.TrimSpace(reason)
	if actor == "" || reason == "" || len(reason) > 2000 || at.IsZero() || (kind != "endorsement" && kind != "contention" && kind != "concern") {
		return w, false, ErrInvalid
	}
	if w.Status != Pending || w.Version != version {
		return w, false, ErrConflict
	}
	for _, e := range w.Evidence {
		if e.Actor == actor && e.Kind == kind && e.Reason == reason {
			return w, false, nil
		}
	}
	w.Evidence = append(append([]Evidence(nil), w.Evidence...), Evidence{Actor: actor, Kind: kind, Reason: reason, At: at.UTC()})
	if kind == "contention" || kind == "concern" {
		w.ReviewRequired = true
	}
	w.Version++
	return w, true, nil
}

type PolicyChange struct {
	Previous Rule      `json:"previous"`
	Actor    string    `json:"actor"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
}

// Reevaluate replaces a pending workflow's pinned rule only on an explicit
// authorized, versioned action. It never changes completed decisions.
func (w Workflow) Reevaluate(rule Rule, actor, reason string, version int64, at time.Time) (Workflow, bool, error) {
	reason = strings.TrimSpace(reason)
	if rule.Key != w.Kind || rule.Revision == "" || actor == "" || reason == "" || len(reason) > 2000 || at.IsZero() {
		return w, false, ErrInvalid
	}
	if _, err := Evaluate(rule.Mode, Facts{}); err != nil {
		return w, false, err
	}
	if w.Status != Pending || version != w.Version {
		return w, false, ErrConflict
	}
	if w.Policy == rule {
		return w, false, nil
	}
	w.PolicyChanges = append(append([]PolicyChange(nil), w.PolicyChanges...), PolicyChange{Previous: w.Policy, Actor: actor, Reason: reason, At: at.UTC()})
	w.Policy = rule
	w.Version++
	return w, true, nil
}
