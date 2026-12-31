// Package messaging provides the only supported appliance producer and
// consumer interface. Services must not import the underlying NATS client.
package messaging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	gen "appliance-code/sdk/golang/gen/messaging"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var DefaultStreams = []StreamSpec{
	{Name: "operational", Subjects: []string{"event.operational.>"}},
	{Name: "workflow", Subjects: []string{"event.workflow.>", "command.workflow.>"}},
	{Name: "audit", Subjects: []string{"event.audit.>"}},
	{Name: "system", Subjects: []string{"event.system.>", "system.>"}},
	{Name: "identity", Subjects: []string{"event.identity.>"}},
}

type StreamSpec struct {
	Name     string
	Subjects []string
	MaxAge   time.Duration
}

type Options struct {
	URL       string
	Name      string
	Timeout   time.Duration
	JetStream bool
	Replicas  int
}

type Client struct {
	conn     *nats.Conn
	js       nats.JetStreamContext
	replicas int
}

// ReplicaFactor parses the shared deployment setting. Omitted settings retain
// the singleton contract for existing installations.
func ReplicaFactor(raw string) (int, error) {
	switch strings.TrimSpace(raw) {
	case "", "1":
		return 1, nil
	case "3":
		return 3, nil
	default:
		return 0, fmt.Errorf("messaging: replica factor must be 1 or 3")
	}
}

func Connect(opts Options) (*Client, error) {
	if opts.URL == "" {
		return nil, errors.New("messaging: URL is required")
	}
	if opts.Name == "" {
		return nil, errors.New("messaging: Name is required")
	}
	if opts.Timeout == 0 {
		opts.Timeout = 3 * time.Second
	}
	if opts.Replicas == 0 {
		opts.Replicas = 1
	}
	if opts.Replicas != 1 && opts.Replicas != 3 {
		return nil, errors.New("messaging: replica factor must be 1 or 3")
	}
	// A node outage can leave the client socket open while the broker is
	// unreachable. The default two-minute ping permits a stale connection
	// for several minutes. Use the same bounded detection policy on every
	// deployment, retaining server discovery and reconnect jitter.
	conn, err := nats.Connect(opts.URL,
		nats.Name(opts.Name), nats.Timeout(opts.Timeout),
		nats.PingInterval(3*time.Second), nats.MaxPingsOutstanding(2),
		nats.ReconnectWait(time.Second), nats.MaxReconnects(-1))
	if err != nil {
		return nil, fmt.Errorf("messaging: connect: %w", err)
	}
	client := &Client{conn: conn, replicas: opts.Replicas}
	if opts.JetStream {
		client.js, err = conn.JetStream(nats.MaxWait(3 * time.Second))
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("messaging: jetstream: %w", err)
		}
	}
	return client, nil
}

func (c *Client) Close() {
	if c != nil && c.conn != nil {
		c.conn.Close()
	}
}

func (c *Client) EnsureStream(ctx context.Context, spec StreamSpec) error {
	if c.js == nil {
		return errors.New("messaging: stream management requires JetStream")
	}
	if spec.Name == "" || len(spec.Subjects) == 0 {
		return errors.New("messaging: stream name and subjects are required")
	}
	if spec.MaxAge == 0 {
		spec.MaxAge = 7 * 24 * time.Hour
	}
	info, err := c.js.StreamInfo(spec.Name, nats.Context(ctx))
	if errors.Is(err, nats.ErrStreamNotFound) {
		info, err = c.js.AddStream(&nats.StreamConfig{Name: spec.Name, Subjects: spec.Subjects, Storage: nats.FileStorage, MaxAge: spec.MaxAge, Retention: nats.LimitsPolicy, Replicas: c.replicas}, nats.Context(ctx))
		if errors.Is(err, nats.ErrStreamNameAlreadyInUse) {
			info, err = c.js.StreamInfo(spec.Name, nats.Context(ctx))
		}
	}
	if err != nil {
		return fmt.Errorf("messaging: ensure stream %s: %w", spec.Name, err)
	}
	if !hasSubjects(info.Config.Subjects, spec.Subjects) {
		return fmt.Errorf("messaging: stream %s exists without required subjects", spec.Name)
	}
	if info.Config.Replicas != c.replicas {
		// Never silently downgrade a durable stream.
		if info.Config.Replicas < 1 || info.Config.Replicas > c.replicas {
			return fmt.Errorf("messaging: stream %s has %d replicas, expected %d", spec.Name, info.Config.Replicas, c.replicas)
		}
		config := info.Config
		config.Replicas = c.replicas
		if _, err := c.js.UpdateStream(&config, nats.Context(ctx)); err != nil {
			return fmt.Errorf("messaging: replicate stream %s: %w", spec.Name, err)
		}
	}
	return nil
}

