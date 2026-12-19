package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/httpapi"
	"appliance-code/services/provider-svc/internal/provider"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var buildVersion = "development"

func main() { os.Exit(execute()) }

func execute() int {
	file, err := servicehealth.OpenApplicationLog(getenv("PROVIDER_SVC_APPLICATION_LOG_PATH", "/data/zon/logs/provider-svc/application.log"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open provider-svc application log")
		return 1
	}
	defer file.Close()
	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(file, os.Stdout), nil)).With("service", "provider-svc")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger); err != nil {
		// Database and transport errors may contain credentials; log only the
		// startup errors we control, never raw dependency errors.
		logger.Error("service_stopped", "reason", err.Error())
		return 1
	}
	logger.Info("service_stopped")
	return 0
}

func run(ctx context.Context, logger *slog.Logger) error {
	if logger == nil {
		return errors.New("missing service logger")
	}
	databaseURL := os.Getenv("PROVIDER_SVC_DATABASE_URL")
	if databaseURL == "" {
		return errors.New("PROVIDER_SVC_DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("cannot open provider database")
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(2 * time.Minute)

	internalAuth := os.Getenv("PROVIDER_SVC_INTERNAL_AUTH")
	if len(internalAuth) < 32 {
		return errors.New("PROVIDER_SVC_INTERNAL_AUTH must contain at least 32 characters")
	}
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		return errors.New("cannot initialize provider store")
	}
	initialized := new(atomic.Bool)
	ready := servicehealth.SchemaReadiness(initialized, db.PingContext)
	options := httpapi.Handler{Store: store, Ready: ready, InternalAuth: internalAuth}
	if identityURL := os.Getenv("PROVIDER_SVC_IDENTITY_URL"); identityURL != "" {
		identity, err := httpapi.NewHTTPProviderZonityCatalog(identityURL, internalAuth)
		if err != nil {
			return err
		}
		options.ZonityCatalog = identity
		options.EnrollWork = identity.EnrollServiceProvider
	}
	handler, err := httpapi.New(options)
	if err != nil {
		return errors.New("cannot initialize provider HTTP handler")
	}
	initialize := func(ctx context.Context) error {
		return (servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}).Wait(ctx, func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return err
			}
			return provider.EnsureSchema(ctx, db)
		}, func(_ error, retryIn time.Duration) {
			logger.Warn("database_initialization_retry", "retry_in", retryIn.String())
		})
	}
	return servicehealth.Serve(ctx, getenv("PROVIDER_SVC_LISTEN_ADDR", ":8080"), buildVersion, handler, initialized, initialize, logger)
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
