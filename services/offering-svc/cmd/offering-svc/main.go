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

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/geoclient"
	"appliance-code/services/offering-svc/internal/httpapi"
	"appliance-code/services/offering-svc/internal/identityclient"
	"appliance-code/services/offering-svc/internal/providerclient"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var buildVersion = "development"

func main() { os.Exit(execute()) }

func execute() int {
	file, err := servicehealth.OpenApplicationLog(getenv("OFFERING_SVC_APPLICATION_LOG_PATH", "/data/zon/logs/offering-svc/application.log"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open offering-svc application log")
		return 1
	}
	defer file.Close()
	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(file, os.Stdout), nil)).With("service", "offering-svc")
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
	databaseURL := os.Getenv("OFFERING_SVC_DATABASE_URL")
	if databaseURL == "" {
		return errors.New("OFFERING_SVC_DATABASE_URL is required")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("cannot open offering database")
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(2 * time.Minute)
	policy, err := approval.LoadFile(os.Getenv("ZON_APPROVAL_POLICY_PATH"))
	if err != nil {
		return errors.New("invalid approval policy configuration")
	}

	directory, err := providerclient.New(os.Getenv("OFFERING_SVC_PROVIDER_URL"), os.Getenv("OFFERING_SVC_INTERNAL_AUTH"))
	if err != nil {
		return errors.New("invalid provider API configuration")
	}
	base, err := foundation.NewPostgresStoreWithPolicy(db, directory, nil, policy)
	if err != nil {
		return errors.New("cannot initialize offering store")
	}
	zones, err := geoclient.New(os.Getenv("OFFERING_SVC_GEO_URL"), os.Getenv("OFFERING_SVC_GEO_KEY"))
	if err != nil {
		return errors.New("invalid coverage GeoData configuration")
	}
	store, err := commerce.NewPostgresStore(db, base, zones)
	if err != nil {
		return errors.New("cannot initialize commerce store")
	}
	customerAccess, err := customerAccessChecker(os.Getenv("OFFERING_SVC_IDENTITY_URL"), os.Getenv("OFFERING_SVC_IDENTITY_KEY"))
	if err != nil {
		return err
	}
	initialized := new(atomic.Bool)
	ready := servicehealth.SchemaReadiness(initialized, db.PingContext)
	handler, err := httpapi.New(httpapi.Handler{CustomerAccess: customerAccess, Catalog: base, Listings: store, Orders: store, Participation: base, Ready: ready, ChannelID: getenv("OFFERING_SVC_CHANNEL_ID", "offering-web")})
	if err != nil {
		return errors.New("cannot initialize offering HTTP handler")
	}
	initialize := func(ctx context.Context) error {
		return (servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}).Wait(ctx, func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return err
			}
			if err := foundation.EnsureSchema(ctx, db); err != nil {
				return err
			}
			return commerce.EnsureSchema(ctx, db)
		}, func(_ error, retryIn time.Duration) {
			logger.Warn("database_initialization_retry", "retry_in", retryIn.String())
		})
	}
	return servicehealth.Serve(ctx, getenv("OFFERING_SVC_LISTEN_ADDR", ":8080"), buildVersion, handler, initialized, initialize, logger)
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func customerAccessChecker(origin, key string) (httpapi.CustomerAccessChecker, error) {
	if origin == "" && key == "" {
		return identityclient.Unavailable{}, nil
	}
	client, err := identityclient.New(origin, key)
	if err != nil {
		return nil, errors.New("invalid customer identity API configuration")
	}
	return client, nil
}
