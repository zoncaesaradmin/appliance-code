package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/provider-svc/internal/httpapi"
	"appliance-code/services/provider-svc/internal/provider"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var buildVersion = "development"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	address := getenv("PROVIDER_SVC_LISTEN_ADDR", ":8080")
	databaseURL := os.Getenv("PROVIDER_SVC_DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "PROVIDER_SVC_DATABASE_URL is required")
		os.Exit(1)
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot open provider database")
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(2 * time.Minute)
	store, err := provider.NewPostgresStore(db)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ready := func(ctx context.Context) error {
		if err := db.PingContext(ctx); err != nil {
			return err
		}
		var version int64
		if err := db.QueryRowContext(ctx, `SELECT version FROM public.provider_schema_migrations WHERE version=1`).Scan(&version); err != nil {
			return err
		}
		if version != 1 {
			return errors.New("provider migration is not ready")
		}
		return nil
	}
	handler, err := httpapi.New(httpapi.Handler{Store: store, Ready: ready, InternalAuth: os.Getenv("PROVIDER_SVC_INTERNAL_AUTH")})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot bind HTTP listener")
		os.Exit(1)
	}
	server := &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() {
		err := (servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}).Wait(ctx, func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return err
			}
			return provider.EnsureSchema(ctx, db)
		}, func(err error, retryIn time.Duration) {
			fmt.Fprintf(os.Stderr, "{\"level\":\"warn\",\"service\":\"provider-svc\",\"event\":\"database_unavailable\",\"retry_in\":%q,\"error\":%q}\n", retryIn.String(), err.Error())
		})
		if err != nil && !errors.Is(err, context.Canceled) {
			fmt.Fprintf(os.Stderr, "provider database initialization stopped: %v\n", err)
		}
	}()
	errs := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errs <- err
	}()
	fmt.Fprintf(os.Stdout, "{\"level\":\"info\",\"service\":\"provider-svc\",\"event\":\"service_started\",\"version\":%q,\"address\":%q}\n", buildVersion, address)
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			os.Exit(1)
		}
	case err := <-errs:
		if err != nil {
			os.Exit(1)
		}
	}
}

func getenv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
