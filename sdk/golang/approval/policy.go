package approval

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Mode selects the product behavior for one approval workflow kind.
type Mode string

const (
	ModeUnknown       Mode = ""
	ModeManual        Mode = "manual"
	ModeAuto          Mode = "auto"
	ModeAutoIfNoAdmin Mode = "auto-if-no-admin"
	ModeAutoIfNoOwner Mode = "auto-if-no-owner"
)

// Policy is the boot-time product approval behavior map. Domain services own
// the meaning of each workflow kind; this package only loads and validates the
// small set of deterministic modes.
type Policy struct {
	Workflows map[string]Mode `json:"workflows"`
}

// ModeFor returns the configured mode for kind, or ModeUnknown when the policy
// does not mention it. Callers should provide a domain-specific safe default.
func (p Policy) ModeFor(kind string) Mode {
	if p.Workflows == nil {
		return ModeUnknown
	}
	return p.Workflows[kind]
}

// LoadFile loads a boot-time approval policy. An empty path preserves the
// service's built-in defaults for local development and older deployments.
func LoadFile(path string) (Policy, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Policy{}, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Policy{}, fmt.Errorf("read approval policy: %w", err)
	}
	var policy *Policy
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return Policy{}, fmt.Errorf("decode approval policy: %w", err)
	}
	if policy == nil {
		return Policy{}, errors.New("approval policy: expected an object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Policy{}, errors.New("approval policy: unexpected content after document")
	}
	if err := policy.Validate(); err != nil {
		return Policy{}, err
	}
	return *policy, nil
}

// Validate rejects malformed workflow keys and unsupported modes. Unknown
// workflow kinds remain valid so independently deployed domain modules can add
// their own cases without changing this package.
func (p Policy) Validate() error {
	for kind, mode := range p.Workflows {
		if strings.TrimSpace(kind) == "" {
			return errors.New("approval policy: workflow kind is empty")
		}
		if strings.TrimSpace(kind) != kind {
			return fmt.Errorf("approval policy: unexpected whitespace in workflow %q", kind)
		}
		switch mode {
		case ModeManual, ModeAuto, ModeAutoIfNoAdmin, ModeAutoIfNoOwner:
		default:
			return fmt.Errorf("approval policy: unsupported mode %q for workflow %q", mode, kind)
		}
	}
	return nil
}

// Rule pins the selected mode to a workflow and revision for its lifetime.
// The revision includes an explicit definition version so changing the meaning
// of a named mode can be audited separately from configuration changes.
type Rule struct {
	Key      string
	Mode     Mode
	Revision string
}

// Resolve selects a registered workflow's mode and rejects incompatible modes.
// The domain supplies a default and the supported alternatives. Unrelated
// policy keys remain available to other domains.
func (p Policy) Resolve(key, definitionVersion string, fallback Mode, allowed ...Mode) (Rule, error) {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(definitionVersion) == "" {
		return Rule{}, ErrInvalid
	}
	mode := p.ModeFor(key)
	if mode == ModeUnknown {
		mode = fallback
	}
	for _, candidate := range allowed {
		if mode == candidate && mode != ModeUnknown {
			hash := sha256.Sum256([]byte(key + "\x00" + definitionVersion + "\x00" + string(mode)))
			return Rule{Key: key, Mode: mode, Revision: hex.EncodeToString(hash[:])}, nil
		}
	}
	return Rule{}, fmt.Errorf("approval policy: unsupported mode %q for workflow %q", mode, key)
}
