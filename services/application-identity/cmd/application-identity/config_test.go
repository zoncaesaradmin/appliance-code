package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestProviderApplicationOriginConfiguration(t *testing.T) {
	values := map[string]string{"APPLICATION_IDENTITY_DATABASE_URL": "postgres://unused", "APPLICATION_IDENTITY_ORIGIN": "https://customers.example", "APPLICATION_IDENTITY_AUTH_SERVICE_URL": "http://auth-service:8080", "APPLICATION_IDENTITY_RATE_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("r", 32))), "APPLICATION_IDENTITY_INTERNAL_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("i", 32)))}
	for _, tt := range []struct {
		name, origin string
		valid        bool
	}{{"unset remains fail-closed for generic provider writes", "", true}, {"configured", "https://partners.example:8443", true}, {"plaintext", "http://partners.example", false}, {"path", "https://partners.example/path", false}, {"query", "https://partners.example?query=1", false}, {"userinfo", "https://user:secret@partners.example", false}} {
		t.Run(tt.name, func(t *testing.T) {
			values["APPLICATION_IDENTITY_PROVIDER_ORIGIN"] = tt.origin
			c, err := loadConfig(func(key string) string { return values[key] })
			if (err == nil) != tt.valid {
				t.Fatal(err)
			}
			if tt.valid && c.providerOrigin != tt.origin {
				t.Fatal("provider origin not bound")
			}
		})
	}
}
