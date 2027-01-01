// Package geoclient validates retained commerce coverage against GeoData's
// authoritative appliance-internal API; it owns no zone or membership state.
package geoclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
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

func (c *Client) Search(ctx context.Context, account, term string, offset int) (commerce.ZonityPage, error) {
	return c.zonities(ctx, account, url.Values{"q": {term}, "limit": {"25"}, "offset": {strconv.Itoa(offset)}})
}

func (c *Client) Nearby(ctx context.Context, account string, settings foundation.ZonitySearch, offset int, selected []string) (commerce.ZonityPage, error) {
	if settings.Latitude == nil || settings.Longitude == nil || settings.RadiusKM < 1 || settings.RadiusKM > 100 || math.Trunc(settings.RadiusKM) != settings.RadiusKM {
		return commerce.ZonityPage{}, foundation.ErrUnavailable
	}
	return c.zonities(ctx, account, url.Values{
		"latitude":  {strconv.FormatFloat(*settings.Latitude, 'f', -1, 64)},
		"longitude": {strconv.FormatFloat(*settings.Longitude, 'f', -1, 64)},
		"radius_km": {strconv.Itoa(int(settings.RadiusKM))},
		"limit":     {"25"}, "offset": {strconv.Itoa(offset)}, "selected": {strings.Join(selected, ",")},
	})
}

func (c *Client) zonities(ctx context.Context, account string, q url.Values) (commerce.ZonityPage, error) {
	var page commerce.ZonityPage
	if c.origin == "" || account == "" {
		return page, foundation.ErrUnavailable
	}
	q.Set("view", "summary")
	body, err := c.get(ctx, account, "/api/v1/geo/zones?"+q.Encode())
	if err != nil {
		return page, err
	}
	var result struct {
		Zones    []commerce.ZonityOption `json:"zones"`
		Selected []commerce.ZonityOption `json:"selected"`
		Total    int                     `json:"total"`
	}
	if json.Unmarshal(body, &result) != nil || result.Zones == nil || result.Total < len(result.Zones) {
		return page, foundation.ErrUnavailable
	}
	return commerce.ZonityPage{Zonities: result.Zones, Selected: result.Selected, Total: result.Total}, nil
}

func (c *Client) Validate(ctx context.Context, account, zoneID string) error {
	_, err := c.Zonity(ctx, account, zoneID)
	return err
}

func (c *Client) Zonity(ctx context.Context, account, zoneID string) (commerce.ZonityOption, error) {
	return c.zonity(ctx, account, zoneID, true)
}

// ValidateOwned checks whether the account can manage the Zonity itself.
func (c *Client) ValidateOwned(ctx context.Context, account, zoneID string) error {
	_, err := c.zonity(ctx, account, zoneID, false)
	return err
}

func (c *Client) zonity(ctx context.Context, account, zoneID string, allowShared bool) (commerce.ZonityOption, error) {
	if c.origin == "" {
		return commerce.ZonityOption{}, foundation.ErrUnavailable
	}
	if account == "" || zoneID == "" || strings.Contains(zoneID, "/") {
		return commerce.ZonityOption{}, foundation.ErrInvalid
	}
	body, err := c.get(ctx, account, "/api/v1/geo/zones/"+url.PathEscape(zoneID)+"?view=summary")
	if err != nil {
		return commerce.ZonityOption{}, err
	}
	var zone struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Account string `json:"operator_account_id"`
		Scope   string `json:"access_scope"`
		Type    string `json:"zone_type"`
	}
	if json.Unmarshal(body, &zone) != nil || zone.ID != zoneID || strings.TrimSpace(zone.Name) == "" || (zone.Type != "residential" && zone.Type != "commercial") {
		return commerce.ZonityOption{}, foundation.ErrUnavailable
	}
	if zone.Account != account && (!allowShared || zone.Scope != "platform_shared") {
		return commerce.ZonityOption{}, foundation.ErrForbidden
	}
	return commerce.ZonityOption{ID: zone.ID, Name: zone.Name}, nil
}

func (c *Client) get(ctx context.Context, account, target string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", c.origin+target, nil)
	if err != nil {
		return nil, foundation.ErrUnavailable
	}
	r.Header.Set("X-Application-Identity-Key", c.key)
	r.Header.Set("X-Application-Operator-Account-ID", account)
	if id := servicehealth.RequestID(ctx); id != "" {
		r.Header.Set("X-Request-ID", id)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return nil, foundation.ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 404 {
		return nil, foundation.ErrNotFound
	}
	if res.StatusCode == 403 {
		return nil, foundation.ErrForbidden
	}
	if res.StatusCode != 200 {
		return nil, foundation.ErrUnavailable
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(body) > 64<<10 {
		return nil, foundation.ErrUnavailable
	}
	return body, nil
}
