package brokerrecovery

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	sampleInterval   = 30 * time.Second
	incidentAlertAge = 10 * time.Minute
	serviceAccount   = "/var/run/secrets/kubernetes.io/serviceaccount/"
)

type client struct {
	api, namespace, broker, token string
	kube, monitor                 *http.Client
}

type metadata struct {
	Name, UID, ResourceVersion string
	Generation                 int64
	DeletionTimestamp          *time.Time
	Labels                     map[string]string
	OwnerReferences            []struct {
		UID        string
		Controller bool
	}
}

type statefulSet struct {
	Metadata metadata
	Spec     struct{ Replicas int }
	Status   struct {
		ObservedGeneration                       int64
		Replicas, ReadyReplicas, UpdatedReplicas int
		CurrentRevision, UpdateRevision          string
	}
}

type pod struct {
	Metadata metadata
	Status   struct {
		PodIP, Phase string
		Conditions   []struct {
			Type, Status       string
			LastTransitionTime time.Time
		}
		ContainerStatuses []struct {
			Name         string
			Ready        bool
			RestartCount int
		}
	}
}

type incident struct {
	Name string
	UID  string
	At   time.Time
}
type recoveryRecord struct {
	Metadata metadata
	Data     map[string]string
}

// Run is called by a Kubernetes CronJob. The API's compare-and-set state is
// shared by successive jobs, including jobs rescheduled on another node.
func Run(ctx context.Context, namespace, broker string) error {
	if namespace == "" || broker == "" {
		return fmt.Errorf("namespace and broker are required")
	}
	token, err := os.ReadFile(serviceAccount + "token")
	if err != nil {
		return err
	}
	ca, err := os.ReadFile(serviceAccount + "ca.crt")
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return fmt.Errorf("invalid Kubernetes CA")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	monitorTransport := http.DefaultTransport.(*http.Transport).Clone()
	monitorTransport.Proxy = nil
	c := client{
		api:       "https://" + net.JoinHostPort(os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")),
		namespace: namespace, broker: broker, token: strings.TrimSpace(string(token)),
		kube:    &http.Client{Transport: transport, Timeout: 5 * time.Second},
		monitor: &http.Client{Transport: monitorTransport, Timeout: 5 * time.Second},
	}
	return c.reconcile(ctx, sampleInterval)
}

type statusError struct {
	Method, Path string
	Code         int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s %s returned HTTP %d", e.Method, e.Path, e.Code)
}

func request(ctx context.Context, httpClient *http.Client, method, address, token string, body any, output any) error {
	var raw []byte
	var err error
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		contentType := "application/json"
		if method == http.MethodPatch {
			contentType = "application/merge-patch+json"
		}
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &statusError{method, req.URL.Path, resp.StatusCode}
	}
	const maxResponse = 32 << 20
	if output == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(output)
}

func (c client) corePath() string { return "/api/v1/namespaces/" + c.namespace }
func (c client) stsPath() string {
	return "/apis/apps/v1/namespaces/" + c.namespace + "/statefulsets/" + c.broker
}
func (c client) recordPath() string { return c.corePath() + "/configmaps/" + c.broker + "-recovery" }
func (c client) get(ctx context.Context, path string, output any) error {
	return request(ctx, c.kube, http.MethodGet, c.api+path, c.token, nil, output)
}

