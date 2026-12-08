// Package providerclient implements the offering runtime's narrow provider API.
package providerclient

import (
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	baseURL, token string
	http           *http.Client
}

func New(baseURL, token string) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || len(token) < 32 || strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("invalid provider API configuration")
	}
	return &Client{strings.TrimRight(baseURL, "/"), token, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (c *Client) Resolve(ctx context.Context, actor, id string) (foundation.ProviderAccess, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/internal/v1/providers/"+url.PathEscape(id)+"?actor_id="+url.QueryEscape(actor), nil)
	if err != nil {
		return foundation.ProviderAccess{}, err
	}
	r.Header.Set("X-Appliance-Internal-Auth", c.token)
	if id := servicehealth.RequestID(ctx); id != "" {
		r.Header.Set("X-Request-ID", id)
	}
	res, err := c.http.Do(r)
	if err != nil {
		return foundation.ProviderAccess{}, fmt.Errorf("provider lookup: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == 403 {
		return foundation.ProviderAccess{}, foundation.ErrForbidden
	}
	if res.StatusCode == 404 {
		return foundation.ProviderAccess{}, foundation.ErrNotFound
	}
	if res.StatusCode != 200 {
		return foundation.ProviderAccess{}, foundation.ErrUnavailable
	}
	var a foundation.ProviderAccess
	body, readErr := io.ReadAll(io.LimitReader(res.Body, (16<<10)+1))
	if readErr != nil || len(body) > 16<<10 {
		return a, foundation.ErrUnavailable
	}
	if err = json.Unmarshal(body, &a); err != nil {
		return a, foundation.ErrUnavailable
	}
	if a.ProviderID != id || a.OperatorAccountID == "" || strings.TrimSpace(a.Name) == "" || (actor != "" && a.Role != "provider-admin" && a.Role != "provider-operator" && a.Role != "provider-viewer") {
		return a, foundation.ErrUnavailable
	}
	return a, nil
}
