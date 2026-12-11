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
	const module = appliance.ModuleNameGeoDataAPI
	if !appliance.ModuleEnabled(modules, module) {
		return nil
	}
	token, err := readInternalTokenFile(cfg.GeoInternalTokenFile)
	if err != nil {
		return fmt.Errorf("configure %s proxy: %w", module, err)
	}
	for i := range proxies {
		if proxies[i].Name == module {
			proxies[i].InternalToken = token
			return nil
		}
	}
	return fmt.Errorf("configure %s proxy: module has no service registration", module)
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
