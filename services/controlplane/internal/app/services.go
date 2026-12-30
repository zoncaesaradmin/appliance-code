package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"appliance-code/services/controlplane/internal/appliance"
	"appliance-code/services/controlplane/internal/artifactserver"
	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/auditops"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/authz"
	"appliance-code/services/controlplane/internal/automationruntimeauth"
	"appliance-code/services/controlplane/internal/automationruntimeclient"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/configuration"
	"appliance-code/services/controlplane/internal/dnsrecords"
	"appliance-code/services/controlplane/internal/inference"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/licensing"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/notifications"
	"appliance-code/services/controlplane/internal/operators"
	"appliance-code/services/controlplane/internal/profiles"
	"appliance-code/services/controlplane/internal/registryauth"
	"appliance-code/services/controlplane/internal/roles"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/tokens"
	"appliance-code/services/controlplane/internal/webui"
)

const (
	SessionAudience               = "appliance-api"
	artifactServerAudience        = "artifact-server"
	internalArtifactServerSubject = "appliance-control-plane"
)

type Services struct {
	ApplianceProfile appliance.ResolvedProfile
	Modules          []appliance.ModuleDescriptor

	DB storage.DB

	OperatorUserStore    storage.OperatorUserStore
	OperatorAccountStore storage.OperatorAccountStore
	RoleStore            storage.RoleStore
	AuditStore           storage.AuditStore
	RegistryGrantStore   storage.RegistryGrantStore
	DNSRecordStore       storage.DNSRecordStore
	FocusContentStore    storage.FocusContentStore
	WebUIGrantStore      storage.WebUILaunchGrantStore
	WebUIBridgeStore     storage.WebUIBridgeSessionStore

	Operators            *operators.Service
	Roles                *roles.Service
	Tokens               *tokens.Service
	Sessions             *authn.SessionService
	Authz                *authz.Service
	RegistryAuthorizer   *registryauth.Authorizer
	ArtifactServer       artifactserver.Client
	DNS                  *dnsrecords.Service
	Licensing            *licensing.Service
	Metadata             metadatabundle.Runtime
	Profiles             *profiles.Service
	Notifications        *notifications.Service
	Inference            *inference.Service
	WebUI                *webui.Service
	Configuration        *configuration.Service
	ConfigurationArchive configuration.ArchiveService

	Keys     *keys.Material
	Audit    *audit.Recorder
	AuditOps *auditops.Service
}

type dnsBootstrapper interface {
	BootstrapSelf(context.Context) error
}

func WireServices(cfg config.Config, logger logging.Logger) (*Services, error) {
	if err := cfg.LoadMetadata(); err != nil {
		return nil, err
	}
	resolved, err := cfg.ResolveProfile()
	if err != nil {
		return nil, fmt.Errorf("app: resolving appliance profile: %w", err)
	}
	return wireServices(cfg, resolved, logger)
}

func wireServices(cfg config.Config, resolved appliance.ResolvedProfile, logger logging.Logger) (*Services, error) {
	provider, err := storageProviderFor(cfg)
	if err != nil {
		return nil, err
	}
	return wireServicesWithStorageProvider(cfg, resolved, logger, provider)
}

