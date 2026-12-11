package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/httpapi"
)

func TestReadInternalTokenFile(t *testing.T) {
	if _, err := readInternalTokenFile(""); err == nil {
		t.Fatal("empty path accepted")
	}
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readInternalTokenFile(path); err == nil {
		t.Fatal("short token accepted")
	}
	want := strings.Repeat("a", minimumInternalTokenLength)
	if err := os.WriteFile(path, []byte("  "+want+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readInternalTokenFile(path)
	if err != nil || got != want {
		t.Fatalf("token=%q err=%v", got, err)
	}
}

func TestConfigureFileProxyCredentials(t *testing.T) {
	geoToken := strings.Repeat("g", minimumInternalTokenLength)
	cfg := config.Config{GeoInternalTokenFile: filepath.Join(t.TempDir(), "geo")}
	geo := appliance.ModuleDescriptor{Name: appliance.ModuleNameGeoDataAPI}
	proxies := []httpapi.ServiceProxyRegistration{{Name: geo.Name}}
	if err := configureFileProxyCredentials(cfg, nil, proxies); err != nil {
		t.Fatalf("disabled module tried to read a token: %v", err)
	}
	modules := []appliance.ModuleDescriptor{geo}
	if err := configureFileProxyCredentials(cfg, modules, proxies); err == nil {
		t.Fatal("enabled Geo accepted a missing credential")
	}
	if err := os.WriteFile(cfg.GeoInternalTokenFile, []byte(geoToken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := configureFileProxyCredentials(cfg, modules, nil); err == nil {
		t.Fatal("enabled Geo accepted a missing route registration")
	}
	if err := configureFileProxyCredentials(cfg, modules, proxies); err != nil {
		t.Fatal(err)
	}
	if proxies[0].InternalToken != geoToken {
		t.Fatal("Geo proxy did not receive its configured credential")
	}
}
