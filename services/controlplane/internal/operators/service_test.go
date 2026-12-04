package operators

import (
	"context"
	"testing"

	"appliance-code/services/controlplane/internal/storage"
)

type scopedOperatorStore struct {
	storage.OperatorStore
	items []storage.Operator
}

func (s scopedOperatorStore) Get(_ context.Context, id string) (storage.Operator, error) {
	for _, operator := range s.items {
		if operator.ID == id {
			return operator, nil
		}
	}
	return storage.Operator{}, storage.ErrNotFound
}

func (s scopedOperatorStore) List(context.Context) ([]storage.Operator, error) {
	return append([]storage.Operator(nil), s.items...), nil
}

func TestOperatorQueriesUseSingleScope(t *testing.T) {
	store := scopedOperatorStore{items: []storage.Operator{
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
