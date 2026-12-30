package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"appliance-code/services/controlplane/internal/audit"
	"appliance-code/services/controlplane/internal/authn"
	"appliance-code/services/controlplane/internal/config"
	"appliance-code/services/controlplane/internal/keys"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/version"
)

// TestSharedControlPlaneFailover requires disposable, empty localhost
// PostgreSQL and MinIO services. It exercises two independent app processes'
// storage and listeners with the same signing keys and database.
func TestSharedControlPlaneFailover(t *testing.T) {
	dsn, endpoint := os.Getenv("ZON_TEST_POSTGRES_DSN"), os.Getenv("ZON_TEST_MINIO_ENDPOINT")
	if dsn == "" || endpoint == "" {
		t.Skip("set disposable localhost PostgreSQL and MinIO test endpoints")
	}
	for _, raw := range []string{dsn, endpoint} {
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() != "127.0.0.1" {
			t.Fatal("HA test requires isolated loopback services")
		}
	}
	source, err := metadatabundle.DevelopmentDirectory()
	if err != nil {
		t.Fatal(err)
	}
	prior := version.Version
	version.Version = "2.4.0"
	defer func() { version.Version = prior }()
	root := t.TempDir()
	stage := func(dest, metadataVersion string) {
		t.Helper()
		if err := os.CopyFS(dest, os.DirFS(source)); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dest, "bundle.yaml")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		contents := strings.ReplaceAll(string(data), "0.0.0-dev", "2.4.0")
		contents = strings.ReplaceAll(contents, "0.0.0.0", metadataVersion)
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	keyDir := filepath.Join(root, "keys")
	if _, err := keys.LoadOrGenerate(keyDir); err != nil {
		t.Fatal(err)
	}
	addr := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := l.Addr().String()
		l.Close()
		return address
	}
	makeConfig := func(i int) config.Config {
		cfg := config.Default()
		cfg.DataDir = filepath.Join(root, fmt.Sprintf("node%d", i))
		cfg.PublicAddr, cfg.InternalAddr = addr(), addr()
		cfg.Database.Driver, cfg.Database.DSN = "postgres", dsn
		cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 8, 4
		cfg.BlobStorageEndpoint = endpoint
		cfg.BlobStorageAccessKey = "zon-test-user"
		cfg.BlobStorageSecretKey = "zon-test-secret-local"
		cfg.SharedControlPlaneState = true
		stage(filepath.Join(cfg.DataDir, "metadata-bundles", metadatabundle.DirectoryName("2.4.0.0")), "2.4.0.0")
		if err := os.CopyFS(cfg.KeysDir(), os.DirFS(keyDir)); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	cfgs := []config.Config{makeConfig(0), makeConfig(1)}
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	var apps [2]*App
	var startupErrors [2]error
	var wg sync.WaitGroup
	for i := range apps {
		wg.Add(1)
		go func(i int) { defer wg.Done(); apps[i], startupErrors[i] = New(cfgs[i], logger, logger) }(i)
	}
	wg.Wait()
	for i, err := range startupErrors {
		if err != nil {
			t.Fatalf("replica %d: %v", i, err)
		}
	}
	// Concurrent writers must maintain a single audit hash chain.
	var writeErrors = make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			writeErrors <- apps[i%2].services.AuditStore.Append(context.Background(), storage.AuditEvent{ID: fmt.Sprintf("ha-event-%d", i), ActorType: storage.AuditActorSystem, Action: "ha.test", Outcome: storage.AuditOutcomeSuccess, Severity: storage.AuditSeverityInfo})
		}(i)
	}
	wg.Wait()
	close(writeErrors)
	for err := range writeErrors {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := apps[1].services.AuditStore.VerifyChain(context.Background()); err != nil {
		t.Fatal(err)
	}
	// An uploaded bundle is recovered in the other replica's local cache.
	uploadDir := filepath.Join(root, metadatabundle.DirectoryName("2.4.0.1"))
	stage(uploadDir, "2.4.0.1")
	archive := filepath.Join(root, "metadata.tar.zst")
	if err := metadatabundle.PackDirectory(uploadDir, archive); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, err := apps[0].services.Metadata.InstallArchive(ctx, audit.SystemActor, archive, "offline-dev"); err != nil {
		t.Fatal(err)
	}
	bundle, err := apps[1].services.Metadata.ActiveBundle(ctx)
	if err != nil || bundle.Manifest.Metadata.MetadataVersion != "2.4.0.1" {
		t.Fatalf("shared metadata: %v", err)
	}
	// A session issued by one replica remains valid on the other.
	const password = "Test-Only-Strong-Password-123"
	user, err := apps[0].services.Operators.Create(ctx, audit.SystemActor, "ha-test-operator", "HA test", password)
	if err != nil {
		t.Fatal(err)
	}
	login, err := apps[0].services.Sessions.Login(ctx, "127.0.0.1", "ha-test", authn.AuthDomainLocal, user.Username, password)
	if err != nil {
		t.Fatal(err)
	}
	authenticated, _, err := apps[1].services.Sessions.ValidateAccessToken(ctx, login.AccessToken)
	if err != nil || authenticated.ID != user.ID {
		t.Fatalf("cross-replica authentication: %v", err)
	}
	revision, err := apps[0].services.Configuration.Capture(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := apps[0].services.ConfigurationArchive.Export(ctx, revision.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apps[1].services.ConfigurationArchive.Verify(ctx, sealed.ArchiveID); err != nil {
		t.Fatal(err)
	}
	// Enqueue an export on the first replica before its worker starts.
	op, err := apps[0].services.AuditOps.StartExport(ctx, "ha-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := apps[0].services.DB.Close(); err != nil {
		t.Fatal(err)
	}
	// The second replica can serve HTTP and recover the durable export.
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- apps[1].Run(runCtx) }()
	deadline := time.Now().Add(20 * time.Second)
	for {
		response, err := http.Get("http://" + cfgs[1].InternalAddr + "/health/ready")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("surviving control plane unavailable")
		}
		time.Sleep(100 * time.Millisecond)
	}
	for {
		got, err := apps[1].services.AuditOps.GetExport(ctx, op.ID)
		if err == nil && got.Status == storage.OperationStatusSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("shared export not recovered: %s %v", got.Status, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	path, cleanup, err := apps[1].services.AuditOps.OpenExportContent(ctx, op.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	bytes, err := io.ReadAll(file)
	if err != nil || !strings.Contains(string(bytes), "ha.test") {
		t.Fatalf("missing audit export content: %v", err)
	}
	if _, err := apps[1].services.Metadata.Rollback(ctx, audit.SystemActor); err != nil {
		t.Fatal(err)
	}
	bundle, err = apps[1].services.Metadata.ActiveBundle(ctx)
	if err != nil || bundle.Manifest.Metadata.MetadataVersion != "2.4.0.0" {
		t.Fatalf("metadata rollback: %v", err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("survivor did not shut down")
	}
}
