package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBootstrapHealthHandler(t *testing.T) {
	handler := bootstrapHealthHandler()
	tests := []struct {
		path string
		want int
	}{
		{path: "/health/live", want: http.StatusOK},
		{path: "/health/startup", want: http.StatusServiceUnavailable},
		{path: "/health/ready", want: http.StatusServiceUnavailable},
		{path: "/api/v1/operators", want: http.StatusServiceUnavailable},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, test.path, nil)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != test.want {
				t.Fatalf("status = %d, want %d", res.Code, test.want)
			}
		})
	}
}

func TestBootstrapListenerAndApplicationLog(t *testing.T) {
	server, err := startBootstrapServer("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err = server.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if duplicate, err := startBootstrapServer(listener.Addr().String()); err == nil {
		duplicate.Close()
		t.Fatal("duplicate bootstrap listener started")
	}
	path := filepath.Join(t.TempDir(), "logs", "application.log")
	f, err := openApplicationLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("first\n"); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	f, err = openApplicationLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("second\n"); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "first\nsecond\n" {
		t.Fatalf("log=%q err=%v", content, err)
	}
	if f, err = openApplicationLog(filepath.Join(path, "invalid.log")); err == nil {
		f.Close()
		t.Fatal("log opened beneath regular file")
	}
}
