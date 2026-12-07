package provider

import "testing"

func TestLoadToolDefinitions(t *testing.T) {
	items, err := loadToolDefinitions()
	if err != nil {
		t.Fatalf("load tool definitions: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("tool definitions = %d, want 3", len(items))
	}
	for _, item := range items {
		if item.ToolID == "" || item.Name == "" || item.Description == "" || item.Category == "" {
			t.Fatalf("incomplete tool definition: %#v", item)
		}
	}
	if items[0].ToolID != "business-records" || items[1].ToolID != "customer-communications" || items[2].ToolID != "service-planning" {
		t.Fatalf("tool definitions are not sorted by id: %#v", items)
	}
}