// Ready verifies that the client has a live NATS round trip and that the
// required JetStream stream is present with the expected subjects. It does
// not create or modify streams, so callers can safely use it from readiness
// probes.
func (c *Client) Ready(ctx context.Context, spec StreamSpec) error {
	if c == nil || c.conn == nil || !c.conn.IsConnected() {
		return errors.New("messaging: connection is not ready")
	}
	if err := c.conn.FlushWithContext(ctx); err != nil {
		return fmt.Errorf("messaging: connection flush: %w", err)
	}
	if c.js == nil {
		return errors.New("messaging: readiness requires JetStream")
	}
	if spec.Name == "" || len(spec.Subjects) == 0 {
		return errors.New("messaging: stream name and subjects are required")
	}
	info, err := c.js.StreamInfo(spec.Name, nats.Context(ctx))
	if err != nil {
		return fmt.Errorf("messaging: inspect stream %s: %w", spec.Name, err)
	}
	if !hasSubjects(info.Config.Subjects, spec.Subjects) {
		return fmt.Errorf("messaging: stream %s exists without required subjects", spec.Name)
	}
	if info.Config.Replicas != c.replicas {
		return fmt.Errorf("messaging: stream %s has %d replicas, expected %d", spec.Name, info.Config.Replicas, c.replicas)
	}
	if c.replicas > 1 && (info.Cluster == nil || info.Cluster.Leader == "") {
		return fmt.Errorf("messaging: stream %s has no leader", spec.Name)
	}

	return nil
}

