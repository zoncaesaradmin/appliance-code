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
	Status         string   `json:"status"`
	Profile        string   `json:"profile"`
	ContractSHA256 string   `json:"contractSHA256"`
	RuntimeCommit  string   `json:"runtimeCommit"`
	Checks         []Result `json:"checks"`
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
func (c *Client) ProductSmoke(ctx context.Context, contract []byte, profile, revision, consoleToken, operatorToken string) (ProductReport, error) {
	report := ProductReport{Status: "failed", Profile: profile, Checks: []Result{}}
	if !c.ReadOnly || consoleToken == "" || profile == "" || len(revision) != 40 || !json.Valid(contract) {
		return report, fmt.Errorf("product smoke requires read-only mode, console credentials, profile and contract")
	}
	served, err := c.Do(ctx, http.MethodGet, "/api-contract-v1.json", nil, nil)
	if err != nil {
		return report, err
	}
	localDigest, servedDigest := sha256.Sum256(contract), sha256.Sum256(served.Body)
	media, _, mediaErr := mime.ParseMediaType(served.Headers.Get("Content-Type"))
	if served.Status != 200 || mediaErr != nil || media != "application/json" || localDigest != servedDigest {
		return report, fmt.Errorf("served public contract does not match tested contract")
	}
	report.ContractSHA256 = hex.EncodeToString(localDigest[:])
	report.Checks = append(report.Checks, Result{"public-contract", served.Status, true})
	auth := func(token string) http.Header { return http.Header{"Authorization": []string{"Bearer " + token}} }
	versionResponse, err := c.Do(ctx, http.MethodGet, "/version", nil, nil)
	if err != nil {
		return report, err
	}
	var version struct {
		Commit string `json:"commit"`
	}
	versionMedia, _, versionMediaErr := mime.ParseMediaType(versionResponse.Headers.Get("Content-Type"))
	if versionResponse.Status != 200 || versionMediaErr != nil || versionMedia != "application/json" || json.Unmarshal(versionResponse.Body, &version) != nil || len(version.Commit) < 7 || len(version.Commit) > 40 || !strings.HasPrefix(revision, version.Commit) {
		return report, fmt.Errorf("runtime commit does not match tested source revision")
	}
	if _, err := hex.DecodeString(version.Commit + strings.Repeat("0", len(version.Commit)%2)); err != nil {
		return report, fmt.Errorf("invalid runtime commit")
	}
	report.RuntimeCommit = version.Commit
	report.Checks = append(report.Checks, Result{"runtime-revision", versionResponse.Status, true})
	response, err := c.Do(ctx, http.MethodGet, "/api/v1/capabilities", auth(consoleToken), nil)
	if err != nil {
		return report, err
	}
	var capabilities struct {
		Profile      string   `json:"profile"`
		Capabilities []string `json:"capabilities"`
	}
	capMedia, _, capMediaErr := mime.ParseMediaType(response.Headers.Get("Content-Type"))
	if response.Status != 200 || capMediaErr != nil || capMedia != "application/json" || json.Unmarshal(response.Body, &capabilities) != nil || capabilities.Profile != profile || len(capabilities.Capabilities) == 0 {
		return report, fmt.Errorf("installed capability/profile response is invalid")
	}
	report.Checks = append(report.Checks, Result{"installed-capabilities", response.Status, true})
	enabled := map[string]bool{}
	for _, capability := range capabilities.Capabilities {
		enabled[capability] = true
	}
	if !enabled["base"] {
		return report, fmt.Errorf("installed capability response omits required base capability")
	}
	checks := []Check{{Name: "console-session", Path: "/api/v1/auth/session", Status: 200, Headers: auth(consoleToken)}}
	providerStatus, commerceStatus := 404, 404
	if enabled["provider-management"] {
		providerStatus = 401
	}
	if enabled["commerce"] {
		commerceStatus = 401
	}
	checks = append(checks, Check{Name: "provider-audience-required", Path: "/api/provider/v1/provider/me", Status: providerStatus},
		Check{Name: "commerce-auth-required", Path: "/api/offering/v1/offerings", Status: commerceStatus})
	if enabled["provider-management"] {
		if operatorToken == "" {
			return report, fmt.Errorf("enabled provider management requires operator credentials")
		}
		checks = append(checks, Check{Name: "operator-providers", Path: "/api/v1/operator/providers", Status: 200, Headers: auth(operatorToken)},
			Check{Name: "console-cannot-act-as-operator", Path: "/api/v1/operator/providers", Status: 403, Headers: auth(consoleToken)})
		checks = append(checks, Check{Name: "operator-offerings", Path: "/api/v1/operator/offerings", Status: 200, Headers: auth(operatorToken)})
	}
	for _, check := range checks {
		response, err := c.Do(ctx, http.MethodGet, check.Path, check.Headers, nil)
		if err != nil {
			return report, err
		}
		ok := response.Status == check.Status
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
			case "operator-offerings":
				var catalog struct {
					Offerings []json.RawMessage `json:"offerings"`
				}
				ok = ok && json.Unmarshal(response.Body, &catalog) == nil && catalog.Offerings != nil
			}
		}
		report.Checks = append(report.Checks, Result{check.Name, response.Status, ok})
		if !ok {
			return report, fmt.Errorf("product check %s: unexpected response", check.Name)
		}
	}
	report.Status = "passed"
	return report, nil
}
