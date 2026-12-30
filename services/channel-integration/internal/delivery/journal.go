// Package delivery records external-send ownership and outcomes without storing
// phone numbers, message bodies, OTPs or credentials.
package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"appliance-code/sdk/golang/messaging"
	"appliance-code/services/channel-integration/internal/meta"
)

const (
	Bucket           = "channel-delivery"
	Retention        = 7 * 24 * time.Hour
	preparationLease = 2 * time.Minute

	Preparing = "preparing"
	Sending   = "sending"
	Accepted  = "accepted"
	Rejected  = "rejected"
	Uncertain = "uncertain"
	Partial   = "partial"
)

type Keys interface {
	Get(string) ([]byte, uint64, error)
	Create(string, []byte) (uint64, error)
	Update(string, []byte, uint64) (uint64, error)
	Delete(string, uint64) error
}

type Journal struct {
	keys Keys
	now  func() time.Time
}

func New(keys Keys) *Journal {
	return &Journal{keys: keys, now: time.Now}
}

type record struct {
	State string
	Until time.Time
}

type Claim struct {
	journal  *Journal
	key      string
	revision uint64
}

// Reserve acquires a short preparation lease. Only its current owner may
// transition to sending. A crashed preparation can be reclaimed; a crashed
// send remains uncertain until retention expires, since Meta may have accepted
// it before the process lost the response.
func (j *Journal) Reserve(scope, id string) (*Claim, string, error) {
	if id == "" {
		return nil, "", errors.New("delivery: missing stable event ID")
	}
	digest := sha256.Sum256([]byte(scope + "\x00" + id))
	key := hex.EncodeToString(digest[:])
	next, _ := json.Marshal(record{State: Preparing, Until: j.now().Add(preparationLease)})
	revision, err := j.keys.Create(key, next)
	if err == nil {
		return &Claim{journal: j, key: key, revision: revision}, "", nil
	}
	if !errors.Is(err, messaging.ErrKeyConflict) {
		return nil, "", err
	}
	value, revision, err := j.keys.Get(key)
	if errors.Is(err, messaging.ErrKeyMissing) {
		return nil, Preparing, nil // another worker released the key; retry
	}
	if err != nil {
		return nil, "", err
	}
	var existing record
	if err := json.Unmarshal(value, &existing); err != nil {
		return nil, "", err
	}
	switch existing.State {
	case Preparing:
		if existing.Until.After(j.now()) {
			return nil, Preparing, nil
		}
		newRevision, err := j.keys.Update(key, next, revision)
		if errors.Is(err, messaging.ErrKeyConflict) {
			return nil, Preparing, nil
		}
		if err != nil {
			return nil, "", err
		}
		return &Claim{journal: j, key: key, revision: newRevision}, "", nil
	case Sending:
		if existing.Until.After(j.now()) {
			return nil, Sending, nil
		}
		uncertain, _ := json.Marshal(record{State: Uncertain})
		if _, err := j.keys.Update(key, uncertain, revision); err != nil && !errors.Is(err, messaging.ErrKeyConflict) {
			return nil, "", err
		}
		return nil, Uncertain, nil
	case Accepted, Rejected, Uncertain, Partial:
		return nil, existing.State, nil
	default:
		return nil, "", errors.New("delivery: invalid recorded state")
	}
}

func (c *Claim) BeginSend() error {
	return c.set(record{State: Sending, Until: c.journal.now().Add(preparationLease)})
}

func (c *Claim) Finish(state string) error {
	return c.set(record{State: state})
}

func (c *Claim) set(value record) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	revision, err := c.journal.keys.Update(c.key, data, c.revision)
	if err == nil {
		c.revision = revision
	}
	return err
}

// Release is used only before attempting an external send, or after a
// definitive response permitting a safe retry.
func (c *Claim) Release() error {
	return c.journal.keys.Delete(c.key, c.revision)
}

// Outcome distinguishes an explicit rejection from an ambiguous request
// failure. Only an explicit rate-limit or too-early rejection is retried.
func Outcome(err error) (state string, retry bool) {
	if err == nil {
		return Accepted, false
	}
	var failure *meta.DeliveryError
	if errors.As(err, &failure) && failure != nil {
		if failure.Kind == "provider_rejected" {
			switch {
			case failure.StatusCode == 425 || failure.StatusCode == 429:
				return Rejected, true
			case failure.StatusCode >= 400 && failure.StatusCode < 500 && failure.StatusCode != 408:
				return Rejected, false
			}
		}
		switch failure.Kind {
		case "invalid_request", "request_create_failed", "request_encode_failed":
			return Rejected, false
		}
	}
	return Uncertain, false
}

// NewMemory is used by standalone single-process development and tests.
// Appliance deployments always provision the file-backed durable journal.
func NewMemory() *Journal {
	return New(&memoryKeys{entries: map[string]memoryEntry{}})
}

type memoryEntry struct {
	value    []byte
	revision uint64
	expires  time.Time
}

type memoryKeys struct {
	mu       sync.Mutex
	entries  map[string]memoryEntry
	revision uint64
}

func (m *memoryKeys) Get(key string) ([]byte, uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok || !entry.expires.After(time.Now()) {
		return nil, 0, messaging.ErrKeyMissing
	}
	return entry.value, entry.revision, nil
}

func (m *memoryKeys) Create(key string, value []byte) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, entry := range m.entries {
		if !entry.expires.After(now) {
			delete(m.entries, id)
		}
	}
	if _, ok := m.entries[key]; ok {
		return 0, messaging.ErrKeyConflict
	}
	if len(m.entries) >= 10000 {
		return 0, errors.New("delivery: local journal is full")
	}
	return m.write(key, value), nil
}

func (m *memoryKeys) Update(key string, value []byte, revision uint64) (uint64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok || entry.revision != revision || !entry.expires.After(time.Now()) {
		return 0, messaging.ErrKeyConflict
	}
	return m.write(key, value), nil
}

func (m *memoryKeys) Delete(key string, revision uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok || entry.revision != revision {
		return messaging.ErrKeyConflict
	}
	delete(m.entries, key)
	return nil
}

func (m *memoryKeys) write(key string, value []byte) uint64 {
	m.revision++
	m.entries[key] = memoryEntry{value: value, revision: m.revision, expires: time.Now().Add(Retention)}
	return m.revision
}
