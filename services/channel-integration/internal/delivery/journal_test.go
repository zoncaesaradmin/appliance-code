package delivery

import (
	"errors"
	"testing"
	"time"

	"appliance-code/sdk/golang/messaging"
)

func TestJournalFencesPreparationAndRetainsAmbiguousSend(t *testing.T) {
	keys := &memoryKeys{entries: map[string]memoryEntry{}}
	first, second := New(keys), New(keys)
	now := time.Now()
	first.now = func() time.Time { return now }
	second.now = first.now
	claim, _, err := first.Reserve("otp", "challenge")
	if err != nil || claim == nil {
		t.Fatalf("initial claim: %v", err)
	}
	if duplicate, state, err := second.Reserve("otp", "challenge"); err != nil || duplicate != nil || state != Preparing {
		t.Fatalf("concurrent claim: %v %s %v", duplicate, state, err)
	}
	now = now.Add(preparationLease + time.Second)
	owner, _, err := second.Reserve("otp", "challenge")
	if err != nil || owner == nil {
		t.Fatalf("expired preparation not reclaimed: %v", err)
	}
	if err := claim.BeginSend(); !errors.Is(err, messaging.ErrKeyConflict) {
		t.Fatalf("stale owner was allowed to send: %v", err)
	}
	if err := owner.BeginSend(); err != nil {
		t.Fatal(err)
	}
	now = now.Add(preparationLease + time.Second)
	if duplicate, state, err := New(keys).Reserve("otp", "challenge"); err != nil || duplicate != nil || state != Sending {
		// A newly restarted process uses wall time, the sending lease was
		// set against the synthetic clock and remains active for that clock.
		t.Fatalf("unexpected restarted claim: %v %s %v", duplicate, state, err)
	}
	if duplicate, state, err := first.Reserve("otp", "challenge"); err != nil || duplicate != nil || state != Uncertain {
		t.Fatalf("ambiguous send was replayed: %v %s %v", duplicate, state, err)
	}
}

func TestJournalRetainsAcceptedAndAllowsProvenRetry(t *testing.T) {
	keys := &memoryKeys{entries: map[string]memoryEntry{}}
	journal := New(keys)
	claim, _, err := journal.Reserve("webhook:customer", "event")
	if err != nil || claim == nil {
		t.Fatal(err)
	}
	if err := claim.BeginSend(); err != nil {
		t.Fatal(err)
	}
	if err := claim.Release(); err != nil {
		t.Fatal(err)
	}
	retry, _, err := New(keys).Reserve("webhook:customer", "event")
	if err != nil || retry == nil {
		t.Fatalf("safe retry unavailable: %v", err)
	}
	if err := retry.BeginSend(); err != nil {
		t.Fatal(err)
	}
	if err := retry.Finish(Accepted); err != nil {
		t.Fatal(err)
	}
	if duplicate, state, err := journal.Reserve("webhook:customer", "event"); err != nil || duplicate != nil || state != Accepted {
		t.Fatalf("accepted send was repeated: %v %s %v", duplicate, state, err)
	}
}
