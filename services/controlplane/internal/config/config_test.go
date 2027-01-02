package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/serviceregistry"
)

func TestDefaultIsValid(t *testing.T) {
	if err := config.Default().Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v, want nil", err)
	}
}

func TestLoadAppliesEnvironmentOverrides(t *testing.T) {
	environ := []string{
		"APPLIANCE_PUBLIC_ADDR=0.0.0.0:9000",
		"APPLIANCE_LOG_LEVEL=debug",
		"APPLIANCE_CANONICAL_ORIGIN=https://appliance.example.internal",
		"APPLIANCE_FILES_OBJECT_PREFIX=operator-files",
	}
	cfg, err := config.Load(environ)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PublicAddr != "0.0.0.0:9000" {
		t.Errorf("PublicAddr = %q, want 0.0.0.0:9000", cfg.PublicAddr)
	}
	if cfg.ApplianceProfile != "core" {
		t.Errorf("ApplianceProfile = %q, want core", cfg.ApplianceProfile)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel = %q, want debug", cfg.LogLevel)
	}
	if cfg.CanonicalOrigin != "https://appliance.example.internal" {
		t.Errorf("CanonicalOrigin = %q, want https://appliance.example.internal", cfg.CanonicalOrigin)
	}
	if cfg.FilesObjectPrefix != "operator-files" {
		t.Errorf("FilesObjectPrefix = %q, want operator-files", cfg.FilesObjectPrefix)
	}
}

func TestLoadAppliesPostgresDatabaseProviderConfiguration(t *testing.T) {
	cfg, err := config.Load([]string{
		"APPLIANCE_DATABASE_DRIVER=postgres",
		"APPLIANCE_DATABASE_DSN=postgresql://postgres.example.internal:5432/controlplane?sslmode=require",
		"APPLIANCE_DATABASE_MAX_OPEN_CONNS=12",
		"APPLIANCE_DATABASE_MAX_IDLE_CONNS=4",
		"APPLIANCE_DATABASE_CONN_MAX_LIFETIME=30m",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Database.Driver != "postgres" {
		t.Errorf("Database.Driver = %q, want postgres", cfg.Database.Driver)
	}
	if cfg.Database.MaxOpenConns != 12 || cfg.Database.MaxIdleConns != 4 {
		t.Errorf("database connection limits = %d/%d, want 12/4", cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns)
	}
	if cfg.Database.ConnMaxLifetime.String() != "30m0s" {
		t.Errorf("Database.ConnMaxLifetime = %s, want 30m", cfg.Database.ConnMaxLifetime)
	}
}

func TestLoadAppliesS3ConfigurationArchiveTarget(t *testing.T) {
	cfg, err := config.Load([]string{
		"APPLIANCE_CONFIGURATION_ARCHIVE_TARGET=s3",
		"APPLIANCE_CONFIGURATION_ARCHIVE_PREFIX=controlplane-config",
		"APPLIANCE_CONFIGURATION_ARCHIVE_ENDPOINT=https://archives.example.internal",
		"APPLIANCE_CONFIGURATION_ARCHIVE_BUCKET=controlplane-backups",
		"APPLIANCE_CONFIGURATION_ARCHIVE_ACCESS_KEY=archive-access",
		"APPLIANCE_CONFIGURATION_ARCHIVE_SECRET_KEY=archive-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigurationArchiveTarget != "s3" || cfg.ConfigurationArchivePrefix != "controlplane-config" {
		t.Fatalf("archive configuration = %q/%q", cfg.ConfigurationArchiveTarget, cfg.ConfigurationArchivePrefix)
	}
}

func TestLoadRejectsInvalidPostgresDatabaseProviderConfiguration(t *testing.T) {
	_, err := config.Load([]string{
		"APPLIANCE_DATABASE_DRIVER=postgres",
		"APPLIANCE_DATABASE_DSN=sqlite:///tmp/controlplane.db",
	})
	if err == nil || !strings.Contains(err.Error(), "database.dsn") {
		t.Fatalf("Load invalid PostgreSQL configuration error = %v, want database.dsn validation error", err)
	}
}

func TestLoadRejectsInvalidOverride(t *testing.T) {
	environ := []string{"APPLIANCE_LOG_LEVEL=verbose"}
	_, err := config.Load(environ)
	if err == nil {
		t.Fatal("Load with invalid log level should fail")
	}
	if !strings.Contains(err.Error(), "logLevel") {
		t.Errorf("error = %v, want it to mention logLevel", err)
	}
}

func TestLoadRejectsSameAddrForBothListeners(t *testing.T) {
	environ := []string{
		"APPLIANCE_PUBLIC_ADDR=127.0.0.1:8080",
		"APPLIANCE_INTERNAL_ADDR=127.0.0.1:8080",
	}
	_, err := config.Load(environ)
	if err == nil {
		t.Fatal("Load with identical public/internal addrs should fail")
	}
}

func TestLoadRejectsMalformedDuration(t *testing.T) {
	environ := []string{"APPLIANCE_SHUTDOWN_TIMEOUT=not-a-duration"}
	_, err := config.Load(environ)
	if err == nil {
		t.Fatal("Load with malformed duration should fail")
	}
}

func TestValidateRejectsWebUIWithoutOpenWebUICapability(t *testing.T) {
	cfg := config.Default()
	cfg.WebUIEnabled = true
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "webUIEnabled requires") {
		t.Fatalf("WebUI without open-webui profile must be rejected, got %v", err)
	}
}

func TestValidateRejectsCanonicalOriginWithPath(t *testing.T) {
	cfg := config.Default()
	cfg.CanonicalOrigin = "https://appliance.example.internal/some/path"
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate should reject a canonical origin with a path component")
	}
}

func TestLoadRejectsUnknownApplianceProfile(t *testing.T) {
	environ := []string{"APPLIANCE_PROFILE=unknown"}
	_, err := config.Load(environ)
	if err == nil {
		t.Fatal("Load with an unknown appliance profile should fail")
	}
	if !strings.Contains(err.Error(), "applianceProfile") {
		t.Fatalf("error = %v, want applianceProfile mentioned", err)
	}
}

func TestArtifactProfilesRequireRealArtifactServerInProduction(t *testing.T) {
	for _, profile := range []string{"storage-landns"} {
		t.Run(profile, func(t *testing.T) {
			cfg := config.Default()
			cfg.ApplianceProfile = profile
			cfg.ArtifactServerAllowFake = false
			cfg.DNSReadyURL = "http://dns-server.dns.svc.cluster.local:8181/ready"
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "artifactServerBaseURL") {
				t.Fatalf("Validate without artifact server URL = %v, want artifactServerBaseURL error", err)
			}
			cfg.ArtifactServerBaseURL = "http://appliance-registry.artifacts.svc.cluster.local:5000"
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate with real artifact server URL: %v", err)
			}
		})
	}
}