func wireServicesWithStorageProvider(cfg config.Config, resolved appliance.ResolvedProfile, logger logging.Logger, provider StorageProvider) (*Services, error) {
	resolvedModules, err := cfg.ResolveModules(resolved)
	if err != nil {
		return nil, fmt.Errorf("app: resolving modules: %w", err)
	}
	artifactEnabled := appliance.ModuleEnabled(resolvedModules, appliance.ModuleNameArtifactRegistry)
	dnsEnabled := appliance.ModuleEnabled(resolvedModules, appliance.ModuleNameLANDNS)
	inferenceEnabled := appliance.ModuleEnabled(resolvedModules, appliance.ModuleNameInferenceRuntime)
	ctx := context.Background()
	stores, err := provider.Open(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("app: opening storage: %w", err)
	}
	db := stores.DB

	roleStore := stores.RoleStore
	operatorStore := stores.OperatorUserStore
	operatorAccountStore := stores.OperatorAccountStore
	if err := storage.WithLockedTask(ctx, db, "controlplane-bootstrap-identities", func(ctx context.Context) error {
		if err := roles.Seed(ctx, roleStore); err != nil {
			return fmt.Errorf("app: seeding roles: %w", err)
		}
		if resolved.Capabilities.Enabled(appliance.CapabilityGuestAccess) {
			if err := ensureGuestOperator(ctx, db, operatorStore, roleStore); err != nil {
				return fmt.Errorf("app: ensuring guest user: %w", err)
			}
		}
		return nil
	}); err != nil {
		db.Close()
		return nil, err
	}
	keyMaterial, err := keys.LoadOrGenerate(cfg.KeysDir())
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("app: loading key material: %w", err)
	}

	tokenStore := stores.TokenStore
	sessionStore := stores.SessionStore
	throttleStore := stores.ThrottleStore
	auditStore := stores.AuditStore
	operationsStore := stores.OperationsStore
	registryGrantStore := stores.RegistryGrantStore
	dnsRecordStore := stores.DNSRecordStore
	licensingStore := stores.LicensingStore
	recorder := audit.NewRecorder(auditStore)
	capabilityCatalog, err := appliance.CapabilityCatalogFromMetadata(cfg.Metadata.Capabilities)
	if err != nil {
		db.Close()
		return nil, err
	}
	licensingSvc := licensing.NewService(db, licensingStore, recorder, capabilityCatalog)
	auditOps, err := auditops.NewService(auditStore, operationsStore, cfg.DataDir, cfg.AuditRetentionDays, logger)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("app: initializing audit ops: %w", err)
	}
	var sharedObjects *blobstore.Client
	if cfg.Database.Driver == "postgres" {
		sharedObjects, err = blobstore.New(cfg.BlobStorageEndpoint, "appliance-internal", cfg.BlobStorageAccessKey, cfg.BlobStorageSecretKey, cfg.BlobStorageRegion)
		if err == nil {
			err = sharedObjects.EnsureBucket(ctx)
		}
		if err == nil {
			err = auditOps.UseSharedStorage(db, sharedObjects, stores.MaintenanceStore)
		}
		if err == nil {
			err = storage.WithLockedTask(ctx, db, "controlplane-metadata", func(ctx context.Context) error {
				return metadatabundle.MigrateLegacyArchives(ctx, stores.MetadataStore, sharedObjects, cfg.DataDir)
			})
		}
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("app: shared control-plane storage: %w", err)
		}
	}
	var metadataSvc metadatabundle.Runtime
	if strings.TrimSpace(cfg.AutomationRuntimeBaseURL) != "" {
		metadataSvc, err = automationruntimeclient.New(cfg.AutomationRuntimeBaseURL, nil, automationruntimeauth.TokenFromPepper(keyMaterial.APITokenPepper))
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("app: initializing automation runtime client: %w", err)
		}
	} else {
		metadataStore := stores.MetadataStore
		if sharedObjects != nil {
			metadataSvc, err = metadatabundle.NewSharedService(db, metadataStore, recorder, auditOps, cfg.DataDir, sharedObjects)
		} else {
			metadataSvc, err = metadatabundle.NewService(db, metadataStore, recorder, auditOps, cfg.DataDir)
		}
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("app: initializing metadata bundle: %w", err)
		}
	}
	profilesSvc := profiles.NewService(db, licensingStore, licensingSvc, metadataSvc, recorder, string(resolved.Name), profiles.CompleteBundleChecker{})
	notificationsSvc := notifications.NewService(licensingSvc, licensingStore)

	var artifactServerClient artifactserver.Client
	var registryAuthorizer *registryauth.Authorizer
	if artifactEnabled {
		registryAuthorizer = registryauth.NewAuthorizer(registryGrantStore, roleStore)
		if cfg.ArtifactServerBaseURL != "" {
			artifactServerClient = artifactserver.NewHTTPClient(cfg.ArtifactServerBaseURL, nil, newInternalArtifactServerRequestEditor(keyMaterial, cfg.CanonicalOrigin))
		} else if cfg.ArtifactServerAllowFake {
			artifactServerClient = artifactserver.NewFake()
		} else {
			db.Close()
			return nil, fmt.Errorf("app: artifact capability requires a real artifact-server base URL")
		}
	}

	focusContentStore := stores.FocusContentStore
	webuiGrantStore := stores.WebUIGrantStore
	webuiBridgeStore := stores.WebUIBridgeStore
	var inferenceSvc *inference.Service
	var webuiSvc *webui.Service
	if inferenceEnabled {
		var scheduler inference.NodeScheduler
		// The control plane is the sole scheduler in a cluster. Unit tests and
		// the supported legacy single-node development mode do not have a pod
		// service-account, so retain the local manager path there.
		if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
			scheduler, err = inference.NewInClusterScheduler("inference")
			if err != nil {
				db.Close()
				return nil, fmt.Errorf("app: wiring Kubernetes inference scheduler: %w", err)
			}
		}
		inferenceSvc, err = inference.New(inference.Config{
			BaseURL: cfg.InferenceGatewayBaseURL, Package: cfg.InferenceRuntimePackage,
			Engine: cfg.InferenceEngine, Architecture: cfg.InferenceArchitecture,
		}, nil, scheduler)
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("app: wiring inference management: %w", err)
		}
		webuiSvc, err = webui.New(webuiGrantStore, webuiBridgeStore, operatorStore, sessionStore, authz.NewService(roleStore), keyMaterial.RefreshPepper)
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("app: wiring WebUI grants: %w", err)
		}
	}
	operatorsSvc := operators.NewService(db, operatorStore, operatorAccountStore, roleStore, tokenStore, sessionStore, throttleStore, recorder, keyMaterial)
	rolesSvc := roles.NewService(db, roleStore, operatorStore, recorder)
	tokensSvc := tokens.NewService(db, tokenStore, recorder, keyMaterial)

	var dnsSvc *dnsrecords.Service
	if dnsEnabled {
		var syncer dnsrecords.ZoneSyncer
		if cfg.DNSAllowFakeZoneSync {
			syncer = &dnsrecords.MemoryZoneSyncer{}
		} else {
			var err error
			syncer, err = dnsrecords.NewInClusterConfigMapZoneSyncer(cfg.DNSConfigMapNamespace, cfg.DNSConfigMapName)
			if err != nil {
				db.Close()
				return nil, fmt.Errorf("app: wiring dns zone syncer: %w", err)
			}
		}
		dnsSvc = dnsrecords.NewService(dnsRecordStore, db, syncer, recorder, dnsrecords.Config{
			Zone:               cfg.DNSZoneName,
			ConfigMapNamespace: cfg.DNSConfigMapNamespace,
			ConfigMapName:      cfg.DNSConfigMapName,
			BootstrapHostname:  cfg.DNSBootstrapHostname,
			BootstrapIPv4:      cfg.DNSBootstrapIPv4,
		})
		// Reconcile (and optionally seed) the zone. Default install leaves
		// bootstrap hostname/IP empty so no product A record is created;
		// records come from the DNS API/UI or peer publish. During fresh
		// install, the DNS support namespace/RBAC may still be converging,
		// so zone sync failure must not block ace-control startup.
		if err := bootstrapDNS(ctx, logger, dnsSvc); err != nil {
			db.Close()
			return nil, fmt.Errorf("app: reconciling dns zone: %w", err)
		}
	}

	var reconcileDNS func(context.Context) error
	if dnsSvc != nil {
		reconcileDNS = dnsSvc.ReconcileZone
	}
	configurationSvc, err := configuration.NewService(configuration.Stores{
		DB:           db,
		Revisions:    stores.ConfigurationStore,
		Licensing:    licensingStore,
		DNS:          dnsRecordStore,
		Metadata:     stores.MetadataStore,
		ReconcileDNS: reconcileDNS,
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("app: wiring configuration revisions: %w", err)
	}
	var archiveTarget configuration.ArchiveTarget = configuration.FileArchiveTarget{Root: filepath.Join(cfg.DataDir, "configuration-archives")}
	if cfg.SharedControlPlaneState && sharedObjects != nil && strings.EqualFold(strings.TrimSpace(cfg.ConfigurationArchiveTarget), "file") {
		archiveTarget = configuration.S3ArchiveTarget{Client: sharedObjects, Prefix: cfg.ConfigurationArchivePrefix}
	} else if strings.EqualFold(strings.TrimSpace(cfg.ConfigurationArchiveTarget), "s3") {
		archiveClient, archiveErr := blobstore.New(cfg.ConfigurationArchiveEndpoint, cfg.ConfigurationArchiveBucket, cfg.ConfigurationArchiveAccessKey, cfg.ConfigurationArchiveSecretKey, cfg.ConfigurationArchiveRegion)
		if archiveErr != nil {
			db.Close()
			return nil, fmt.Errorf("app: wiring configuration archive target: %w", archiveErr)
		}
		archiveTarget = configuration.S3ArchiveTarget{Client: archiveClient, Prefix: cfg.ConfigurationArchivePrefix}
	}
	configurationArchive := configuration.ArchiveService{
		Revisions: stores.ConfigurationStore,
		Config:    configurationSvc,
		Keys:      keyMaterial,
		// ArchiveTarget is deliberately storage-neutral: appliance profiles use
		// a local protected directory, while cloud profiles use a dedicated
		// S3-compatible prefix with separately scoped credentials.
		Target: archiveTarget,
	}

	return &Services{
		ApplianceProfile:     resolved,
		Modules:              resolvedModules,
		DB:                   db,
		OperatorUserStore:    operatorStore,
		OperatorAccountStore: operatorAccountStore,
		RoleStore:            roleStore,
		AuditStore:           auditStore,
		RegistryGrantStore:   registryGrantStore,
		DNSRecordStore:       dnsRecordStore,
		FocusContentStore:    focusContentStore,
		WebUIGrantStore:      webuiGrantStore,
		WebUIBridgeStore:     webuiBridgeStore,
		Operators:            operatorsSvc,
		Roles:                rolesSvc,
		Tokens:               tokensSvc,
		Sessions:             authn.NewSessionService(db, operatorStore, sessionStore, throttleStore, recorder, keyMaterial, cfg.CanonicalOrigin, SessionAudience),
		Authz:                authz.NewService(roleStore),
		RegistryAuthorizer:   registryAuthorizer,
		ArtifactServer:       artifactServerClient,
		DNS:                  dnsSvc,
		Licensing:            licensingSvc,
		Metadata:             metadataSvc,
		Profiles:             profilesSvc,
		Notifications:        notificationsSvc,
		Inference:            inferenceSvc,
		WebUI:                webuiSvc,
		Configuration:        configurationSvc,
		ConfigurationArchive: configurationArchive,
		Keys:                 keyMaterial,
		Audit:                recorder,
		AuditOps:             auditOps,
	}, nil
}

