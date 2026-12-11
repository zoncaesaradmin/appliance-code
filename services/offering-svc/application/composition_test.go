package application_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"appliance-code/services/offering-svc/application"
)

func component(name, slug string, deps ...string) application.Component {
	prefix := "/api/provider/v1/applications/" + slug + "/"
	if slug == "" {
		prefix = "/internal/" + name + "/"
	}
	return application.Component{Descriptor: application.Descriptor{Name: name, CatalogSlug: slug, Audiences: []string{"provider"}, Dependencies: deps, RoutePrefixes: []string{prefix}}, Handlers: map[string]http.Handler{prefix: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })}, Initialize: func(context.Context) error { return nil }, Ready: func(context.Context) error { return nil }}
}

func TestCompositionValidation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func([]application.Component) []application.Component
	}{
		{"invalid component name", func(c []application.Component) []application.Component {
			c[0].Descriptor.Name = "Invalid Name"
			return c
		}},
		{"missing application audience", func(c []application.Component) []application.Component { c[1].Descriptor.Audiences = nil; return c }},
		{"invalid audience", func(c []application.Component) []application.Component {
			c[1].Descriptor.Audiences = []string{"administrator"}
			return c
		}},
		{"duplicate audience", func(c []application.Component) []application.Component {
			c[1].Descriptor.Audiences = []string{"provider", "provider"}
			return c
		}},
		{"unmounted audience", func(c []application.Component) []application.Component {
			c[1].Descriptor.Audiences = []string{"provider", "customer"}
			return c
		}},
		{"invalid prefix", func(c []application.Component) []application.Component {
			c[0].Descriptor.RoutePrefixes = []string{"/bad%path/"}
			c[0].Handlers = map[string]http.Handler{"/bad%path/": http.NotFoundHandler()}
			return c
		}},
		{"extra handler", func(c []application.Component) []application.Component {
			c[0].Handlers["/extra/"] = http.NotFoundHandler()
			return c
		}},
		{"duplicate component", func(c []application.Component) []application.Component { return append(c, c[0]) }},
		{"duplicate slug", func(c []application.Component) []application.Component {
			x := component("other", "synthetic")
			return append(c, x)
		}},
		{"unknown catalog", func(c []application.Component) []application.Component {
			c[1] = component("synthetic", "unknown")
			return c
		}},
		{"missing dependency", func(c []application.Component) []application.Component {
			c[1].Descriptor.Dependencies = []string{"missing"}
			return c
		}},
		{"duplicate dependency", func(c []application.Component) []application.Component {
			c[1].Descriptor.Dependencies = []string{"foundation", "foundation"}
			return c
		}},
		{"cyclic dependency", func(c []application.Component) []application.Component {
			c[0].Descriptor.Dependencies = []string{"synthetic"}
			return c
		}},
		{"missing init", func(c []application.Component) []application.Component { c[1].Initialize = nil; return c }},
		{"missing readiness", func(c []application.Component) []application.Component { c[1].Ready = nil; return c }},
		{"missing handler", func(c []application.Component) []application.Component {
			c[1].Handlers = map[string]http.Handler{}
			return c
		}},
		{"route collision", func(c []application.Component) []application.Component {
			c[0].Descriptor.RoutePrefixes = []string{"/api/provider/v1/applications/"}
			c[0].Handlers = map[string]http.Handler{c[0].Descriptor.RoutePrefixes[0]: http.NotFoundHandler()}
			return c
		}},
		{"outside owner prefix", func(c []application.Component) []application.Component {
			c[1].Descriptor.RoutePrefixes = []string{"/arbitrary/"}
			c[1].Handlers = map[string]http.Handler{"/arbitrary/": http.NotFoundHandler()}
			return c
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := application.New([]string{"synthetic"}, tt.change([]application.Component{component("foundation", ""), component("synthetic", "synthetic", "foundation")}))
			if err == nil {
				t.Fatal("invalid composition accepted")
			}
		})
	}
}

