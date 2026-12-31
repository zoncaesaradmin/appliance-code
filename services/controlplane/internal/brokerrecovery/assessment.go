// Package brokerrecovery implements conservative JetStream replica recovery.
package brokerrecovery

import (
	"fmt"
	"reflect"
	"sort"
	"time"
)

type peer struct {
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Offline bool   `json:"offline"`
	Lag     uint64 `json:"lag"`
}

type group struct {
	Leader    string `json:"leader"`
	Replicas  []peer `json:"replicas"`
	RaftGroup string `json:"raft_group"`
}

type asset struct {
	Name    string `json:"name"`
	Cluster *group `json:"cluster"`
	Config  struct {
		Replicas int `json:"num_replicas"`
	} `json:"config"`
	State struct {
		Consumers int    `json:"consumer_count"`
		LastSeq   uint64 `json:"last_seq"`
	} `json:"state"`
	Consumers []asset `json:"consumer_detail"`
}

type jetstream struct {
	ID       string `json:"server_id"`
	Disabled bool   `json:"disabled"`
	Streams  int    `json:"streams"`
	Meta     *struct {
		group
		Size int `json:"cluster_size"`
	} `json:"meta_cluster"`
	Accounts []struct {
		ID      string  `json:"id"`
		Streams []asset `json:"stream_detail"`
	} `json:"account_details"`
}

type raftProgress struct {
	Size       int    `json:"size"`
	Quorum     int    `json:"quorum_needed"`
	State      string `json:"state"`
	Term       uint64 `json:"term"`
	CatchingUp bool   `json:"catching_up"`
	Applied    uint64 `json:"applied"`
	Committed  uint64 `json:"committed"`
	Index      uint64 `json:"pindex"`
}

type observation struct {
	UID        string
	Revision   string
	Restarts   int
	ReadySince time.Time
	JS         jetstream
	Raft       map[string]map[string]raftProgress
}

type groupKey struct{ Account, Stream, Consumer string }
type groupView struct {
	source   string
	info     group
	expected int
}

type stall struct {
	Leader, RaftGroup string
	Members           []string
	Lag               uint64
	Progress          raftProgress
	Sequence          uint64
}

type assessment struct {
	Target string
	// A change to any pod identity or group progress invalidates the stall window.
	Identities map[string]string
	Stalls     map[groupKey]stall
}

