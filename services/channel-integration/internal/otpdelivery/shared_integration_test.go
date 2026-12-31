package otpdelivery

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gen "appliance-code/sdk/golang/gen/messaging"
	"appliance-code/sdk/golang/messaging"
	"appliance-code/services/channel-integration/internal/delivery"
	"appliance-code/services/channel-integration/internal/meta"
	"github.com/nats-io/nats.go"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type integrationSender struct{ sent atomic.Int32 }

func (s *integrationSender) SendOTPTemplate(context.Context, string, string, string, string) (*meta.SendMessageResponse, error) {
	s.sent.Add(1)
	return &meta.SendMessageResponse{}, nil
}

type integrationLogger struct{}

func (integrationLogger) Infow(string, ...interface{})  {}
func (integrationLogger) Warnw(string, ...interface{})  {}
func (integrationLogger) Errorw(string, ...interface{}) {}

// The new shared durable starts at the retained stream's beginning. A prior
// completed delivery must not be sent again, while a pending event and a
// duplicate publication must result in exactly one new external acceptance.
func TestSharedOTPWorkersReplayWithDeliveryJournal(t *testing.T) {
	binary := os.Getenv("ZON_TEST_NATS_SERVER")
	if binary == "" {
		t.Skip("set ZON_TEST_NATS_SERVER to the pinned nats-server executable")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	broker := exec.Command(binary, "-js", "-sd", t.TempDir(), "-a", "127.0.0.1", "-p", fmt.Sprint(port))
	if err := broker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = broker.Process.Kill(); _ = broker.Wait() }()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	url := fmt.Sprintf("nats://127.0.0.1:%d", port)
	var publisher *messaging.Client
	for ctx.Err() == nil {
		publisher, err = messaging.Connect(messaging.Options{URL: url, Name: "otp-integration-publisher", JetStream: true, Replicas: 1, Timeout: time.Second})
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if publisher == nil || err != nil {
		t.Fatal(err)
	}
	defer publisher.Close()
	if err := publisher.EnsureStream(ctx, messaging.StreamSpec{Name: "identity", Subjects: []string{"event.identity.>"}, MaxAge: 24 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	ledger, err := publisher.OpenRevisionKeys(ctx, delivery.Bucket, delivery.Retention)
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	code, err := messaging.Seal(key, []byte("123456"))
	if err != nil {
		t.Fatal(err)
	}
	oldID, newID := strings.Repeat("a", 32), strings.Repeat("b", 32)
	publish := func(id string) {
		t.Helper()
		if err := publisher.Publish(ctx, Subject, "otp-fixture", &gen.IdentityEvent{Type: gen.IdentityEvent_OTP_REQUESTED, ChallengeId: id, Phone: "+15550000001", DeliveryChannels: []string{"whatsapp"}, EncryptedCode: code, ExpiresAt: timestamppb.New(time.Now().Add(time.Minute))}); err != nil {
			t.Fatal(err)
		}
	}
	// Capture an existing acknowledged delivery before the worker cutover.
	claim, _, err := delivery.New(ledger).Reserve("otp", oldID)
	if err != nil {
		t.Fatal(err)
	}
	if err := claim.BeginSend(); err != nil {
		t.Fatal(err)
	}
	if err := claim.Finish(delivery.Accepted); err != nil {
		t.Fatal(err)
	}
	raw, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	js, err := raw.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	prior := "channel-integration-whatsapp-otp"
	_, err = js.AddConsumer("identity", &nats.ConsumerConfig{Durable: prior, DeliverSubject: nats.NewInbox(), FilterSubject: Subject, AckPolicy: nats.AckExplicitPolicy})
	if err != nil {
		t.Fatal(err)
	}
	oldSub, err := js.SubscribeSync(Subject, nats.Bind("identity", prior), nats.ManualAck())
	if err != nil {
		t.Fatal(err)
	}
	publish(oldID)
	oldMessage, err := oldSub.NextMsg(3 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := oldMessage.AckSync(); err != nil {
		t.Fatal(err)
	}
	if err := oldSub.Unsubscribe(); err != nil {
		t.Fatal(err)
	}
	publish(newID)
	publish(newID)
	sender := &integrationSender{}
	channels := []Channel{{ID: "default", Sender: sender, TemplateName: "test", TemplateLanguage: "en"}}
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	done := make(chan error, 2)
	for i := range 2 {
		client, err := messaging.Connect(messaging.Options{URL: url, Name: fmt.Sprintf("otp-worker-%d", i), JetStream: true, Replicas: 1})
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		keys, err := client.OpenRevisionKeys(ctx, delivery.Bucket, delivery.Retention)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			done <- RunSharedWithJournal(workerCtx, client, key, channels, "default", "", integrationLogger{}, delivery.New(keys), nil)
		}()
	}
	for ctx.Err() == nil {
		info, err := js.ConsumerInfo("identity", Durable, nats.Context(ctx))
		if err == nil && info.AckFloor.Stream == 3 && info.NumAckPending == 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("worker stopped before delivery: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	if sender.sent.Load() != 1 {
		t.Fatalf("external acceptance count = %d, want exactly one", sender.sent.Load())
	}
	priorInfo, err := js.ConsumerInfo("identity", prior, nats.Context(ctx))
	if err != nil || priorInfo.AckFloor.Stream != 1 {
		t.Fatalf("prior acknowledgement history changed: %v", err)
	}
	stopWorkers()
	for range 2 {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
