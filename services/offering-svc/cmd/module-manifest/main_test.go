package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"appliance-code/services/offering-svc/application"
)

func TestWriteManifest(t *testing.T) {
	var out bytes.Buffer
	if err := writeManifest(&out); err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Components []application.Descriptor `json:"components"`
	}
	decoder := json.NewDecoder(&out)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Components) == 0 {
		t.Fatal("missing offering API components")
	}
	for _, d := range manifest.Components {
		if d.CatalogSlug == "monthly-fee" {
			t.Fatal("standalone Monthly Bills was registered as a compiled module")
		}
	}
}
