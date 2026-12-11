package foundation

import (
	"appliance-code/sdk/golang/approval"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"time"
)

var (
	ErrConflict        = errors.New("conflicting resource version")
	ErrNotFound        = errors.New("offering not found")
	ErrCatalogDisabled = errors.New("offering catalog entry is disabled")
	ErrUnavailable     = errors.New("offering foundation unavailable")
	ErrInvalid         = errors.New("invalid offering input")
	idPattern          = regexp.MustCompile(`^[0-9a-f]{32}$`)
	actorIDPattern     = regexp.MustCompile(`^([0-9a-f]{32}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	catalogSlugPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
)

type PostgresStore struct {
	db           *sql.DB
	providers    ProviderDirectory
	modules      *ModuleRegistry
	approvalMode approval.Mode
}

func NewPostgresStore(db *sql.DB, providers ProviderDirectory, modules *ModuleRegistry) (*PostgresStore, error) {
	return NewPostgresStoreWithPolicy(db, providers, modules, approval.Policy{})
}

func NewPostgresStoreWithPolicy(db *sql.DB, providers ProviderDirectory, modules *ModuleRegistry, policy approval.Policy) (*PostgresStore, error) {
	if db == nil {
		return nil, errors.New("missing foundation database")
	}
	if providers == nil {
		return nil, errors.New("missing provider directory")
	}
	if err := modules.validateCatalog(); err != nil {
		return nil, err
	}
	mode := policy.ModeFor(offeringParticipationKind)
	if mode == approval.ModeUnknown {
		// Provider offering participation is intentionally low-friction while the
		// product is establishing its provider network. The policy file can still
		// switch this workflow to manual review without changing the API.
		mode = approval.ModeAuto
	}
	if mode != approval.ModeManual && mode != approval.ModeAuto {
		return nil, fmt.Errorf("unsupported offering approval mode %q", mode)
	}
	return &PostgresStore{db: db, providers: providers, modules: modules, approvalMode: mode}, nil
}

type CatalogOffering struct {
	ProviderType      string         `json:"provider_type,omitempty"`
	Slug              string         `json:"slug"`
	Name              string         `json:"name"`
	Description       string         `json:"description"`
	Enabled           bool           `json:"enabled"`
	MenuEnabled       bool           `json:"menu_enabled,omitempty"`
	Runnable          bool           `json:"runnable"`
	Version           int64          `json:"version"`
	UpdatedAt         time.Time      `json:"updated_at"`
	Participation     *AccessRequest `json:"participation,omitempty"`
	AuthorizedActions []string       `json:"authorized_actions"`
}

type CatalogUpdate struct {
	ProviderType string
	Slug         string
	Enabled      bool
	Version      int64
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New("cannot generate request identifier")
	}
	return hex.EncodeToString(b[:]), nil
}

type scanner interface{ Scan(...any) error }

// ValidCatalogSlug shares the UI module identifier semantics and bounds.
func ValidCatalogSlug(slug string) bool {
	return len(slug) >= 2 && len(slug) <= 64 && catalogSlugPattern.MatchString(slug)
}
