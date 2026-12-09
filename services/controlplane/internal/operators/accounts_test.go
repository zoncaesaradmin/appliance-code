package operators

import (
	"context"
	"testing"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/storage"
)

type accountLookup struct {
	storage.OperatorAccountStore
	account   storage.OperatorAccount
	err       error
	requested string
}

func (s *accountLookup) Get(_ context.Context, id string) (storage.OperatorAccount, error) {
	s.requested = id
	return s.account, s.err
}

func TestResolveActiveAccount(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		account  storage.OperatorAccount
		err      error
		wantOK   bool
	}{
		{name: "active trusted scope", id: " scope ", account: storage.OperatorAccount{ID: "scope", State: storage.OperatorAccountStateActive}, wantOK: true},
		{name: "absent scope", account: storage.OperatorAccount{ID: storage.DefaultOperatorAccountID, State: storage.OperatorAccountStateActive}},
		{name: "missing account", id: "scope", err: storage.ErrNotFound},
		{name: "disabled account", id: "scope", account: storage.OperatorAccount{ID: "scope", State: storage.OperatorAccountStateDisabled}},
		{name: "wrong account returned", id: "scope", account: storage.OperatorAccount{ID: storage.DefaultOperatorAccountID, State: storage.OperatorAccountStateActive}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &accountLookup{account: tc.account, err: tc.err}
			got, err := ResolveActiveAccount(t.Context(), store, tc.id)
			if (err == nil) != tc.wantOK {
				t.Fatalf("account = %+v, error = %v", got, err)
			}
			if tc.wantOK && (got.ID != "scope" || store.requested != "scope") {
				t.Fatalf("unexpected scope: %+v, lookup %q", got, store.requested)
			}
			if tc.id == "" && store.requested != "" {
				t.Fatal("absent scope fell back to an account")
			}
		})
	}
	if _, err := ResolveActiveAccount(t.Context(), nil, "scope"); err == nil {
		t.Fatal("missing account store accepted")
	}
}

func TestInvalidAccountCannotCreateOrListStaff(t *testing.T) {
	for _, state := range []storage.OperatorAccountState{"", storage.OperatorAccountStateDisabled} {
		service := &Service{accounts: &accountLookup{account: storage.OperatorAccount{ID: "scope", State: state}}}
		if _, err := service.CreateOperatorUser(t.Context(), audit.Actor{}, "scope", "staff", "Staff", "a-long-enough-password"); err == nil {
			t.Fatal("invalid account admitted provisioning")
		}
		if _, err := service.ListOperatorUsers(t.Context(), "scope"); err == nil {
			t.Fatal("invalid account admitted staff query")
		}
	}
}
