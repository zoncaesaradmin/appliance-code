package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"appliance-code/sdk/golang/geosnapshot"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/controlplane/internal/blobstore"
	"appliance-code/services/controlplane/internal/geodata"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const defaultSnapshotDir = "/data/zon/geo/snapshots"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "migrate-local-snapshots" {
		if err := migrateLocalSnapshots(); err != nil {
			log.Printf("Geo snapshot migration failed: %v", err)
			os.Exit(1)
		}
		return
	}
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

func migrateLocalSnapshots() error {
	if strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_ENDPOINT")) == "" {
		return errors.New("shared snapshot destination is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	source, _, err := localSnapshotStoreFromEnv()
	if err != nil {
		return err
	}
	destination, prefix, err := snapshotStoreFromEnv()
	if err != nil {
		return err
	}
	// The foundation provider's bucket normally exists before Geo starts.
	// Ensure it exists on migration from a previously unused appliance.
	if os.Getenv("GEO_SNAPSHOT_STORAGE_MANAGED") == "true" {
		// A new migration pod can start before the cluster has programmed its
		// network policy. Wait for access to the managed provider before copying.
		if err := waitForManagedSnapshotBucket(ctx, destination.(snapshotBlobStore).client); err != nil {
			return err
		}
	}
	count, err := geosnapshot.MigrateDirectory(ctx, source, destination, prefix)
	if err != nil {
		return err
	}
	log.Printf("verified %d local Geo snapshots in shared storage", count)
	return nil
}

func waitForManagedSnapshotBucket(ctx context.Context, client *blobstore.Client) error {
	readyCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return (servicehealth.RetryPolicy{
		InitialDelay:   time.Second,
		MaxDelay:       10 * time.Second,
		AttemptTimeout: 10 * time.Second,
	}).Wait(readyCtx, client.EnsureBucket, func(err error, retryIn time.Duration) {
		log.Printf("managed Geo snapshot bucket unavailable; retrying in %s: %v", retryIn, err)
	})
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

func identityKeyFile(env string) (string, error) {
	encoded, err := secretFile(env)
	if err != nil {
		return "", err
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(decoded) < 32 {
		return "", fmt.Errorf("%s must be base64-encoded and at least 32 bytes", env)
	}
	return string(decoded), nil
}

type snapshotBlobStore struct{ client *blobstore.Client }

var _ geosnapshot.DeleteStore = snapshotBlobStore{}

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
	if errors.Is(err, blobstore.ErrNotFound) {
		return nil, fs.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

func (s snapshotBlobStore) Delete(ctx context.Context, key string) error {
	return s.client.Delete(ctx, key)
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
		return localSnapshotStoreFromEnv()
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
	prefix = strings.Trim(prefix, "/")
	if prefix == "" {
		prefix = geosnapshot.DefaultPrefix
	}
	return snapshotBlobStore{client: client}, prefix, nil
}

func localSnapshotStoreFromEnv() (geodata.SnapshotObjectStore, string, error) {
	dir := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_DIR"))
	if dir == "" {
		dir = defaultSnapshotDir
	}
	store, err := geosnapshot.NewDirStore(dir)
	if err != nil {
		return nil, "", fmt.Errorf("configure local geo snapshot storage: %w", err)
	}
	return store, "", nil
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
	identityToken := ""
	if strings.TrimSpace(os.Getenv("GEO_APPLICATION_IDENTITY_KEY_FILE")) != "" {
		identityKey, keyErr := identityKeyFile("GEO_APPLICATION_IDENTITY_KEY_FILE")
		if keyErr != nil {
			return keyErr
		}
		identityToken = identityKey
	}
	var consumer *geodata.SnapshotConsumer
	if os.Getenv("GEO_SNAPSHOT_CONSUMER") == "true" {
		endpoint := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_ENDPOINT"))
		if endpoint == "" {
			return errors.New("Geo consumer requires an explicit S3 snapshot source")
		}
		interval := 24 * time.Hour
		if raw := strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_SYNC_INTERVAL")); raw != "" {
			interval, err = time.ParseDuration(raw)
			if err != nil || interval <= 0 {
				return errors.New("Geo snapshot synchronization interval must be a positive duration")
			}
		}
		source := strings.TrimRight(endpoint, "/") + "/" + strings.TrimSpace(os.Getenv("GEO_SNAPSHOT_STORAGE_BUCKET")) + "/" + snapshotPrefix
		consumer, err = geodata.NewSnapshotConsumer(store, snapshotStore, snapshotPrefix, source, interval)
		if err != nil {
			return err
		}
	}
	handler, err := geodata.NewHandlerWithSnapshotConsumer(store, token, snapshotStore, snapshotPrefix, identityToken, consumer)
	if err != nil {
		return err
	}
	addr := strings.TrimSpace(os.Getenv("GEO_LISTEN_ADDR"))
	if addr == "" {
		addr = ":8080"
	}
	var schemaReady atomic.Bool
	readyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health/ready" && !schemaReady.Load() {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}
		handler.ServeHTTP(w, r)
	})
	server := &http.Server{Addr: addr, Handler: readyHandler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	log.Printf("listening on %s", addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()
	log.Printf("geo data API started on %s; waiting for database readiness", addr)
	if err := waitForSchemaInitialization(ctx, db); err != nil {
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	schemaReady.Store(true)
	if consumer != nil {
		go consumer.Run(ctx)
	}
	log.Printf("geo schema is current")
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

func waitForSchemaInitialization(ctx context.Context, db *sql.DB) error {
	return (servicehealth.RetryPolicy{
		InitialDelay:   time.Second,
		MaxDelay:       30 * time.Second,
		AttemptTimeout: 2 * time.Minute,
	}).Wait(ctx, func(ctx context.Context) error {
		schemaCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		return geodata.EnsureSchema(schemaCtx, db)
	}, func(err error, retryIn time.Duration) {
		log.Printf("geo database unavailable; retrying in %s: %v", retryIn, err)
	})
}
