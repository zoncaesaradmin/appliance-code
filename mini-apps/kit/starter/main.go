package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"

	"miniapp/sdk"
)

//go:embed web/*
var assets embed.FS

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	logger, closeLog, err := sdk.OpenLogger(os.Getenv("ZON_APP_LOG_PATH"))
	if err != nil {
		return err
	}
	defer closeLog()

	mux := http.NewServeMux()
	sdk.RegisterHealth(mux, nil)
	web, err := fs.Sub(assets, "web")
	if err != nil {
		return err
	}
	const prefix = "/app/mini-apps/example-mini-app/"
	mux.Handle("GET "+prefix, http.StripPrefix(prefix, http.FileServerFS(web)))
	sdk.RegisterWorkspaceHeader(mux, prefix)
	mux.HandleFunc("GET /api/customer/v1/applications/example-mini-app/note", func(w http.ResponseWriter, r *http.Request) {
		principal, ok := sdk.PrincipalFromRequest(r, sdk.Customer)
		if !ok {
			http.Error(w, "customer session required", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		json.NewEncoder(w).Encode(map[string]string{
			"account": principal.AccountID,
			"note":    "Your first Zon mini-app is running.",
		})
	})
	server := sdk.NewServer(os.Getenv("ZONAPP_LISTEN_ADDR"), mux)
	logger.Info("example_mini_app_listening", "address", server.Addr)
	return server.ListenAndServe()
}
