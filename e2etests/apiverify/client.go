// Package apiverify provides external HTTP checks shared by local tests and
// installed-appliance verification. It has no product-internal dependencies.
package apiverify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const maxBody = 2 << 20

type Client struct {
	origin   string
	http     *http.Client
	ReadOnly bool
	// TraceFile defaults to API_CONTRACT_TRACE_FILE. Use one file per process.
	TraceFile string
	mu        sync.Mutex
}

func New(origin string) (*Client, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("API origin must be an HTTP(S) origin")
	}
	c := &Client{origin: strings.TrimRight(origin, "/"), TraceFile: os.Getenv("API_CONTRACT_TRACE_FILE")}
	c.http = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: recordingTransport{owner: c}}
	return c, nil
}

// HTTPClient lets existing typed SDKs use the same bounded, redirect-denying,
// origin-bound recorder. Configure ReadOnly and TraceFile before concurrent use.
func (c *Client) HTTPClient() *http.Client { return c.http }

type recordingTransport struct {
	owner *Client
	base  http.RoundTripper
}

func (t recordingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c := t.owner
	if r.URL.Scheme+"://"+r.URL.Host != c.origin || r.URL.User != nil {
		return nil, fmt.Errorf("API client origin mismatch")
	}
	if c.ReadOnly && r.Method != http.MethodGet {
		return nil, fmt.Errorf("read-only client permits GET only")
	}
	var requestBody []byte
	if r.Body != nil {
		var err error
		requestBody, err = io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		_ = r.Body.Close()
		if err != nil || len(requestBody) > maxBody {
			return nil, fmt.Errorf("API request body unreadable or too large")
		}
		r.Body = io.NopCloser(bytes.NewReader(requestBody))
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	response, err := base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	_ = response.Body.Close()
	if err != nil || len(data) > maxBody {
		return nil, fmt.Errorf("API response unreadable or too large")
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	if c.TraceFile != "" {
		x := Exchange{r.Method, r.URL.RequestURI(), response.StatusCode, redactHeaders(r.Header), redactBody(requestBody), redactHeaders(response.Header), redactBody(data)}
		if err := c.record(x); err != nil {
			_ = response.Body.Close()
			return nil, err
		}
	}
	return response, nil
}

func (c *Client) record(x Exchange) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, e := os.OpenFile(c.TraceFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		e = json.NewEncoder(f).Encode(x)
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
	}
	if e != nil {
		return fmt.Errorf("write API contract trace")
	}
	return nil
}

type Exchange struct {
	Method          string      `json:"method"`
	Path            string      `json:"path"`
	Status          int         `json:"status"`
	RequestHeaders  http.Header `json:"requestHeaders"`
	RequestBody     any         `json:"requestBody"`
	ResponseHeaders http.Header `json:"responseHeaders"`
	ResponseBody    any         `json:"responseBody"`
}

type Response struct {
	Status  int
	Headers http.Header
	Body    []byte
}

// Do records the actual wire response, without putting credentials or raw error
// bodies into returned errors. Paths are always relative to the configured origin.
func (c *Client) Do(ctx context.Context, method, path string, headers http.Header, body any) (Response, error) {
	if c.ReadOnly && method != http.MethodGet {
		return Response{}, fmt.Errorf("read-only client permits GET only")
	}
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || u.IsAbs() || u.Host != "" || u.Fragment != "" {
		return Response{}, fmt.Errorf("invalid API path")
	}
	var payload []byte
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return Response{}, err
		}
	}
	r, err := http.NewRequestWithContext(ctx, method, c.origin+path, bytes.NewReader(payload))
	if err != nil {
		return Response{}, fmt.Errorf("create API request")
	}
	r.Header = headers.Clone()
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(r)
	if err != nil {
		return Response{}, fmt.Errorf("%s %s: transport failed", method, u.Path)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(data) > maxBody {
		return Response{}, fmt.Errorf("%s %s: response unreadable or too large", method, u.Path)
	}
	got := Response{res.StatusCode, res.Header.Clone(), data}
	return got, nil
}

func redactHeaders(h http.Header) http.Header {
	out := h.Clone()
	for k := range out {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "internal-auth") || strings.Contains(lower, "secret") || strings.Contains(lower, "cookie") || strings.Contains(lower, "key") || strings.Contains(lower, "token") {
			out[k] = []string{"[redacted]"}
		}
	}
	return out
}

func redactBody(data []byte) any {
	if len(data) == 0 {
		return nil
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF {
		return "[non-JSON body omitted]"
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				lower := strings.ToLower(k)
				text, isText := item.(string)
				if isText && (strings.Contains(lower, "password") || strings.Contains(lower, "token") || strings.Contains(lower, "secret")) {
					x[k] = strings.Repeat("x", len(text))
				} else if isText && lower == "code" && len(text) == 6 && strings.Trim(text, "0123456789") == "" {
					x[k] = "000000"
				} else {
					walk(item)
				}
			}
		case []any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(value)
	return value
}

// Check describes one predeclared read. Disabled capabilities must supply their
// expected denial status explicitly; a failed read is never silently skipped.
type Check struct {
	Name    string      `json:"name"`
	Path    string      `json:"path"`
	Status  int         `json:"status"`
	Headers http.Header `json:"-"`
}
type Result struct {
	Name   string `json:"name"`
	Status int    `json:"status"`
	OK     bool   `json:"ok"`
}

// Smoke performs GETs only: no login, OTP, refresh, bootstrap or stateful probes.
// The caller supplies existing session credentials through Headers.
func (c *Client) Smoke(ctx context.Context, checks []Check) ([]Result, error) {
	if !c.ReadOnly {
		return nil, fmt.Errorf("smoke requires read-only client")
	}
	if len(checks) == 0 {
		return nil, fmt.Errorf("smoke requires explicit checks")
	}
	results := make([]Result, 0, len(checks))
	for _, check := range checks {
		if check.Name == "" || check.Status < 200 || check.Status > 599 {
			return results, fmt.Errorf("invalid smoke expectation")
		}
		response, err := c.Do(ctx, http.MethodGet, check.Path, check.Headers, nil)
		if err != nil {
			return results, err
		}
		ok := response.Status == check.Status
		if check.Status == 200 {
			media, _, e := mime.ParseMediaType(response.Headers.Get("Content-Type"))
			ok = ok && e == nil && media == "application/json" && json.Valid(response.Body)
		}
		results = append(results, Result{check.Name, response.Status, ok})
		if !ok {
			return results, fmt.Errorf("smoke %s: unexpected status or JSON response", check.Name)
		}
	}
	return results, nil
}