// assess uses only the leader's group view to determine current replicas.
// Every discovered asset must have a leader view, all other members must be
// current, and the candidate must be a follower in every group it belongs to.
func assess(members map[string]observation) (assessment, error) {
	result := assessment{Identities: map[string]string{}, Stalls: map[groupKey]stall{}}
	views := map[groupKey][]groupView{}
	sequences := map[string]map[groupKey]uint64{}
	for name, member := range members {
		result.Identities[name] = fmt.Sprintf("%s/%s/%d/%s", member.UID, member.Revision, member.Restarts, member.JS.ID)
		js := member.JS
		if js.Disabled || js.ID == "" || js.Meta == nil || js.Meta.Size != len(members) || js.Meta.Leader == "" {
			return result, fmt.Errorf("%s has incomplete metadata membership", name)
		}
		meta := js.Meta.group
		meta.RaftGroup = "_meta_"
		views[groupKey{}] = append(views[groupKey{}], groupView{name, meta, len(members)})
		sequences[name] = map[groupKey]uint64{}
		streams := 0
		for _, account := range js.Accounts {
			if account.ID == "" {
				return result, fmt.Errorf("%s has an unnamed JetStream account", name)
			}
			for _, stream := range account.Streams {
				streams++
				key := groupKey{Account: account.ID, Stream: stream.Name}
				if stream.Name == "" || stream.Cluster == nil || stream.Config.Replicas < 1 || len(stream.Consumers) != stream.State.Consumers {
					return result, fmt.Errorf("%s has incomplete stream or consumer inventory", name)
				}
				views[key] = append(views[key], groupView{name, *stream.Cluster, stream.Config.Replicas})
				sequences[name][key] = stream.State.LastSeq
				for _, consumer := range stream.Consumers {
					if consumer.Name == "" || consumer.Cluster == nil {
						return result, fmt.Errorf("%s has incomplete consumer membership", name)
					}
					key := groupKey{account.ID, stream.Name, consumer.Name}
					views[key] = append(views[key], groupView{name, *consumer.Cluster, consumer.Config.Replicas})
				}
			}
		}
		if streams != js.Streams {
			return result, fmt.Errorf("%s has incomplete stream inventory", name)
		}
	}
	// Find the authoritative view for every group, and determine whether the
	// degraded groups all name exactly the same stale follower.
	leaders := map[groupKey]groupView{}
	for key, groupViews := range views {
		for _, view := range groupViews {
			if view.info.Leader == "" {
				return result, fmt.Errorf("group %v has no observed leader", key)
			}
			if view.source != view.info.Leader {
				continue
			}
			if _, exists := leaders[key]; exists {
				return result, fmt.Errorf("group %v has competing leader views", key)
			}
			leaders[key] = view
		}
		leader, ok := leaders[key]
		if !ok {
			return result, fmt.Errorf("group %v has no authoritative leader view", key)
		}
		names := map[string]bool{leader.source: true}
		for _, p := range leader.info.Replicas {
			if _, ok := members[p.Name]; !ok || names[p.Name] {
				return result, fmt.Errorf("group %v has ambiguous membership", key)
			}
			names[p.Name] = true
		}
		if leader.expected > 0 && len(names) != leader.expected {
			return result, fmt.Errorf("group %v has incomplete replica membership", key)
		}
		if leader.info.RaftGroup != "" {
			raft, exists := members[leader.source].Raft[key.Account][leader.info.RaftGroup]
			if !exists || raft.State != "LEADER" || raft.Size != len(names) || raft.Quorum != len(names)/2+1 {
				return result, fmt.Errorf("group %v has no matching authoritative RAFT quorum", key)
			}
			for _, p := range leader.info.Replicas {
				if !p.Current || p.Offline {
					continue
				}
				follower, exists := members[p.Name].Raft[key.Account][leader.info.RaftGroup]
				if !exists || follower.State != "FOLLOWER" || follower.Term != raft.Term || follower.Size != raft.Size || follower.CatchingUp {
					return result, fmt.Errorf("group %v replica %s is not independently current", key, p.Name)
				}
			}
		} else if len(names) != 1 {
			return result, fmt.Errorf("group %v has no RAFT identity", key)
		}
		for _, view := range groupViews {
			if view.info.Leader != leader.source || !names[view.source] || view.info.RaftGroup != leader.info.RaftGroup {
				return result, fmt.Errorf("group %v membership or leadership is changing", key)
			}
		}
		current := 1 // The authoritative leader is itself reachable.
		for _, p := range leader.info.Replicas {
			if p.Current && !p.Offline {
				current++
				continue
			}
			if result.Target != "" && result.Target != p.Name {
				return result, fmt.Errorf("multiple degraded brokers")
			}
			result.Target = p.Name
			member := members[p.Name]
			progressAccount := key.Account
			if key == (groupKey{}) {
				progressAccount = ""
			}
			progress, found := member.Raft[progressAccount][leader.info.RaftGroup]
			if !found {
				return result, fmt.Errorf("group %v has no follower progress observation", key)
			}
			ordered := make([]string, 0, len(names))
			for name := range names {
				ordered = append(ordered, name)
			}
			sort.Strings(ordered)
			result.Stalls[key] = stall{leader.source, leader.info.RaftGroup, ordered, p.Lag, progress, sequences[p.Name][key]}
		}
		if current < len(names)/2+1 {
			return result, fmt.Errorf("group %v has no verified current majority", key)
		}
	}
	if result.Target != "" {
		for key, leader := range leaders {
			if leader.source == result.Target {
				return result, fmt.Errorf("stale broker leads group %v", key)
			}
			for _, p := range leader.info.Replicas {
				if p.Name == result.Target && len(leader.info.Replicas) < (len(leader.info.Replicas)+1)/2+1 {
					return result, fmt.Errorf("eviction would remove quorum for group %v", key)
				}
			}
		}
	}
	return result, nil
}

func sameStall(previous, current assessment) bool {
	if previous.Target == "" || previous.Target != current.Target || !reflect.DeepEqual(previous.Identities, current.Identities) || len(previous.Stalls) != len(current.Stalls) {
		return false
	}
	for key, old := range previous.Stalls {
		next, exists := current.Stalls[key]
		if !exists || next.Lag < old.Lag {
			return false
		}
		// Backlog can grow as the leader accepts more writes. The local RAFT
		// progress and sequence distinguish a stalled replica from catch-up.
		next.Lag = old.Lag
		if !reflect.DeepEqual(old, next) {
			return false
		}
	}
	return true
}
