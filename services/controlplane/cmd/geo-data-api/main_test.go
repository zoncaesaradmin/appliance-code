package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestSecretFileRequiresNonemptyFile(t *testing.T) {
	t.Setenv("GEO_TEST_SECRET_FILE", "")
	if _, err := secretFile("GEO_TEST_SECRET_FILE"); err == nil {
		t.Fatal("missing path accepted")
	}
	path := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(path, []byte(" \n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_TEST_SECRET_FILE", path)
	if _, err := secretFile("GEO_TEST_SECRET_FILE"); err == nil {
		t.Fatal("empty secret accepted")
	}
	if err := os.WriteFile(path, []byte("token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := secretFile("GEO_TEST_SECRET_FILE")
	if err != nil || got != "token" {
		t.Fatalf("secret=%q err=%v", got, err)
	}
}

func TestIdentityKeyFileDecodesMountedSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity-key")
	raw := []byte("01234567890123456789012345678901")
	if err := os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(raw)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_APPLICATION_IDENTITY_KEY_FILE", path)
	got, err := identityKeyFile("GEO_APPLICATION_IDENTITY_KEY_FILE")
	if err != nil {
		t.Fatal(err)
	}
	if got != string(raw) {
		t.Fatalf("identity key = %q, want decoded key", got)
	}
}

func TestSnapshotStoreFromEnvUsesLocalDirectoryWhenS3IsUnset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GEO_SNAPSHOT_STORAGE_ENDPOINT", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_BUCKET", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_REGION", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_PREFIX", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_ACCESS_KEY_FILE", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_SECRET_KEY_FILE", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_DIR", dir)
	store, prefix, err := snapshotStoreFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if store == nil || prefix != "" {
		t.Fatalf("store=%v prefix=%q, want local store and empty prefix", store, prefix)
	}
}

func TestSnapshotStoreFromEnvRejectsPartialS3Configuration(t *testing.T) {
	t.Setenv("GEO_SNAPSHOT_STORAGE_ENDPOINT", "https://s3.example.test")
	t.Setenv("GEO_SNAPSHOT_STORAGE_BUCKET", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_ACCESS_KEY_FILE", "")
	t.Setenv("GEO_SNAPSHOT_STORAGE_SECRET_KEY_FILE", "")
	if _, _, err := snapshotStoreFromEnv(); err == nil {
		t.Fatal("partial S3 configuration accepted")
	}
}

func TestIdentityKeyFileRejectsInvalidEncoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "identity-key")
	if err := os.WriteFile(path, []byte("not-base64\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEO_APPLICATION_IDENTITY_KEY_FILE", path)
	if _, err := identityKeyFile("GEO_APPLICATION_IDENTITY_KEY_FILE"); err == nil {
		t.Fatal("invalid identity key encoding accepted")
	}
}
