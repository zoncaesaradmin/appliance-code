package apiverify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// AudienceOrigins contains explicit install-time overrides. Empty values use
// the installed UI bootstrap policy; this client never derives audience labels.
type AudienceOrigins struct {
	ProviderOrigin string
	OperatorOrigin string
}

func parseAudienceOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil ||
		u.Opaque != "" || u.ForceQuery || strings.ContainsAny(raw, "?#") || (u.Path != "" && u.Path != "/") || strings.HasSuffix(u.Host, ":") {
		return nil, fmt.Errorf("workspace origin must be an HTTP(S) origin without credentials, path, query or fragment")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("workspace origin port is invalid")
		}
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !validWorkspaceHost(host) {
		return nil, fmt.Errorf("workspace origin host is invalid")
	}
	u.Path, u.RawPath = "", ""
	if u.Port() != "" {
		u.Host = net.JoinHostPort(host, u.Port())
	} else if strings.Contains(host, ":") {
		u.Host = "[" + host + "]"
	} else {
		u.Host = host
	}
	return u, nil
}

var workspaceDNSLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func validWorkspaceHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if host == "" || len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !workspaceDNSLabel.MatchString(label) {
			return false
		}
	}
	return true
}

type workspaceClient struct {
	*Client
	loginPath string
}

func (c *Client) workspaceClients(body []byte, input AudienceOrigins) (*workspaceClient, *workspaceClient, error) {
	const prefix = "window.ZON_WORKSPACE_HOSTS="
	if !bytes.HasPrefix(body, []byte(prefix)) {
		return nil, nil, fmt.Errorf("workspace bootstrap policy is missing")
	}
	var hosts map[string]*string
	decoder := json.NewDecoder(bytes.NewReader(body[len(prefix):]))
	if err := decoder.Decode(&hosts); err != nil || hosts == nil || !bytes.HasPrefix(bytes.TrimSpace(body[len(prefix)+int(decoder.InputOffset()):]), []byte(";")) {
		return nil, nil, fmt.Errorf("workspace bootstrap policy is invalid")
	}
	base, err := parseAudienceOrigin(c.origin)
	if err != nil {
		return nil, nil, err
	}
	resolve := func(name, explicit string) (*workspaceClient, error) {
		rawHost, present := hosts[name]
		if !present || rawHost == nil {
			return nil, fmt.Errorf("installed workspace host is missing or invalid")
		}
		host := *rawHost
		if host != "" && !validWorkspaceHost(host) {
			return nil, fmt.Errorf("installed workspace host is missing or invalid")
		}
		rootHost := host
		if host == "" {
			host = base.Hostname()
		}
		origin := *base
		if explicit != "" {
			configured, err := parseAudienceOrigin(explicit)
			if err != nil || (rootHost != "" && configured.Hostname() != rootHost) {
				return nil, fmt.Errorf("configured workspace origin disagrees with installed bootstrap policy")
			}
			origin = *configured
		} else if base.Port() != "" {
			origin.Host = net.JoinHostPort(host, base.Port())
		} else if strings.Contains(host, ":") {
			origin.Host = "[" + host + "]"
		} else {
			origin.Host = host
		}
		client, err := c.clientAt(origin.String())
		if err != nil {
			return nil, err
		}
		loginPath := "/"
		if rootHost == "" {
			loginPath = "/" + name + "/login"
		}
		return &workspaceClient{Client: client, loginPath: loginPath}, nil
	}
	provider, err := resolve("provider", input.ProviderOrigin)
	if err != nil {
		return nil, nil, err
	}
	operator, err := resolve("operator", input.OperatorOrigin)
	if err != nil {
		return nil, nil, err
	}
	return provider, operator, nil
}

func (c *Client) clientAt(origin string) (*Client, error) {
	client, err := New(origin)
	if err != nil {
		return nil, err
	}
	// Keep the IP/TLS transport and bind the recorder to the new origin.
	transport, ok := c.http.Transport.(recordingTransport)
	if !ok {
		return nil, fmt.Errorf("workspace client requires the configured product transport")
	}
	client.ReadOnly, client.TraceFile = c.ReadOnly, c.TraceFile
	client.http.Transport = recordingTransport{owner: client, base: transport.base}
	return client, nil
}
