package servicehealth

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
)

// Problem is the shared JSON API error boundary. Details are safe descriptions,
// never raw database or dependency errors.
type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail,omitempty"`
	Instance  string `json:"instance,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// WriteProblem follows the control-plane Problem convention. It also works for
// private handlers that do not run under ObserveRequests.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, title, detail string) {
	id := RequestID(r.Context())
	if id == "" {
		id = r.Header.Get("X-Request-ID")
		if !requestIDPattern.MatchString(id) {
			id = rand.Text()
		}
	}
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{Type: "https://appliance.local/problems/" + code,
		Title: title, Status: status, Code: code, Detail: detail, Instance: r.URL.Path, RequestID: id})
}

// WriteHTTPProblem supplies stable generic codes for transport rejections.
// Domain conflicts should call WriteProblem with their own stable code.
func WriteHTTPProblem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	code := "internal_error"
	switch status {
	case http.StatusBadRequest:
		code = "validation_error"
	case http.StatusUnauthorized:
		code = "unauthorized"
	case http.StatusForbidden:
		code = "forbidden"
	case http.StatusNotFound:
		code = "not_found"
	case http.StatusMethodNotAllowed:
		code = "method_not_allowed"
	case http.StatusConflict:
		code = "conflict"
	case http.StatusRequestEntityTooLarge:
		code = "request_too_large"
	case http.StatusUnsupportedMediaType:
		code = "unsupported_media_type"
	case http.StatusTooManyRequests:
		code = "rate_limited"
	case http.StatusBadGateway:
		code = "upstream_error"
	case http.StatusServiceUnavailable:
		code = "service_unavailable"
	}
	WriteProblem(w, r, status, code, http.StatusText(status), detail)
}
