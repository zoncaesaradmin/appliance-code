package chart

import (
	"encoding/base64"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func cnpgRenderArgs(instances int) []string {
	return append(defaultRenderArgs(),
		"--kube-version", "1.36.8",
		"--api-versions", "postgresql.cnpg.io/v1/Cluster",
		"--api-versions", "postgresql.cnpg.io/v1/Database",
		"--api-versions", "postgresql.cnpg.io/v1/ImageCatalog",
		"--set", "rollout.aceInfra.enabled=true",
		"--set", "database.driver=postgres",
		"--set", "database.postgres.connectionSecretName=controlplane-database-connection",
		"--set", "database.postgres.cnpg.enabled=true",
		"--set", "database.postgres.cnpg.imageReference=registry.local/cnpg-postgis@sha256:"+strings.Repeat("b", 64),
		"--set", fmt.Sprintf("database.postgres.cnpg.instances=%d", instances),
		"--set", fmt.Sprintf("database.postgres.cnpg.synchronousStandbys=%d", instances/2),
		"--set", "database.postgres.cnpg.storageClass=zon-local-ha",
		"--set", "database.postgres.cnpg.apiServerCIDRs={10.43.0.1/32,192.168.1.155/32}",
		"--set", "database.postgres.cnpg.spreadAcrossZones=true",
		"--set", "database.postgres.local.geoDatabase.enabled=true",
		"--set", "database.postgres.local.providerDatabase.enabled=true",
		"--set", "database.postgres.local.offeringDatabase.enabled=true",
	)
}

func TestCNPGProvider(t *testing.T) {
	for _, instances := range []int{1, 3, 5} {
		t.Run(fmt.Sprint(instances), func(t *testing.T) {
			docs := renderChart(t, cnpgRenderArgs(instances)...)
			cluster := findByKindAndName(docs, "Cluster", "platform-postgres-ha")
			if cluster == nil || at(cluster, "spec", "instances") != instances {
				t.Fatalf("expected CNPG Cluster with %d instances", instances)
			}
			catalog := findByKindAndName(docs, "ImageCatalog", "platform-postgres-ha-images")
			if at(cluster, "spec", "imageCatalogRef", "major") != 16 ||
				!strings.Contains(fmt.Sprint(at(catalog, "spec", "images")), "registry.local/cnpg-postgis@sha256:") {
				t.Fatal("CNPG must select the signed image and explicit PostgreSQL major")
			}
			if at(cluster, "spec", "storage", "storageClass") != "zon-local-ha" ||
				at(cluster, "spec", "affinity", "podAntiAffinityType") != "required" ||
				at(cluster, "spec", "affinity", "topologyKey") != "kubernetes.io/hostname" {
				t.Fatal("CNPG must use separate provisioned PVCs and distinct hosts")
			}
			env := at(cluster, "spec", "env")
			wantEnv := []any{
				map[string]any{"name": "KUBERNETES_SERVICE_HOST", "valueFrom": map[string]any{"fieldRef": map[string]any{"fieldPath": "status.hostIP"}}},
				map[string]any{"name": "KUBERNETES_SERVICE_PORT", "value": "6443"},
			}
			if !reflect.DeepEqual(env, wantEnv) {
				t.Fatalf("CNPG instance manager must use its hosting server's Kubernetes API: %v", env)
			}
			sync := at(cluster, "spec", "postgresql", "synchronous")
			if instances == 1 {
				if sync != nil {
					t.Fatal("singleton candidate must not wait for a standby")
				}
			} else if at(cluster, "spec", "postgresql", "synchronous", "number") != instances/2 ||
				at(cluster, "spec", "postgresql", "synchronous", "dataDurability") != "required" ||
				at(cluster, "spec", "postgresql", "synchronous", "failoverQuorum") != true {
				t.Fatalf("invalid synchronous durability policy: %v", sync)
			}
			if findByKindAndName(docs, "StatefulSet", "platform-postgres") != nil ||
				findByKindAndName(docs, "PersistentVolume", "controlplane-database-data") != nil {
				t.Fatal("CNPG must not render the legacy database or hostPath PV")
			}
			for _, name := range []string{"controlplane", "geo", "provider", "offering"} {
				secret := findByKindAndName(docs, "Secret", name+"-database-connection")
				if secret == nil || at(secret, "type") != "kubernetes.io/basic-auth" {
					t.Fatalf("missing CNPG basic-auth Secret for %s", name)
				}
				raw, ok := at(secret, "data", "dsn").(string)
				if !ok {
					t.Fatalf("missing database DSN for %s", name)
				}
				dsn, err := base64.StdEncoding.DecodeString(raw)
				if err != nil || !strings.Contains(string(dsn), "@platform-postgres-ha-rw.ace-infra.svc.cluster.local:5432/") ||
					!strings.HasSuffix(string(dsn), "?sslmode=require&connect_timeout=3&target_session_attrs=read-write") {
					t.Fatalf("invalid connection contract for %s", name)
				}
			}
			for _, db := range []string{"geodata", "provider", "offering"} {
				resource := findByKindAndName(docs, "Database", "platform-postgres-ha-"+db)
				if resource == nil || at(resource, "spec", "databaseReclaimPolicy") != "retain" {
					t.Fatalf("missing retained database resource for %s", db)
				}
			}
			geo := findByKindAndName(docs, "Database", "platform-postgres-ha-geodata")
			if !strings.Contains(fmt.Sprint(at(geo, "spec", "extensions")), "postgis") ||
				!strings.Contains(fmt.Sprint(at(geo, "spec", "extensions")), "pgcrypto") {
				t.Fatal("Geo database must declare its required extensions")
			}
			policy := findByKindAndName(docs, "NetworkPolicy", "platform-postgres-allow")
			if at(policy, "spec", "podSelector", "matchLabels", "cnpg.io/cluster") != "platform-postgres-ha" {
				t.Fatal("network policy must select CNPG instances")
			}
		})
	}
}

func TestCNPGRecoveryPolicy(t *testing.T) {
	for _, tc := range []struct {
		availability string
		instances    int
	}{{"standard", 1}, {"standard", 3}, {"ha", 3}, {"ha", 5}} {
		t.Run(fmt.Sprintf("%s/%d", tc.availability, tc.instances), func(t *testing.T) {
			docs := renderChart(t, append(cnpgRenderArgs(tc.instances), "--set", "availability="+tc.availability)...)
			cluster := findByKindAndName(docs, "Cluster", "platform-postgres-ha")
			if tc.availability == "standard" {
				if at(cluster, "spec", "primaryLease") != nil || at(cluster, "spec", "probes") != nil ||
					at(cluster, "spec", "postgresql", "parameters", "wal_retrieve_retry_interval") != nil {
					t.Fatal("standard availability must use CNPG defaults")
				}
				return
			}
			if at(cluster, "spec", "primaryLease", "leaseDurationSeconds") != 10 ||
				at(cluster, "spec", "primaryLease", "renewDeadlineSeconds") != 6 ||
				at(cluster, "spec", "primaryLease", "retryPeriodSeconds") != 1 ||
				at(cluster, "spec", "probes", "liveness", "isolationCheck", "enabled") != true ||
				at(cluster, "spec", "postgresql", "synchronous", "number") != tc.instances/2 ||
				at(cluster, "spec", "postgresql", "synchronous", "failoverQuorum") != true ||
				at(cluster, "spec", "postgresql", "synchronous", "dataDurability") != "required" {
				t.Fatal("HA recovery must preserve fencing and synchronous quorum")
			}
			if at(cluster, "spec", "postgresql", "parameters", "wal_retrieve_retry_interval") != "2s" {
				t.Fatal("HA recovery must shorten standby WAL retrieval retries")
			}
			if at(cluster, "spec", "postgresql", "parameters", "wal_receiver_timeout") != nil {
				t.Fatal("HA recovery must preserve the CNPG receiver timeout")
			}
			for _, probe := range []string{"liveness", "readiness"} {
				if at(cluster, "spec", "probes", probe, "periodSeconds") != 5 ||
					at(cluster, "spec", "probes", probe, "failureThreshold") != 6 {
					t.Fatalf("unexpected %s probe timing", probe)
				}
			}
		})
	}
}

func TestCNPGRejectsUnsupportedValues(t *testing.T) {
	requireHelm(t)
	for _, override := range []string{
		"database.postgres.local.enabled=true",
		"database.postgres.cnpg.instances=2",
		"database.postgres.cnpg.synchronousStandbys=0",
		"database.postgres.cnpg.imageReference=ghcr.io/cloudnative-pg/postgis:latest",
		"database.postgres.cnpg.storageClass=",
	} {
		t.Run(override, func(t *testing.T) {
			args := append([]string{"template", "appliance", chartDir(t)}, cnpgRenderArgs(3)...)
			args = append(args, "--set", override)
			if err := exec.Command("helm", args...).Run(); err == nil {
				t.Fatal("expected invalid CNPG values to fail rendering")
			}
		})
	}
}

func TestCNPGRequiresCompatibleKubernetesAndEstablishedAPIs(t *testing.T) {
	requireHelm(t)
	args := append([]string{"template", "appliance", chartDir(t)}, cnpgRenderArgs(3)...)
	if err := exec.Command("helm", append(args, "--kube-version", "1.30.4")...).Run(); err == nil {
		t.Fatal("CNPG must reject the soaked Kubernetes 1.30 substrate")
	}
	argsWithoutAPIs := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == "--api-versions" {
			i++
			continue
		}
		argsWithoutAPIs = append(argsWithoutAPIs, args[i])
	}
	if err := exec.Command("helm", argsWithoutAPIs...).Run(); err == nil {
		t.Fatal("CNPG must reject a cluster without the operator APIs")
	}
}

