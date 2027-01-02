package identity

import (
	"appliance-code/sdk/golang/approval"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"errors"
)

// PostgresStore persists onboarding and channel identity state. Authentication
// tables are owned and mutated by Auth Service; this store only uses the
// shared session table for channel-created sessions and domain lookups.
type PostgresStore struct {
	db            *sql.DB
	key           []byte
	approvalRules map[string]approval.Rule
	approvalRepo  approval.Repository
}

func NewPostgresStore(db *sql.DB, key []byte) (*PostgresStore, error) {
	return NewPostgresStoreWithPolicy(db, key, approval.Policy{})
}

func NewPostgresStoreWithPolicy(db *sql.DB, key []byte, policy approval.Policy) (*PostgresStore, error) {
	if db == nil || len(key) < 32 {
		return nil, errors.New("invalid postgres identity configuration")
	}
	rules, err := identityApprovalRules(policy)
	if err != nil {
		return nil, err
	}
	return &PostgresStore{db: db, key: append([]byte(nil), key...), approvalRules: rules}, nil
}

func (s *PostgresStore) rateDigest(kind, value string) []byte {
	mac := hmac.New(sha256.New, s.key)
	_, _ = mac.Write([]byte(kind + ":" + value))
	return mac.Sum(nil)
}

// SetApprovalEventSink is called at startup before accepting requests.
func (s *PostgresStore) SetApprovalEventSink(sink approval.EventSink) {
	s.approvalRepo.Sink = sink
}
