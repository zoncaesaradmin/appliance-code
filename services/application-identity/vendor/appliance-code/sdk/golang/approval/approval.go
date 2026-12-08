// Package approval defines decision mechanics. The calling domain owns permission
// checks, persistence, and the transaction applying a decision and its effects.
package approval

import (
	"errors"
	"strings"
	"time"
)

type Status string

const (
	Pending  Status = "pending"
	Approved Status = "approved"
	Rejected Status = "rejected"
)

var (
	ErrInvalid  = errors.New("approval: invalid decision")
	ErrConflict = errors.New("approval: decision conflicts with current request")
)

type Request struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	TargetID    string     `json:"target_id"`
	ScopeID     string     `json:"scope_id"`
	RequestedBy string     `json:"requested_by"`
	Status      Status     `json:"status"`
	Version     int64      `json:"version"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
}

type Decision struct {
	Status  Status `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Version int64  `json:"version"`
}

// Decide is pure: callers authorize the actor and persist the returned request
// with its domain effects atomically. changed=false is an identical retry and
// must not repeat side effects. Terminal decisions cannot be rewritten.
func Decide(current Request, actor string, d Decision, now time.Time) (next Request, changed bool, err error) {
	d.Reason = strings.TrimSpace(d.Reason)
	if actor == "" || current.ID == "" || current.Kind == "" || current.ScopeID == "" || current.TargetID == "" || current.RequestedBy == "" || current.Version < 1 || now.IsZero() || d.Version < 1 || len(d.Reason) > 2000 || (d.Status != Approved && d.Status != Rejected) {
		return Request{}, false, ErrInvalid
	}
	if current.Status != Pending {
		if current.Status == d.Status && current.ReviewedBy == actor && current.Reason == d.Reason && (d.Version == current.Version || d.Version == current.Version-1) {
			return current, false, nil
		}
		return Request{}, false, ErrConflict
	}
	if current.Version != d.Version {
		return Request{}, false, ErrConflict
	}
	current.Status = d.Status
	current.Version++
	current.ReviewedBy = actor
	current.Reason = d.Reason
	at := now.UTC()
	current.ReviewedAt = &at
	return current, true, nil
}
