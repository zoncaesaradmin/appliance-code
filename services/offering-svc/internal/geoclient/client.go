// Package geoclient validates retained commerce coverage against GeoData's
// authoritative appliance-internal API; it owns no zone or membership state.
package geoclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
)

type Client struct {
	origin string
	key    string
	http   *http.Client
}

func New(origin, encodedKey string) (*Client, error) {
	// Coverage is optional; provider identity/foundation startup must not require
	// GeoData. An unconfigured owner fails closed only when coverage is activated.
	if origin == "" && encodedKey == "" {
		return &Client{}, nil
	}
	u, err := url.Parse(origin)
	key, keyErr := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || keyErr != nil || len(key) < 32 {
		return nil, errors.New("invalid GeoData API configuration")
	}
	return &Client{origin: origin, key: encodedKey, http: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) Validate(ctx context.Context, account, zoneID string) error {
	if c.origin == "" {
		return foundation.ErrUnavailable
	}
	if account == "" || zoneID == "" || strings.Contains(zoneID, "/") {
		return foundation.ErrInvalid
	}
	r, err := http.NewRequestWithContext(ctx, "GET", c.origin+"/internal/v1/geodata/zones/"+url.PathEscape(zoneID), nil)
	if err != nil {
		return foundation.ErrUnavailable
	}
	r.Header.Set("X-Application-Identity-Key", c.key)
	r.Header.Set("X-Application-Operator-Account-ID", account)
	if id := servicehealth.RequestID(ctx); id != "" {
		r.Header.Set("X-Request-ID", id)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return foundation.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return foundation.ErrNotFound
	}
	if res.StatusCode == 403 {
		return foundation.ErrForbidden
	}
	if res.StatusCode != 200 {
		return foundation.ErrUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(body) > 64<<10 {
		return foundation.ErrUnavailable
	}
	var zone struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Account string `json:"operator_account_id"`
		Scope   string `json:"access_scope"`
		Type    string `json:"zone_type"`
	}
	if json.Unmarshal(body, &zone) != nil || zone.ID != zoneID || strings.TrimSpace(zone.Name) == "" || (zone.Type != "residential" && zone.Type != "commercial") {
		return foundation.ErrUnavailable
	}
	if zone.Account != account && zone.Scope != "platform_shared" {
		return foundation.ErrForbidden
	}
	return nil
}
