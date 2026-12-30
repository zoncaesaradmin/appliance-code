package blobstore

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestDistributedBlobFailover exercises the pinned server binary with three
// independent local processes. The root-disk threshold is test-only because
// temporary directories share the development filesystem.
func TestDistributedBlobFailover(t *testing.T) {
	binary := os.Getenv("ZON_TEST_MINIO")
	if binary == "" {
		t.Skip("set ZON_TEST_MINIO to the pinned MinIO executable")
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
	const access = "zon-test-user"
	const secret = "zon-test-secret-local"
	var ports, consolePorts [3]int
	var endpoints, args []string
	for i := range ports {
		ports[i], consolePorts[i] = allocate(), allocate()
		endpoint := fmt.Sprintf("http://127.0.0.1:%d", ports[i])
		disk := filepath.Join(dir, fmt.Sprintf("disk%d", i))
		if err := os.Mkdir(disk, 0700); err != nil {
			t.Fatal(err)
		}
		endpoints = append(endpoints, endpoint)
		args = append(args, endpoint+disk)
	}
	var servers [3]*exec.Cmd
	start := func(i int) {
		commandArgs := append([]string{"server", "--address", fmt.Sprintf("127.0.0.1:%d", ports[i]), "--console-address", fmt.Sprintf("127.0.0.1:%d", consolePorts[i])}, args...)
		cmd := exec.Command(binary, commandArgs...)
		cmd.Env = append(os.Environ(), "MINIO_ROOT_USER="+access, "MINIO_ROOT_PASSWORD="+secret, "MINIO_STORAGE_CLASS_STANDARD=EC:1", "MINIO_STORAGE_CLASS_RRS=EC:1", "MINIO_BROWSER=off", "MINIO_UPDATE=off", "MINIO_ROOTDISK_THRESHOLD_SIZE=1B")
		log, err := os.Create(filepath.Join(dir, fmt.Sprintf("node%d-%d.log", i, time.Now().UnixNano())))
		if err != nil {
			t.Fatal(err)
		}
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
		deadline := time.Now().Add(60 * time.Second)
		var err error
		for time.Now().Before(deadline) {
			if err = fn(); err == nil {
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
		logs, _ := filepath.Glob(filepath.Join(dir, "*.log"))
		for _, p := range logs {
			data, _ := os.ReadFile(p)
			if len(data) > 3000 {
				data = data[len(data)-3000:]
			}
			t.Logf("%s: %s", p, data)
		}
		t.Fatalf("%s: %v", label, err)
	}
	clients := make([]*Client, 3)
	for i, endpoint := range endpoints {
		c, err := New(endpoint, "appliance-ha-test", access, secret, "us-east-1")
		if err != nil {
			t.Fatal(err)
		}
		c.HTTP = &http.Client{Timeout: 3 * time.Second}
		clients[i] = c
	}
	ctx := context.Background()
	checkHealth := func(i int) error {
		r, err := clients[i].HTTP.Get(endpoints[i] + "/minio/health/cluster")
		if err != nil {
			return err
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return fmt.Errorf("write quorum: %d", r.StatusCode)
		}
		return nil
	}
	eventually("three-node write quorum", func() error {
		for i := range clients {
			if err := checkHealth(i); err != nil {
				return err
			}
		}
		return nil
	})
	eventually("bucket creation", func() error { return clients[0].EnsureBucket(ctx) })
	put := func(i int, key, value string) error {
		_, err := clients[i].Put(ctx, key, strings.NewReader(value), int64(len(value)), "text/plain")
		return err
	}
	get := func(i int, key, value string) error {
		r, _, err := clients[i].Get(ctx, key, "")
		if err != nil {
			return err
		}
		defer r.Body.Close()
		data, err := io.ReadAll(r.Body)
		if err != nil {
			return err
		}
		if string(data) != value {
			return fmt.Errorf("data mismatch: %q", data)
		}
		return nil
	}
	eventually("write before failure", func() error { return put(0, "before", "first payload") })
	stop(0)
	eventually("surviving quorum", func() error { return checkHealth(1) })
	eventually("existing object during failure", func() error { return get(1, "before", "first payload") })
	eventually("write during failure", func() error { return put(2, "during", "second payload") })
	start(0)
	eventually("returning node available", func() error { return checkHealth(0) })
	eventually("read original and new object through returning member", func() error {
		if err := get(0, "before", "first payload"); err != nil {
			return err
		}
		return get(0, "during", "second payload")
	})
}