func TestDNSProfilesRequireDNSReadyURL(t *testing.T) {
	for _, profile := range []string{"storage-landns"} {
		t.Run(profile, func(t *testing.T) {
			cfg := config.Default()
			cfg.ApplianceProfile = profile
			cfg.DNSReadyURL = ""
			cfg.ArtifactServerAllowFake = true
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "dnsReadyURL") {
				t.Fatalf("Validate without DNS ready URL = %v, want dnsReadyURL error", err)
			}
			cfg.DNSReadyURL = "http://dns-server.dns.svc.cluster.local:8181/ready"
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate with DNS ready URL: %v", err)
			}
		})
	}
}

func TestInferenceProfilesRequireInferenceGatewayBaseURL(t *testing.T) {
	for _, profile := range []string{"private-ai"} {
		t.Run(profile, func(t *testing.T) {
			cfg := config.Default()
			cfg.ApplianceProfile = profile
			cfg.InferenceGatewayBaseURL = ""
			if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "inferenceGatewayBaseURL") {
				t.Fatalf("Validate without inference gateway URL = %v, want inferenceGatewayBaseURL error", err)
			}
			cfg.InferenceGatewayBaseURL = "http://inference-gateway.inference.svc.cluster.local:8080"
			cfg.InferenceRuntimePackage = "std-llm"
			cfg.InferenceEngine = "ollama"
			cfg.InferenceArchitecture = "amd64"
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate with inference gateway URL: %v", err)
			}
		})
	}
}

func TestTrainingProfileRequiresBlobStorage(t *testing.T) {
	cfg := config.Default()
	cfg.ApplianceProfile = "training"
	cfg.BlobStorageEndpoint = ""
	cfg.BlobStorageAccessKey = "test-access-key"
	cfg.BlobStorageSecretKey = "test-secret-key"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "blobStorageEndpoint") {
		t.Fatalf("Validate without blob storage endpoint = %v, want blobStorageEndpoint error", err)
	}
	cfg.BlobStorageEndpoint = "http://blob-storage.ace-infra.svc.cluster.local:9000"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate with video gateway URL: %v", err)
	}
}

func TestArtifactProfileAllowsExplicitFakeArtifactServerForLocalTests(t *testing.T) {
	cfg := config.Default()
	cfg.ApplianceProfile = "storage-landns"
	cfg.ArtifactServerAllowFake = true
	cfg.ArtifactServerBaseURL = ""
	cfg.DNSReadyURL = "http://dns-server.dns.svc.cluster.local:8181/ready"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("explicit local fake artifact server should remain valid: %v", err)
	}
}

