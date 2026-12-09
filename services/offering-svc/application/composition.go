// Package application composes explicitly compiled components. The caller owns
// database pools, retries, HTTP server shutdown and all background work. Components
// initialize only their own persistence, synchronously and idempotently.
package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/foundation"
)

// Descriptor separates compiled implementation from catalog and runtime state.
// An empty CatalogSlug describes infrastructure (including generic commerce),
// never an executable catalog offering. RoutePrefixes are complete owner paths;
// a trailing slash mounts a subtree without stripping the prefix.
type Descriptor struct {
	Name                 string   `json:"name"`
	CatalogSlug          string   `json:"catalog_slug,omitempty"`
	Audiences            []string `json:"audiences"`
	Dependencies         []string `json:"dependencies"`
	RoutePrefixes        []string `json:"route_prefixes"`
	RequiredCapabilities []string `json:"required_capabilities,omitempty"`
}

// Component is constructed in Go, never from catalog data or dynamic plugins.
// Every declared prefix must have exactly one handler. Applications bind narrow
// owner interfaces in their constructors; the runtime exposes no repositories.
type Component struct {
	Descriptor Descriptor
	Handlers   map[string]http.Handler
	Initialize func(context.Context) error
	Ready      func(context.Context) error
}

type Runtime struct {
	components []Component // dependency order, copied at construction
	mux        *http.ServeMux
}

func New(definitions []string, components []Component) (*Runtime, error) {
	known := map[string]bool{}
	for _, slug := range definitions {
		if !foundation.ValidCatalogSlug(slug) || known[slug] {
			return nil, errors.New("invalid catalog definitions")
		}
		known[slug] = true
	}
	byName := map[string]Component{}
	slugs := map[string]bool{}
	prefixes := []string{}
	for _, c := range components {
		d := c.Descriptor
		if !foundation.ValidCatalogSlug(d.Name) || c.Initialize == nil || c.Ready == nil || len(d.RoutePrefixes) == 0 || len(c.Handlers) != len(d.RoutePrefixes) {
			return nil, errors.New("invalid compiled component")
		}
		if _, ok := byName[d.Name]; ok {
			return nil, fmt.Errorf("duplicate component %s", d.Name)
		}
		if d.CatalogSlug != "" {
			if !known[d.CatalogSlug] || slugs[d.CatalogSlug] {
				return nil, errors.New("unknown or duplicate application slug")
			}
			slugs[d.CatalogSlug] = true
			if len(d.Audiences) == 0 {
				return nil, errors.New("missing application audiences")
			}
		}
		audiences := map[string]bool{}
		for _, a := range d.Audiences {
			if (a != "customer" && a != "provider" && a != "operator") || audiences[a] {
				return nil, errors.New("invalid component audiences")
			}
			audiences[a] = true
		}
		mountedAudiences := map[string]bool{}
		for _, prefix := range d.RoutePrefixes {
			if prefix == "/" || !strings.HasPrefix(prefix, "/") || strings.ContainsAny(prefix, " {}?#%\\\t\r\n") || path.Clean(prefix) != strings.TrimSuffix(prefix, "/") || c.Handlers[prefix] == nil {
				return nil, errors.New("invalid route prefix or missing handler")
			}
			if d.CatalogSlug != "" {
				owned := false
				for a := range audiences {
					if strings.HasPrefix(prefix, "/api/"+a+"/v1/applications/"+d.CatalogSlug+"/") {
						owned = true
						mountedAudiences[a] = true
					}
				}
				if !owned {
					return nil, errors.New("application route outside explicit owner prefix")
				}
			}
			for _, previous := range prefixes {
				if prefix == previous || (strings.HasSuffix(previous, "/") && strings.HasPrefix(prefix, previous)) || (strings.HasSuffix(prefix, "/") && strings.HasPrefix(previous, prefix)) {
					return nil, errors.New("route prefix collision")
				}
			}
			prefixes = append(prefixes, prefix)
		}
		if d.CatalogSlug != "" {
			for a := range audiences {
				if !mountedAudiences[a] {
					return nil, errors.New("declared audience has no application route")
				}
			}
		}
		d.Audiences = append([]string{}, d.Audiences...)
		d.Dependencies = append([]string{}, d.Dependencies...)
		d.RoutePrefixes = append([]string{}, d.RoutePrefixes...)
		d.RequiredCapabilities = slices.Clone(d.RequiredCapabilities)
		c.Descriptor = d
		handlers := map[string]http.Handler{}
		for k, v := range c.Handlers {
			handlers[k] = v
		}
		c.Handlers = handlers
		byName[d.Name] = c
	}
	r := &Runtime{mux: http.NewServeMux()}
	r.mux.HandleFunc("/", func(w http.ResponseWriter, req *http.Request) {
		servicehealth.WriteHTTPProblem(w, req, http.StatusNotFound, "offering route not found")
	})
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(name string) error {
		c, ok := byName[name]
		if !ok {
			return fmt.Errorf("missing component dependency %s", name)
		}
		if visiting[name] {
			return errors.New("cyclic component dependency")
		}
		if visited[name] {
			return nil
		}
		visiting[name] = true
		dependencies := map[string]bool{}
		for _, dep := range c.Descriptor.Dependencies {
			if dependencies[dep] {
				return errors.New("duplicate component dependency")
			}
			dependencies[dep] = true
			if err := visit(dep); err != nil {
				return err
			}
		}
		visiting[name] = false
		visited[name] = true
		r.components = append(r.components, c)
		return nil
	}
	for _, c := range components {
		if err := visit(c.Descriptor.Name); err != nil {
			return nil, err
		}
	}
	for _, c := range r.components {
		for _, prefix := range c.Descriptor.RoutePrefixes {
			r.mux.Handle(prefix, c.Handlers[prefix])
		}
	}
	return r, nil
}

