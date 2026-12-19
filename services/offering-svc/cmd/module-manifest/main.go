// module-manifest exports the mounted offering API routes for local
// verification. It is not part of runtime startup or a dynamic module loader.
package main

import (
	"encoding/json"
	"io"
	"os"

	"appliance-code/services/offering-svc/application"
)

func writeManifest(out io.Writer) error {
	manifest := struct {
		Components []application.Descriptor `json:"components"`
	}{Components: application.CoreManifest(true)}
	return json.NewEncoder(out).Encode(manifest)
}
func main() {
	if err := writeManifest(os.Stdout); err != nil {
		os.Exit(1)
	}
}
