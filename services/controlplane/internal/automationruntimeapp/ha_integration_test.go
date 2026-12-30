package automationruntimeapp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"appliance-code/services/controlplane/internal/automationruntimeauth"
	"appliance-code/services/controlplane/internal/automationruntimeconfig"
	"appliance-code/services/controlplane/internal/logging"
	"appliance-code/services/controlplane/internal/metadatabundle"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
	"appliance-code/services/controlplane/internal/version"
)

// Exercise the existing signed automation, legacy conversion, and durable
// queue on isolated, disposable PostgreSQL and MinIO providers.
func TestAutomationSharedStateMigrationAndWorkerRecovery(t *testing.T) {
	dsn, endpoint := os.Getenv("ZON_TEST_POSTGRES_DSN"), os.Getenv("ZON_TEST_MINIO_ENDPOINT")
	if dsn == "" || endpoint == "" {
		t.Skip("requires disposable localhost PostgreSQL and MinIO")
	}
	for _, raw := range []string{dsn, endpoint} {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() != "127.0.0.1" {
			t.Fatal("test only supports isolated loopback providers")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	metadata, err := metadatabundle.DevelopmentDirectory()
	if err != nil {
		t.Fatal(err)
	}
	prior := version.Version
	version.Version = "2.4.0"
	defer func() { version.Version = prior }()
	makeConfig := func(shared bool) automationruntimeconfig.Config {
		t.Helper()
		cfg := automationruntimeconfig.Default()
		cfg.DataDir = t.TempDir()
		cfg.Addr = "127.0.0.1:0"
		cfg.ApplicationLogPath = filepath.Join(cfg.DataDir, "application.log")
		dir := filepath.Join(cfg.DataDir, "metadata-bundles", metadatabundle.DirectoryName("2.4.0.0"))
		if err := os.CopyFS(dir, os.DirFS(metadata)); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "bundle.yaml")
		contents, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(strings.ReplaceAll(string(contents), "0.0.0-dev", "2.4.0"), "0.0.0.0", "2.4.0.0")
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(cfg.DataDir, "keys"), 0750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cfg.DataDir, "keys", "api_token_pepper.key"), []byte(base64.StdEncoding.EncodeToString(make([]byte, 32))), 0440); err != nil {
			t.Fatal(err)
		}
		if shared {
			cfg.DatabaseDSN = dsn
			cfg.BlobEndpoint = endpoint
			cfg.BlobAccessKey = "zon-test-user"
			cfg.BlobSecretKey = "zon-test-secret-local"
			cfg.BlobRegion = "us-east-1"
		}
		return cfg
	}
	logger, err := logging.New("error")
	if err != nil {
		t.Fatal(err)
	}
	newApp := func(cfg automationruntimeconfig.Config) *App {
		t.Helper()
		app, err := New(cfg, logger, logger)
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	invoke := func(app *App) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/internal/v1/automations/zon.debug-tools:export-audit-events/invoke", strings.NewReader(`{"actor":{"actorType":"system"},"input":{}}`))
		req.Header.Set(automationruntimeauth.HeaderName, automationruntimeauth.TokenFromPepper(make([]byte, 32)))
		rec := httptest.NewRecorder()
		app.server.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("invoke: %d %s", rec.Code, rec.Body.String())
		}
		var result metadatabundle.AutomationInvokeResult
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		id, _ := result.Output["exportId"].(string)
		if id == "" {
			t.Fatal("missing export id")
		}
		return id
	}
	waitExport := func(app *App, id string) storage.Operation {
		t.Helper()
		for {
			op, err := app.auditOps.GetExport(ctx, id)
			if err == nil && op.Status == storage.OperationStatusSucceeded {
				return op
			}
			if err == nil && op.Status == storage.OperationStatusFailed {
				t.Fatalf("export failed: %s", op.ProblemBody)
			}
			select {
			case <-ctx.Done():
				t.Fatalf("export %s did not complete: %v %v", id, op.Status, err)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	legacyCfg := makeConfig(false)
	legacy := newApp(legacyCfg)
	id := invoke(legacy)
	waitExport(legacy, id)
	legacyBytes, err := os.ReadFile(filepath.Join(legacyCfg.DataDir, "audit-exports", id+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.db.Close(); err != nil {
		t.Fatal(err)
	}
	sharedCfg := makeConfig(true)
	migrateCfg := sharedCfg
	migrateCfg.DataDir = legacyCfg.DataDir
	if err := MigrateLegacyState(ctx, migrateCfg); err != nil {
		t.Fatal(err)
	}
	first := newApp(sharedCfg)
	second := newApp(makeConfig(true))
	defer second.db.Close()
	readExport := func(app *App, id string) []byte {
		t.Helper()
		path, cleanup, err := app.auditOps.OpenExportContent(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return content
	}
	if got := readExport(second, id); string(got) != string(legacyBytes) {
		t.Fatal("legacy completed export bytes changed")
	}
	pendingID := invoke(first)
	otherID := invoke(first)
	// Simulate a worker owning the first operation while the other available
	// worker takes the next job, then lose the original transaction.
	locked := make(chan struct{})
	claimCtx, cancelClaim := context.WithCancel(ctx)
	defer cancelClaim()
	claimDone := make(chan error, 1)
	go func() {
		claimDone <- storage.WithLockedTask(claimCtx, first.db, "audit-export:"+pendingID, func(ctx context.Context) error {
			close(locked)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	select {
	case <-locked:
	case err := <-claimDone:
		t.Fatalf("claim failed: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stop := second.auditOps.StartMaintenance(ctx, time.Hour)
	defer stop()
	waitExport(second, otherID)
	pending, err := second.auditOps.GetExport(ctx, pendingID)
	if err != nil || pending.Status != storage.OperationStatusPending {
		t.Fatalf("locked operation unexpectedly changed: %v %v", pending.Status, err)
	}
	cancelClaim()
	<-claimDone
	if err := first.db.Close(); err != nil {
		t.Fatal(err)
	}
	waitExport(second, pendingID)
	if got := readExport(second, pendingID); !strings.Contains(string(got), "automation.invoke") {
		t.Fatalf("shared export omitted invocation: %s", got)
	}
	if err := MigrateLegacyState(ctx, migrateCfg); err != nil {
		t.Fatal(fmt.Errorf("retry migration: %w", err))
	}
	checkpoint, err := sqlstore.NewMaintenanceStore(second.db.(*sqlstore.DB)).Get(ctx, "automation-runtime-migration-v1")
	if err != nil || !strings.HasPrefix(checkpoint.Cursor, "automation-legacy/") {
		t.Fatalf("migration checkpoint missing: %v", err)
	}
}
