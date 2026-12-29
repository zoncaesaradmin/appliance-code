// Package sdk provides Go helpers for standalone mini-apps.
package sdk

import (
	"net/http"
	"strings"
)

// Audience identifies a supported application session audience.
type Audience string

const (
	Customer Audience = "customer"
	Provider Audience = "provider"
	Operator Audience = "operator"
)

// Principal contains the operator-account and user IDs asserted by the gateway.
type Principal struct {
	AccountID string
	UserID    string
}

// PrincipalFromRequest accepts an application session for the requested
// audience. Use it only on a private listener behind the appliance or fixture
// gateway, which authenticates the session and replaces incoming identity
// headers. The app still authorizes access to each operation and record.
func PrincipalFromRequest(r *http.Request, audience Audience) (Principal, bool) {
	if audience != Customer && audience != Provider && audience != Operator {
		return Principal{}, false
	}
	if headerValue(r, "X-Appliance-Auth-Audience") != string(audience) {
		return Principal{}, false
	}
	if audience == Operator {
		if headerValue(r, "X-Appliance-Auth-Domain") == "application" || headerValue(r, "X-Appliance-Auth-Domain") == "" || headerValue(r, "X-Appliance-Auth-Method") != "session" || headerValue(r, "X-Zonapp-Provider-Grant") == "" {
			return Principal{}, false
		}
	} else if headerValue(r, "X-Appliance-Auth-Domain") != "application" || headerValue(r, "X-Appliance-Auth-Method") != "mobile_otp" {
		return Principal{}, false
	}
	accountID := headerValue(r, "X-Appliance-Operator-Account-ID")
	userID := headerValue(r, "X-Appliance-Operator-User-ID")
	if accountID == "" || userID == "" {
		return Principal{}, false
	}
	return Principal{AccountID: accountID, UserID: userID}, true
}

func headerValue(r *http.Request, name string) string {
	values := r.Header.Values(name)
	if len(values) != 1 {
		return ""
	}
	value := values[0]
	if strings.TrimSpace(value) != value || strings.Contains(value, ",") {
		return ""
	}
	return value
}
