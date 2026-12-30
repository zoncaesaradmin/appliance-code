package otpdelivery

import (
	"errors"
	"net/http"
	"testing"

	"appliance-code/services/channel-integration/internal/delivery"
	"appliance-code/services/channel-integration/internal/meta"
)

func TestDeliveryOutcomeClassifiesProviderResponses(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   bool
	}{
		{name: "transport", want: false},
		{name: "rate limited", status: http.StatusTooManyRequests, want: true},
		{name: "server", status: http.StatusBadGateway, want: false},
		{name: "bad template", status: http.StatusBadRequest, want: false},
		{name: "unauthorized", status: http.StatusUnauthorized, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.name != "transport" {
				err = &meta.DeliveryError{Kind: "provider_rejected", StatusCode: tc.status}
			} else {
				err = errors.New("network unavailable")
			}
			if _, got := delivery.Outcome(err); got != tc.want {
				t.Fatalf("delivery retry = %v, want %v", got, tc.want)
			}
		})
	}
}
