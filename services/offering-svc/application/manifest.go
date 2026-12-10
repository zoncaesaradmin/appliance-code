package application

// CompiledManifest is the production backend ownership seam for UI/catalog/API
// consistency checks. These components implement generic platform APIs, not any
// production catalog offering. New offering implementations must be compiled,
// constructed and validated by New before advertising runnable availability.
func CompiledManifest(commerceEnabled bool) []Descriptor {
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
