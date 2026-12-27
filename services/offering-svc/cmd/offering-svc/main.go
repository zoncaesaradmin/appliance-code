package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync/atomic"
	"syscall"
	"time"

	"appliance-code/sdk/golang/approval"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/sdk/golang/servicehealth/zonappgrant"
	"appliance-code/services/offering-svc/application"
	"appliance-code/services/offering-svc/internal/commerce"
	"appliance-code/services/offering-svc/internal/foundation"
	"appliance-code/services/offering-svc/internal/geoclient"
	"appliance-code/services/offering-svc/internal/httpapi"
	"appliance-code/services/offering-svc/internal/identityclient"
	"appliance-code/services/offering-svc/internal/payments"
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
	commerceEnabled, err := commerceEnabledFromEnv()
	if err != nil {
		return err
	}
	initialized := new(atomic.Bool)
	var runtime *application.Runtime
	ready := servicehealth.SchemaReadiness(initialized, func(ctx context.Context) error {
		if err := db.PingContext(ctx); err != nil {
			return err
		}
		return runtime.Ready(ctx)
	})
	runtime, appContext, err := composeRuntime(db, directory, policy, commerceEnabled, ready)
	if err != nil {
		return err
	}
	handler := httpapi.Scoped(runtime)
	initialize := func(ctx context.Context) error {
		return (servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}).Wait(ctx, func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return err
			}
			return runtime.Initialize(ctx)
		}, func(_ error, retryIn time.Duration) {
			logger.Warn("database_initialization_retry", "retry_in", retryIn.String())
		})
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if appContext != nil {
		addr := os.Getenv("OFFERING_SVC_APP_CONTEXT_ADDR")
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			return errors.New("cannot bind provider app context listener")
		}
		server := &http.Server{
			Handler: appContext, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
		}
		defer server.Close()
		go func() {
			if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
				logger.Error("provider_app_context_listener_stopped")
				cancel()
			}
		}()
	}
	return servicehealth.Serve(ctx, getenv("OFFERING_SVC_LISTEN_ADDR", ":8080"), buildVersion, handler, initialized, initialize, logger)
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

type customerIdentity interface {
	httpapi.CustomerAccessChecker
	httpapi.MemberRosterReader
}

func customerAccessChecker(origin, key string) (customerIdentity, error) {
	if origin == "" && key == "" {
		return identityclient.Unavailable{}, nil
	}
	client, err := identityclient.New(origin, key)
	if err != nil {
		return nil, errors.New("invalid customer identity API configuration")
	}
	return client, nil
}

// Raw launches retain generic commerce by default; charts set this capability
// explicitly. Invalid values fail startup rather than silently changing routes.
func commerceEnabledFromEnv() (bool, error) {
	value, ok := os.LookupEnv("OFFERING_SVC_COMMERCE_ENABLED")
	if !ok {
		return true, nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, errors.New("invalid OFFERING_SVC_COMMERCE_ENABLED")
	}
	return enabled, nil
}

// composeRuntime binds foundation and application constructors from the same
// compiled metadata used by local verification. Metadata registration precedes
// handler construction; mount/dependency validation finishes before Serve.
func composeRuntime(db *sql.DB, directory foundation.ProviderDirectory, policy approval.Policy, commerceEnabled bool, ready func(context.Context) error) (*application.Runtime, http.Handler, error) {
	definitions, err := foundation.CatalogSlugs()
	if err != nil {
		return nil, nil, errors.New("invalid offering catalog")
	}
	geoOrigin, identityOrigin := os.Getenv("OFFERING_SVC_GEO_URL"), os.Getenv("OFFERING_SVC_IDENTITY_URL")
	bindings, err := zonappgrant.ParseBindings(os.Getenv("ZONAPP_PROVIDER_BINDINGS"))
	if err != nil {
		return nil, nil, err
	}
	var descriptors []application.Descriptor
	var omittedCatalogSlugs []string
	for _, binding := range bindings {
		if !binding.Installed {
			omittedCatalogSlugs = append(omittedCatalogSlugs, binding.Offering)
			continue
		}
		descriptors = append(descriptors, application.Descriptor{CatalogSlug: binding.Offering, Audiences: binding.Audiences})
	}
	appContextEnabled := len(descriptors) > 0
	if appContextEnabled != (os.Getenv("OFFERING_SVC_APP_CONTEXT_ADDR") != "") {
		return nil, nil, errors.New("provider app context listener does not match the selected apps")
	}
	registry, err := foundation.NewModuleRegistry(definitions, application.CatalogModules(descriptors))
	if err != nil {
		return nil, nil, errors.New("invalid offering registry")
	}
	base, err := foundation.NewPostgresStoreWithPolicy(db, directory, registry, policy)
	if err != nil {
		return nil, nil, errors.New("cannot initialize offering store")
	}
	h := httpapi.Handler{Catalog: base, Participation: base, Ready: ready, PaymentPolicy: base}
	effects := map[string]payments.Effect{}
	var zones *geoclient.Client
	var identity customerIdentity
	if commerceEnabled {
		zones, err = geoclient.New(geoOrigin, os.Getenv("OFFERING_SVC_GEO_KEY"))
		if err != nil {
			return nil, nil, errors.New("invalid GeoData configuration")
		}
	}
	identityKey := os.Getenv("OFFERING_SVC_IDENTITY_KEY")
	if commerceEnabled || appContextEnabled {
		identity, err = customerAccessChecker(identityOrigin, identityKey)
		if err != nil {
			return nil, nil, err
		}
	}
	if commerceEnabled {
		store, err := commerce.NewPostgresStore(db, base, zones)
		if err != nil {
			return nil, nil, errors.New("cannot initialize commerce store")
		}
		h.Listings, h.Orders, h.Menus, h.Advertisements, h.CustomerAccess = store, store, store, store, identity
		h.WaterPayments = store
		effects["water-can"] = store.ApplyWaterPayment
		h.ChannelID = getenv("OFFERING_SVC_CHANNEL_ID", "offering-web")
	}
	h.Payments, err = payments.New(db, effects)
	if err != nil {
		return nil, nil, err
	}
	components, err := httpapi.Components(h, commerceEnabled)
	if err != nil {
		return nil, nil, errors.New("cannot initialize offering HTTP handler")
	}
	for i := range components {
		switch components[i].Descriptor.Name {
		case "foundation":
			components[i].Initialize = func(ctx context.Context) error { return foundation.EnsureSchema(ctx, db, omittedCatalogSlugs...) }
		case "payments":
			components[i].Initialize = func(ctx context.Context) error { return payments.EnsureSchema(ctx, db) }
		case "commerce":
			components[i].Initialize = func(ctx context.Context) error { return commerce.EnsureSchema(ctx, db) }
		}
	}
	var appContext http.Handler
	if appContextEnabled {
		key, err := base64.StdEncoding.DecodeString(identityKey)
		if err != nil || len(key) < 32 || identityOrigin == "" {
			return nil, nil, errors.New("provider app context requires application identity")
		}
		appContext = httpapi.ProviderAppContext(base, identity, key, bindings)
		officeAccess, _ := identity.(httpapi.OfficePaymentAccess)
		appContext = httpapi.PaymentAppContext(h.Payments, base, officeAccess, key, bindings, appContext)
	}
	runtime, err := application.New(definitions, components)
	if err != nil {
		return nil, nil, errors.New("cannot compose offering runtime")
	}

	return runtime, appContext, nil
}
