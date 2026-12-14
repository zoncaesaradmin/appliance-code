package application

import (
	"encoding/json"
	"fmt"
)

// CompiledManifest is the complete inventory for OpenAPI and UI conformance.
func CompiledManifest(commerceEnabled bool) []Descriptor {
	return append(CoreManifest(commerceEnabled), compiledApplications()...)
}

func compiledApplications() []Descriptor {
	return []Descriptor{MonthlyFeeDescriptor()}
}

// SelectedApplications resolves the JSON list supplied by the product chart.
// An unconfigured local process mounts no application implementations.
func SelectedApplications(selection string) ([]Descriptor, error) {
	if selection == "" {
		return nil, nil
	}
	var names []string
	if err := json.Unmarshal([]byte(selection), &names); err != nil || names == nil {
		return nil, fmt.Errorf("compiled application selection must be a JSON array of IDs")
	}
	available := make(map[string]Descriptor)
	for _, app := range compiledApplications() {
		available[app.Name] = app
	}
	selected := make([]Descriptor, 0, len(names))
	for _, name := range names {
		app, ok := available[name]
		if !ok {
			return nil, fmt.Errorf("unknown or duplicate compiled application %q", name)
		}
		delete(available, name)
		selected = append(selected, app)
	}
	return selected, nil
}

func MonthlyFeeDescriptor() Descriptor {
	return Descriptor{Name: "monthly-fee", CatalogSlug: "monthly-fee",
		Audiences: []string{"customer", "provider"}, Dependencies: []string{"foundation"},
		RequiredCapabilities: []string{"provider-management", "application-identity", "application-auth"},
		RoutePrefixes: []string{"/api/customer/v1/applications/monthly-fee/bills",
			"/api/provider/v1/applications/monthly-fee/bills"}}
}

func CoreManifest(commerceEnabled bool) []Descriptor {
	result := []Descriptor{{Name: "foundation", Audiences: []string{"provider", "operator"}, Dependencies: []string{}, RoutePrefixes: []string{
		"/health/live", "/health/ready", "/api/offering/v1/release",
		"/api/provider/v1/offering/operator-offerings", "/api/provider/v1/offering/operator-offerings/",
		"/api/provider/v1/offering/order-statistics",
		"/api/provider/v1/offering/offering-access/", "/api/operator/v1/offerings",
		"/api/operator/v1/overview",
		"/api/operator/v1/offering-access-requests", "/api/operator/v1/offering-access-requests/",
	}}}
	if commerceEnabled {
		result = append(result, Descriptor{Name: "commerce", RequiredCapabilities: []string{"commerce"}, Audiences: []string{"customer", "provider", "operator"}, Dependencies: []string{"foundation"}, RoutePrefixes: []string{
			"/api/offering/v1/offerings", "/api/offering/v1/orders", "/api/offering/v1/orders/",
			"/api/provider/v1/offering/offerings/", "/api/operator/v1/offering-coverage/",
			"/api/offering/v1/menus", "/api/offering/v1/cart", "/api/offering/v1/purchases",
			"/api/provider/v1/offering/menu-items", "/api/provider/v1/offering/menu-zonities", "/api/provider/v1/offering/work",
			"/api/provider/v1/offering/menu-products",
			"/api/provider/v1/offering/zonity-coverage",
		}})
	}
	return result
}
