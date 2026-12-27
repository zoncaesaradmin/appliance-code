// Package identityclient checks customer zone admission with identity's private API.
package identityclient

import (
	"bytes"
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
)

var (
	ErrInvalid     = errors.New("invalid customer access request")
	ErrForbidden   = errors.New("customer zone access denied")
	ErrUnavailable = errors.New("customer access verification unavailable")
)

type Client struct {
	origin, key string
	http        *http.Client
}

func New(origin, encodedKey string) (*Client, error) {
	u, err := url.Parse(origin)
	key, keyErr := base64.StdEncoding.DecodeString(encodedKey)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || keyErr != nil || len(key) < 32 {
		return nil, errors.New("invalid customer identity API configuration")
	}
	return &Client{origin: origin, key: encodedKey, http: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) Check(ctx context.Context, userID, accountID, zoneID string) error {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(accountID) == "" || strings.TrimSpace(zoneID) == "" || len(userID) > 256 || len(accountID) > 63 || len(zoneID) > 256 {
		return ErrInvalid
	}
	body, err := json.Marshal(struct {
		UserID            string `json:"user_id"`
		OperatorAccountID string `json:"operator_account_id"`
		GeoZoneID         string `json:"geo_zone_id"`
	}{userID, accountID, zoneID})
	if err != nil {
		return ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.origin+"/internal/v1/customer-access/check", bytes.NewReader(body))
	if err != nil {
		return ErrUnavailable
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Application-Identity-Key", c.key)
	if id := servicehealth.RequestID(ctx); id != "" {
		r.Header.Set("X-Request-ID", id)
	}
	response, err := c.http.Do(r)
	if err != nil {
		return ErrUnavailable
	}
	defer response.Body.Close()
	// Bound even error responses; never surface dependency bodies or credentials.
	raw, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil || len(raw) > 4096 {
		return ErrUnavailable
	}
	switch response.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusBadRequest:
		return ErrInvalid
	case http.StatusForbidden:
		return ErrForbidden
	default:
		return ErrUnavailable
	}
}

// Unavailable is an explicit fail-closed adapter for provider-only composition.
type Unavailable struct{}

func (Unavailable) Check(context.Context, string, string, string) error { return ErrUnavailable }

type RosterMember struct {
	ID          string `json:"id"`
	PhoneSuffix string `json:"phone_suffix"`
}

type MemberRoster struct {
	ZonityName string         `json:"zonity_name"`
	Members    []RosterMember `json:"members"`
}

func (Unavailable) MemberRoster(context.Context, string, string) (MemberRoster, error) {
	return MemberRoster{}, ErrUnavailable
}

func (c *Client) MemberRoster(ctx context.Context, account, zone string) (MemberRoster, error) {
	query := url.Values{"operator_account_id": {account}, "zonity_id": {zone}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+"/internal/v1/member-roster?"+query.Encode(), nil)
	if err != nil {
		return MemberRoster{}, ErrUnavailable
	}
	req.Header.Set("X-Application-Identity-Key", c.key)
	if id := servicehealth.RequestID(ctx); id != "" {
		req.Header.Set("X-Request-ID", id)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return MemberRoster{}, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return MemberRoster{}, ErrRosterZonityUnavailable
	}
	if res.StatusCode == http.StatusConflict {
		return MemberRoster{}, ErrRosterTooLarge
	}
	if res.StatusCode != http.StatusOK {
		return MemberRoster{}, ErrUnavailable
	}
	const limit = 512 << 10
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var roster MemberRoster
	if err != nil || len(raw) > limit || json.Unmarshal(raw, &roster) != nil ||
		strings.TrimSpace(roster.ZonityName) == "" || strings.ContainsRune(roster.ZonityName, 0) || roster.Members == nil || len(roster.Members) > 2000 {
		return MemberRoster{}, ErrUnavailable
	}
	return roster, nil
}

var (
	ErrRosterZonityUnavailable = errors.New("Zonity is no longer available")
	ErrRosterTooLarge          = errors.New("Zonity exceeds the supported roster size")
)

// OfficePaymentAccess revalidates the app grant against the current Admin Team assignment.
func (c *Client) OfficePaymentAccess(ctx context.Context, token string) (bool, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, c.origin+"/internal/v1/zonapps/office-context", nil)
	if e != nil {
		return false, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, e := c.http.Do(req)
	if e != nil {
		return false, ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusForbidden {
		return false, ErrForbidden
	}
	if res.StatusCode != http.StatusOK {
		return false, ErrUnavailable
	}
	var v struct {
		Permissions []string `json:"permissions"`
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&v); e != nil {
		return false, ErrUnavailable
	}
	use, manage := false, false
	for _, p := range v.Permissions {
		if p == "office.app.use" {
			use = true
		}
		if p == "office.app.manage" {
			manage = true
		}
	}
	if !use {
		return false, ErrForbidden
	}
	return manage, nil
}
