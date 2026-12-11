package app

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/httpapi"
)

func configureFileProxyCredentials(cfg config.Config, modules []appliance.ModuleDescriptor, proxies []httpapi.ServiceProxyRegistration) error {
	for _, entry := range []struct{ module, path string }{
		{appliance.ModuleNameGeoDataAPI, cfg.GeoInternalTokenFile},
		{appliance.ModuleNameZonitySetup, cfg.ZonitySetupTokenFile},
	} {
		if !appliance.ModuleEnabled(modules, entry.module) {
			continue
		}
		token, err := readInternalTokenFile(entry.path)
		if err != nil {
			return fmt.Errorf("configure %s proxy: %w", entry.module, err)
		}
		found := false
		for i := range proxies {
			if proxies[i].Name == entry.module {
				proxies[i].InternalToken = token
				found = true
			}
		}
		if !found {
			return fmt.Errorf("configure %s proxy: module has no service registration", entry.module)
		}
	}
	return nil
}

const minimumInternalTokenLength = 32

func readInternalTokenFile(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("internal token file is required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read internal token file: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if len(token) < minimumInternalTokenLength {
		return "", fmt.Errorf("internal token must contain at least %d bytes", minimumInternalTokenLength)
	}
	return token, nil
}
