package httpapi_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"appliance-code/services/controlplane/internal/configuration"
	"appliance-code/services/controlplane/internal/storage"
	"appliance-code/services/controlplane/internal/storage/sqlstore"
)

func TestConfigurationBackupAPI(t *testing.T) {
	const path = "/api/v1/system-backups/configuration"
	source := newTestServer(t)
	source.bootstrapAdmin(t, "admin", testPassword)
	token := source.login(t, "admin", testPassword)
	sourceDNS := sqlstore.NewDNSRecordStore(source.services.DB.(*sqlstore.DB))
	ctx := context.Background()
	for _, record := range []storage.DNSRecord{
		{Name: "example", IPv4: "192.0.2.10", TTL: 60, Source: storage.DNSRecordSourceAdmin},
		{Name: "source-node", IPv4: "192.0.2.11", TTL: 60, Source: storage.DNSRecordSourceBootstrap},
	} {
		if err := sourceDNS.Upsert(ctx, record); err != nil {
			t.Fatal(err)
		}
	}

	call := func(server *testServer, bearer, method, suffix, body string, status int, out any) {
		t.Helper()
		response := server.doJSON(t, method, path+suffix, bearer, body)
		defer response.Body.Close()
		if response.StatusCode != status {
			details, _ := io.ReadAll(response.Body)
			t.Fatalf("%s %s = %d, want %d: %s", method, suffix, response.StatusCode, status, details)
		}
		if out != nil {
			if err := json.NewDecoder(response.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		call(source, "", method, "", "", http.StatusUnauthorized, nil)
	}
	var backup struct{ ID, Scope, Status string }
	call(source, token, http.MethodPost, "", "", http.StatusCreated, &backup)
	if backup.ID == "" || backup.Scope != "configuration" || backup.Status != "ready" {
		t.Fatalf("backup = %+v", backup)
	}
	unavailableID := "archive-11111111111111111111111111111111"
	dir := source.services.ConfigurationArchive.Target.(configuration.FileArchiveTarget).Root
	if err := os.WriteFile(filepath.Join(dir, unavailableID+".json"), []byte("unreadable archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	var list struct {
		Backups     []struct{ ID string }
		Unavailable []string
	}
	call(source, token, http.MethodGet, "", "", http.StatusOK, &list)
	if len(list.Backups) != 1 || list.Backups[0].ID != backup.ID || len(list.Unavailable) != 1 || list.Unavailable[0] != unavailableID {
		t.Fatalf("list = %+v", list)
	}
	call(source, token, http.MethodGet, "/"+backup.ID, "", http.StatusOK, nil)
	call(source, token, http.MethodGet, "/"+unavailableID, "", http.StatusConflict, nil)
	call(source, token, http.MethodGet, "/archive-00000000000000000000000000000000", "", http.StatusNotFound, nil)

	if err := sourceDNS.Upsert(ctx, storage.DNSRecord{Name: "example", IPv4: "192.0.2.20", TTL: 60, Source: storage.DNSRecordSourceAdmin}); err != nil {
		t.Fatal(err)
	}
	stored := `"archiveId":"` + backup.ID + `"`
	var exported struct{ Payload json.RawMessage }
	call(source, token, http.MethodPost, "/export", "{"+stored+"}", http.StatusCreated, &exported)
	var preview configuration.RestorePreview
	call(source, token, http.MethodPost, "/restore-preview", "{}", http.StatusBadRequest, nil)
	call(source, token, http.MethodPost, "/restore-preview", "{"+stored+"}", http.StatusOK, &preview)
	if preview.Incoming.DNSRecords != 1 || preview.Confirmation == "" {
		t.Fatalf("preview = %+v", preview)
	}
	restore := "{" + stored + `,"confirmation":"` + preview.Confirmation + `"}`
	call(source, token, http.MethodPost, "/restore", restore, http.StatusCreated, nil)
	call(source, token, http.MethodPost, "/restore", restore, http.StatusConflict, nil)
	record, err := sourceDNS.Get(ctx, "example")
	if err != nil || record.IPv4 != "192.0.2.10" {
		t.Fatalf("restored DNS = %+v, %v", record, err)
	}
	if record, err := sourceDNS.Get(ctx, "source-node"); err != nil || record.IPv4 != "192.0.2.11" {
		t.Fatalf("target-owned DNS = %+v, %v", record, err)
	}

	target := newTestServer(t)
	target.bootstrapAdmin(t, "target-admin", testPassword)
	targetToken := target.login(t, "target-admin", testPassword)
	portable := `"payload":` + string(exported.Payload)
	call(target, targetToken, http.MethodPost, "/restore-preview", "{"+portable+"}", http.StatusOK, &preview)
	call(target, targetToken, http.MethodPost, "/restore", "{"+portable+`,"confirmation":"`+preview.Confirmation+`"}`, http.StatusCreated, nil)
	targetDNS := sqlstore.NewDNSRecordStore(target.services.DB.(*sqlstore.DB))
	if record, err := targetDNS.Get(ctx, "example"); err != nil || record.IPv4 != "192.0.2.10" {
		t.Fatalf("portable restore DNS = %+v, %v", record, err)
	}
	if _, err := targetDNS.Get(ctx, "source-node"); err != storage.ErrNotFound {
		t.Fatalf("portable archive contained source-owned DNS: %v", err)
	}
}
