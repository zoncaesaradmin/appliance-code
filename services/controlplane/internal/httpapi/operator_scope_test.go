package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperatorProvisioningRejectsUntrustedScope(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, authenticated := range []bool{false, true} {
			r := httptest.NewRequest(method, "/api/v1/operators", strings.NewReader(`{"username":"staff","password":"unused"}`))
			r.Header.Set("X-Zon-Operator-Account-ID", "default-operator-account")
			if authenticated {
				r = r.WithContext(context.WithValue(r.Context(), principalCtxKey{}, Principal{OperatorUserID: "admin"}))
			}
			w := httptest.NewRecorder()
			h := &OperatorHandlers{} // No store may be reached without a trusted scope.
			if method == http.MethodGet {
				h.List(w, r)
			} else {
				h.Create(w, r)
			}
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s authenticated=%v: status %d", method, authenticated, w.Code)
			}
		}
	}
}
