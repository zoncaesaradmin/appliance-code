package apiverify

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

// ProductReport contains bounded evidence without response bodies or credentials.
type ProductReport struct {
	ProviderOrigin string   `json:"providerOrigin,omitempty"`
	OperatorOrigin string   `json:"operatorOrigin,omitempty"`
	Status         string   `json:"status"`
	Profile        string   `json:"profile"`
	ContractSHA256 string   `json:"contractSHA256"`
	RuntimeCommit  string   `json:"runtimeCommit"`
	Checks         []Result `json:"checks"`
	FailureCode    string   `json:"failureCode,omitempty"`
	UnrunChecks    []string `json:"unrunChecks,omitempty"`
}

// ConfigureConnection preserves the public hostname while optionally dialing a
// configured LAN IP. Call before requests or concurrent use.
func (c *Client) ConfigureConnection(connectIP string, insecure bool) error {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: insecure}
	if connectIP != "" {
		if net.ParseIP(connectIP) == nil {
			return fmt.Errorf("invalid connect IP")
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(connectIP, port))
		}
	}
	c.http.Transport = recordingTransport{owner: c, base: transport}
	return nil
}

// ProductSmoke owns the mandatory installed checks; callers cannot replace them
// with a freeform list. It accepts existing sessions and performs GETs only.
func (c *Client) ProductSmoke(ctx context.Context, contract []byte, profile, revision, consoleToken, operatorToken string, origins AudienceOrigins) (ProductReport, error) {
	report := ProductReport{Status: "failed", Profile: profile, Checks: []Result{}}
	fail := func(check, code string, status int, err error) (ProductReport, error) {
		report.FailureCode = code
		report.Checks = append(report.Checks, Result{check, status, false})
		return report, err
	}
	if !c.ReadOnly || profile == "" || len(revision) != 40 || !json.Valid(contract) {
		return fail("product-inputs", "invalid_inputs", 0, fmt.Errorf("product smoke requires read-only mode, profile, revision and contract"))
	}
	for _, origin := range []string{origins.ProviderOrigin, origins.OperatorOrigin} {
		if origin != "" {
			if _, err := parseAudienceOrigin(origin); err != nil {
				return fail("product-inputs", "invalid_inputs", 0, err)
			}
		}
	}
	served, err := c.Do(ctx, http.MethodGet, "/api-contract-v1.json", nil, nil)
	if err != nil {
		return fail("public-contract", "request_failed", 0, err)
	}
	localDigest, servedDigest := sha256.Sum256(contract), sha256.Sum256(served.Body)
	media, _, mediaErr := mime.ParseMediaType(served.Headers.Get("Content-Type"))
	if served.Status != 200 {
		return fail("public-contract", "unexpected_status", served.Status, fmt.Errorf("public contract returned HTTP %d; want 200", served.Status))
	}
	if mediaErr != nil || media != "application/json" {
		return fail("public-contract", "unexpected_media_type", served.Status, fmt.Errorf("public contract must be application/json"))
	}
	if localDigest != servedDigest {
		return fail("public-contract", "contract_mismatch", served.Status, fmt.Errorf("served public contract does not match tested contract"))
	}
	report.ContractSHA256 = hex.EncodeToString(localDigest[:])
	report.Checks = append(report.Checks, Result{"public-contract", served.Status, true})
	auth := func(token string) http.Header {
		if token == "" {
			return nil
		}
		return http.Header{"Authorization": []string{"Bearer " + token}}
	}
	versionResponse, err := c.Do(ctx, http.MethodGet, "/version", nil, nil)
	if err != nil {
		return fail("runtime-revision", "request_failed", 0, err)
	}
	var version struct {
		Commit string `json:"commit"`
	}
	versionMedia, _, versionMediaErr := mime.ParseMediaType(versionResponse.Headers.Get("Content-Type"))
	if versionResponse.Status != 200 || versionMediaErr != nil || versionMedia != "application/json" || json.Unmarshal(versionResponse.Body, &version) != nil || len(version.Commit) < 7 || len(version.Commit) > 40 || !strings.HasPrefix(revision, version.Commit) {
		return fail("runtime-revision", "revision_mismatch", versionResponse.Status, fmt.Errorf("runtime commit does not match tested source revision"))
	}
	if _, err := hex.DecodeString(version.Commit + strings.Repeat("0", len(version.Commit)%2)); err != nil {
		return fail("runtime-revision", "revision_mismatch", versionResponse.Status, fmt.Errorf("invalid runtime commit"))
	}
	report.RuntimeCommit = version.Commit
	report.Checks = append(report.Checks, Result{"runtime-revision", versionResponse.Status, true})
	response, err := c.Do(ctx, http.MethodGet, "/api/v1/capabilities", auth(consoleToken), nil)
	if err != nil {
		return fail("installed-capabilities", "request_failed", 0, err)
	}
	var capabilities struct {
		Profile      string   `json:"profile"`
		Capabilities []string `json:"capabilities"`
	}
	capMedia, _, capMediaErr := mime.ParseMediaType(response.Headers.Get("Content-Type"))
	if response.Status != 200 || capMediaErr != nil || capMedia != "application/json" || json.Unmarshal(response.Body, &capabilities) != nil || capabilities.Profile != profile || len(capabilities.Capabilities) == 0 {
		return fail("installed-capabilities", "invalid_response", response.Status, fmt.Errorf("installed capability/profile response is invalid"))
	}
	report.Checks = append(report.Checks, Result{"installed-capabilities", response.Status, true})
	enabled := map[string]bool{}
	for _, capability := range capabilities.Capabilities {
		enabled[capability] = true
	}
	if !enabled["base"] {
		return fail("installed-base-capability", "missing_capability", response.Status, fmt.Errorf("installed capability response omits required base capability"))
	}
	operatorClient := c
	if enabled["provider-management"] {
		metadata, err := c.Do(ctx, http.MethodGet, "/host-metadata.js", nil, nil)
		if err != nil {
			return fail("installed-workspace-hosts", "request_failed", 0, err)
		}
		if metadata.Status != http.StatusOK {
			return fail("installed-workspace-hosts", "unexpected_status", metadata.Status, fmt.Errorf("installed workspace metadata unavailable"))
		}
		media, _, mediaErr := mime.ParseMediaType(metadata.Headers.Get("Content-Type"))
		if mediaErr != nil || (media != "application/javascript" && media != "text/javascript") {
			return fail("installed-workspace-hosts", "unexpected_media_type", metadata.Status, fmt.Errorf("workspace metadata must be JavaScript"))
		}
		providerClient, operator, err := c.workspaceClients(metadata.Body, origins)
		if err != nil {
			return fail("installed-workspace-hosts", "invalid_response", metadata.Status, err)
		}
		operatorClient = operator.Client
		report.ProviderOrigin, report.OperatorOrigin = providerClient.origin, operator.origin
		report.Checks = append(report.Checks, Result{"installed-workspace-hosts", metadata.Status, true})
		for _, entry := range []struct {
			name, audience string
			client         *workspaceClient
		}{{"provider-login", "provider", providerClient}, {"operator-login", "operator", operator}} {
			response, err := entry.client.Do(ctx, http.MethodGet, entry.client.loginPath, nil, nil)
			if err != nil {
				return fail(entry.name, "request_failed", 0, err)
			}
			if response.Status != http.StatusOK {
				return fail(entry.name, "unexpected_status", response.Status, fmt.Errorf("workspace login unavailable"))
			}
			media, _, mediaErr := mime.ParseMediaType(response.Headers.Get("Content-Type"))
			body := strings.ToLower(string(response.Body))
			if mediaErr != nil || media != "text/html" || !strings.Contains(body, "<html") || !strings.Contains(body, "/host-metadata.js") ||
				(entry.audience == "provider" && !strings.Contains(body, "/provider-manifest.webmanifest")) ||
				(entry.audience == "operator" && !strings.Contains(body, "/manifest.webmanifest")) {
				return fail(entry.name, "invalid_response", response.Status, fmt.Errorf("workspace login document is invalid"))
			}
			report.Checks = append(report.Checks, Result{entry.name, response.Status, true})
		}
		providerResponse, err := providerClient.Do(ctx, http.MethodGet, "/api/provider/v1/provider/me", nil, nil)
		if err != nil {
			return fail("provider-auth-required", "request_failed", 0, err)
		}
		if providerResponse.Status != http.StatusUnauthorized {
			return fail("provider-auth-required", "unexpected_status", providerResponse.Status, fmt.Errorf("provider audience must expose a protected API"))
		}
		report.Checks = append(report.Checks, Result{"provider-auth-required", providerResponse.Status, true})
	}
	var checks []Check
	if consoleToken != "" {
		checks = append(checks, Check{Name: "console-session", Path: "/api/v1/auth/session", Status: 200, Headers: auth(consoleToken)})
	} else {
		report.UnrunChecks = append(report.UnrunChecks, "console-session")
	}
	// ProductSmoke runs against the configured application origin. Provider
	// APIs are protected by the provider audience, but their API paths may be
	// rejected at either ingress (404) or authentication (401) before a
	// provider session is present. Both responses prove that an anonymous
	// application-origin request cannot read provider data. Provider-host
	// authentication is a separate origin concern.
	commerceStatus := 404
	if enabled["commerce"] {
		commerceStatus = 401
	}
	acceptedStatuses := map[string][]int{
		"provider-route-isolated": {http.StatusNotFound, http.StatusUnauthorized},
		"commerce-auth-required":  {commerceStatus},
	}
	checks = append(checks, Check{Name: "provider-route-isolated", Path: "/api/provider/v1/provider/me", Status: http.StatusNotFound},
		Check{Name: "commerce-auth-required", Path: "/api/offering/v1/offerings", Status: commerceStatus})
	if enabled["provider-management"] {
		if operatorToken == "" {
			report.UnrunChecks = append(report.UnrunChecks, "operator-providers", "operator-offerings", "operator-overview")
		} else {
			checks = append(checks, Check{Name: "operator-providers", Path: "/api/v1/operator/providers", Status: 200, Headers: auth(operatorToken)},
				Check{Name: "operator-offerings", Path: "/api/v1/operator/offerings", Status: 200, Headers: auth(operatorToken)},
				Check{Name: "operator-overview", Path: "/api/v1/operator/overview", Status: 200, Headers: auth(operatorToken)})
		}
		if consoleToken == "" {
			report.UnrunChecks = append(report.UnrunChecks, "console-cannot-act-as-operator")
		} else {
			checks = append(checks, Check{Name: "console-cannot-act-as-operator", Path: "/api/v1/operator/providers", Status: 403, Headers: auth(consoleToken)})
		}
	}
	for _, check := range checks {
		checkClient := c
		if check.Name == "operator-providers" || check.Name == "operator-offerings" || check.Name == "operator-overview" || check.Name == "console-cannot-act-as-operator" {
			checkClient = operatorClient
		}
		response, err := checkClient.Do(ctx, http.MethodGet, check.Path, check.Headers, nil)
		if err != nil {
			return fail(check.Name, "request_failed", 0, err)
		}
		statuses := []int{check.Status}
		if accepted, exists := acceptedStatuses[check.Name]; exists {
			statuses = accepted
		}
		statusAccepted := false
		for _, status := range statuses {
			if response.Status == status {
				statusAccepted = true
				break
			}
		}
		ok := statusAccepted
		if check.Status == http.StatusOK {
			media, _, mediaErr := mime.ParseMediaType(response.Headers.Get("Content-Type"))
			ok = ok && mediaErr == nil && media == "application/json"
			switch check.Name {
			case "console-session":
				var session struct {
					Username string `json:"username"`
				}
				ok = ok && json.Unmarshal(response.Body, &session) == nil && session.Username != ""
			case "operator-providers":
				var providers struct {
					Providers []json.RawMessage `json:"providers"`
				}
				ok = ok && json.Unmarshal(response.Body, &providers) == nil && providers.Providers != nil
			case "operator-overview":
				var overview struct {
					Pending   *int64            `json:"pending_request_count"`
					Enabled   *int64            `json:"enabled_offering_count"`
					Providers *int64            `json:"provider_count"`
					Available *bool             `json:"provider_statistics_available"`
					Recent    []json.RawMessage `json:"recent_pending_requests"`
				}
				ok = ok && json.Unmarshal(response.Body, &overview) == nil &&
					overview.Pending != nil && *overview.Pending >= 0 && overview.Enabled != nil && *overview.Enabled >= 0 &&
					overview.Available != nil && overview.Recent != nil && len(overview.Recent) <= 5 && int64(len(overview.Recent)) <= *overview.Pending
				if ok {
					ok = (*overview.Available && overview.Providers != nil && *overview.Providers >= 0) || (!*overview.Available && overview.Providers == nil)
				}
			case "operator-offerings":
				var catalog struct {
					Offerings []json.RawMessage `json:"offerings"`
				}
				ok = ok && json.Unmarshal(response.Body, &catalog) == nil && catalog.Offerings != nil
			}
		}
		if !ok {
			code := "invalid_response"
			if !statusAccepted {
				code = "unexpected_status"
			}
			return fail(check.Name, code, response.Status, fmt.Errorf("product check %s: unexpected response", check.Name))
		}
		report.Checks = append(report.Checks, Result{check.Name, response.Status, true})
	}
	report.Status = "passed"
	if len(report.UnrunChecks) != 0 {
		report.Status = "warning"
	}
	return report, nil
}
