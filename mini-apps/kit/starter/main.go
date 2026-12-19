package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"

	"miniapp/sdk"
)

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
	mux.HandleFunc("GET /app/mini-apps/example-mini-app/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><title>Example mini-app</title>
<h1>Example mini-app</h1><a href="/api/customer/v1/applications/example-mini-app/note">Open my note</a>
`)
	})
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