// snapshot requires every expected peer to be reachable and Ready and the
// StatefulSet to have completed any rollout before checking NATS groups.
func (c client) snapshot(ctx context.Context) (map[string]observation, error) {
	var sts statefulSet
	if err := c.get(ctx, c.stsPath(), &sts); err != nil {
		return nil, err
	}
	n := sts.Spec.Replicas
	status := sts.Status
	if sts.Metadata.UID == "" || sts.Metadata.DeletionTimestamp != nil || n < 3 || status.ObservedGeneration != sts.Metadata.Generation || status.Replicas != n || status.ReadyReplicas != n || status.UpdatedReplicas != n || status.CurrentRevision == "" || status.CurrentRevision != status.UpdateRevision {
		return nil, fmt.Errorf("broker StatefulSet is unavailable or rolling out")
	}
	members := make(map[string]observation, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("%s-%d", c.broker, i)
		var p pod
		if err := c.get(ctx, c.corePath()+"/pods/"+name, &p); err != nil {
			return nil, err
		}
		owned := false
		for _, owner := range p.Metadata.OwnerReferences {
			if owner.Controller && owner.UID == sts.Metadata.UID {
				owned = true
			}
		}
		if !owned || p.Metadata.UID == "" || p.Metadata.DeletionTimestamp != nil || p.Status.Phase != "Running" || p.Metadata.Labels["controller-revision-hash"] != status.CurrentRevision || net.ParseIP(p.Status.PodIP) == nil {
			return nil, fmt.Errorf("broker pod %s is unavailable or changing", name)
		}
		item := observation{UID: p.Metadata.UID, Revision: status.CurrentRevision, Raft: map[string]map[string]raftProgress{}}
		for _, condition := range p.Status.Conditions {
			if condition.Type == "Ready" && condition.Status == "True" {
				item.ReadySince = condition.LastTransitionTime
			}
		}
		ready := false
		for _, container := range p.Status.ContainerStatuses {
			if container.Name == "nats" {
				ready = container.Ready
				item.Restarts = container.RestartCount
			}
		}
		if !ready || item.ReadySince.IsZero() {
			return nil, fmt.Errorf("broker pod %s is not ready", name)
		}
		addr := "http://" + net.JoinHostPort(p.Status.PodIP, "8222")
		var server struct {
			Name string `json:"server_name"`
			ID   string `json:"server_id"`
		}
		if err := request(ctx, c.monitor, http.MethodGet, addr+"/varz", "", nil, &server); err != nil {
			return nil, err
		}
		if server.Name != name || server.ID == "" {
			return nil, fmt.Errorf("broker monitoring identity changed for %s", name)
		}
		if err := request(ctx, c.monitor, http.MethodGet, addr+"/jsz?accounts=true&streams=true&consumers=true&config=true", "", nil, &item.JS); err != nil {
			return nil, err
		}
		if item.JS.ID != server.ID {
			return nil, fmt.Errorf("broker %s restarted during monitoring", name)
		}
		// /raftz defaults to the system account containing the metadata group.
		// Query application accounts individually for the stream/consumer groups.
		var sys map[string]map[string]raftProgress
		if err := request(ctx, c.monitor, http.MethodGet, addr+"/raftz", "", nil, &sys); err != nil {
			return nil, err
		}
		for _, groups := range sys {
			if _, ok := groups["_meta_"]; ok {
				item.Raft[""] = groups
			}
		}
		for _, account := range item.JS.Accounts {
			if len(account.Streams) == 0 {
				continue
			}
			var groups map[string]map[string]raftProgress
			if err := request(ctx, c.monitor, http.MethodGet, addr+"/raftz?acc="+url.QueryEscape(account.ID), "", nil, &groups); err != nil {
				return nil, err
			}
			item.Raft[account.ID] = groups[account.ID]
		}
		members[name] = item
	}
	return members, nil
}

// The recovery pod can start before Kubernetes has propagated its monitoring
// NetworkPolicy rules. Retry transport failures only during the initial read;
// no partial observation can enter the stall window or authorize eviction.
func (c client) initialSnapshot(ctx context.Context, retryInterval time.Duration) (map[string]observation, error) {
	for attempt := 0; ; attempt++ {
		members, err := c.snapshot(ctx)
		var transportErr *url.Error
		if err == nil || !errors.As(err, &transportErr) || attempt == 7 {
			return members, err
		}
		log.Printf("Initial broker monitoring connection unavailable; retrying: %v", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryInterval):
		}
	}
}

// Preserve ambiguous eviction claims while alerting on a stale incident.
// A healthy observation alone cannot prove that a delayed UID-bound eviction
// request has completed.
func unresolvedIncident(previous incident) error {
	if previous.UID != "" && time.Since(previous.At) >= incidentAlertAge {
		return fmt.Errorf("broker recovery incident for %s (UID %s) has been unresolved for %s; reconcile the original eviction before another attempt", previous.Name, previous.UID, time.Since(previous.At).Round(time.Second))
	}
	return nil
}

