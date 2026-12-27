package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPaymentsFailClosedWhenUnavailable(t *testing.T) {
	h := Handler{}
	for _, tc := range []struct {
		name     string
		audience string
		handler  http.HandlerFunc
	}{
		{"customer payment", "customer", h.customerPayments},
		{"provider collection", "provider", h.providerPayments},
		{"customer Water Can payment", "customer", h.customerWaterPayment},
		{"provider Water Can collection", "provider", h.providerWaterPayment},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/payment", nil)
			r.Header.Set("X-Appliance-Auth-Audience", tc.audience)
			r.Header.Set("X-Appliance-Operator-User-ID", strings.Repeat("1", 32))
			w := httptest.NewRecorder()
			tc.handler(w, r)
			if w.Code != http.StatusServiceUnavailable {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}
