package automationruntimeapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/auditops"
	"appliance-code/services/controlplane/internal/automationruntimeapi"
	"appliance-code/services/controlplane/internal/automationruntimeauth"
	"appliance-code/services/controlplane/internal/automationruntimeconfig"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
)

type App struct {
	cfg           automationruntimeconfig.Config
	logger        logging.Logger
	processLogger logging.Logger
	db            storage.DB
	server        *http.Server
	auditOps      *auditops.Service
}

func New(cfg automationruntimeconfig.Config, logger, processLogger logging.Logger) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		return nil, errors.New("application logger is required")
	}
	if processLogger == nil {
		return nil, errors.New("process logger is required")
	}
	ctx := context.Background()
	var db *sqlstore.DB
	var err error
	if cfg.DatabaseDSN != "" {
		db, err = sqlstore.OpenPostgres(ctx, cfg.DatabaseDSN, 10, 2, time.Minute*5)
	} else {
		db, err = sqlstore.OpenSQLite(automationruntimeconfig.SQLitePath(cfg.DataDir))
	}
	if err != nil {
		return nil, fmt.Errorf("automation runtime: opening storage: %w", err)
	}
	if err := db.EnsureSchema(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("automation runtime: initializing schema: %w", err)
	}
	apiTokenPepper, err := keys.LoadAPITokenPepper(cfg.DataDir + "/keys")
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("automation runtime: loading key material: %w", err)
	}
	auditStore := sqlstore.NewAuditStore(db)
	operationsStore := sqlstore.NewOperationsStore(db)
	auditOps, err := auditops.NewService(auditStore, operationsStore, cfg.DataDir, cfg.AuditRetentionDays, logger)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("automation runtime: initializing audit ops: %w", err)
	}
	recorder := audit.NewRecorder(auditStore)
	var metadataSvc *metadatabundle.Service
	if cfg.DatabaseDSN != "" {
		var objects *blobstore.Client
		objects, err = blobstore.New(cfg.BlobEndpoint, "appliance-internal", cfg.BlobAccessKey, cfg.BlobSecretKey, cfg.BlobRegion)
		if err == nil {
			err = objects.EnsureBucket(ctx)
		}
		if err == nil {
			err = auditOps.UseSharedStorage(db, objects, sqlstore.NewMaintenanceStore(db))
		}
		if err == nil {
			metadataSvc, err = metadatabundle.NewSharedService(db, sqlstore.NewMetadataBundleStore(db), recorder, auditOps, cfg.DataDir, objects)
		}
	} else {
		metadataSvc, err = metadatabundle.NewService(db, sqlstore.NewMetadataBundleStore(db), recorder, auditOps, cfg.DataDir)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("automation runtime: initializing metadata bundle: %w", err)
	}
	handler := automationruntimeapi.NewMux(automationruntimeapi.Deps{
		Logger:        logger,
		Metadata:      metadataSvc,
		InternalToken: automationruntimeauth.TokenFromPepper(apiTokenPepper),
		Ready:         dbReady{db},
	})
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    int(cfg.MaxHeaderBytes),
	}
	return &App{cfg: cfg, logger: logger, processLogger: processLogger, db: db, server: server, auditOps: auditOps}, nil
}

type dbReady struct{ db storage.DB }

func (r dbReady) Ready(ctx context.Context) error { return r.db.Ping(ctx) }

func (a *App) Run(ctx context.Context) error {
	defer a.db.Close()
	if a.cfg.DatabaseDSN != "" {
		defer a.auditOps.StartMaintenance(ctx, time.Hour)()
	}
	errCh := make(chan error, 1)
	go func() {
		a.processLogger.Infow("automation runtime listener starting", "addr", a.cfg.Addr)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
		defer cancel()
		err := a.server.Shutdown(shutdownCtx)
		return err
	case err := <-errCh:
		return err
	}
}
