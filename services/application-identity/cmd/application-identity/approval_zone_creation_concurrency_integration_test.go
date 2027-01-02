//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/testdb"
)

func TestZoneCreationDuplicateDoesNotBlockOperatorReview(t *testing.T) {
	f := makeApprovalRaceFixture(t, testdb.Start(t), 0, 1)
	user := f.users[0]
	const name = "Proposed Zonity"
	if _, err := f.store.CreateZoneCreationRequest(t.Context(), user, raceApprovalAccount, name, time.Now()); err != nil {
		t.Fatal(err)
	}
	workflows, err := f.store.ListZoneCreationWorkflows(t.Context(), raceApprovalAccount)
	if err != nil || len(workflows) != 1 {
		t.Fatalf("expected one creation workflow: %v %v", workflows, err)
	}
	w := workflows[0]
	review, err := f.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer review.Rollback()
	// An operator review locks the workflow before updating its proposal.
	// A duplicate submission must finish without waiting for that lock.
	var id string
	if err = review.QueryRowContext(t.Context(), `SELECT id FROM approval_workflows WHERE id=$1 FOR UPDATE`, w.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	request, err := f.store.CreateZoneCreationRequest(ctx, user, raceApprovalAccount, name, time.Now())
	if err != nil || request.Status != "pending" {
		t.Fatalf("duplicate blocked by operator workflow lock: %+v %v", request, err)
	}
	if err = review.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err = f.store.ReviewZoneCreationWorkflow(t.Context(), raceApprovalAccount, "operator", w.ID, approval.Decision{Status: approval.Approved, Version: w.Version}); err != nil {
		t.Fatal(err)
	}
	request, err = f.store.CreateZoneCreationRequest(t.Context(), user, raceApprovalAccount, name, time.Now())
	if err != nil || request.Status != "accepted" {
		t.Fatalf("duplicate after review: %+v %v", request, err)
	}
	workflows, err = f.store.ListZoneCreationWorkflows(t.Context(), raceApprovalAccount)
	if err != nil || len(workflows) != 1 || workflows[0].ID != w.ID {
		t.Fatalf("duplicate created a new workflow: %v %v", workflows, err)
	}
}
