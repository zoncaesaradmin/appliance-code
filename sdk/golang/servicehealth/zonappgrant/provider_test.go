package zonappgrant

import (
	"bytes"
	"net/http"
	"testing"
	"time"
)

func TestProviderGrant(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{99}, 32)
	now := time.Unix(100, 0)
	in := Provider{App: "bills", Account: "account-a", User: "user", Provider: "provider", Method: http.MethodPost}
	token := in.Sign(key, now)
	grant, ok := VerifyProvider(key, token, now.Add(time.Second))
	in.Expires = 130
	if !ok || grant != in {
		t.Fatal("verified grant did not match original subject and operation")
	}
	for _, tc := range []struct {
		name  string
		key   []byte
		token string
		at    time.Time
	}{
		{"expired", key, token, now.Add(30 * time.Second)},
		{"wrong key", bytes.Repeat([]byte{55}, 32), token, now},
		{"tampered", key, "A" + token, now},
		{"missing", key, "", now},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := VerifyProvider(tc.key, tc.token, tc.at); ok {
				t.Fatal("invalid grant was accepted")
			}
		})
	}
	in.Method = http.MethodDelete
	if in.Sign(key, now) != "" {
		t.Fatal("grant issued for unsupported method")
	}
}

func TestOfficeAndProviderGrantsUseSeparateSigningContexts(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{42}, 32)
	now := time.Unix(100, 0)
	grant := Provider{App: "bills", Account: "account-a", User: "user", Provider: "zonity", Method: http.MethodGet}
	office := grant.SignOffice(key, now)
	if _, ok := VerifyOffice(key, office, now); !ok {
		t.Fatal("valid Office grant was rejected")
	}
	if _, ok := VerifyProvider(key, office, now); ok {
		t.Fatal("Office grant accepted by provider context")
	}
	if _, ok := VerifyOffice(key, grant.Sign(key, now), now); ok {
		t.Fatal("provider grant accepted by Office context")
	}
}

func TestCustomerGrantIsSeparate(t *testing.T) {
	t.Parallel()
	key := bytes.Repeat([]byte{22}, 32)
	now := time.Unix(100, 0)
	g := Provider{App: "bills", Account: "a", User: "u", Provider: "p", Method: http.MethodPost}
	token := g.SignCustomer(key, now)
	got, ok := VerifyCustomer(key, token, now)
	if !ok || got.User != g.User || got.App != g.App || got.Provider != "customer" {
		t.Fatal("customer grant invalid")
	}
	if _, ok = VerifyProvider(key, token, now); ok {
		t.Fatal("customer grant accepted as provider")
	}
	if _, ok = VerifyOffice(key, token, now); ok {
		t.Fatal("customer grant accepted as office")
	}
	if _, ok = VerifyCustomer(key, g.Sign(key, now), now); ok {
		t.Fatal("provider grant accepted as customer")
	}
}

func TestOperatorOfficeGrants(t *testing.T) {
	key := bytes.Repeat([]byte{42}, 32)
	now := time.Unix(100, 0)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete} {
		g := Provider{App: "bills", Account: "account-a", User: "operator", Provider: "zonity", Method: method}
		token := g.SignOperatorOffice(key, now)
		got, ok := VerifyOperatorOffice(key, token, now)
		if !ok || got.User != g.User || got.Method != method {
			t.Fatalf("invalid operator grant for %s", method)
		}
		if _, ok := VerifyOffice(key, token, now); ok {
			t.Fatal("operator grant accepted as Office member")
		}
		if _, ok := VerifyProvider(key, token, now); ok {
			t.Fatal("operator grant accepted as provider")
		}
		if _, ok := VerifyOperatorOffice(key, g.SignOffice(key, now), now); ok {
			t.Fatal("member grant accepted as operator")
		}
		if _, ok := VerifyOffice(key, g.SignOffice(key, now), now); !ok {
			t.Fatal("Office method unavailable")
		}
	}
}
