package main

import (
	"appliance-code/services/offering-svc/application"
	"bytes"
	"encoding/json"
	"testing"
)

func TestWriteManifest(t *testing.T) {
	var out bytes.Buffer
	if err := writeManifest(&out); err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Components   []application.Descriptor `json:"components"`
		CatalogSlugs []string                 `json:"catalog_slugs"`
	}
	if err := json.Unmarshal(out.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Components) != 2 || len(manifest.CatalogSlugs) == 0 {
		t.Fatal(out.String())
	}
	for _, d := range manifest.Components {
		if d.CatalogSlug != "" {
			t.Fatal("catalog offering advertised as implemented")
		}
	}
}
