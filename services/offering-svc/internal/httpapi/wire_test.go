package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfferingInputBoundary(t *testing.T) {
	var in offeringInput
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"provider_id":"untrusted-body-provider","catalog_slug":"water-can","name":"Service","currency":"INR","price_minor":100}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	if err := decodeJSON(w, r, &in, 4096); err != nil {
		t.Fatal(err)
	}
	got := in.storeInput("authorized-path-provider")
	if got.ProviderID != "authorized-path-provider" || got.Name != "Service" || got.PriceMinor != 100 {
		t.Fatalf("wrong projection: %+v", got)
	}
	for _, body := range []string{`{"active":true}`, `{"operator_account_id":"forged"}`, `{"version":1}`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if decodeJSON(w, r, &in, 4096) == nil || w.Code != 400 {
			t.Fatalf("accepted store-owned field: %s", body)
		}
		var problem map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || problem["code"] != "validation_error" {
			t.Fatalf("bad rejection: %s", w.Body)
		}
	}
}