func (c client) reconcile(ctx context.Context, interval time.Duration) error {
	var record recoveryRecord
	if err := c.get(ctx, c.recordPath(), &record); err != nil {
		return err
	}
	if record.Metadata.ResourceVersion == "" {
		return fmt.Errorf("recovery record has no resource version")
	}
	var previous incident
	if raw := record.Data["incident"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &previous); err != nil {
			return err
		}
		if previous.Name == "" || previous.UID == "" || previous.At.IsZero() {
			return fmt.Errorf("invalid recovery incident")
		}
	}
	var first assessment
	var members map[string]observation
	for sample := 0; sample < 3; sample++ {
		var err error
		if sample == 0 {
			members, err = c.initialSnapshot(ctx, min(2*time.Second, interval))
		} else {
			members, err = c.snapshot(ctx)
		}
		if err != nil {
			log.Printf("Recovery deferred: %v", err)
			return unresolvedIncident(previous)
		}
		current, err := assess(members)
		if err != nil {
			log.Printf("Recovery deferred: %v", err)
			return unresolvedIncident(previous)
		}
		if previous.UID != "" {
			old, exists := members[previous.Name]
			replaced := exists && old.UID != previous.UID
			// When the old UID has disappeared, the eviction precondition
			// makes a delayed request harmless. A distinct degraded follower
			// also proves the previously repaired member is current again.
			if replaced && current.Target != previous.Name {
				log.Printf("Previous broker recovery completed: %s", previous.Name)
				_, err := c.record(ctx, record.Metadata.ResourceVersion, "")
				return err
			}
			log.Printf("Recovery deferred: prior eviction attempt %s at %s; waiting for full replication and retirement of the old pod UID", previous.UID, previous.At)
			return unresolvedIncident(previous)
		}
		if current.Target == "" {
			log.Print("JetStream replication current")
			return nil
		}
		if sample == 0 {
			first = current
		} else if !sameStall(first, current) {
			log.Print("Recovery deferred: replication or broker membership is changing")
			return nil
		}
		if sample < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(interval):
			}
		}
	}
	target := members[first.Target]
	if time.Since(target.ReadySince) < 2*interval {
		log.Print("Recovery deferred: broker only recently became ready")
		return nil
	}
	// Atomically claim the incident before issuing any mutation. A concurrent
	// CronJob, or a lost response, cannot issue a second eviction for it.
	data, err := json.Marshal(incident{Name: first.Target, UID: target.UID, At: time.Now().UTC()})
	if err != nil {
		return err
	}
	claimedVersion, err := c.record(ctx, record.Metadata.ResourceVersion, string(data))
	if err != nil {
		return err
	}
	// Recheck after claiming the record. A release or natural catch-up may
	// have started while the claim was being written.
	latest, err := c.snapshot(ctx)
	if err == nil {
		var current assessment
		current, err = assess(latest)
		if err == nil && !sameStall(first, current) {
			err = fmt.Errorf("broker state advanced after recovery claim")
		}
	}
	if err != nil {
		log.Printf("Recovery deferred: %v", err)
		_, clearErr := c.record(ctx, claimedVersion, "")
		return clearErr
	}
	// Eviction respects the StatefulSet's disruption budget. A UID precondition
	// fences a pod already replaced by Kubernetes between observation and action.
	body := map[string]any{"apiVersion": "policy/v1", "kind": "Eviction", "metadata": map[string]string{"name": first.Target, "namespace": c.namespace}, "deleteOptions": map[string]any{"preconditions": map[string]string{"uid": target.UID}}}
	log.Printf("Evicting stalled broker %s, UID %s, with verified surviving quorum", first.Target, target.UID)
	err = request(ctx, c.kube, http.MethodPost, c.api+c.corePath()+"/pods/"+first.Target+"/eviction", c.token, body, nil)
	var rejected *statusError
	if errors.As(err, &rejected) && (rejected.Code == http.StatusTooManyRequests || rejected.Code == http.StatusConflict || rejected.Code == http.StatusNotFound) {
		// The API explicitly rejected this eviction. Let the next job
		// re-observe the cluster. An ambiguous timeout retains the fence.
		_, clearErr := c.record(ctx, claimedVersion, "")
		return errors.Join(err, clearErr)
	}
	return err
}

func (c client) record(ctx context.Context, version, value string) (string, error) {
	body := map[string]any{"metadata": map[string]string{"resourceVersion": version}, "data": map[string]string{"incident": value}}
	var record recoveryRecord
	if err := request(ctx, c.kube, http.MethodPatch, c.api+c.recordPath(), c.token, body, &record); err != nil {
		return "", err
	}
	if record.Metadata.ResourceVersion == "" {
		return "", fmt.Errorf("recovery record update lacks resource version")
	}
	return record.Metadata.ResourceVersion, nil
}
