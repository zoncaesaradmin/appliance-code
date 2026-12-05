// Package app wires configuration, logging, storage, and the public/internal
// HTTP servers together and owns the process's start/run/shutdown lifecycle.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/automationruntimeauth"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/httpapi"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/mcp"
	"appliance-code/services/controlplane/internal/reqauth"
	"appliance-code/services/controlplane/internal/storage"
)

// App is the wired, runnable control plane process.
type App struct {
	cfg           config.Config
	logger        logging.Logger
	processLogger logging.Logger
	services      *Services
	public        *http.Server
	internal      *http.Server
	startup       *httpapi.StartupState
}

// readinessAdapter adapts storage.DB to httpapi.ReadinessChecker without
// exposing the rest of the storage surface to the HTTP layer.
type readinessAdapter struct {
	db storage.DB
}

func (r readinessAdapter) Ready(ctx context.Context) error {
	return r.db.Ping(ctx)
}

// New wires every service and builds the public and internal HTTP servers.
// It does not start listening; call Run for that.
func New(cfg config.Config, logger, processLogger logging.Logger) (*App, error) {
	if logger == nil {
		return nil, errors.New("application logger is required")
	}
	if processLogger == nil {
		return nil, errors.New("process logger is required")
	}
	if err := cfg.LoadMetadata(); err != nil {
		return nil, err
	}
	resolved, err := cfg.ResolveProfile()
	if err != nil {
		return nil, err
	}
	services, err := wireServices(cfg, resolved, logger)
	if err != nil {
		return nil, err
	}
	if err := importBootstrapConfiguration(context.Background(), cfg.BootstrapConfigurationPayloadPath, services.Configuration); err != nil {
		services.DB.Close()
		return nil, err
	}
	if _, err := services.Configuration.ReconcileLatest(context.Background()); err != nil && !errors.Is(err, storage.ErrNotFound) {
		services.DB.Close()
		return nil, fmt.Errorf("reconcile persisted configuration: %w", err)
	}
	proxyRegistrations := httpapi.RegistrationsFromRegistry(cfg.ServiceRegistry)
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameGeoDataAPI) {
		geoToken, tokenErr := readInternalTokenFile(cfg.GeoInternalTokenFile)
		if tokenErr != nil {
			services.DB.Close()
			return nil, fmt.Errorf("configure geo data API proxy: %w", tokenErr)
		}
		found := false
		for i := range proxyRegistrations {
			if proxyRegistrations[i].Name == appliance.ModuleNameGeoDataAPI {
				proxyRegistrations[i].InternalToken = geoToken
				found = true
			}
		}
		if !found {
			services.DB.Close()
			return nil, errors.New("configure geo data API proxy: geo module has no service registration")
		}
	}
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameChannelIntegration) {
		found := false
		for i := range proxyRegistrations {
			if proxyRegistrations[i].Name == appliance.ModuleNameChannelIntegration {
				proxyRegistrations[i].InternalToken = automationruntimeauth.TokenFromPepper(services.Keys.APITokenPepper)
				found = true
			}
		}
		if !found {
			services.DB.Close()
			return nil, errors.New("configure channel integration proxy: channel-integration module has no service registration")
		}
	}

	startup := &httpapi.StartupState{}
	startup.MarkStarted()

	authDeps := reqauth.Deps{
		Sessions: services.Sessions, Tokens: services.Tokens, Authz: services.Authz,
		Operators: services.Operators, Roles: services.Roles, OperatorAccounts: services.OperatorAccountStore,
	}
	deps := httpapi.Deps{
		Logger: logger,
		Auth:   authDeps,
		AuthH:  &httpapi.AuthHandlers{Sessions: services.Sessions, Operators: services.Operators, Roles: services.Roles, OperatorUserStore: services.OperatorUserStore, OperatorAccountStore: services.OperatorAccountStore},
		SetupH: &httpapi.SetupHandlers{DB: services.DB, OperatorUserStore: services.OperatorUserStore, OperatorAccountStore: services.OperatorAccountStore, RoleStore: services.RoleStore, Operators: services.Operators},
		CapabilitiesH: &httpapi.CapabilitiesHandlers{
			Profile:      services.ApplianceProfile.Name,
			Capabilities: services.ApplianceProfile.Capabilities,
		},
		IdentityH: &httpapi.IdentityHandlers{
			ApplianceName:   cfg.ApplianceName,
			DNSZone:         cfg.DNSZoneName,
			NodeIPv4:        cfg.NodeIPv4,
			CanonicalOrigin: cfg.CanonicalOrigin,
			CACertPath:      cfg.TLSCACertPath,
		},
		ForwardAuthH: &httpapi.ForwardAuthHandlers{
			Auth: authDeps, Audit: services.Audit, Capabilities: services.ApplianceProfile.Capabilities,
		},
		OperatorsH:     &httpapi.OperatorHandlers{Operators: services.Operators, Roles: services.Roles},
		RolesH:         &httpapi.RoleHandlers{Roles: services.Roles},
		TokensH:        &httpapi.TokenHandlers{Tokens: services.Tokens, Operators: services.Operators},
		LANDNSPublishH: &httpapi.LANDNSPublishHandlers{Audit: services.Audit},
		LicensingH:     &httpapi.LicensingHandlers{Licensing: services.Licensing},
		SetupStateH: &httpapi.SetupStateHandlers{
			Licensing: services.Licensing, Profiles: services.Profiles, Metadata: services.Metadata,
			Notifications: services.Notifications, RuntimeProfile: string(services.ApplianceProfile.Name),
		},
		NotificationsH: &httpapi.NotificationHandlers{Notifications: services.Notifications, Audit: services.Audit},
		FocusContentH:  &httpapi.FocusContentHandlers{Store: services.FocusContentStore, Audit: services.Audit},
		ProfilesH:      &httpapi.ProfileHandlers{Profiles: services.Profiles},
		MetadataH:      &httpapi.MetadataBundleHandlers{Metadata: services.Metadata},
		ConfigurationH: &httpapi.ConfigurationHandlers{Configuration: services.Configuration, Archives: services.ConfigurationArchive},
		AuditH: &httpapi.AuditHandlers{
			Store: services.AuditStore, Ops: services.AuditOps, CursorKey: services.Keys.CursorHMACKey,
		},
		MCPHandler: mcp.NewHandler(authDeps, cfg.CanonicalOrigin),
		ProxiedServices: append(proxyRegistrations,
			httpapi.ServiceProxyRegistration{
				Name: appliance.ModuleNameHostAgent, Capability: appliance.CapabilityHost,
				BaseURL:       "http://host-agent.ace-apps.svc.cluster.local:8080",
				InternalToken: automationruntimeauth.TokenFromPepper(services.Keys.APITokenPepper),
				Routes: []httpapi.ServiceProxyRoute{
					{Method: "POST", ExternalPath: "/api/v1/system-backups", UpstreamPath: "/internal/v1/system-backups", Permission: "system.operate"},
					{Method: "GET", ExternalPath: "/api/v1/system-backups/{id}", UpstreamPath: "/internal/v1/system-backups/{id}", Permission: "system.read"},
					{Method: "POST", ExternalPath: "/api/v1/system-backups/{id}/restore", UpstreamPath: "/internal/v1/system-backups/{id}/restore", Permission: "system.operate"},
				},
			},
		),
		Audit: services.Audit,
	}
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameInferenceRuntime) {
		deps.AIProxy, err = httpapi.NewAIProxyHandler(logger, cfg.InferenceGatewayBaseURL)
		if err != nil {
			services.DB.Close()
			return nil, fmt.Errorf("building AI proxy: %w", err)
		}
		deps.InferenceH = &httpapi.InferenceHandlers{Inference: services.Inference, Audit: services.Audit}
		deps.WebUIH = &httpapi.WebUIHandlers{WebUI: services.WebUI, Inference: services.Inference, Enabled: cfg.WebUIEnabled, HealthURL: cfg.WebUIHealthURL}
	}
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameArtifactRegistry) {
		deps.RegistryH = &httpapi.RegistryTokenHandlers{
			Auth: authDeps, Operators: services.Operators, Authorizer: services.RegistryAuthorizer,
			Keys: services.Keys, Issuer: cfg.CanonicalOrigin,
		}
		deps.RegistryGrantsH = &httpapi.RegistryGrantHandlers{Grants: services.RegistryGrantStore, Audit: services.Audit}
		deps.RegistryCatalogH = &httpapi.RegistryCatalogHandlers{
			ArtifactServer: services.ArtifactServer, Authorizer: services.RegistryAuthorizer, Operators: services.Operators,
		}
	}
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameFiles) || services.ApplianceProfile.Capabilities.Enabled(appliance.CapabilityVideo) {
		blobClient, err := blobstore.New(cfg.BlobStorageEndpoint, cfg.BlobStorageBucket, cfg.BlobStorageAccessKey, cfg.BlobStorageSecretKey, cfg.BlobStorageRegion)
		if err != nil {
			services.DB.Close()
			return nil, fmt.Errorf("configure blob storage: %w", err)
		}
		if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameFiles) {
			deps.FilesH = &httpapi.FileHandlers{
				Store:           blobClient,
				ObjectPrefix:    cfg.FilesObjectPrefix,
				MaxUploadBytes:  cfg.FilesMaxUploadBytes,
				TransferTimeout: cfg.FilesTransferTimeout,
				Audit:           services.Audit,
				Logger:          logger,
			}
		}
		if services.ApplianceProfile.Capabilities.Enabled(appliance.CapabilityVideo) {
			deps.VideoLibraryH = &httpapi.VideoLibraryHandlers{
				Store:           blobClient,
				ObjectPrefix:    cfg.VideoLibraryObjectPrefix,
				MaxUploadBytes:  cfg.VideoMaxUploadBytes,
				TransferTimeout: cfg.VideoTransferTimeout,
				Audit:           services.Audit,
				Logger:          logger,
			}
		}
	}
	if appliance.ModuleEnabled(services.Modules, appliance.ModuleNameLANDNS) {
		if services.DNS == nil {
			services.DB.Close()
			return nil, fmt.Errorf("building public mux: dns capability enabled but DNS service is nil")
		}
		deps.DNSH = &httpapi.DNSHandlers{DNS: services.DNS}
	}

	publicHandler, err := httpapi.NewPublicMux(deps, services.ApplianceProfile.Capabilities, services.Modules)
	if err != nil {
		services.DB.Close()
		return nil, fmt.Errorf("building public mux: %w", err)
	}
	internalHandler := httpapi.NewInternalMux(logger, readinessAdapter{db: services.DB}, startup)

	public := &http.Server{
		Addr:              cfg.PublicAddr,
		Handler:           publicHandler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    int(cfg.MaxHeaderBytes),
	}
	internal := &http.Server{
		Addr:              cfg.InternalAddr,
		Handler:           internalHandler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    int(cfg.MaxHeaderBytes),
	}

	return &App{
		cfg:           cfg,
		logger:        logger,
		processLogger: processLogger,
		services:      services,
		public:        public,
		internal:      internal,
		startup:       startup,
	}, nil
}

