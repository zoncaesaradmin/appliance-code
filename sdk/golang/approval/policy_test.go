package approval

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "approval-policy.json")
	if err := os.WriteFile(path, []byte(`{"workflows":{"document-publication":"manual","membership":"auto"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.ModeFor("document-publication"); got != ModeManual {
		t.Fatalf("manual mode=%q", got)
	}
	if got := policy.ModeFor("membership"); got != ModeAuto {
		t.Fatalf("auto mode=%q", got)
	}
	if got := policy.ModeFor("missing"); got != ModeUnknown {
		t.Fatalf("missing mode=%q", got)
	}
}

func TestLoadFileRejectsUnsupportedMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "approval-policy.json")
	if err := os.WriteFile(path, []byte(`{"workflows":{"membership":"later"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("unsupported mode accepted")
	}
}

func TestLoadFileEmptyPathUsesDefaults(t *testing.T) {
	policy, err := LoadFile("")
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.ModeFor("membership"); got != ModeUnknown {
		t.Fatalf("empty policy mode=%q", got)
	}
}

func TestMalformedAndMissingPolicyInputs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if _, err := LoadFile(path); err == nil {
		t.Fatal("missing policy file accepted")
	}
	if err := os.WriteFile(path, []byte(`{`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(path); err == nil {
		t.Fatal("malformed policy accepted")
	}
	if err := (Policy{Workflows: map[string]Mode{" ": ModeAuto}}).Validate(); err == nil {
		t.Fatal("empty policy key accepted")
	}
	if _, err := (Policy{}).Resolve("", "1", ModeAuto, ModeAuto); err == nil {
		t.Fatal("empty rule key accepted")
	}
}
