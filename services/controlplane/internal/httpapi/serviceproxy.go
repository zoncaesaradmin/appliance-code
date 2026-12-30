package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/zoncaesaradmin/platformkit/ctxutil"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/authz"
	"appliance-code/services/controlplane/internal/forwardauth"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/serviceregistry"
	"appliance-code/services/controlplane/internal/storage"
)

type ServiceProxyRoute struct {
	Method       string
	ExternalPath string
	UpstreamPath string
	StripPrefix  string
	Permission   string
}

type ServiceProxyRegistration struct {
	Name          string
	Capability    appliance.Capability
	BaseURL       string
	Routes        []ServiceProxyRoute
	InternalToken string
	NodeTargets   map[string]string
}

func RegistrationsFromRegistry(registry serviceregistry.Registry) []ServiceProxyRegistration {
	registrations := make([]ServiceProxyRegistration, 0, len(registry.Services))
	for _, service := range registry.Services {
		registration := ServiceProxyRegistration{
			Name:       strings.TrimSpace(service.Name),
			Capability: service.Capability,
			BaseURL:    strings.TrimSpace(service.BaseURL),
			Routes:     make([]ServiceProxyRoute, 0, len(service.Routes)),
		}
		for _, route := range service.Routes {
			registration.Routes = append(registration.Routes, ServiceProxyRoute{
				Method:       strings.ToUpper(strings.TrimSpace(route.Method)),
				ExternalPath: strings.TrimSpace(route.ExternalPath),
				UpstreamPath: strings.TrimSpace(route.UpstreamPath),
				StripPrefix:  strings.TrimSpace(route.StripPrefix),
				Permission:   strings.TrimSpace(route.Permission),
			})
		}
		registrations = append(registrations, registration)
	}
	return registrations
}

func proxiedServiceRoutes(registrations []ServiceProxyRegistration) []publicRoute {
	var routes []publicRoute
	for _, registration := range registrations {
		reg := registration
		for _, route := range reg.Routes {
			rt := route
			routes = append(routes, publicRoute{
				capability: reg.Capability,
				moduleName: reg.Name,
				pattern:    proxyPattern(rt),
				build: func(deps Deps, w wrappers) (http.Handler, error) {
					handler, err := newServiceProxyHandler(deps.Logger, deps.Audit, reg, rt)
					if err != nil {
						return nil, err
					}
					return w.authenticatedOnly(func(wr http.ResponseWriter, r *http.Request) {
						handler.ServeHTTP(wr, r)
					}), nil
				},
			})
		}
	}
	return routes
}

func proxyPattern(route ServiceProxyRoute) string {
	method := strings.ToUpper(strings.TrimSpace(route.Method))
	path := strings.TrimSpace(route.ExternalPath)
	if method == "" || method == "ANY" || method == "*" {
		return path
	}
	return method + " " + path
}

