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

func TestTenantScopedOperatorQueries(t *testing.T) {
	store := scopedOperatorStore{items: []storage.Operator{
		{ID: "operator-a", TenantID: "tenant-a"},
		{ID: "operator-b", TenantID: "tenant-b"},
	}}
	service := &Service{operators: store}

	if _, err := service.GetInTenant(context.Background(), "operator-b", "tenant-a"); err != storage.ErrNotFound {
		t.Fatalf("GetInTenant cross-tenant error = %v, want storage.ErrNotFound", err)
	}
	list, err := service.ListInTenant(context.Background(), "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != "operator-a" {
		t.Fatalf("ListInTenant = %+v, want only tenant-a operator", list)
	}
}
