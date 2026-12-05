package offering

import "testing"

func TestLoadCatalogDefinitions(t *testing.T) {
	items, err := loadCatalogDefinitions()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("catalog entries = %d, want 3", len(items))
	}
	want := map[string]string{
		"water-can":   "Water can service",
		"common-fund": "Common fund",
		"monthly-fee": "Monthly fee",
	}
	for _, item := range items {
		if item.EnabledByDefault {
			t.Errorf("catalog entry %q is enabled by default", item.Slug)
		}
		if item.Name != want[item.Slug] {
			t.Errorf("catalog entry %q has name %q", item.Slug, item.Name)
		}
		delete(want, item.Slug)
	}
	if len(want) != 0 {
		t.Errorf("catalog is missing entries: %v", want)
	}
}