func ensureGuestOperator(ctx context.Context, db storage.DB, operatorStore storage.OperatorUserStore, roleStore storage.RoleStore) error {
	guest, err := operatorStore.GetByUsername(ctx, authn.GuestUsername)
	if err == nil {
		return roleStore.AssignOperatorRole(ctx, guest.ID, roles.GuestRoleID)
	}
	if !errors.Is(err, storage.ErrNotFound) {
		return err
	}

	now := time.Now().UTC()
	guest = storage.OperatorUser{
		ID: uuid.Must(uuid.NewV7()).String(), Username: authn.GuestUsername, DisplayName: "Guest",
		State: storage.OperatorUserStateActive, CredentialVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	return db.WithTx(ctx, func(ctx context.Context) error {
		if err := operatorStore.Create(ctx, guest); err != nil {
			return err
		}
		return roleStore.AssignOperatorRole(ctx, guest.ID, roles.GuestRoleID)
	})
}

func bootstrapDNS(ctx context.Context, logger logging.Logger, svc dnsBootstrapper) error {
	if svc == nil {
		return nil
	}
	if err := svc.BootstrapSelf(ctx); err != nil {
		if logger != nil {
			logger.Warnw("dns zone bootstrap deferred until dns support is ready", "error", err.Error())
		}
		return nil
	}
	return nil
}

func newInternalArtifactServerRequestEditor(keyMaterial *keys.Material, issuer string) func(*http.Request) error {
	return func(req *http.Request) error {
		access, err := internalArtifactServerAccess(req.URL.Path)
		if err != nil {
			return err
		}
		if len(access) == 0 {
			return nil
		}
		token, _, err := registryauth.IssueToken(
			keyMaterial.RegistryPrivateKey,
			keyMaterial.RegistryKeyID,
			issuer,
			internalArtifactServerSubject,
			artifactServerAudience,
			uuid.Must(uuid.NewV7()).String(),
			access,
		)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
}

func internalArtifactServerAccess(path string) ([]registryauth.AccessEntry, error) {
	switch {
	case path == "/v2" || path == "/v2/":
		return nil, nil
	case path == "/v2/_catalog":
		// The in-cluster artifact-server service challenges catalog reads
		// with the repository::pull scope shape. A registry-scoped
		// catalog token is rejected there, even though the public ingress
		// path may allow anonymous catalog reads.
		return []registryauth.AccessEntry{{
			Type:    "repository",
			Name:    "",
			Actions: []string{"pull"},
		}}, nil
	case strings.HasSuffix(path, "/tags/list"):
		return pullAccessForArtifactServerPath(path, "/tags/list")
	case strings.Contains(path, "/referrers/"):
		return pullAccessForArtifactServerPath(path, "/referrers/")
	default:
		return nil, fmt.Errorf("unsupported artifact-server path %q", path)
	}
}

func pullAccessForArtifactServerPath(path, suffix string) ([]registryauth.AccessEntry, error) {
	repoPath := strings.TrimPrefix(path, "/v2/")
	if repoPath == path {
		return nil, fmt.Errorf("unsupported artifact-server path %q", path)
	}
	if strings.HasSuffix(path, suffix) {
		repoPath = strings.TrimSuffix(repoPath, suffix)
	} else {
		idx := strings.Index(repoPath, suffix)
		if idx < 0 {
			return nil, fmt.Errorf("unsupported artifact-server path %q", path)
		}
		repoPath = repoPath[:idx]
	}
	repository, err := url.PathUnescape(repoPath)
	if err != nil {
		return nil, fmt.Errorf("unescape repository path %q: %w", repoPath, err)
	}
	repository, err = registryauth.NormalizeRepositoryName(repository)
	if err != nil {
		return nil, err
	}
	return []registryauth.AccessEntry{{
		Type:    "repository",
		Name:    repository,
		Actions: []string{"pull"},
	}}, nil
}
