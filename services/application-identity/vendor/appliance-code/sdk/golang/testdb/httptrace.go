package testdb

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// TraceHTTP executes a real owner handler and optionally appends its actual
// exchange to API_CONTRACT_TRACE_FILE. Use isolated fixture data only. External
// HTTP client scenarios have their own recorder in e2etests/apiverify.
func TraceHTTP(t *testing.T, handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	path := os.Getenv("API_CONTRACT_TRACE_FILE")
	var requestBody []byte
	if path != "" && r.Body != nil {
		var err error
		requestBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Body.Close(); err != nil {
			t.Fatal(err)
		}
		r.Body = io.NopCloser(bytes.NewReader(requestBody))
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	RecordHTTP(t, r, requestBody, w.Code, w.Header(), w.Body.Bytes())
	return w
}

// RecordHTTP retains a sanitized exchange already executed over HTTP. It does
// not make a second request or replace assertions in the calling test.
func RecordHTTP(t *testing.T, r *http.Request, requestBody []byte, status int, responseHeaders http.Header, responseBody []byte) {
	t.Helper()
	path := os.Getenv("API_CONTRACT_TRACE_FILE")
	if path == "" {
		return
	}
	header := func(h http.Header) http.Header {
		out := make(http.Header)
		for _, key := range []string{"Content-Type", "Origin", "Allow", "X-Request-ID", "Idempotency-Key"} {
			if values, ok := h[http.CanonicalHeaderKey(key)]; ok {
				out[key] = append([]string{}, values...)
			}
		}
		return out
	}
	body := func(data []byte) any {
		if len(data) == 0 {
			return nil
		}
		var value any
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.UseNumber()
		if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF {
			return "[non-JSON body omitted]"
		}
		var redact func(any)
		redact = func(value any) {
			switch v := value.(type) {
			case map[string]any:
				for key, item := range v {
					name := strings.ToLower(key)
					text, isText := item.(string)
					if isText && (strings.Contains(name, "password") || strings.Contains(name, "token") || strings.Contains(name, "secret")) {
						v[key] = strings.Repeat("x", len(text))
					} else if isText && name == "code" && len(text) == 6 && strings.Trim(text, "0123456789") == "" {
						v[key] = "000000"
					} else {
						redact(item)
					}
				}
			case []any:
				for _, item := range v {
					redact(item)
				}
			}
		}
		redact(value)
		return value
	}
	exchange := struct {
		Method          string      `json:"method"`
		Path            string      `json:"path"`
		Status          int         `json:"status"`
		RequestHeaders  http.Header `json:"requestHeaders"`
		RequestBody     any         `json:"requestBody"`
		ResponseHeaders http.Header `json:"responseHeaders"`
		ResponseBody    any         `json:"responseBody"`
	}{r.Method, r.URL.RequestURI(), status, header(r.Header), body(requestBody), header(responseHeaders), body(responseBody)}
	data, err := json.Marshal(exchange)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.Write(append(data, '\n'))
	closeErr := f.Close()
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
}
