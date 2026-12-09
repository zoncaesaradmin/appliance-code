package foundation_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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

func TestCompiledRuntimeHasNoApplicationPersistence(t *testing.T) {
	entries, err := os.ReadDir("../../application")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join("../../application", entry.Name())
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range file.Imports {
			imported, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if imported == "database/sql" || (strings.Contains(imported, "offering-svc/internal/") && !strings.HasSuffix(imported, "/foundation")) {
				t.Errorf("compiled runtime imports application persistence/transport: %s", imported)
			}
		}
	}
}

// This lexical check covers the known foundation/commerce tables, not arbitrary
// SQL or dynamically assembled identifiers. Keep it aligned with those schemas.
var foreignApplicationTable = regexp.MustCompile(`(?i)\b(offering_catalog|offering_operator_catalog|offering_participations|offering_access_requests|offering_audit_events|offering_provider_refs|offering_offerings|offering_zonity_coverage|offering_orders|offering_order_lines|offering_idempotency_keys)\b`)

func applicationBoundaryViolations(root string) ([]string, error) {
	if _, err := os.Stat(root); os.IsNotExist(err) {
		// Production has no application packages yet. Fixture tests below still
		// exercise this guard, so its behavior cannot pass only by vacuity.
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var violations []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || strings.HasSuffix(entry.Name(), "_test.go") || (filepath.Ext(path) != ".go" && filepath.Ext(path) != ".sql") {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		owner, _, _ := strings.Cut(relative, "/")
		if filepath.Ext(path) == ".go" {
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			const internal = "appliance-code/services/offering-svc/internal/"
			for _, imp := range file.Imports {
				imported, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				sibling := false
				if rest, ok := strings.CutPrefix(imported, internal+"applications/"); ok {
					target, _, _ := strings.Cut(rest, "/")
					sibling = target != owner
				}
				if sibling || imported == internal+"commerce" || strings.HasPrefix(imported, internal+"commerce/") {
					violations = append(violations, fmt.Sprintf("%s imports another application owner: %s", relative, imported))
				}
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, table := range foreignApplicationTable.FindAll(data, -1) {
			violations = append(violations, fmt.Sprintf("%s references foreign table %s", relative, table))
		}
		return nil
	})
	return violations, err
}

func TestApplicationOwnershipBoundaries(t *testing.T) {
	violations, err := applicationBoundaryViolations("../applications")
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range violations {
		t.Error(violation)
	}
}

func TestApplicationBoundaryGuardFixtures(t *testing.T) {
	const internal = "appliance-code/services/offering-svc/internal/"
	for _, tt := range []struct {
		name, file, source, want string
	}{
		{"own package", "alpha/nested/repository.go", `package nested; import _ "` + internal + `applications/alpha"`, ""},
		{"own nested package", "alpha/nested/repository.go", `package nested; import _ "` + internal + `applications/alpha/storage"`, ""},
		{"foundation contract", "alpha/nested/handler.go", `package nested; import _ "` + internal + `foundation"`, ""},
		{"owner client", "alpha/nested/handler.go", `package nested; import _ "` + internal + `providerclient"`, ""},
		{"own persistence", "alpha/nested/repository.go", "package nested; import _ \"database/sql\"; const query = `SELECT * FROM alpha_notes`", ""},
		{"own schema", "alpha/nested/schema.sql", "CREATE TABLE alpha_notes(id text)", ""},
		{"identifier boundary", "alpha/nested/schema.sql", "SELECT * FROM offering_orders_archive", ""},
		{"sibling package", "alpha/handler.go", `package alpha; import _ "` + internal + `applications/beta"`, "imports another application owner"},
		{"nested sibling", "alpha/nested/deeper/repository.go", `package deeper; import _ "` + internal + `applications/beta/storage"`, "imports another application owner"},
		{"similar owner prefix", "alpha/nested/repository.go", `package nested; import _ "` + internal + `applications/alpha-extra"`, "imports another application owner"},
		{"sibling foundation suffix", "alpha/nested/repository.go", `package nested; import _ "` + internal + `applications/beta/foundation"`, "imports another application owner"},
		{"commerce package", "alpha/nested/handler.go", `package nested; import _ "` + internal + `commerce"`, "imports another application owner"},
		{"nested commerce", "alpha/nested/handler.go", `package nested; import _ "` + internal + `commerce/storage"`, "imports another application owner"},
		{"foundation query", "alpha/nested/repository.go", "package nested; const query = `SELECT * FROM offering_participations`", "foreign table offering_participations"},
		{"commerce schema reference", "alpha/nested/deeper/schema.sql", `REFERENCES public."OFFERING_ORDERS"(id)`, "foreign table OFFERING_ORDERS"},
		{"test-only cross owner fixture", "alpha/nested/handler_test.go", `package nested; import _ "` + internal + `applications/beta"`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, filepath.FromSlash(tt.file))
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tt.source), 0600); err != nil {
				t.Fatal(err)
			}
			violations, err := applicationBoundaryViolations(root)
			if err != nil {
				t.Fatal(err)
			}
			if tt.want == "" {
				if len(violations) != 0 {
					t.Fatal(violations)
				}
			} else if len(violations) != 1 || !strings.Contains(violations[0], tt.file) || !strings.Contains(violations[0], tt.want) {
				t.Fatalf("violations = %v; want %s: %s", violations, tt.file, tt.want)
			}
		})
	}
}
