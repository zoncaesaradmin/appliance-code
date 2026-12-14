package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr                        string
	StaticDir                   string
	ApplicationLogPath          string
	ControlPlaneBaseURL         string
	ControlPlaneInternalBaseURL string
	ControlPlaneTrace           bool
	ApplianceProfile            string
	CookieSecure                bool
	ProviderHost                string
	OperatorHost                string
	CustomerHost                string
	WorkspaceHostsConfigured    bool
	CompiledApplications        string
	MiniAppNavigation           string
	LogLevel                    slog.Level
}

func FromEnv() Config {
	_, customerConfigured := os.LookupEnv("APPLIANCE_UI_CUSTOMER_HOST")
	_, providerConfigured := os.LookupEnv("APPLIANCE_UI_PROVIDER_HOST")
	_, operatorConfigured := os.LookupEnv("APPLIANCE_UI_OPERATOR_HOST")
	return Config{
		Addr:                        env("APPLIANCE_UI_ADDR", "0.0.0.0:8080"),
		StaticDir:                   env("APPLIANCE_UI_STATIC_DIR", "bin/dist"),
		ApplicationLogPath:          env("APPLIANCE_UI_APPLICATION_LOG_PATH", "/data/zon/logs/ui/application.log"),
		ControlPlaneBaseURL:         strings.TrimRight(env("APPLIANCE_CONTROL_PLANE_BASE_URL", "http://controlplane:8080"), "/"),
		ControlPlaneInternalBaseURL: strings.TrimRight(env("APPLIANCE_CONTROL_PLANE_INTERNAL_BASE_URL", "http://controlplane-internal:8081"), "/"),
		ControlPlaneTrace:           envBool("APPLIANCE_UI_CONTROL_PLANE_TRACE", true),
		ApplianceProfile:            env("APPLIANCE_PROFILE", "core"),
		CookieSecure:                envBool("APPLIANCE_UI_COOKIE_SECURE", true),
		ProviderHost:                env("APPLIANCE_UI_PROVIDER_HOST", ""),
		OperatorHost:                env("APPLIANCE_UI_OPERATOR_HOST", ""),
		CustomerHost:                env("APPLIANCE_UI_CUSTOMER_HOST", ""),
		WorkspaceHostsConfigured:    customerConfigured || providerConfigured || operatorConfigured,
		CompiledApplications:        env("APPLIANCE_UI_COMPILED_APPLICATIONS", ""),
		MiniAppNavigation:           env("APPLIANCE_UI_MINI_APPS", ""),
		LogLevel:                    logLevel(env("APPLIANCE_UI_LOG_LEVEL", env("APPLIANCE_LOG_LEVEL", "debug"))),
	}
}

func env(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}

func envBool(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func logLevel(value string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
