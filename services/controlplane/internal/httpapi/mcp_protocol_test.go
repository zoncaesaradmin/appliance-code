package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// MCP retains its native JSON-RPC contract rather than being recorded as an
// ordinary REST operation. This runs the actual handler over the test TCP server.
func TestMCPProtocolLifecycle(t *testing.T) {
	ts := newTestServer(t)
	ts.bootstrapAdmin(t, "admin", testPassword)
	token := ts.login(t, "admin", testPassword)
	call := func(method, session string, payload any, want int) (http.Header, []byte) {
		t.Helper()
		var body []byte
		var err error
		if payload != nil {
			body, err = json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
		}
		r, err := http.NewRequestWithContext(t.Context(), method, ts.URL+"/mcp", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		if session != "" {
			r.Header.Set("Mcp-Session-Id", session)
		}
		res, err := ts.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s /mcp status=%d want=%d body=%s", method, res.StatusCode, want, data)
		}
		return res.Header, data
	}
	headers, data := call("POST", "", map[string]any{"jsonrpc": "2.0", "id": "init", "method": "initialize", "params": map[string]any{"protocolVersion": "2025-03-26", "clientInfo": map[string]string{"name": "owner-test", "version": "1"}}}, 200)
	session := headers.Get("Mcp-Session-Id")
	if session == "" {
		t.Fatal("initialize omitted session")
	}
	var initialized struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &initialized); err != nil || initialized.Result.ProtocolVersion == "" {
		t.Fatal("invalid initialization response", err)
	}
	for _, method := range []string{"ping", "tools/list"} {
		_, data := call("POST", session, map[string]any{"jsonrpc": "2.0", "id": method, "method": method}, 200)
		var response map[string]json.RawMessage
		if err := json.Unmarshal(data, &response); err != nil {
			t.Fatal(err)
		}
		if _, ok := response["result"]; !ok {
			t.Fatalf("%s response has no result", method)
		}
		if method == "tools/list" {
			var result struct {
				Tools []json.RawMessage `json:"tools"`
			}
			if err := json.Unmarshal(response["result"], &result); err != nil || result.Tools == nil {
				t.Fatal("tools/list omitted array", err)
			}
		}
	}
	call("DELETE", session, nil, 204)
	call("POST", session, map[string]any{"jsonrpc": "2.0", "id": "replay", "method": "ping"}, 400)
}
