package messaging

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
)

// RevisionKeys is a durable, compare-and-set key store backed by JetStream.
// Values and conditional mutations are replicated with the deployment policy.
type RevisionKeys struct {
	client *Client
	bucket nats.KeyValue
	stream string
}

var (
	ErrKeyMissing  = errors.New("messaging: key missing")
	ErrKeyConflict = errors.New("messaging: key revision conflict")
)

// OpenRevisionKeys creates or opens a file-backed bucket. A singleton bucket
// can be promoted to the clustered placement; an accidental downgrade fails.
func (c *Client) OpenRevisionKeys(ctx context.Context, name string, retention time.Duration) (*RevisionKeys, error) {
	if c == nil || c.js == nil || name == "" || retention <= 0 {
		return nil, errors.New("messaging: invalid durable key configuration")
	}
	stream := "KV_" + name
	info, err := c.js.StreamInfo(stream, nats.Context(ctx))
	if errors.Is(err, nats.ErrStreamNotFound) {
		_, err = c.js.CreateKeyValue(&nats.KeyValueConfig{
			Bucket: name, Storage: nats.FileStorage, History: 1, TTL: retention, Replicas: c.replicas,
		})
		if err != nil && !errors.Is(err, nats.ErrStreamNameAlreadyInUse) {
			return nil, fmt.Errorf("messaging: create key bucket: %w", err)
		}
		info, err = c.js.StreamInfo(stream, nats.Context(ctx))
	}
	if err != nil {
		return nil, fmt.Errorf("messaging: inspect key bucket: %w", err)
	}
	if info.Config.Storage != nats.FileStorage || info.Config.MaxAge != retention || info.Config.MaxMsgsPerSubject != 1 {
		return nil, errors.New("messaging: incompatible durable key bucket")
	}
	if info.Config.Replicas != c.replicas {
		if info.Config.Replicas < 1 || info.Config.Replicas > c.replicas {
			return nil, errors.New("messaging: incompatible durable key replica count")
		}
		config := info.Config
		config.Replicas = c.replicas
		if _, err := c.js.UpdateStream(&config, nats.Context(ctx)); err != nil {
			return nil, fmt.Errorf("messaging: replicate key bucket: %w", err)
		}
	}
	bucket, err := c.js.KeyValue(name)
	if err != nil {
		return nil, fmt.Errorf("messaging: open key bucket: %w", err)
	}
	return &RevisionKeys{client: c, bucket: bucket, stream: stream}, nil
}

func (k *RevisionKeys) Ready(ctx context.Context) error {
	info, err := k.client.js.StreamInfo(k.stream, nats.Context(ctx))
	if err != nil {
		return err
	}
	if !k.client.conn.IsConnected() || info.Config.Replicas != k.client.replicas ||
		(k.client.replicas > 1 && (info.Cluster == nil || info.Cluster.Leader == "")) {
		return errors.New("messaging: durable keys unavailable")
	}
	return nil
}

func (k *RevisionKeys) Get(key string) ([]byte, uint64, error) {
	entry, err := k.bucket.Get(key)
	if errors.Is(err, nats.ErrKeyNotFound) || errors.Is(err, nats.ErrKeyDeleted) {
		return nil, 0, ErrKeyMissing
	}
	if err != nil {
		return nil, 0, err
	}
	return entry.Value(), entry.Revision(), nil
}

func (k *RevisionKeys) Create(key string, value []byte) (uint64, error) {
	revision, err := k.bucket.Create(key, value)
	if errors.Is(err, nats.ErrKeyExists) {
		return 0, ErrKeyConflict
	}
	return revision, err
}

func (k *RevisionKeys) Update(key string, value []byte, revision uint64) (uint64, error) {
	next, err := k.bucket.Update(key, value, revision)
	if errors.Is(err, nats.ErrKeyExists) {
		return 0, ErrKeyConflict
	}
	return next, err
}

func (k *RevisionKeys) Delete(key string, revision uint64) error {
	err := k.bucket.Delete(key, nats.LastRevision(revision))
	if errors.Is(err, nats.ErrKeyExists) {
		return ErrKeyConflict
	}
	return err
}
