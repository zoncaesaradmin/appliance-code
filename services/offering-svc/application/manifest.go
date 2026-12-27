package application

func CoreManifest(commerceEnabled bool) []Descriptor {
	result := []Descriptor{{Name: "foundation", Audiences: []string{"provider", "operator"}, Dependencies: []string{}, RoutePrefixes: []string{
		"/health/live", "/health/ready", "/api/offering/v1/release",
		"/api/provider/v1/offering/operator-offerings", "/api/provider/v1/offering/operator-offerings/",
		"/api/provider/v1/offering/order-statistics",
		"/api/provider/v1/offering/offering-access/", "/api/operator/v1/offerings",
		"/api/operator/v1/overview",
		"/api/operator/v1/offering-access-requests", "/api/operator/v1/offering-access-requests/",
	}}}
	result = append(result, Descriptor{Name: "payments", Audiences: []string{"customer", "provider"}, Dependencies: []string{"foundation"}, RoutePrefixes: []string{"/api/offering/v1/payments/", "/api/provider/v1/offering/payments/"}})
	if commerceEnabled {
		result = append(result, Descriptor{Name: "commerce", RequiredCapabilities: []string{"commerce"}, Audiences: []string{"customer", "provider", "operator"}, Dependencies: []string{"foundation"}, RoutePrefixes: []string{
			"/api/offering/v1/offerings", "/api/offering/v1/orders", "/api/offering/v1/orders/",
			"/api/provider/v1/offering/offerings/", "/api/operator/v1/offering-coverage/",
			"/api/offering/v1/menus", "/api/offering/v1/cart", "/api/offering/v1/purchases",
			"/api/offering/v1/water-khata", "/api/offering/v1/water-khata/payment-context", "/api/provider/v1/offering/water-khata/payment-context", "/api/provider/v1/offering/water-khata", "/api/provider/v1/offering/water-khata/overview",
			"/api/provider/v1/offering/menu-items", "/api/provider/v1/offering/menu-zonities", "/api/provider/v1/offering/work",
			"/api/provider/v1/offering/menu-products",
			"/api/provider/v1/offering/menu-pricing",
			"/api/provider/v1/offering/menu-zonity-prices",
			"/api/provider/v1/offering/pricing-customers",
			"/api/provider/v1/offering/zonity-coverage",
			"/api/provider/v1/offering/water-schedule",
			"/api/provider/v1/offering/water-delivery-day",
			"/api/offering/v1/advertisements", "/api/offering/v1/advertisements/",
			"/api/operator/v1/advertisements", "/api/operator/v1/advertisements/",
			"/api/operator/v1/zonities/",
		}})
	}
	return result
}
