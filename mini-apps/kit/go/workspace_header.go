package sdk

import (
	"embed"
	"net/http"
)

//go:embed workspace-header/*.css workspace-header/*.js workspace-header/*.png workspace-header/*.svg
var workspaceHeaderAssets embed.FS

// RegisterWorkspaceHeader serves the kit's header assets under an app's UI
// prefix. Pass the same trailing-slash prefix used to serve the app's page.
func RegisterWorkspaceHeader(mux *http.ServeMux, prefix string) {
	mux.Handle("GET "+prefix+"workspace-header/", http.StripPrefix(prefix, http.FileServerFS(workspaceHeaderAssets)))
}
