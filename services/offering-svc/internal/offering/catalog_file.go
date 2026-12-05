package offering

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
	Slug             string `yaml:"slug"`
	Name             string `yaml:"name"`
	Description      string `yaml:"description"`
	EnabledByDefault bool   `yaml:"enabledByDefault"`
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
		if !catalogSlugPattern.MatchString(item.Slug) || item.Name == "" || len(item.Name) > 160 || len(item.Description) > 2000 {
			return nil, fmt.Errorf("invalid offering catalog entry %q", item.Slug)
		}
		if _, exists := seen[item.Slug]; exists {
			return nil, fmt.Errorf("duplicate offering catalog entry %q", item.Slug)
		}
		seen[item.Slug] = struct{}{}
	}
	return file.Offerings, nil
}
