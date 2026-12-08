package foundation_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"appliance-code/services/offering-svc/internal/foundation"
)

type syntheticModule struct{}

func (syntheticModule) CatalogSlug() string { return "synthetic-app" }
func (syntheticModule) Audiences() []string { return []string{"provider"} }

func TestModuleRegistryWithoutCommerce(t *testing.T) {
	for _, slug := range []string{"--", "1app", "app--name", "app-", "app_foo"} {
		if foundation.ValidCatalogSlug(slug) {
			t.Fatalf("invalid semantic slug %q", slug)
		}
	}
	var absent *foundation.ModuleRegistry
	if absent.Describe("definition-only").Runnable {
		t.Fatal("nil modules runnable")
	}
	empty, err := foundation.NewModuleRegistry([]string{"synthetic-app", "definition-only"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty.Describe("definition-only").Runnable {
		t.Fatal("empty modules runnable")
	}
	registry, err := foundation.NewModuleRegistry([]string{"synthetic-app", "definition-only"}, []foundation.Module{syntheticModule{}})
	if err != nil {
		t.Fatal(err)
	}
	if !registry.Describe("synthetic-app").Runnable || registry.Describe("definition-only").Runnable {
		t.Fatal("implementation metadata does not match registration")
	}
	if _, err := foundation.NewModuleRegistry([]string{"synthetic-app"}, []foundation.Module{syntheticModule{}, syntheticModule{}}); err == nil {
		t.Fatal("duplicate module accepted")
	}
	if _, err := foundation.NewModuleRegistry([]string{"synthetic-app"}, []foundation.Module{nil}); err == nil {
		t.Fatal("nil module accepted")
	}
	if _, err := foundation.NewModuleRegistry([]string{"definition-only"}, []foundation.Module{syntheticModule{}}); err == nil {
		t.Fatal("unknown module accepted")
	}
}

func TestFoundationAndCommerceOwnershipBoundaries(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(path, "offering-svc/internal/") && !strings.HasSuffix(path, "/foundation") {
				t.Errorf("foundation imports another application owner: %s", path)
			}
		}
	}
	entries, err = os.ReadDir("../commerce")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "_test.go") || (!strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), ".sql")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join("../commerce", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"offering_catalog", "offering_operator_catalog", "offering_participations", "offering_access_requests", "offering_audit_events"} {
			if strings.Contains(string(data), table) {
				t.Errorf("commerce %s references foundation table %s", entry.Name(), table)
			}
		}
	}
}
