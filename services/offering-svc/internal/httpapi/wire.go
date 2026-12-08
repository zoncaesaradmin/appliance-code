package httpapi

import "appliance-code/services/offering-svc/internal/commerce"

// offeringInput owns accepted JSON fields independently of store inputs.
// Provider identity is always replaced with the authorized path value.
type offeringInput struct {
	ProviderID   string         `json:"provider_id"`
	CatalogSlug  string         `json:"catalog_slug"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	PriceMinor   int64          `json:"price_minor"`
	Currency     string         `json:"currency"`
	Capabilities []string       `json:"capabilities"`
	Availability map[string]any `json:"availability"`
}

func (in offeringInput) storeInput(providerID string) commerce.OfferingInput {
	return commerce.OfferingInput{ProviderID: providerID, CatalogSlug: in.CatalogSlug,
		Name: in.Name, Description: in.Description, PriceMinor: in.PriceMinor,
		Currency: in.Currency, Capabilities: in.Capabilities, Availability: in.Availability}
}
