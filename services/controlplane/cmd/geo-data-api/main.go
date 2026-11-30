package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/geodata"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	closeLog, err := configureLog()
	if err != nil {
		fmt.Fprintln(os.Stderr, "geo-data-api:", err)
		os.Exit(1)
	}
	defer closeLog()
	if err := run(); err != nil {
		log.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func configureLog() (func(), error) {
	path := strings.TrimSpace(os.Getenv("GEO_LOG_PATH"))
	if path == "" {
		log.SetOutput(os.Stderr)
		return func() {}, nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	log.SetOutput(io.MultiWriter(os.Stderr, file))
	return func() { _ = file.Close() }, nil
}

func secretFile(env string) (string, error) {
	path := strings.TrimSpace(os.Getenv(env))
	if path == "" {
		return "", fmt.Errorf("%s is required", env)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", env, err)
	}
	value := strings.TrimSpace(string(content))
	if value == "" {
		return "", fmt.Errorf("%s is empty", env)
	}
	return value, nil
}

type snapshotBlobStore struct{ client *blobstore.Client }

var _ geodata.SnapshotObjectStore = snapshotBlobStore{}

func (s snapshotBlobStore) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) (geodata.SnapshotObject, error) {
	object, err := s.client.Put(ctx, key, body, size, contentType)
	if err != nil {
		return geodata.SnapshotObject{}, err
	}
	return geodata.SnapshotObject{Key: object.Key, Size: object.Size}, nil
}

func (s snapshotBlobStore) List(ctx context.Context, prefix string) ([]string, error) {
	result, err := s.client.ListAll(ctx, strings.Trim(prefix, "/")+"/")
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(result.Objects))
	for _, object := range result.Objects {
		keys = append(keys, object.Key)
	}
	return keys, nil
}

func (s snapshotBlobStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	response, _, err := s.client.Get(ctx, key, "")
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

func snapshotStoreFromEnv() (geodata.SnapshotObjectStore, string, error) {
	endpoint := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_BUCKET"))
	region := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_REGION"))
	prefix := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_PREFIX"))
	accessKeyFile := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_ACCESS_KEY_FILE"))
	secretKeyFile := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_SECRET_KEY_FILE"))
	configured := endpoint != "" || bucket != "" || region != "" || prefix != "" || accessKeyFile != "" || secretKeyFile != ""
	if !configured {
		return nil, "", nil
	}
	if endpoint == "" || bucket == "" || accessKeyFile == "" || secretKeyFile == "" {
		return nil, "", errors.New("geo snapshot storage requires endpoint, bucket, access key file, and secret key file")
	}
	accessKey, err := readSecretPath(accessKeyFile, "GEO_SNAPSHOT_STORAGE_ACCESS_KEY_FILE")
	if err != nil {
		return nil, "", err
	}
	secretKey, err := readSecretPath(secretKeyFile, "GEO_SNAPSHOT_STORAGE_SECRET_KEY_FILE")
	if err != nil {
		return nil, "", err
	}
	client, err := blobstore.New(endpoint, bucket, accessKey, secretKey, region)
	if err != nil {
		return nil, "", fmt.Errorf("configure geo snapshot storage: %w", err)
	}
	if prefix == "" {
		prefix = "geo/zones"
	}
	return snapshotBlobStore{client: client}, prefix, nil
}

func readSecretPath(path, label string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", label, err)
	}
	value := strings.TrimSpace(string(content))
	if value == "" {
		return "", fmt.Errorf("%s is empty", label)
	}
	return value, nil
}

func run() error {
	databaseURL, err := secretFile("GEO_DATABASE_URL_FILE")
	if err != nil {
		return err
	}
	token, err := secretFile("GEO_INTERNAL_TOKEN_FILE")
	if err != nil {
		return err
	}
	snapshotStore, snapshotPrefix, err := snapshotStoreFromEnv()
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer db.Close()
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(2 * time.Minute)
	store := geodata.PostgresStore{DB: db}
	var projector geodata.ZoneProjector
	identityURL := strings.TrimSpace(os.Getenv("GEO_APPLICATION_IDENTITY_URL"))
	if identityURL != "" {
		identityKey, keyErr := secretFile("GEO_APPLICATION_IDENTITY_KEY_FILE")
		if keyErr != nil {
			return keyErr
		}
		identityProjector, projectorErr := geodata.NewApplicationIdentityProjector(identityURL, identityKey, &http.Client{Timeout: 10 * time.Second})
		if projectorErr != nil {
			return fmt.Errorf("configure application identity projection: %w", projectorErr)
		}
		projector = identityProjector
	}
	handler, err := geodata.NewHandlerWithSnapshotStoreAndProjector(store, token, snapshotStore, snapshotPrefix, projector)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(os.Getenv("GEO_LISTEN_ADDR"))
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	log.Printf("listening on %s", addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()
	log.Printf("geo data API started on %s; waiting for database readiness", addr)
	if err := waitForSchema(ctx, db); err != nil {
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	log.Printf("geo schema is current")
	if projector != nil {
		if err := (servicehealth.RetryPolicy{
			InitialDelay:   time.Second,
			MaxDelay:       30 * time.Second,
			AttemptTimeout: 15 * time.Second,
		}).Wait(ctx, func(ctx context.Context) error {
			return geodata.SynchronizeZones(ctx, store, projector)
		}, func(err error, retryIn time.Duration) {
			log.Printf("application discovery projection unavailable; retrying in %s: %v", retryIn, err)
		}); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
		log.Printf("application discovery projection is current")
	}
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	case err := <-errs:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve geo API: %w", err)
	}
}

func waitForSchema(ctx context.Context, db *sql.DB) error {
	return (servicehealth.RetryPolicy{
		InitialDelay:   time.Second,
		MaxDelay:       30 * time.Second,
		AttemptTimeout: 2 * time.Minute,
	}).Wait(ctx, func(ctx context.Context) error {
		schemaCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		return geodata.ApplySchema(schemaCtx, db)
	}, func(err error, retryIn time.Duration) {
		log.Printf("geo database unavailable; retrying in %s: %v", retryIn, err)
	})
}
