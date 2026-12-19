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
	in := Provider{App: "monthly-fee", Account: "account-a", User: "user", Provider: "provider", Method: http.MethodPost}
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
	grant := Provider{App: "monthly-fee", Account: "account-a", User: "user", Provider: "zonity", Method: http.MethodGet}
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
