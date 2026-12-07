package provider

import (
	_ "embed"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed tools.yaml
var toolsYAML []byte

type ToolDefinition struct {
	ToolID      string `json:"tool_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

type toolCatalogFile struct {
	APIVersion string           `yaml:"apiVersion"`
	Kind       string           `yaml:"kind"`
	Tools      []toolDefinition `yaml:"tools"`
}

type toolDefinition struct {
	ToolID      string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Category    string `yaml:"category"`
}

func loadToolDefinitions() ([]ToolDefinition, error) {
	var file toolCatalogFile
	if err := yaml.Unmarshal(toolsYAML, &file); err != nil {
		return nil, fmt.Errorf("parse business tool catalog: %w", err)
	}
	if file.APIVersion != "provider.zon/v1" || file.Kind != "BusinessToolCatalog" || len(file.Tools) == 0 {
		return nil, errors.New("invalid business tool catalog metadata")
	}
	seen := make(map[string]struct{}, len(file.Tools))
	definitions := make([]ToolDefinition, 0, len(file.Tools))
	for _, item := range file.Tools {
		definition := ToolDefinition{
			ToolID:      strings.TrimSpace(item.ToolID),
			Name:        strings.TrimSpace(item.Name),
			Description: strings.TrimSpace(item.Description),
			Category:    strings.TrimSpace(item.Category),
		}
		if !toolPattern.MatchString(definition.ToolID) || definition.Name == "" || len(definition.Name) > 160 || len(definition.Description) > 2000 || !toolPattern.MatchString(definition.Category) {
			return nil, fmt.Errorf("invalid business tool catalog entry %q", definition.ToolID)
		}
		if _, exists := seen[definition.ToolID]; exists {
			return nil, fmt.Errorf("duplicate business tool catalog entry %q", definition.ToolID)
		}
		seen[definition.ToolID] = struct{}{}
		definitions = append(definitions, definition)
	}
	sort.Slice(definitions, func(i, j int) bool {
		return definitions[i].ToolID < definitions[j].ToolID
	})
	return definitions, nil
}
