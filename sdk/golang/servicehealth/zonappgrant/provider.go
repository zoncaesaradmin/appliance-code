package zonappgrant

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	Header      = "X-Zonapp-Provider-Grant"
	ContextPath = "/internal/v1/zonapps/provider-context"
	Lifetime    = 30 * time.Second
)

var id = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Binding is a platform-reviewed grant of access for one installed app.
type Binding struct {
	Offering       string   `json:"offering"`
	ProviderType   string   `json:"providerType"`
	Office         bool     `json:"office,omitempty"`
	OperatorOffice bool     `json:"operatorOffice,omitempty"`
	MemberRoster   bool     `json:"memberRoster"`
	Audiences      []string `json:"audiences"`
	Installed      bool     `json:"installed"`
}

type Bindings map[string]Binding

func ParseBindings(raw string) (Bindings, error) {
	bindings := Bindings{}
	if raw == "" {
		return bindings, nil
	}
	if err := json.Unmarshal([]byte(raw), &bindings); err != nil || bindings == nil {
		return nil, errors.New("invalid provider app bindings")
	}
	offerings := map[string]bool{}
	for app, binding := range bindings {
		if !validApp(app) || !validApp(binding.Offering) || offerings[binding.Offering] ||
			(binding.ProviderType != "internal" && binding.ProviderType != "external") || binding.MemberRoster && binding.ProviderType != "internal" || binding.OperatorOffice && !binding.Office {
			return nil, errors.New("invalid provider app binding")
		}
		offerings[binding.Offering] = true
	}
	return bindings, nil
}

func validApp(app string) bool { return len(app) <= 40 && id.MatchString(app) }

type Provider struct {
	App, Account, User, Provider, Method string
	Expires                              int64
}

func (g Provider) allowsMethod(workType string) bool {
	if (workType == "office" || workType == "operator-office") && (g.Method == http.MethodPut || g.Method == http.MethodDelete) {
		return true
	}
	return g.Method == http.MethodGet || g.Method == http.MethodPost || g.Method == http.MethodPatch
}

func (g Provider) Sign(key []byte, now time.Time) string {
	return g.sign(key, now, "provider")
}

// SignOffice uses the same envelope with a separate signing context. Provider
// is the resource slot in that envelope and carries the Zonity ID here.
func (g Provider) SignOffice(key []byte, now time.Time) string {
	return g.sign(key, now, "office")
}

// SignCustomer binds an authenticated customer to one reviewed application.
func (g Provider) SignCustomer(key []byte, now time.Time) string {
	g.Provider = "customer"
	return g.sign(key, now, "customer")
}

func VerifyCustomer(key []byte, token string, now time.Time) (Provider, bool) {
	grant, valid := verify(key, token, now, "customer")
	return grant, valid && grant.Provider == "customer"
}

func (g Provider) sign(key []byte, now time.Time, workType string) string {
	if len(key) < 32 || !validApp(g.App) || !g.allowsMethod(workType) || g.Account == "" || g.User == "" || g.Provider == "" || len(g.Provider) > 128 {
		return ""
	}
	g.Expires = now.Add(Lifetime).Unix()
	data, _ := json.Marshal(g)
	payload := base64.RawURLEncoding.EncodeToString(data)
	return payload + "." + base64.RawURLEncoding.EncodeToString(signature(key, payload, workType))
}

func VerifyProvider(key []byte, token string, now time.Time) (Provider, bool) {
	return verify(key, token, now, "provider")
}

// An operator office grant is issued only after operator authorization and
// ownership checks. It has a distinct signing context from a member's grant.
func (g Provider) SignOperatorOffice(key []byte, now time.Time) string {
	return g.sign(key, now, "operator-office")
}
func VerifyOperatorOffice(key []byte, token string, now time.Time) (Provider, bool) {
	return verify(key, token, now, "operator-office")
}

func VerifyOffice(key []byte, token string, now time.Time) (Provider, bool) {
	return verify(key, token, now, "office")
}

func verify(key []byte, token string, now time.Time, workType string) (Provider, bool) {
	var grant Provider
	if len(key) < 32 || len(token) > 4096 {
		return grant, false
	}
	payload, encoded, ok := strings.Cut(token, ".")
	tag, err := base64.RawURLEncoding.DecodeString(encoded)
	if !ok || err != nil || !hmac.Equal(signature(key, payload, workType), tag) {
		return grant, false
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(data, &grant) != nil || !validApp(grant.App) || !grant.allowsMethod(workType) || grant.Account == "" || grant.User == "" || grant.Provider == "" || len(grant.Provider) > 128 {
		return Provider{}, false
	}
	return grant, grant.Expires > now.Unix() && grant.Expires <= now.Add(Lifetime).Unix()
}

func signature(key []byte, payload, workType string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("zonapp/" + workType + "-context/v1\x00" + payload))
	return mac.Sum(nil)
}
