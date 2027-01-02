package testdb

import (
	"net/url"
	"testing"
)

func TestClusterURLUsesPrivateSocket(t *testing.T) {
	cluster := &Cluster{socketDir: "/tmp/isolated pg"}
	parsed, err := url.Parse(cluster.URL())
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "postgres" || parsed.User.Username() != "postgres" || parsed.Path != "/postgres" || parsed.Query().Get("host") != cluster.socketDir || parsed.Query().Get("sslmode") != "disable" {
		t.Fatalf("wrong local cluster URL: %s", parsed)
	}
}