func TestCompositionLifecycleAndManifest(t *testing.T) {
	calls := []string{}
	base, app := component("foundation", ""), component("synthetic", "synthetic", "foundation")
	base.Initialize = func(context.Context) error { calls = append(calls, "foundation"); return nil }
	app.Initialize = func(context.Context) error { calls = append(calls, "synthetic"); return nil }
	unavailable := errors.New("fixture unavailable")
	app.Ready = func(context.Context) error { return unavailable }
	runtime, err := application.New([]string{"synthetic", "definition-only"}, []application.Component{app, base})
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.Initialize(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"foundation", "synthetic"}) {
		t.Fatal(calls)
	}
	if !errors.Is(runtime.Ready(t.Context()), unavailable) {
		t.Fatal("readiness failure lost")
	}
	w := httptest.NewRecorder()
	runtime.ServeHTTP(w, httptest.NewRequest("GET", "/api/provider/v1/applications/synthetic/records", nil))
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	manifest := runtime.Manifest()
	manifest[1].RoutePrefixes[0] = "/mutated/"
	if runtime.Manifest()[1].RoutePrefixes[0] == "/mutated/" {
		t.Fatal("manifest alias")
	}
	if len(runtime.CatalogModules()) != 1 {
		t.Fatal("infrastructure advertised as application")
	}
	base.Initialize = func(context.Context) error { return unavailable }
	runtime, err = application.New([]string{"synthetic"}, []application.Component{app, base})
	if err != nil {
		t.Fatal(err)
	}
	calls = nil
	if !errors.Is(runtime.Initialize(t.Context()), unavailable) || len(calls) != 0 {
		t.Fatal("dependent initialized after failure")
	}
	for _, d := range application.CoreManifest(true) {
		if d.CatalogSlug != "" {
			t.Fatal("production offering implementation added")
		}
	}
}

func TestMonthlyFeeManifestIsIndependentOfCommerce(t *testing.T) {
	if got := application.MonthlyFeeDescriptor().Audiences; !reflect.DeepEqual(got, []string{"customer", "provider"}) {
		t.Fatalf("monthly fee audiences: %v", got)
	}
	for _, enabled := range []bool{false, true} {
		modules := application.CatalogModules(application.CompiledManifest(enabled))
		if len(modules) != 1 || modules[0].CatalogSlug() != "monthly-fee" {
			t.Fatal("monthly billing must be independent of the generic commerce module")
		}
	}
}

func TestCompositionInvalidDefinitions(t *testing.T) {
	for _, tt := range []struct {
		name        string
		definitions []string
	}{{"invalid", []string{"Invalid Slug"}}, {"duplicate", []string{"synthetic", "synthetic"}}} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := application.New(tt.definitions, nil); err == nil {
				t.Fatal("invalid definitions accepted")
			}
		})
	}
}

func TestRequiredCapabilitiesImmutability(t *testing.T) {
	for _, tt := range []struct {
		name         string
		capabilities []string
	}{
		{"nil", nil}, {"empty", []string{}}, {"commerce", []string{"commerce"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := component("foundation", "")
			c.Descriptor.RequiredCapabilities = tt.capabilities
			runtime, err := application.New(nil, []application.Component{c})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(runtime.Manifest()[0].RequiredCapabilities, tt.capabilities) {
				t.Fatal("capability copy changed nil/empty representation")
			}
			if len(tt.capabilities) > 0 {
				tt.capabilities[0] = "mutated-constructor-input"
				if got := runtime.Manifest()[0].RequiredCapabilities; !reflect.DeepEqual(got, []string{"commerce"}) {
					t.Fatal("constructor retained capability alias", got)
				}
				exported := runtime.Manifest()
				exported[0].RequiredCapabilities[0] = "mutated-manifest"
				if got := runtime.Manifest()[0].RequiredCapabilities; !reflect.DeepEqual(got, []string{"commerce"}) {
					t.Fatal("manifest exposed capability alias", got)
				}
			}
		})
	}
	for _, enabled := range []bool{false, true} {
		for _, d := range application.CoreManifest(enabled) {
			if d.Name == "commerce" {
				if !reflect.DeepEqual(d.RequiredCapabilities, []string{"commerce"}) {
					t.Fatal("commerce requirement missing", d)
				}
				d.RequiredCapabilities[0] = "mutated-production-manifest"
			} else if d.RequiredCapabilities != nil {
				t.Fatal("non-commerce component gained requirements", d)
			}
		}
	}
	for _, d := range application.CoreManifest(true) {
		if d.Name == "commerce" && !reflect.DeepEqual(d.RequiredCapabilities, []string{"commerce"}) {
			t.Fatal("compiled manifest retained capability alias", d)
		}
	}
}