// importBootstrapConfiguration consumes the installer-staged configuration
// payload before the public API is made available. A missing optional file is
// normal after zonctl has deleted the one-shot Secret; any present file must
// be valid and is imported only through the same clean-target service used by
// the authenticated operator API.
func importBootstrapConfiguration(ctx context.Context, path string, service interface {
	Import(context.Context, []byte, string) (storage.ConfigurationRevision, error)
}) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	payload, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read bootstrap configuration payload: %w", err)
	}
	if len(payload) == 0 {
		return errors.New("bootstrap configuration payload is empty")
	}
	if _, err := service.Import(ctx, payload, "installer-bootstrap"); err != nil {
		return fmt.Errorf("import bootstrap configuration: %w", err)
	}
	return nil
}

// Run starts both listeners and blocks until ctx is cancelled, then drains
// both servers within the configured shutdown timeout before returning.
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 2)

	if a.services != nil && a.services.AuditOps != nil {
		a.services.AuditOps.StartMaintenance(ctx, time.Hour)
	}
	go func() {
		a.processLogger.Infow("public listener starting", "addr", a.cfg.PublicAddr)
		if err := a.public.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("public listener: %w", err)
			return
		}
		errCh <- nil
	}()

	go func() {
		a.processLogger.Infow("internal listener starting", "addr", a.cfg.InternalAddr)
		if err := a.internal.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("internal listener: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		a.processLogger.Info("shutdown signal received, draining")
	case err := <-errCh:
		if err != nil {
			a.shutdown()
			return err
		}
	}

	return a.shutdown()
}

func (a *App) shutdown() error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
	defer cancel()

	var errs []error
	if err := a.public.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("shutting down public listener: %w", err))
	}
	if err := a.internal.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("shutting down internal listener: %w", err))
	}
	if err := a.services.DB.Close(); err != nil {
		errs = append(errs, fmt.Errorf("closing storage: %w", err))
	}

	return errors.Join(errs...)
}
