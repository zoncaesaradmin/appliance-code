package brokerrecovery

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func testMembers(t *testing.T, n int, stale string) map[string]observation {
	t.Helper()
	result := map[string]observation{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("message-broker-%d", i)
		var replicas []peer
		for j := 0; j < n; j++ {
			member := fmt.Sprintf("message-broker-%d", j)
			if member == name {
				continue
			}
			replicas = append(replicas, peer{Name: member, Current: member != stale, Lag: 5})
		}
		// The follower views do not carry authoritative metadata replica state.
		metaPeers := replicas
		if i != 0 {
			metaPeers = nil
		}
		js := fmt.Sprintf(`{"server_id":%q,"streams":1,"meta_cluster":{"leader":"message-broker-0","cluster_size":%d,"replicas":%s},"account_details":[{"id":"$G","stream_detail":[{"name":"events","config":{"num_replicas":%d},"state":{"consumer_count":1,"last_seq":8},"cluster":{"leader":"message-broker-0","raft_group":"stream","replicas":%s},"consumer_detail":[{"name":"durable","config":{"num_replicas":%d},"cluster":{"leader":"message-broker-0","raft_group":"consumer","replicas":%s}}]}]}]}`, name, n, jsonString(t, metaPeers), n, jsonString(t, replicas), n, jsonString(t, replicas))
		var obs observation
		if err := json.Unmarshal([]byte(js), &obs.JS); err != nil {
			t.Fatal(err)
		}
		obs.UID = name + "-uid"
		state := "FOLLOWER"
		if i == 0 {
			state = "LEADER"
		}
		forGroup := func(applied uint64) raftProgress {
			return raftProgress{Size: n, Quorum: n/2 + 1, State: state, Term: 1, Applied: applied}
		}
		obs.Raft = map[string]map[string]raftProgress{"": {"_meta_": forGroup(3)}, "$G": {"stream": forGroup(5), "consumer": forGroup(2)}}
		result[name] = obs
	}
	return result
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRecoveryAssessment(t *testing.T) {
	const target = "message-broker-1"
	for _, count := range []int{3, 5} {
		healthy, err := assess(testMembers(t, count, ""))
		if err != nil || healthy.Target != "" {
			t.Fatalf("healthy %d: %+v %v", count, healthy, err)
		}
		a, err := assess(testMembers(t, count, target))
		if err != nil || a.Target != target || len(a.Stalls) != 3 {
			t.Fatalf("stalled %d: %+v %v", count, a, err)
		}
		b, err := assess(testMembers(t, count, target))
		if err != nil || !sameStall(a, b) {
			t.Fatal("identical stale group should be eligible after observation window")
		}
		progressing := testMembers(t, count, target)
		progressing[target].Raft["$G"]["stream"] = raftProgress{Applied: 6}
		b, err = assess(progressing)
		if err != nil || sameStall(a, b) {
			t.Fatal("advancing follower should reset observation")
		}
		changed := testMembers(t, count, target)
		obs := changed[target]
		obs.UID = "replacement"
		changed[target] = obs
		b, err = assess(changed)
		if err != nil || sameStall(a, b) {
			t.Fatal("replacement must reset observation")
		}
	}
	cases := map[string]func(map[string]observation){
		"other replica behind": func(m map[string]observation) { m["message-broker-0"].JS.Meta.Replicas[1].Current = false },
		"missing metadata":     func(m map[string]observation) { obs := m[target]; obs.JS.Meta = nil; m[target] = obs },
		"unknown group leader": func(m map[string]observation) { m[target].JS.Accounts[0].Streams[0].Cluster.Leader = "absent" },
		"missing progress":     func(m map[string]observation) { delete(m[target].Raft["$G"], "consumer") },
		"competing leader":     func(m map[string]observation) { m[target].JS.Accounts[0].Streams[0].Cluster.Leader = target },
		"sole copy on stale broker": func(m map[string]observation) {
			obs := m[target]
			s := asset{Name: "singleton", Cluster: &group{Leader: target}}
			s.Config.Replicas = 1
			obs.JS.Accounts[0].Streams = append(obs.JS.Accounts[0].Streams, s)
			obs.JS.Streams++
			m[target] = obs
		},
		"missing consumer inventory": func(m map[string]observation) { m["message-broker-0"].JS.Accounts[0].Streams[0].Consumers = nil },
		"two-replica group would lose quorum": func(m map[string]observation) {
			for name, obs := range m {
				s := &obs.JS.Accounts[0].Streams[0]
				if name == "message-broker-2" {
					obs.JS.Accounts[0].Streams = nil
					obs.JS.Streams = 0
				} else {
					s.Config.Replicas = 2
					s.Cluster.Replicas = s.Cluster.Replicas[:1]
					s.Consumers[0].Config.Replicas = 2
					s.Consumers[0].Cluster.Replicas = s.Consumers[0].Cluster.Replicas[:1]
				}
				m[name] = obs
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			members := testMembers(t, 3, target)
			mutate(members)
			if _, err := assess(members); err == nil {
				t.Fatal("unsafe recovery accepted")
			}
		})
	}
}

// The reduced fixture preserves the monitoring fields captured from three
// native NATS 2.10.26 processes with a replicated stream and durable consumer.
func TestNativeMonitoringFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/native-monitor.json")
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]observation
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	first, err := assess(members)
	if err != nil || first.Target != "" {
		t.Fatalf("native healthy view: %+v %v", first, err)
	}
	// Pick a member that leads no group and inject one deterministic stale
	// leader-side report into the live wire capture.
	leader := members["message-broker-0"].JS.Meta.Leader
	candidate := ""
	for name := range members {
		if name == leader {
			continue
		}
		leads := false
		for _, account := range members[name].JS.Accounts {
			for _, s := range account.Streams {
				if s.Cluster.Leader == name {
					leads = true
				}
				for _, c := range s.Consumers {
					if c.Cluster.Leader == name {
						leads = true
					}
				}
			}
		}
		if !leads {
			candidate = name
			break
		}
	}
	if candidate == "" {
		t.Fatal("native capture has no follower-only member")
	}
	for i, p := range members[leader].JS.Meta.Replicas {
		if p.Name == candidate {
			members[leader].JS.Meta.Replicas[i].Current = false
		}
	}
	result, err := assess(members)
	if err != nil || result.Target != candidate {
		t.Fatalf("native stale view: %+v %v", result, err)
	}
}

// Qualify the real monitor response from the broker version selected for
// the replicated snapshot-restore health fix.
func TestQualifiedNativeMonitoringFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/native-monitor-2.11.9.json")
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]observation
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	result, err := assess(members)
	if err != nil || result.Target != "" {
		t.Fatalf("native healthy view: %+v %v", result, err)
	}
}