func newServiceProxyHandler(logger logging.Logger, recorder *audit.Recorder, registration ServiceProxyRegistration, route ServiceProxyRoute) (http.Handler, error) {
	target, err := url.Parse(strings.TrimSpace(registration.BaseURL))
	if err != nil {
		return nil, fmt.Errorf("parse proxied service %q base URL: %w", registration.Name, err)
	}
	if target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("proxied service %q base URL must be absolute", registration.Name)
	}

	targets := make(map[string]*url.URL, len(registration.NodeTargets))
	for node, raw := range registration.NodeTargets {
		parsed, err := url.Parse(raw)
		if err != nil || node == "" || parsed.Scheme != "http" || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("invalid host agent target for node %q", node)
		}
		targets[node] = parsed
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			selected := target
			if node := pr.In.URL.Query().Get("node"); targets[node] != nil {
				selected = targets[node]
				query := pr.Out.URL.Query()
				query.Del("node")
				pr.Out.URL.RawQuery = query.Encode()
			}
			pr.SetURL(selected)
			if route.StripPrefix != "" {
				pr.Out.URL.Path = stripProxyPrefix(pr.In.URL.Path, route.StripPrefix)
				pr.Out.URL.RawPath = ""
			} else {
				pr.Out.URL.Path, pr.Out.URL.RawPath = expandProxyPath(route.UpstreamPath, pr.In)
			}
			pr.Out.Host = selected.Host
			if registration.InternalToken != "" {
				pr.Out.Header.Set("X-Appliance-Internal-Auth", registration.InternalToken)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			logger.WithContext(r.Context()).Warnw("proxied service call failed",
				"service", registration.Name,
				"method", r.Method,
				"path", r.URL.Path,
				"error", err,
			)
			WriteProblem(w, r, http.StatusBadGateway, "upstream_unavailable", "The upstream service is unavailable", "")
		},
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Authentication required", "")
			return
		}
		if !authz.HasPermission(principal.Permissions, route.Permission) {
			WriteProblem(w, r, http.StatusForbidden, "forbidden", "Insufficient permissions", "")
			return
		}
		audience := forwardauth.AudienceFor(r.Host, r.URL.RequestURI())
		if audience == "operator" && !principal.OperatorMember {
			WriteProblem(w, r, http.StatusForbidden, "forbidden", "Operator account membership required", "")
			return
		}
		// Operator account is selected by the authenticated console user. Do not
		// forward a browser-supplied scope header to an operator-account-owned upstream.
		r.Header.Del("X-Appliance-Operator-Account-ID")
		r.Header.Set("X-Appliance-Operator-Account-ID", principal.OperatorAccountID)

		r.Header.Del(forwardauth.HeaderPrincipalID)
		r.Header.Del(forwardauth.HeaderOperatorAccountID)
		r.Header.Del(forwardauth.HeaderUsername)
		r.Header.Del(forwardauth.HeaderAuthDomain)
		r.Header.Del(forwardauth.HeaderAuthMethod)
		r.Header.Del(forwardauth.HeaderScopes)
		r.Header.Del(forwardauth.HeaderRoles)
		r.Header.Del(forwardauth.HeaderAuthAudience)
		domain := principal.Domain
		if domain == "" {
			domain = authn.AuthDomainLocal
		}
		r.Header.Set(forwardauth.HeaderPrincipalID, principal.OperatorUserID)
		r.Header.Set(forwardauth.HeaderOperatorAccountID, principal.OperatorAccountID)
		r.Header.Set(forwardauth.HeaderUsername, principal.Username)
		r.Header.Set(forwardauth.HeaderAuthDomain, domain)
		r.Header.Set(forwardauth.HeaderAuthMethod, principal.AuthMethod)
		r.Header.Set(forwardauth.HeaderScopes, strings.Join(sortedPermissions(principal.Permissions), ","))
		r.Header.Set(forwardauth.HeaderRoles, strings.Join(sortedStrings(principal.RoleNames), ","))
		r.Header.Set(forwardauth.HeaderAuthAudience, audience)
		if requestID := requestIDFromRequest(r); requestID != "" {
			r.Header.Set(requestIDHeader, requestID)
		}
		if traceID, ok := ctxutil.GetTraceID(r.Context()); ok && traceID != "" {
			r.Header.Set(ctxutil.TraceIDHeader, traceID)
		}

		node := ""
		if registration.Name == appliance.ModuleNameHostAgent && strings.HasPrefix(route.ExternalPath, "/api/v1/host/") {
			query, queryErr := url.ParseQuery(r.URL.RawQuery)
			if queryErr != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "Invalid host query"})
				return
			}
			if nodes, provided := query["node"]; provided {
				if len(nodes) != 1 || targets[nodes[0]] == nil {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(map[string]string{"error": "Unknown host node"})
					return
				}
				node = nodes[0]
			}
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		proxy.ServeHTTP(rec, r)

		if recorder != nil && isMutatingProxyMethod(r.Method) && rec.status >= 200 && rec.status < 300 {
			action, targetType := proxiedMutationAudit(r.URL.Path)
			_ = recorder.Record(r.Context(), principal.Actor(requestIDFromRequest(r), r.RemoteAddr), audit.Event{
				Action: action, TargetType: targetType, TargetID: r.URL.Path,
				Outcome: storage.AuditOutcomeSuccess,
				Details: map[string]any{"method": r.Method, "service": registration.Name, "status": rec.status, "node": node},
			})
		}
	}), nil
}

func expandProxyPath(pattern string, r *http.Request) (string, string) {
	if !strings.Contains(pattern, "{") {
		return pattern, ""
	}
	segments := strings.Split(pattern, "/")
	escaped := make([]string, len(segments))
	for i, segment := range segments {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			name, rest := strings.CutSuffix(segment[1:len(segment)-1], "...")
			segment = r.PathValue(name)
			segments[i] = segment
			if rest {
				escaped[i] = (&url.URL{Path: segment}).EscapedPath()
				continue
			}
		}
		escaped[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/"), strings.Join(escaped, "/")
}

func stripProxyPrefix(path, prefix string) string {
	path = strings.TrimSpace(path)
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return path
	}
	if path == prefix {
		return "/"
	}
	if strings.HasPrefix(path, prefix+"/") {
		out := strings.TrimPrefix(path, prefix)
		if out == "" {
			return "/"
		}
		return out
	}
	return path
}

func isMutatingProxyMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func proxiedMutationAudit(externalPath string) (action, targetType string) {
	switch {
	case strings.HasPrefix(externalPath, "/inference/"):
		return "inference.proxy.mutate", "inference"
	case strings.HasSuffix(externalPath, "/host/wifi/enable"):
		return "host.wifi.enable", "host_wifi"
	case strings.HasSuffix(externalPath, "/host/wifi"):
		return "host.wifi.update", "host_wifi"
	case strings.HasSuffix(externalPath, "/host/wifi-ap"):
		return "host.wifi_ap.update", "host_wifi_ap"
	case strings.HasSuffix(externalPath, "/host/mdns"):
		return "host.mdns.update", "host_mdns"
	default:
		return "service.proxy.mutate", "service_proxy"
	}
}
