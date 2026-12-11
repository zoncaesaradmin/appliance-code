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
	dir := t.TempDir()
	geoToken, setupToken := strings.Repeat("g", minimumInternalTokenLength), strings.Repeat("s", minimumInternalTokenLength)
	cfg := config.Config{GeoInternalTokenFile: filepath.Join(dir, "geo"), ZonitySetupTokenFile: filepath.Join(dir, "setup")}
	geo := appliance.ModuleDescriptor{Name: appliance.ModuleNameGeoDataAPI}
	setup := appliance.ModuleDescriptor{Name: appliance.ModuleNameZonitySetup}
	proxies := []httpapi.ServiceProxyRegistration{{Name: geo.Name}, {Name: setup.Name}}
	if err := configureFileProxyCredentials(cfg, nil, proxies); err != nil {
		t.Fatalf("disabled modules tried to read a token: %v", err)
	}
	if err := configureFileProxyCredentials(cfg, []appliance.ModuleDescriptor{setup}, proxies); err == nil {
		t.Fatal("enabled setup accepted a missing credential")
	}
	for path, token := range map[string]string{cfg.GeoInternalTokenFile: geoToken, cfg.ZonitySetupTokenFile: setupToken} {
		if err := os.WriteFile(path, []byte(token), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := configureFileProxyCredentials(cfg, []appliance.ModuleDescriptor{setup}, proxies[:1]); err == nil {
		t.Fatal("enabled setup accepted a missing route registration")
	}
	if err := configureFileProxyCredentials(cfg, []appliance.ModuleDescriptor{geo, setup}, proxies); err != nil {
		t.Fatal(err)
	}
	if proxies[0].InternalToken != geoToken || proxies[1].InternalToken != setupToken {
		t.Fatal("proxied services did not receive their own configured credentials")
	}
}
