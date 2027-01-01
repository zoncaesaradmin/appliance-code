package brokerrecovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(t *testing.T, code int, object any) (*http.Response, error) {
	t.Helper()
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(jsonString(t, object)))}, nil
}

func TestReconcileFencesEviction(t *testing.T) {
	const target = "message-broker-1"
	for _, tc := range []struct {
		name                                        string
		stale, progress, fenced, conflict, rejected bool
		wantEviction                                int
		startupFailures                             int
		agedFence                                   bool
	}{
		{name: "healthy"},
		{name: "network policy startup delay", startupFailures: 5},
		{name: "monitor remains unreachable", startupFailures: 20},
		{name: "stalled", stale: true, wantEviction: 1},
		{name: "progressing", stale: true, progress: true},
		{name: "prior attempt", stale: true, fenced: true},
		{name: "stale ambiguous eviction", stale: true, fenced: true, agedFence: true},
		{name: "healthy same UID still fenced", fenced: true, agedFence: true},
		{name: "concurrent record update", stale: true, conflict: true},
		{name: "disruption budget rejection", stale: true, rejected: true, wantEviction: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			members := testMembers(t, 3, "")
			if tc.stale {
				members = testMembers(t, 3, target)
			}
			sample, evictions, version := 0, 0, 1
			record := ""
			if tc.fenced {
				record = jsonString(t, incident{Name: target, UID: "old", At: time.Now().UTC()})
				if tc.agedFence {
					record = jsonString(t, incident{Name: target, UID: members[target].UID, At: time.Now().Add(-incidentAlertAge - time.Minute).UTC()})
				}
			}
			kube := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				path := r.URL.Path
				switch {
				case strings.HasSuffix(path, "/configmaps/message-broker-recovery"):
					if r.Method == http.MethodPatch {
						if tc.conflict {
							return response(t, 409, nil)
						}
						var body recoveryRecord
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
							t.Fatal(err)
						}
						if body.Metadata.ResourceVersion != fmt.Sprint(version) {
							t.Fatal("record not fenced")
						}
						version++
						record = body.Data["incident"]
					}
					return response(t, 200, map[string]any{"metadata": map[string]string{"resourceVersion": fmt.Sprint(version)}, "data": map[string]string{"incident": record}})
				case strings.HasSuffix(path, "/statefulsets/message-broker"):
					sample++
					if tc.progress && sample == 2 {
						members[target].Raft["$G"]["stream"] = raftProgress{Applied: 7}
					}
					return response(t, 200, map[string]any{"metadata": map[string]any{"uid": "sts", "generation": 1}, "spec": map[string]int{"replicas": 3}, "status": map[string]any{"observedGeneration": 1, "replicas": 3, "readyReplicas": 3, "updatedReplicas": 3, "currentRevision": "rev", "updateRevision": "rev"}})
				case strings.HasSuffix(path, "/eviction"):
					evictions++
					if sample != 4 || record == "" || !strings.Contains(path, target) {
						t.Fatalf("unfenced eviction: sample=%d record=%q path=%s", sample, record, path)
					}
					raw, err := io.ReadAll(r.Body)
					if err != nil || !strings.Contains(string(raw), `"uid":"message-broker-1-uid"`) {
						t.Fatalf("missing UID precondition: %s %v", raw, err)
					}
					if tc.rejected {
						return response(t, 429, nil)
					}
					return response(t, 201, nil)
				case strings.Contains(path, "/pods/"):
					name := path[strings.LastIndex(path, "/")+1:]
					obs := members[name]
					return response(t, 200, map[string]any{"metadata": map[string]any{"uid": obs.UID, "ownerReferences": []map[string]any{{"uid": "sts", "controller": true}}, "labels": map[string]string{"controller-revision-hash": "rev"}}, "status": map[string]any{"phase": "Running", "podIP": "127.0.0." + string(name[len(name)-1]), "conditions": []map[string]any{{"type": "Ready", "status": "True", "lastTransitionTime": time.Now().Add(-time.Hour).UTC()}}, "containerStatuses": []map[string]any{{"name": "nats", "ready": true, "restartCount": 0}}}})
				default:
					t.Fatalf("unexpected Kubernetes call: %s %s", r.Method, path)
					return nil, nil
				}
			})}
			monitor := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				host := r.URL.Hostname()
				name := "message-broker-" + string(host[len(host)-1])
				obs := members[name]
				switch r.URL.Path {
				case "/varz":
					if sample <= tc.startupFailures {
						return nil, syscall.ECONNREFUSED
					}
					return response(t, 200, map[string]string{"server_name": name, "server_id": obs.JS.ID})
				case "/jsz":
					return response(t, 200, obs.JS)
				case "/raftz":
					account := r.URL.Query().Get("acc")
					return response(t, 200, map[string]any{account: obs.Raft[account]})
				default:
					t.Fatalf("unexpected monitor call: %s", r.URL)
					return nil, nil
				}
			})}
			c := client{api: "https://kube.test", namespace: "ace-infra", broker: "message-broker", kube: kube, monitor: monitor}
			err := c.reconcile(context.Background(), time.Millisecond)
			if (err != nil) != (tc.conflict || tc.rejected || tc.agedFence) || evictions != tc.wantEviction {
				t.Fatalf("evictions=%d err=%v", evictions, err)
			}
			if tc.startupFailures > 0 && sample != min(tc.startupFailures+1, 8) {
				t.Fatalf("startup snapshots %d, expected bounded retry", sample)
			}
			if tc.agedFence && (record == "" || !strings.Contains(err.Error(), "unresolved")) {
				t.Fatal("ambiguous aged eviction was not retained and surfaced")
			}
			if tc.rejected && record != "" {
				t.Fatal("explicitly rejected eviction retained an incident")
			}
		})
	}
}
