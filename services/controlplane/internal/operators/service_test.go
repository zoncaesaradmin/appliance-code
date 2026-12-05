package operators

import (
	"context"
	"testing"

	"appliance-code/services/controlplane/internal/storage"
)

type scopedOperatorUserStore struct {
	storage.OperatorUserStore
	items []storage.OperatorUser
}

func (s scopedOperatorUserStore) Get(_ context.Context, id string) (storage.OperatorUser, error) {
	for _, operator := range s.items {
		if operator.ID == id {
			return operator, nil
		}
	}
	return storage.OperatorUser{}, storage.ErrNotFound
}

func (s scopedOperatorUserStore) List(context.Context) ([]storage.OperatorUser, error) {
	return append([]storage.OperatorUser(nil), s.items...), nil
}

func TestOperatorQueriesUseSingleScope(t *testing.T) {
	store := scopedOperatorUserStore{items: []storage.OperatorUser{
		{ID: "operator-a", Username: "alice"},
		{ID: "operator-b", Username: "bob"},
	}}
	service := &Service{operators: store}

	if got, err := service.Get(context.Background(), "operator-b"); err != nil || got.Username != "bob" {
		t.Fatalf("Get operator-b = %+v, %v", got, err)
	}
	list, err := service.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("List = %+v, want all operator users", list)
	}
}

func TestResolveSingleOperatorAccountID(t *testing.T) {
	tests := []struct {
		name      string
		accounts  []string
		want      string
		wantError bool
	}{
		{name: "one account", accounts: []string{"default-operator-account"}, want: "default-operator-account"},
		{name: "duplicate account values", accounts: []string{" default-operator-account ", "default-operator-account"}, want: "default-operator-account"},
		{name: "no account", accounts: nil, wantError: true},
		{name: "multiple accounts", accounts: []string{"operator-a", "operator-b"}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ResolveSingleOperatorAccountID(test.accounts)
			if test.wantError {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("ResolveSingleOperatorAccountID(%v) = %q, %v; want %q", test.accounts, got, err, test.want)
			}
		})
	}
}
