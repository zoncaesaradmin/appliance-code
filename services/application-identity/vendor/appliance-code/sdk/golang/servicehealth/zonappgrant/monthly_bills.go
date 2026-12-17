package zonappgrant

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	MonthlyBillsHeader      = "X-Zonapp-Provider-Grant"
	MonthlyBillsPrefix      = "/api/provider/v1/applications/monthly-fee/"
	MonthlyBillsContextPath = "/internal/v1/zonapps/monthly-fee/context"
	monthlyBillsLifetime    = 30 * time.Second
)

type MonthlyBills struct {
	Account, User, Provider, Method string
	Expires                         int64
}

func (g MonthlyBills) allowsMethod() bool {
	return g.Method == http.MethodGet || g.Method == http.MethodPost || g.Method == http.MethodPatch
}

func (g MonthlyBills) Sign(key []byte, now time.Time) string {
	if len(key) < 32 || !g.allowsMethod() || g.Account == "" || g.User == "" || g.Provider == "" || len(g.Provider) > 128 {
		return ""
	}
	g.Expires = now.Add(monthlyBillsLifetime).Unix()
	data, _ := json.Marshal(g)
	payload := base64.RawURLEncoding.EncodeToString(data)
	return payload + "." + base64.RawURLEncoding.EncodeToString(signature(key, payload))
}

func VerifyMonthlyBills(key []byte, token string, now time.Time) (MonthlyBills, bool) {
	var grant MonthlyBills
	if len(key) < 32 || len(token) > 4096 {
		return grant, false
	}
	payload, encoded, ok := strings.Cut(token, ".")
	tag, err := base64.RawURLEncoding.DecodeString(encoded)
	if !ok || err != nil || !hmac.Equal(signature(key, payload), tag) {
		return grant, false
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(data, &grant) != nil || !grant.allowsMethod() || grant.Account == "" || grant.User == "" || grant.Provider == "" {
		return MonthlyBills{}, false
	}
	return grant, grant.Expires > now.Unix() && grant.Expires <= now.Add(monthlyBillsLifetime).Unix()
}

func signature(key []byte, payload string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("zonapp/monthly-fee/context/v1\x00" + payload))
	return mac.Sum(nil)
}
