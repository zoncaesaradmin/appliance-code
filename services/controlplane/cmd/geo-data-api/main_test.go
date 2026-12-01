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
