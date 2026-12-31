package messaging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gen "appliance-code/sdk/golang/gen/messaging"
	"github.com/nats-io/nats.go"
)

// TestJetStreamThreeMemberFailover uses the pinned broker executable when
// supplied. No cluster, credentials, or network service outside localhost
// is required.
func TestJetStreamThreeMemberFailover(t *testing.T) {
	binary := os.Getenv("ZON_TEST_NATS_SERVER")
	if binary == "" {
		t.Skip("set ZON_TEST_NATS_SERVER to the pinned nats-server executable")
	}
	dir := t.TempDir()
	allocate := func() int {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		listener.Close()
		return port
	}
	var ports, routes [3]int
	for i := range ports {
		ports[i], routes[i] = allocate(), allocate()
	}
	var urls, routeURLs []string
	for i := range ports {
		urls = append(urls, fmt.Sprintf("nats://127.0.0.1:%d", ports[i]))
		routeURLs = append(routeURLs, fmt.Sprintf("nats://127.0.0.1:%d", routes[i]))
	}
	var servers [3]*exec.Cmd
	start := func(i int) {
		cfg := fmt.Sprintf("server_name: node%d\nport: %d\njetstream {store_dir: %q}\ncluster { name: zon-test, listen: 127.0.0.1:%d, routes: [%s] }\n", i, ports[i], filepath.Join(dir, fmt.Sprint(i)), routes[i], strings.Join(routeURLs, ","))
		path := filepath.Join(dir, fmt.Sprintf("node%d.conf", i))
		if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
		log, err := os.Create(filepath.Join(dir, fmt.Sprintf("node%d-%d.log", i, time.Now().UnixNano())))
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "-c", path)
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Start(); err != nil {
			log.Close()
			t.Fatal(err)
		}
		log.Close()
		servers[i] = cmd
	}
	stop := func(i int) {
		if servers[i] != nil {
			_ = servers[i].Process.Kill()
			_ = servers[i].Wait()
			servers[i] = nil
		}
	}
	defer func() {
		for i := range servers {
			stop(i)
		}
	}()
	for i := range servers {
		start(i)
	}
	eventually := func(label string, fn func() error) {
		t.Helper()
		deadline := time.Now().Add(45 * time.Second)
		var err error
		for time.Now().Before(deadline) {
			if err = fn(); err == nil {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("%s: %v", label, err)
	}
	var client *Client
	eventually("connect", func() error {
		var err error
		client, err = Connect(Options{URL: strings.Join(urls, ","), Name: "ha-test", JetStream: true, Replicas: 3})
		return err
	})
	defer client.Close()
	spec := StreamSpec{Name: "system", Subjects: []string{"event.system.>"}}
	eventually("replicated stream", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return client.EnsureStream(ctx, spec)
	})
	publish := func(state string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return client.Publish(ctx, "event.system.ready", "ha-test", &gen.SystemEvent{Service: state, State: gen.SystemEvent_READY})
	}
	eventually("publish before failure", func() error { return publish("before") })
	var keys *RevisionKeys
	eventually("replicated delivery ledger", func() error {
		var err error
		keys, err = client.OpenRevisionKeys(context.Background(), "channel-delivery-test", 24*time.Hour)
		return err
	})
	revision, err := keys.Create("challenge", []byte("sending"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := Connect(Options{URL: strings.Join(urls, ","), Name: "other-channel", JetStream: true, Replicas: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	otherKeys, err := other.OpenRevisionKeys(context.Background(), "channel-delivery-test", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherKeys.Create("challenge", []byte("sending")); !errors.Is(err, ErrKeyConflict) {
		t.Fatalf("duplicate durable claim: %v", err)
	}
	if _, err := keys.Update("challenge", []byte("accepted"), revision); err != nil {
		t.Fatal(err)
	}

	var leader int
	eventually("all stream peers current", func() error {
		info, err := client.js.StreamInfo(spec.Name)
		if err != nil {
			return err
		}
		if info.Cluster == nil || len(info.Cluster.Replicas) != 2 {
			return fmt.Errorf("missing cluster peers")
		}
		for _, peer := range info.Cluster.Replicas {
			if !peer.Current {
				return fmt.Errorf("peer %s catching up", peer.Name)
			}
		}
		_, err = fmt.Sscanf(info.Cluster.Leader, "node%d", &leader)
		return err
	})
	sub, err := client.js.PullSubscribe("event.system.ready", "ha-durable", nats.BindStream(spec.Name))
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Unsubscribe()
	messages, err := sub.Fetch(1, nats.MaxWait(5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if err := messages[0].AckSync(); err != nil {
		t.Fatal(err)
	}
	// The SDK's managed pull consumer must survive an unsubscribe and
	// reconnect. The client explicitly starts on the broker that will fail.
	// Keep the client-side socket open after the broker disappears, modeling
	// a node loss where no TCP FIN/RST reaches the client. NATS discovery must
	// supply the remaining broker addresses, and its heartbeat must detect
	// the stale connection without a process restart.
	proxy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxyURL := "nats://" + proxy.Addr().String()
	stopProxy, proxyDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(proxyDone)
		clientSide, err := proxy.Accept()
		if err != nil {
			return
		}
		defer clientSide.Close()
		_ = proxy.Close()
		brokerSide, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", ports[leader]), 2*time.Second)
		if err != nil {
			return
		}
		defer brokerSide.Close()
		// Neither EOF nor an error on the broker-side socket closes the
		// client-side socket. The stale connection remains until PINGs fail.
		go func() { _, _ = io.Copy(brokerSide, clientSide) }()
		go func() { _, _ = io.Copy(clientSide, brokerSide) }()
		<-stopProxy
	}()
	defer func() { close(stopProxy); _ = proxy.Close(); <-proxyDone }()
	leaderClient, err := Connect(Options{URL: proxyURL, Name: "leader-client", JetStream: true, Replicas: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer leaderClient.Close()
	if leaderClient.conn.ConnectedUrl() != proxyURL {
		t.Fatal("client did not initially use the fault proxy")
	}
	leaderKeys, err := leaderClient.OpenRevisionKeys(t.Context(), "channel-delivery-test", 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	consume := func(want string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		delivered := false
		err := leaderClient.Subscribe(ctx, "event.system.ready", "ha-sdk-durable", func(_ context.Context, message Message) error {
			if message.Wire.GetSystemEvent().Service != want {
				return fmt.Errorf("unexpected durable message")
			}
			delivered = true
			cancel()
			return nil
		})
		if delivered && ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("durable delivery: %w", err)
	}
	eventually("SDK durable consumer before failure", func() error { return consume("before") })
	if _, err := leaderClient.js.ConsumerInfo(spec.Name, "ha-sdk-durable"); err != nil {
		t.Fatalf("unsubscribe deleted durable: %v", err)
	}
	failedAt := time.Now()
	stop(leader)
	eventually("stale socket reconnects to a surviving discovered broker", func() error {
		if !leaderClient.conn.IsConnected() || leaderClient.conn.ConnectedUrl() == proxyURL {
			return errors.New("client still attached to the failed broker")
		}
		return nil
	})
	if elapsed := time.Since(failedAt); elapsed > 25*time.Second {
		t.Fatalf("stale broker connection recovery took %s", elapsed)
	} else {
		t.Logf("stale broker connection recovered in %s", elapsed.Round(time.Millisecond))
	}
	eventually("existing journal client recovers after stale connection", func() error {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		if err := leaderKeys.Ready(ctx); err != nil {
			return err
		}
		value, _, err := leaderKeys.Get("challenge")
		if err != nil {
			return err
		}
		if string(value) != "accepted" {
			return errors.New("lost journal state")
		}
		return nil
	})
	eventually("durable delivery ledger survives broker loss", func() error {
		value, _, err := otherKeys.Get("challenge")
		if err != nil {
			return err
		}
		if string(value) != "accepted" {
			return fmt.Errorf("lost accepted delivery: %q", value)
		}
		if _, err := otherKeys.Create("challenge", []byte("sending")); !errors.Is(err, ErrKeyConflict) {
			return fmt.Errorf("duplicate after failover: %v", err)
		}
		return otherKeys.Ready(context.Background())
	})
	eventually("publish after leader loss", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return leaderClient.Publish(ctx, "event.system.ready", "ha-test", &gen.SystemEvent{Service: "during", State: gen.SystemEvent_READY})
	})
	eventually("SDK durable delivery after reconnect", func() error { return consume("during") })
	eventually("readiness with one member offline", func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return client.Ready(ctx, spec)
	})
	eventually("durable delivery after leader loss", func() error {
		messages, err := sub.Fetch(1, nats.MaxWait(time.Second))
		if err != nil {
			return err
		}
		return messages[0].AckSync()
	})
	start(leader)
	eventually("restored replication", func() error {
		info, err := client.js.StreamInfo(spec.Name)
		if err != nil {
			return err
		}
		if info.Cluster == nil || len(info.Cluster.Replicas) != 2 {
			return fmt.Errorf("missing cluster peers")
		}
		for _, peer := range info.Cluster.Replicas {
			if !peer.Current || peer.Offline {
				return fmt.Errorf("peer %s catching up", peer.Name)
			}
		}
		if info.State.Msgs < 2 {
			return fmt.Errorf("lost stored messages")
		}
		return nil
	})
}

func TestSingleMemberDeliveryLedgerAndSharedWorkers(t *testing.T) {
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
	store := t.TempDir()
	newBroker := func() *exec.Cmd {
		return exec.Command(binary, "-js", "-sd", store, "-a", "127.0.0.1", "-p", fmt.Sprint(port))
	}
	broker := newBroker()
	if err := broker.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = broker.Process.Kill(); _ = broker.Wait() }()
	url := fmt.Sprintf("nats://127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var active *Client
	for ctx.Err() == nil {
		active, err = Connect(Options{URL: url, Name: "active", JetStream: true, Replicas: 1, Timeout: time.Second})
		if err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	standby, err := Connect(Options{URL: url, Name: "standby", JetStream: true, Replicas: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer standby.Close()
	ledger, err := active.OpenRevisionKeys(ctx, "channel-single-test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := ledger.Create("otp", []byte("sending"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Update("otp", []byte("accepted"), revision); err != nil {
		t.Fatal(err)
	}
	otherLedger, err := standby.OpenRevisionKeys(ctx, "channel-single-test", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherLedger.Create("otp", []byte("sending")); !errors.Is(err, ErrKeyConflict) {
		t.Fatalf("duplicate claim: %v", err)
	}
	spec := StreamSpec{Name: "system", Subjects: []string{"event.system.>"}}
	if err := active.EnsureStream(ctx, spec); err != nil {
		t.Fatal(err)
	}
	firstCtx, stopFirst := context.WithCancel(ctx)
	defer stopFirst()
	firstReady := make(chan struct{})
	firstReceived := make(chan struct{})
	finishFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- active.SubscribeShared(firstCtx, "event.system.ready", "channel-single-durable", func(_ context.Context, message Message) error {
			if message.Wire.GetSystemEvent().Service != "first" {
				return fmt.Errorf("first worker received unexpected message")
			}
			close(firstReceived)
			select {
			case <-finishFirst:
			case <-firstCtx.Done():
				return firstCtx.Err()
			}
			stopFirst()
			return nil
		}, func(ready bool) {
			if ready {
				close(firstReady)
			}
		})
	}()
	select {
	case <-firstReady:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	publish := func(value string) error {
		return active.Publish(ctx, "event.system.ready", "fixture", &gen.SystemEvent{Service: value, State: gen.SystemEvent_READY})
	}
	if err := publish("first"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstReceived:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	secondCtx, stopSecond := context.WithCancel(ctx)
	defer stopSecond()
	secondReady := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		secondDone <- standby.SubscribeShared(secondCtx, "event.system.ready", "channel-single-durable", func(_ context.Context, message Message) error {
			if message.Wire.GetSystemEvent().Service != "second" {
				return fmt.Errorf("second worker received unexpected message")
			}
			stopSecond()
			return nil
		}, func(ready bool) {
			if ready {
				close(secondReady)
			}
		})
	}()
	select {
	case <-secondReady:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := standby.DurableReady(ctx, "event.system.ready", "channel-single-durable"); err != nil {
		t.Fatal(err)
	}
	if err := publish("second"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-secondDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// The second worker processed and acknowledged a separate item while
	// the first remained bound and held its own unacknowledged item.
	close(finishFirst)
	select {
	case err := <-firstDone:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	infoBefore, err := standby.js.ConsumerInfo(spec.Name, "channel-single-durable", nats.Context(ctx))
	if err != nil || infoBefore.AckFloor.Stream != 2 || infoBefore.NumAckPending != 0 {
		t.Fatalf("durable acknowledgement before restart: %+v error: %v", infoBefore, err)
	}
	// The singleton broker batches consumer-state disk writes. An orderly
	// restart flushes acknowledged state; abrupt broker failure is tested
	// against the replicated cluster above.
	if err := broker.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	_ = broker.Wait()
	broker = newBroker()
	if err := broker.Start(); err != nil {
		t.Fatal(err)
	}
	recoveryCtx, cancelRecovery := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancelRecovery()
	for recoveryCtx.Err() == nil {
		probeCtx, cancelProbe := context.WithTimeout(recoveryCtx, time.Second)
		err = otherLedger.Ready(probeCtx)
		cancelProbe()
		if err == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if err != nil || recoveryCtx.Err() != nil {
		t.Fatalf("single broker reconnect failed: %v", err)
	}
	value, _, err := otherLedger.Get("otp")
	if err != nil || string(value) != "accepted" {
		t.Fatalf("journal did not survive restart: %v", err)
	}
	info, err := standby.js.ConsumerInfo(spec.Name, "channel-single-durable", nats.Context(recoveryCtx))
	if err != nil || info.AckFloor.Stream != 2 {
		t.Fatalf("durable acknowledgement position did not survive restart: %+v error: %v", info, err)
	}
}
