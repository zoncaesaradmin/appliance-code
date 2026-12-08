package approval

import (
	"encoding/json"
	"errors"
	"fmt"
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
	var policy Policy
	if err := json.Unmarshal(b, &policy); err != nil {
		return Policy{}, fmt.Errorf("decode approval policy: %w", err)
	}
	if err := policy.Validate(); err != nil {
		return Policy{}, err
	}
	return policy, nil
}

// Validate rejects malformed workflow keys and unsupported modes. Unknown
// workflow kinds remain valid so independently deployed domain modules can add
// their own cases without changing this package.
func (p Policy) Validate() error {
	for kind, mode := range p.Workflows {
		if strings.TrimSpace(kind) == "" {
			return errors.New("approval policy: workflow kind is empty")
		}
		switch mode {
		case ModeManual, ModeAuto, ModeAutoIfNoAdmin:
		default:
			return fmt.Errorf("approval policy: unsupported mode %q for workflow %q", mode, kind)
		}
	}
	return nil
}