func (r *Runtime) ServeHTTP(w http.ResponseWriter, req *http.Request) { r.mux.ServeHTTP(w, req) }
func (r *Runtime) Initialize(ctx context.Context) error {
	for _, c := range r.components {
		if err := c.Initialize(ctx); err != nil {
			return fmt.Errorf("initialize %s: %w", c.Descriptor.Name, err)
		}
	}
	return nil
}
func (r *Runtime) Ready(ctx context.Context) error {
	for _, c := range r.components {
		if err := c.Ready(ctx); err != nil {
			return fmt.Errorf("ready %s: %w", c.Descriptor.Name, err)
		}
	}
	return nil
}
func (r *Runtime) Manifest() []Descriptor {
	result := make([]Descriptor, 0, len(r.components))
	for _, c := range r.components {
		d := c.Descriptor
		d.Audiences = append([]string{}, d.Audiences...)
		d.Dependencies = append([]string{}, d.Dependencies...)
		d.RoutePrefixes = append([]string{}, d.RoutePrefixes...)
		d.RequiredCapabilities = slices.Clone(d.RequiredCapabilities)
		result = append(result, d)
	}
	return result
}

// CatalogModules exposes only validated, actually mounted implementations to
// foundation's availability projection. Metadata/catalog entries cannot add one.
func (r *Runtime) CatalogModules() []foundation.Module { return CatalogModules(r.Manifest()) }

// CatalogModules converts compiled descriptors using the same logic as Runtime.
// Startup may construct foundation from this metadata before binding application
// handlers. All mounts must subsequently pass New before the server is exposed.
func CatalogModules(descriptors []Descriptor) []foundation.Module {
	result := []foundation.Module{}
	for _, d := range descriptors {
		if d.CatalogSlug != "" {
			result = append(result, catalogModule{d})
		}
	}
	return result
}

type catalogModule struct{ descriptor Descriptor }

func (m catalogModule) CatalogSlug() string { return m.descriptor.CatalogSlug }
func (m catalogModule) Audiences() []string { return append([]string{}, m.descriptor.Audiences...) }
