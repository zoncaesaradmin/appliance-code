package apiverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type miniAppSession struct {
	Origin  string `json:"origin"`
	Session string `json:"session"`
}

type miniAppSessions struct {
	Customer miniAppSession `json:"customer"`
	Provider miniAppSession `json:"provider"`
	Billing  struct {
		miniAppSession
		ProviderID    string `json:"providerId"`
		ZonityID      string `json:"zonityId"`
		DeniedScopeID string `json:"deniedScopeId"`
	} `json:"monthlyBills"`
}

func loadMiniAppSessions(path string) (miniAppSessions, error) {
	var sessions miniAppSessions
	if path == "" {
		return sessions, nil
	}
	if !filepath.IsAbs(path) {
		return sessions, errors.New("mini-app sessions file must use an absolute path")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 32768 {
		return sessions, errors.New("mini-app sessions require a protected regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return sessions, errors.New("cannot open mini-app sessions file")
	}
	defer file.Close()
	dec := json.NewDecoder(io.LimitReader(file, 32769))
	dec.DisallowUnknownFields()
	if dec.Decode(&sessions) != nil || dec.Decode(new(any)) != io.EOF {
		return sessions, errors.New("invalid mini-app sessions file")
	}
	return sessions, nil
}

// MiniAppSmoke checks only the app IDs selected by the trusted installed
// catalog evidence. It sends GETs through ingress and records bounded results.
func (c *Client) MiniAppSmoke(ctx context.Context, report *ProductReport, apps []string, sessionsFile string) error {
	fail := func(name, code string, status int) error {
		report.Status, report.FailureCode = "failed", code
		report.Checks = append(report.Checks, Result{name, status, false})
		return fmt.Errorf("product mini-app check %s failed", name)
	}
	if !c.ReadOnly || report.ProviderOrigin == "" {
		return fail("mini-app-inputs", "invalid_inputs", 0)
	}
	sessions, err := loadMiniAppSessions(sessionsFile)
	if err != nil {
		return fail("mini-app-inputs", "invalid_inputs", 0)
	}
	provider, err := c.clientAt(report.ProviderOrigin)
	if err != nil {
		return fail("mini-app-inputs", "invalid_inputs", 0)
	}
	customer, err := c.clientAt(c.origin)
	if err != nil {
		return fail("mini-app-inputs", "invalid_inputs", 0)
	}
	// Billing responses and query scopes belong outside the contract trace.
	customer.TraceFile, provider.TraceFile = "", ""
	get := func(client *Client, name, path string, headers http.Header, want int, shape func([]byte) bool) error {
		response, err := client.Do(ctx, http.MethodGet, path, headers, nil)
		if err != nil {
			return fail(name, "request_failed", 0)
		}
		if response.Status != want && !(want == http.StatusUnauthorized && response.Status == http.StatusForbidden) {
			return fail(name, "unexpected_status", response.Status)
		}
		if shape != nil {
			media, _, err := mime.ParseMediaType(response.Headers.Get("Content-Type"))
			if err != nil || media != "application/json" || !shape(response.Body) {
				return fail(name, "invalid_response", response.Status)
			}
		}
		report.Checks = append(report.Checks, Result{name, response.Status, true})
		return nil
	}

	for _, app := range apps {
		if app != "water-can" && app != "monthly-fee" {
			return fail("mini-app-inputs", "invalid_inputs", 0)
		}
		for _, audience := range []struct {
			name, cookie string
			client       *Client
			session      miniAppSession
		}{
			{"customer", "__Host-app_session", customer, sessions.Customer},
			{"provider", "__Host-provider_session", provider, sessions.Provider},
		} {
			name := "mini-app-" + app + "-" + audience.name
			path := "/api/" + audience.name + "/v1/applications/" + app + "/"
			endpoint, scopeDenied := path+"workspace", ""
			if app == "monthly-fee" {
				endpoint = path + "bills"
				if audience.name == "provider" {
					audience.session = sessions.Billing.miniAppSession
				}
			}
			if err := get(audience.client, name+"-anonymous-denied", endpoint, nil, http.StatusUnauthorized, nil); err != nil {
				return err
			}
			if audience.session.Session == "" {
				report.UnrunChecks = append(report.UnrunChecks, name+"-authorized")
				if app == "monthly-fee" && audience.name == "provider" {
					report.UnrunChecks = append(report.UnrunChecks, name+"-scope-denied")
				}
				continue
			}

			if app == "monthly-fee" && audience.name == "provider" {
				billing := sessions.Billing
				if (billing.ProviderID == "") == (billing.ZonityID == "") {
					return fail("mini-app-inputs", "invalid_inputs", 0)
				}
				key, scope := "provider_id", billing.ProviderID
				query := url.Values{}
				if billing.ZonityID != "" {
					key, scope = "zonity_id", billing.ZonityID
					query.Set("month", time.Now().UTC().Format("2006-01"))
				}
				query.Set(key, scope)
				endpoint += "?" + query.Encode()
				if billing.DeniedScopeID != "" {
					if billing.DeniedScopeID == scope {
						return fail("mini-app-inputs", "invalid_inputs", 0)
					}
					query.Set(key, billing.DeniedScopeID)
					scopeDenied = path + "bills?" + query.Encode()
				}
			}
			authenticated, header, err := audience.session.credentials(audience.client, audience.cookie)
			if err != nil {
				return fail("mini-app-inputs", "invalid_inputs", 0)
			}
			if err := get(authenticated, name+"-authorized", endpoint, header, http.StatusOK, func(body []byte) bool {
				return validMiniAppResponse(app, audience.name, body)
			}); err != nil {
				return err
			}
			if scopeDenied != "" {
				if err := get(authenticated, name+"-scope-denied", scopeDenied, header, http.StatusForbidden, nil); err != nil {
					return err
				}
			} else if app == "monthly-fee" && audience.name == "provider" {
				report.UnrunChecks = append(report.UnrunChecks, name+"-scope-denied")
			}
		}
	}
	if len(report.UnrunChecks) != 0 {
		report.Status = "warning"
	}
	return nil
}

func (s miniAppSession) credentials(probe *Client, name string) (*Client, http.Header, error) {
	target, err := parseAudienceOrigin(s.Origin)
	expected, probeErr := parseAudienceOrigin(probe.origin)
	cookie := http.Cookie{Name: name, Value: s.Session}
	if err != nil || probeErr != nil || target.Scheme != "https" ||
		target.Hostname() != expected.Hostname() || len(s.Session) > 8192 || cookie.Valid() != nil {
		return nil, nil, errors.New("mini-app credentials need a valid session and matching HTTPS origin")
	}
	// When the existing probe goes directly to a plaintext origin behind a
	// TLS-terminating edge, authenticate through the configured HTTPS endpoint.
	client := probe
	if target.String() != probe.origin {
		client, err = New(target.String())
		if err != nil {
			return nil, nil, err
		}
		client.ReadOnly, client.TraceFile = true, ""
		if err := client.ConfigureConnection("", false); err != nil {
			return nil, nil, err
		}
	}
	return client, http.Header{"Cookie": {cookie.String()}}, nil
}

func validMiniAppResponse(app, audience string, body []byte) bool {
	switch app {
	case "water-can":
		var result struct {
			Offering string `json:"offering_slug"`
			Fixture  *bool  `json:"fixture"`
		}
		return json.Unmarshal(body, &result) == nil && result.Offering == app && result.Fixture != nil && !*result.Fixture
	case "monthly-fee":
		var result struct {
			Bills     []json.RawMessage `json:"bills"`
			Due       *int              `json:"due_count"`
			Zonities  []json.RawMessage `json:"zonities"`
			CanRecord bool              `json:"can_record"`
		}
		if json.Unmarshal(body, &result) != nil || result.Bills == nil {
			return false
		}
		if audience == "customer" {
			return result.Due != nil && *result.Due >= 0
		}
		return result.Zonities != nil && result.CanRecord
	}
	return false
}
