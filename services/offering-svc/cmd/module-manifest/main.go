// module-manifest exports the compiled backend/catalog contract for local
// verification. It is not part of runtime startup or a dynamic module loader.
package main

import (
	"encoding/json"
	"io"
	"os"

	"appliance-code/services/offering-svc/application"
	"appliance-code/services/offering-svc/internal/foundation"
)

func writeManifest(out io.Writer) error {
	slugs, err := foundation.CatalogSlugs()
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(struct {
		Components   []application.Descriptor `json:"components"`
		CatalogSlugs []string                 `json:"catalog_slugs"`
	}{application.CompiledManifest(true), slugs})
}
func main() {
	if err := writeManifest(os.Stdout); err != nil {
		os.Exit(1)
	}
}
