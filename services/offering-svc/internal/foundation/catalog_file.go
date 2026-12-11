package foundation

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed catalog.yaml
var catalogYAML []byte

type catalogFile struct {
	APIVersion string              `yaml:"apiVersion"`
	Kind       string              `yaml:"kind"`
	Offerings  []catalogDefinition `yaml:"offerings"`
}

type catalogDefinition struct {
	Slug          string   `yaml:"slug"`
	Name          string   `yaml:"name"`
	Description   string   `yaml:"description"`
	MenuEnabled   bool     `yaml:"menuEnabled"`
	ProviderTypes []string `yaml:"providerTypes"`
}

func loadCatalogDefinitions() ([]catalogDefinition, error) {
	var file catalogFile
	if err := yaml.Unmarshal(catalogYAML, &file); err != nil {
		return nil, fmt.Errorf("parse offering catalog: %w", err)
	}
	if file.APIVersion != "offering.zon/v1" || file.Kind != "OfferingCatalog" || len(file.Offerings) == 0 {
		return nil, errors.New("invalid offering catalog metadata")
	}
	seen := make(map[string]struct{}, len(file.Offerings))
	for i := range file.Offerings {
		item := &file.Offerings[i]
		item.Slug = strings.TrimSpace(item.Slug)
		item.Name = strings.TrimSpace(item.Name)
		item.Description = strings.TrimSpace(item.Description)
		if !ValidCatalogSlug(item.Slug) || item.Name == "" || len(item.Name) > 160 || len(item.Description) > 2000 {
			return nil, fmt.Errorf("invalid offering catalog entry %q", item.Slug)
		}
		if _, exists := seen[item.Slug]; exists {
			return nil, fmt.Errorf("duplicate offering catalog entry %q", item.Slug)
		}
		types := map[string]bool{}
		for _, providerType := range item.ProviderTypes {
			if !validProviderType(providerType) || types[providerType] {
				return nil, fmt.Errorf("invalid or repeated provider type for offering %q", item.Slug)
			}
			types[providerType] = true
		}
		if len(types) == 0 {
			return nil, fmt.Errorf("missing provider types for offering %q", item.Slug)
		}
		seen[item.Slug] = struct{}{}
	}
	return file.Offerings, nil
}

// CatalogSlugs exposes the validated embedded definitions for compiled
// backend/UI/API agreement checks. Definitions never imply runnable code.
func CatalogSlugs() ([]string, error) {
	definitions, err := loadCatalogDefinitions()
	if err != nil {
		return nil, err
	}
	slugs := make([]string, 0, len(definitions))
	for _, d := range definitions {
		slugs = append(slugs, d.Slug)
	}
	return slugs, nil
}

// OfferingName returns the display label from the embedded offering definitions.
func OfferingName(slug string) string {
	definitions, _ := loadCatalogDefinitions()
	for _, definition := range definitions {
		if definition.Slug == slug {
			return definition.Name
		}
	}
	return slug
}
