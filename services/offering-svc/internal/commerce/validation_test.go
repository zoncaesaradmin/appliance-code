package commerce

import (
	"errors"
	"testing"

	"appliance-code/services/offering-svc/internal/foundation"
)

func TestCurrencyValidationMatchesStorage(t *testing.T) {
	for _, currency := range []string{"1$?", "12A", "€", ""} {
		input := OfferingInput{ProviderID: "11111111111111111111111111111111", CatalogSlug: "sample-app", Name: "Sample", Currency: currency}
		if err := validateOfferingInput(input); !errors.Is(err, foundation.ErrInvalid) {
			t.Errorf("currency %q must fail before SQL, got %v", currency, err)
		}
	}
}
