package identity

import (
	"errors"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
)

var applicationSlugPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// applicationTarget validates only the fixed audience/application namespace.
// Unknown compiled applications are left to the runtime's 404, not a catalog
// lookup, dynamic route registration, permission grant or commerce admission.
func applicationTarget(uri *url.URL, audience string) (bool, error) {
	root := "/api/" + audience + "/v1/applications"
	if uri.Path != root && !strings.HasPrefix(uri.Path, root+"/") {
		return false, nil
	}
	escaped := strings.ToLower(uri.EscapedPath())
	if strings.ContainsAny(uri.Path, "\\\x00\r\n%") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") || path.Clean(uri.Path) != strings.TrimSuffix(uri.Path, "/") {
		return true, errors.New("invalid application target")
	}
	tail := strings.TrimPrefix(uri.Path, root+"/")
	slug, _, hasSlash := strings.Cut(tail, "/")
	if !hasSlash || len(slug) < 2 || len(slug) > 64 || !applicationSlugPattern.MatchString(slug) {
		return true, errors.New("invalid application slug or prefix")
	}
	return true, nil
}

func applicationMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