func TestFilesProfilesRequireObjectPrefixAndBlob(t *testing.T) {
	cfg := config.Default()
	cfg.ApplianceProfile = "core"
	cfg.FilesObjectPrefix = "   "
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "filesObjectPrefix") {
		t.Fatalf("Validate with empty filesObjectPrefix = %v, want filesObjectPrefix error", err)
	}
	cfg = config.Default()
	cfg.ApplianceProfile = "core"
	cfg.BlobStorageAccessKey = ""
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "blob storage") {
		t.Fatalf("Validate without blob credentials = %v, want blob storage error", err)
	}
}

func TestLoadRejectsApplianceCatalogJSONOverride(t *testing.T) {
	catalogJSON := `{"version":"appliance.catalog/v1alpha1","profiles":[{"name":"custom","capabilities":["base","host"]}],"modules":[{"name":"host-agent","kind":"platform","requiredCapabilities":["host"],"executionMode":"host-agent","entitlementKey":"host-agent","baseURL":"http://host-agent.ace-apps.svc.cluster.local:8080","securityClass":"host-privileged"}]}`
	_, err := config.Load([]string{
		"APPLIANCE_PROFILE=custom",
		"APPLIANCE_CATALOG_JSON=" + catalogJSON,
	})
	if err == nil {
		t.Fatal("APPLIANCE_CATALOG_JSON must not introduce a custom profile")
	}
}

func TestLoadAppliesServiceRegistryJSON(t *testing.T) {
	registryJSON := `{"services":[{"name":"artifact-server-proxy","capability":"artifact","baseURL":"http://127.0.0.1:18086","routes":[{"method":"GET","externalPath":"/api/v1/artifacts","upstreamPath":"/api/v1/artifacts","permission":"artifact.read"}]}]}`
	cfg, err := config.Load([]string{
		"APPLIANCE_PROFILE=storage-landns",
		"APPLIANCE_DNS_READY_URL=http://dns-server.dns.svc.cluster.local:8181/ready",
		"APPLIANCE_SERVICE_REGISTRY_JSON=" + registryJSON,
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.ServiceRegistry.Services) != 1 {
		t.Fatalf("ServiceRegistry = %+v, want one service", cfg.ServiceRegistry.Services)
	}
	svc := cfg.ServiceRegistry.Services[0]
	if svc.Name != "artifact-server-proxy" || svc.Capability != appliance.CapabilityArtifact || svc.BaseURL != "http://127.0.0.1:18086" {
		t.Fatalf("service = %+v", svc)
	}
}

func TestValidateRejectsServiceRegistryCapabilityMismatch(t *testing.T) {
	cfg := config.Default()
	cfg.ApplianceProfile = "core"
	cfg.ServiceRegistry.Services = []serviceregistry.Service{{
		Name:       "artifact-server-proxy",
		Capability: appliance.CapabilityArtifact,
		BaseURL:    "http://appliance-registry.artifacts.svc.cluster.local:5000",
		Routes: []serviceregistry.Route{
			{Method: "GET", ExternalPath: "/api/v1/artifact-server/health", UpstreamPath: "/healthz", Permission: "registry.read"},
		},
	}}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "not enabled") {
		t.Fatalf("Validate with capability mismatch = %v, want not enabled error", err)
	}
}

func TestValidateRejectsMalformedServiceRegistryRoute(t *testing.T) {
	cfg := config.Default()
	cfg.ServiceRegistry.Services = []serviceregistry.Service{{
		Name:       "host-agent",
		Capability: appliance.CapabilityHost,
		BaseURL:    "http://127.0.0.1:18086",
		Routes: []serviceregistry.Route{
			{Method: "TRACE", ExternalPath: "api/v1/host/info", UpstreamPath: "/internal/v1/host/info", Permission: ""},
		},
	}}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "serviceRegistry") {
		t.Fatalf("Validate with malformed registry route = %v, want serviceRegistry error", err)
	}
}

func TestLoadConfigFileAndEnvironmentPrecedence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"logLevel":"warn"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load([]string{"APPLIANCE_CONFIG_FILE=" + path, "APPLIANCE_LOG_LEVEL=debug"})
	if err != nil || cfg.LogLevel != "debug" {
		t.Fatalf("file/env override: %q %v", cfg.LogLevel, err)
	}
	if _, err = config.Load([]string{"APPLIANCE_CONFIG_FILE=" + path + ".missing"}); err == nil {
		t.Fatal("missing file accepted")
	}
	if err = os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = config.Load([]string{"APPLIANCE_CONFIG_FILE=" + path}); err == nil {
		t.Fatal("malformed file accepted")
	}
}