func TestLocalPostgresConnectionUnchanged(t *testing.T) {
	docs := renderChart(t, append(defaultRenderArgs(),
		"--set", "rollout.aceInfra.enabled=true",
		"--set", "database.driver=postgres",
		"--set", "database.postgres.connectionSecretName=controlplane-database-connection",
		"--set", "database.postgres.local.enabled=true",
		"--set", "database.postgres.local.image.digest=sha256:"+strings.Repeat("a", 64),
	)...)
	if findByKindAndName(docs, "Cluster", "platform-postgres-ha") != nil {
		t.Fatal("legacy PostgreSQL must deploy independently of CNPG APIs")
	}
	secret := findByKindAndName(docs, "Secret", "controlplane-database-connection")
	raw, ok := at(secret, "data", "dsn").(string)
	if !ok || at(secret, "type") != "Opaque" || at(secret, "data", "username") != nil {
		t.Fatal("legacy PostgreSQL connection Secret contract changed")
	}
	dsn, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || !strings.Contains(string(dsn), "@platform-postgres.ace-infra.svc.cluster.local:5432/controlplane?sslmode=disable&connect_timeout=3&target_session_attrs=read-write") {
		t.Fatal("legacy PostgreSQL DSN contract changed")
	}
}

func TestInventoryProviderLayout(t *testing.T) {
	for _, test := range []struct {
		name        string
		nodes       string
		count       int
		distributed bool
	}{
		{"one server", "server-a", 1, false},
		{"three servers standard", "server-a,server-b,server-c", 3, false},
		{"three servers HA", "server-a,server-b,server-c", 3, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			replicas := 1
			if test.distributed {
				replicas = test.count
			}
			docs := renderChart(t, append(cnpgRenderArgs(test.count),
				"--set", "placement.nodeName=server-a,placement.replicaNodes={"+test.nodes+"}",
				"--set", fmt.Sprintf("blobStorage.retainedStorage=true,blobStorage.distributed=%t,blobStorage.replicas=%d,messaging.replicas=%d", test.distributed, replicas, replicas),
			)...)
			blob := findByKindAndName(docs, "StatefulSet", "blob-storage")
			if blob == nil || at(blob, "spec", "replicas") != replicas || at(blob, "spec", "serviceName") != "blob-storage-peers" {
				t.Fatal("expected common object storage StatefulSet")
			}
			if !strings.Contains(fmt.Sprint(at(blob, "spec", "volumeClaimTemplates")), "zon-blob-ha") ||
				findByKindAndName(docs, "PersistentVolumeClaim", "blob-storage-data") != nil ||
				findByKindAndName(docs, "Deployment", "blob-storage") != nil {
				t.Fatal("expected retained object storage volume layout")
			}
			cp := findByKindAndName(docs, "Deployment", controlPlaneDeploymentName)
			if at(cp, "spec", "template", "spec", "nodeSelector") != nil || at(cp, "spec", "template", "spec", "affinity", "nodeAffinity") == nil {
				t.Fatal("singleton application must use eligible inventory placement")
			}
			if findByKindAndName(docs, "PersistentVolumeClaim", controlPlaneDeploymentName+"-data") != nil {
				t.Fatal("control plane requires node-local application data")
			}
			args := []string{"template", "appliance-message-broker", filepath.Join(chartDir(t), "..", "appliance-message-broker"),
				"--namespace", "ace-infra",
				"--set", fmt.Sprintf("retainedStorage=true,clustered=%t,replicaCount=%d", test.distributed, replicas),
				"--set", "nodeNames={" + test.nodes + "}",
				"--set", "storage.storageClassName=zon-nats-ha",
				"--set", "image.digest=sha256:" + strings.Repeat("a", 64),
				"--set", "recovery.image=registry.local/appliance-control-plane:qualification"}
			out, err := exec.Command("helm", args...).CombinedOutput()
			if err != nil {
				t.Fatalf("broker render: %v\n%s", err, out)
			}
			for _, required := range []string{"kind: StatefulSet", "serviceName: message-broker-peers", "name: data-ha", "storageClassName: zon-nats-ha", "runAsUser: 10032", fmt.Sprintf("replicas: %d", replicas)} {
				if !strings.Contains(string(out), required) {
					t.Fatalf("broker lacks common provider contract %q", required)
				}
			}
			if test.distributed {
				for _, required := range []string{"kind: CronJob", "concurrencyPolicy: Forbid", "kind: RoleBinding", "resources: [\"pods/eviction\"]", "port: 8222", "image: \"registry.local/appliance-control-plane:qualification\""} {
					if !strings.Contains(string(out), required) {
						t.Fatalf("broker recovery lacks %q", required)
					}
				}
				for i := 0; i < replicas; i++ {
					if !strings.Contains(string(out), fmt.Sprintf("nats://message-broker-%d.", i)) {
						t.Fatalf("missing route for member %d", i)
					}
				}
			} else if strings.Contains(string(out), "kind: CronJob") {
				t.Fatal("singleton messaging must not enable peer recovery")
			}
		})
	}
}