func hasSubjects(existing, required []string) bool {
	for _, want := range required {
		found := false
		for _, have := range existing {
			if have == want {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// Publish accepts only one of the generated protobuf payload messages. The
// SDK constructs the Message oneof, so callers cannot publish an untyped body.
func (c *Client) Publish(ctx context.Context, subject, producer string, body proto.Message) error {
	wire, err := marshal(subject, producer, body)
	if err != nil {
		return err
	}
	if c.js != nil {
		_, err = c.js.Publish(subject, wire, nats.Context(ctx))
	} else {
		err = c.conn.Publish(subject, wire)
	}
	return err
}

type Message struct {
	Wire *gen.Message
	Ack  func() error
}

// Closed distinguishes terminal closure from the NATS client's automatic
// reconnection. Workers retain a reconnecting client and its discovered peers.
func (c *Client) Closed() bool {
	return c == nil || c.conn == nil || c.conn.IsClosed()
}

// DurableReady verifies the shared pull consumer and its live broker. Pull
// workers do not depend on an exclusive bound subscription.
func (c *Client) DurableReady(ctx context.Context, subject, durable string) error {
	if c == nil || c.js == nil || !c.conn.IsConnected() {
		return errors.New("messaging: durable readiness requires a connected JetStream client")
	}
	stream, err := c.js.StreamNameBySubject(subject, nats.Context(ctx))
	if err != nil {
		return err
	}
	info, err := c.js.ConsumerInfo(stream, durable, nats.Context(ctx))
	if err != nil {
		return err
	}
	return c.validateSharedConsumer(info, subject)
}

func (c *Client) validateSharedConsumer(info *nats.ConsumerInfo, subject string) error {
	if info.Config.DeliverSubject != "" || info.Config.FilterSubject != subject || info.Config.AckPolicy != nats.AckExplicitPolicy || (info.Config.Replicas != 0 && info.Config.Replicas != c.replicas) {
		return errors.New("messaging: incompatible shared durable consumer")
	}
	if c.replicas > 1 && (info.Cluster == nil || info.Cluster.Leader == "") {
		return errors.New("messaging: durable consumer has no leader")
	}
	return nil
}

func (c *Client) Subscribe(ctx context.Context, subject, durable string, handler func(context.Context, Message) error) error {
	return c.SubscribeShared(ctx, subject, durable, handler, nil)
}

// SubscribeShared binds a managed, replicated pull consumer. Each worker
// fetches one message at a time; JetStream distributes pending work among
// replicas and persists acknowledgements independently of worker lifetimes.
// onReady reports the lifetime of the binding, separately from HTTP readiness.
func (c *Client) SubscribeShared(ctx context.Context, subject, durable string, handler func(context.Context, Message) error, onReady func(bool)) error {
	if c == nil || c.js == nil || !c.conn.IsConnected() {
		return errors.New("messaging: durable subscribe requires connected JetStream")
	}
	if subject == "" || durable == "" || handler == nil {
		return errors.New("messaging: durable subject, name and handler are required")
	}
	bindCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	stream, err := c.js.StreamNameBySubject(subject, nats.Context(bindCtx))
	if err != nil {
		return fmt.Errorf("messaging: find stream: %w", err)
	}
	info, err := c.js.ConsumerInfo(stream, durable, nats.Context(bindCtx))
	if errors.Is(err, nats.ErrConsumerNotFound) {
		info, err = c.js.AddConsumer(stream, &nats.ConsumerConfig{
			Durable: durable, AckPolicy: nats.AckExplicitPolicy, FilterSubject: subject,
			// Inherit stream replication so backup/restore and inventory
			// changes never pin the durable to an old member count.
			DeliverPolicy: nats.DeliverAllPolicy,
		}, nats.Context(bindCtx))
		if err != nil {
			// Another worker may have created the identical consumer.
			info, err = c.js.ConsumerInfo(stream, durable, nats.Context(bindCtx))
		}
	}
	if err != nil {
		return fmt.Errorf("messaging: ensure shared durable: %w", err)
	}
	if err := c.validateSharedConsumer(info, subject); err != nil {
		return err
	}
	consumer, err := c.js.PullSubscribe(subject, durable, nats.Bind(stream, durable), nats.ManualAck())
	if err != nil {
		return fmt.Errorf("messaging: bind shared durable: %w", err)
	}
	defer consumer.Unsubscribe()
	cancel()
	if onReady != nil {
		onReady(true)
		defer onReady(false)
	}
	for ctx.Err() == nil {
		if !c.conn.IsConnected() {
			return errors.New("messaging: broker reconnecting")
		}
		fetchCtx, cancelFetch := context.WithTimeout(ctx, 2*time.Second)
		messages, err := consumer.Fetch(1, nats.Context(fetchCtx))
		cancelFetch()
		if err != nil {
			if errors.Is(err, nats.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			return err
		}
		for _, msg := range messages {
			wire := &gen.Message{}
			if err := proto.Unmarshal(msg.Data, wire); err != nil || wire.GetBody() == nil {
				_ = msg.Term()
				continue
			}
			acknowledged := false
			ack := func() error {
				if acknowledged {
					return nil
				}
				// A completed effect must be acknowledged even if a worker's
				// shutdown was requested while the handler was running.
				ackCtx, cancelAck := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancelAck()
				if err := msg.AckSync(nats.Context(ackCtx)); err != nil {
					return err
				}
				acknowledged = true
				return nil
			}
			if err := handler(ctx, Message{Wire: wire, Ack: ack}); err != nil {
				// One work item's temporary failure must not stop the other
				// pending deliveries or destroy the worker's broker connection.
				if err := msg.NakWithDelay(5 * time.Second); err != nil {
					return err
				}
				continue
			}
			if err := ack(); err != nil {
				return err
			}
		}
	}
	return ctx.Err()
}

func (c *Client) Request(ctx context.Context, subject, producer string, body proto.Message) (*gen.Reply, error) {
	wire, err := marshal(subject, producer, body)
	if err != nil {
		return nil, err
	}
	msg, err := c.conn.RequestWithContext(ctx, subject, wire)
	if err != nil {
		return nil, err
	}
	response := &gen.Message{}
	if err := proto.Unmarshal(msg.Data, response); err != nil {
		return nil, fmt.Errorf("messaging: decode reply: %w", err)
	}
	reply := response.GetReply()
	if reply == nil {
		return nil, errors.New("messaging: response is not a reply")
	}
	return reply, nil
}

func marshal(subject, producer string, body proto.Message) ([]byte, error) {
	if subject == "" || producer == "" {
		return nil, errors.New("messaging: subject and producer are required")
	}
	if body == nil {
		return nil, errors.New("messaging: protobuf body is required")
	}
	message := &gen.Message{Header: &gen.Header{Id: nats.NewInbox(), Subject: subject, Producer: producer, CreatedAt: timestamppb.Now()}}
	switch value := body.(type) {
	case *gen.OperationalEvent:
		message.Body = &gen.Message_OperationalEvent{OperationalEvent: value}
	case *gen.WorkflowEvent:
		message.Body = &gen.Message_WorkflowEvent{WorkflowEvent: value}
	case *gen.AuditEvent:
		message.Body = &gen.Message_AuditEvent{AuditEvent: value}
	case *gen.SystemEvent:
		message.Body = &gen.Message_SystemEvent{SystemEvent: value}
	case *gen.WorkflowCommand:
		message.Body = &gen.Message_WorkflowCommand{WorkflowCommand: value}
	case *gen.ServiceCommand:
		message.Body = &gen.Message_ServiceCommand{ServiceCommand: value}
	case *gen.Reply:
		message.Body = &gen.Message_Reply{Reply: value}
	case *gen.IdentityEvent:
		message.Body = &gen.Message_IdentityEvent{IdentityEvent: value}
	default:
		return nil, fmt.Errorf("messaging: unsupported protobuf body %T", body)
	}
	wire, err := proto.Marshal(message)
	if err != nil {
		return nil, fmt.Errorf("messaging: marshal protobuf: %w", err)
	}
	return wire, nil
}
