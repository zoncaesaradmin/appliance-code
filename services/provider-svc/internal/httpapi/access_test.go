package httpapi

import (
	"appliance-code/services/provider-svc/internal/provider"
	"context"
	"net/http/httptest"
	"testing"
)

type accessStore struct {
	Store
	called bool
}

func (s *accessStore) ResolveAccess(context.Context, string, string) (provider.Access, error) {
	s.called = true
	return provider.Access{ProviderID: "11111111111111111111111111111111", OperatorAccountID: "operator-a", Active: true}, nil
}
func TestInternalAccessRequiresServiceCredential(t *testing.T) {
	s := &accessStore{}
	h, err := New(Handler{Store: s, InternalAuth: "12345678901234567890123456789012"})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/internal/v1/providers/11111111111111111111111111111111", nil)
	r.Header.Set("X-Appliance-Auth-Audience", "provider")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || s.called {
		t.Fatal("browser identity bypassed internal credential")
	}
	r.Header.Set("X-Appliance-Internal-Auth", "12345678901234567890123456789012")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !s.called {
		t.Fatal(w.Code, w.Body)
	}
}
