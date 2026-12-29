# K3s Deployment Topology

This document is the visual reference for the appliance's production K3s layout. It distinguishes always-running product pods, the workflow engine, temporary workflow task pods, K3s-managed platform pods, storage, and external systems.

## System View

```mermaid
flowchart TD
    Client["Clients<br/>REST / MCP / Podman / Skopeo / ORAS / Helm"]
    Source["Allowlisted internal Git source"]
    BackupTarget[("Operator-provided local backup target")]

    subgraph Node["Dedicated single-node K3s appliance"]
        subgraph IngressNS["K3s ingress namespace"]
            Traefik["Traefik pod<br/>HTTPS ingress; HTTP when plaintext-http is enabled"]
        end

        subgraph SystemNS["ace-control namespace"]
            Control["Controlplane pod<br/>REST + MCP + auth + orchestration"]
            ControlPVC[("Control-plane RWO PVC<br/>SQLite + durable application state")]
            MessageBroker["Message broker (NATS)<br/>JetStream"]
        end

        subgraph AppsNS["ace-apps namespace"]
            UI["UI pod<br/>SPA + reverse proxy to controlplane"]
            HostAgent["Host-agent pod"]
            AutomationRuntime["Automation-runtime pod"]
        end

        subgraph ArtNS["artifacts namespace"]
            ArtifactServer["Artifact Server pod"]
            ArtifactServerPVC[("Artifact Server RWO PVC")]
        end

        subgraph WorkflowNS["workflows namespace"]
            WorkflowController["Workflow Controller pod<br/>Internal workflow reconciliation"]
        end

        subgraph BuildNS["appliance-builds namespace"]
            Build["Ephemeral Buildah task pod<br/>Created by a Workflow"]
            Scan["Ephemeral Syft / Grype task pod<br/>SBOM + vulnerability evidence"]
            ImageOps["Ephemeral Skopeo / ORAS task pod<br/>Inspect + verify + copy + artifact operations"]
        end

        subgraph OpsNS["appliance-operations namespace"]
            Backup["Backup CronJob pod<br/>Runs only on schedule"]
            Upgrade["Upgrade / restore Job pod<br/>Operator initiated"]
        end

        subgraph K3sSystem["K3s-managed platform pods"]
            K3sAPI["Kubernetes API and controllers"]
            DNS["CoreDNS"]
            Storage["Local-path storage provisioner"]
            Metrics["Metrics server"]
            Network["K3s networking and service load balancer"]
        end
    end

    Client -->|"TCP 443; TCP 80 when plaintext-http is enabled"| Traefik
    Traefik -->|"/ and browser UI paths"| UI
    Traefik -->|"/api/v1/* and /mcp"| Control
    Traefik -.->|ForwardAuth<br/>"/internal/auth/check"| Control
    Traefik -->|"/v2/*"| ArtifactServer

    Control --> ControlPVC
    ArtifactServer --> ArtifactServerPVC
    Control -->|"Submit, observe, and terminate constrained Workflows"| K3sAPI
    WorkflowController -->|"Watch Workflows and reconcile task pods"| K3sAPI
    K3sAPI -->|"Workflow status"| Control
    WorkflowController -.->|"Creates and supervises"| Build
    WorkflowController -.->|"Creates and supervises"| Scan
    WorkflowController -.->|"Creates and supervises"| ImageOps

    Build -->|"Fetch immutable commit"| Source
    Build -->|"Publish OCI image"| ArtifactServer
    Scan -->|"Read image by digest"| ArtifactServer
    ImageOps -->|"OCI image/artifact operations"| ArtifactServer

    Backup --> ControlPVC
    Backup --> ArtifactServerPVC
    Backup --> BackupTarget
    Upgrade --> ControlPVC
    Upgrade --> ArtifactServerPVC
```

## Always-Running Product Pods

| Pod | Replicas | Public route | Responsibility |
| --- | ---: | --- | --- |
| UI service | 1 | `/`, browser UI paths | Login page, appliance shell, and React/TypeScript SPA assets. Browser workflows call the control-plane OpenAPI routes directly under `/api/v1`. |
| Control plane | 1 | `/api/v1/*`, `/mcp` | REST, MCP, local identity, sessions, API tokens, RBAC, registry-token issuance, internal ForwardAuth decisions, audit, builds, artifact metadata, reconciliation, and internal maintenance scheduling |
| Artifact Server | 1 | `/v2/*` | OCI manifests, tags, digests, referrers, blobs, enhanced search, scrub, deduplication, garbage collection, and internal events |
| Workflow Controller | 1 | None | Watches appliance-owned `Workflow` resources and reconciles build, scan, and image-operation task pods |
| Traefik | K3s-managed | TCP 443; TCP 80 when `plaintext-http` is enabled | TLS termination, optional plaintext HTTP for that capability, canonical-host enforcement, request limits, and routing to the control plane or Artifact Server |

SQLite runs inside the control-plane process and stores files on its PVC. It is not a separate pod. MCP is part of the same Go server and is not a separate pod. Argo Server and its UI are not deployed in v1: the Workflow Controller can operate independently, and the appliance's own UI plus control plane remain the only user-facing surfaces.

## Temporary Workload Pods

| Workload | Creation model | Lifetime | Important controls |
| --- | --- | --- | --- |
| Buildah build | One appliance-generated Workflow per build | Until success, failure, cancellation, or deadline | Rootless, non-privileged task pod, no host runtime socket, `emptyDir` workspace, short-lived credentials, default-deny network policy, resource and log limits |
| Syft/Grype analysis | Workflow task per requested image analysis | Until evidence is persisted | Image selected by digest, pinned scanner and database identities, read-only registry scope, bounded output |
| Skopeo/ORAS utility | Workflow task per server-side inspect/copy/promotion/artifact operation when needed | Until operation completes | Structured arguments only, isolated auth file, destination-scoped credentials, digest verification, idempotent reconciliation |
| Backup | Kubernetes CronJob plus on-demand operator run | Scheduled maintenance window | Quiesces relevant background work, captures consistent SQLite/artifact-server state, encrypts and exports off appliance, verifies checksums |
| Upgrade/restore | Explicit operator-controlled Job or node-level installer operation | Maintenance window | Preflight, verified backup, compatibility checks, exclusive locks, restore-based rollback |

The control-plane server does not run arbitrary shell commands in HTTP handlers and does not accept arbitrary user-supplied Workflow YAML. It renders versioned, allowlisted workflow templates through a typed adapter. The workflow engine owns task scheduling and pod reconciliation; the control plane owns authentication, authorization, business state, audit, cancellation intent, and result acceptance.

Completed Workflow resources have a bounded TTL. The control-plane SQLite database is authoritative for durable build/workflow history, so v1 does not enable workflow archive/offloading or add a separate database for the workflow engine.

## K3s Platform Pods

K3s supplies and owns its normal platform components, including:

- Kubernetes API and controllers
- CoreDNS
- local-path storage provisioner
- metrics server
- Traefik and service load-balancer components
- cluster networking components

These are substrate services rather than appliance feature modules. Their exact images and versions are pinned indirectly through the accepted K3s release compatibility manifest.

## Network Paths

| Source | Destination | Allowed purpose |
| --- | --- | --- |
| External clients | Traefik TCP 443 | Canonical HTTPS entry point |
| External clients | Traefik TCP 80 | Public UI and API only when `plaintext-http` is enabled; otherwise unused or HTTPS redirect |
| Traefik | Control plane public listener | REST and MCP routes, plus cluster-internal ForwardAuth checks at `/internal/auth/check` for protected app ingress |
| Traefik | Artifact Server | OCI `/v2/*` data path |
| Control plane | Kubernetes API | Create/get/watch/terminate appliance-owned Workflows and read their task-pod status/logs through namespace-limited RBAC |
| Workflow Controller | Kubernetes API | Reconcile Workflow CRs and their task pods in the managed build namespace |
| Control plane | Artifact Server | Health, catalog reconciliation, and authorized lifecycle operations |
| Build task pod | Allowlisted internal Git hosts | Fetch immutable source commit |
| Build task pod | Artifact Server | Pull approved base images and push only to authorized repository prefixes |
| Scan/utility task pods | Artifact Server | Digest-bound read or explicitly authorized copy/write operations |
| Workload pods | CoreDNS | Cluster and explicitly allowlisted internal name resolution |
| Backup Job | Backup destination | Encrypted recovery-set export |

All namespaces start with default-deny ingress and egress, including denied public egress. The K3s API, internal listeners, metrics, profiling, registry management routes, and health details are not exposed through public ingress.

## Storage View

```mermaid
flowchart LR
    Control["Control-plane pod"] --> CPVC[("RWO PVC")]
    CPVC --> SQLite["SQLite database"]
    CPVC --> State["Audit checkpoints and durable state"]

    ArtifactServer["Artifact Server pod"] --> ZPVC[("RWO PVC")]
    ZPVC --> OCI["OCI layout: manifests and blobs"]
    ZPVC --> Index["Derived search/index state"]

    Backup["Coordinated backup Job"] --> CPVC
    Backup --> ZPVC
    Backup --> Remote[("Encrypted off-appliance recovery set")]
```

The Artifact Server content and control-plane metadata have different authorities:

- Artifact Server is authoritative for OCI manifests, tags, digests, referrers, and blobs.
- The control plane is authoritative for users, RBAC, grants, builds, audit, lifecycle intent, and appliance-specific artifact metadata.
- Search indexes, events, and cached catalog data are derived and must be rebuildable after restore.
- Workflow CRs and task pods are operational state. Versioned workflow templates are release assets, while durable operation history and accepted results live in SQLite.

## Deliberately Absent Pods

V1 does not deploy separate pods for:

- PostgreSQL or another control-plane database
- Redis or a message broker
- MCP
- identity, authorization, or local-user services
- a second registry identity store
- Argo Server/UI or a workflow-archive database
- Podman or Helm as resident services

Podman is a supported client/local runtime and test tool. Helm is packaging and chart tooling. ORAS and Skopeo normally run as clients; server-owned operations may use temporary utility Jobs.

## Steady-State Summary

The normal product steady state is intentionally small:

```text
K3s platform pods
  + one UI pod
  + one control-plane pod
  + one Artifact Server pod
  + one Workflow Controller pod
  + their two RWO PVCs
```

Build, scan, and image-operation task pods exist only while their Workflows are active. Backup, upgrade, and restore pods exist only while their corresponding operational Jobs are active. V1 ships this complete topology as one appliance package; package profiles are deferred.

## CloudNativePG database provider (qualification candidate)

The appliance-control-plane chart supports an explicit CNPG provider in the
infrastructure rollout. It uses the same four connection Secret names and
capability-selected database roles as the existing embedded PostgreSQL provider.
The current signed installer continues to select the local single-instance
provider. Enabling CNPG requires a separate signed operator and operand
qualification and a compatible K3s release.

The candidate chart expects the CNPG 1.31 Cluster, Database and ImageCatalog
APIs to be established before applying the infrastructure release. It selects
PostgreSQL major 16 explicitly through an ImageCatalog and expects the signed
PostGIS operand as `registry.local/cnpg-postgis@sha256:<digest>`. It rejects
concurrent local and CNPG providers, missing APIs, unsupported Kubernetes
versions, and implicit conversion of an existing database.

Each instance has its own PVC in the installer-selected storage class. Required
hostname anti-affinity places the instances on distinct schedulable nodes;
validated availability-zone labels can enable zone spreading. One instance is
useful for functional qualification, and odd multi-instance counts use
`floor(instances/2)` synchronous standbys with required durability and failover
quorum. The read-write Service supplies the database endpoint independent of
the primary instance. The connection Secrets retain their existing names and
include the application's username, password and DSN. CNPG connections require
TLS; certificate verification and trust distribution remain production
qualification requirements.

The infrastructure NetworkPolicy permits application-specific SQL access,
cluster-internal replication, and operator communication. The installer must
supply the Kubernetes API Service and endpoint addresses as host CIDRs; the
chart permits only those destinations for API traffic. The namespace retains
the appliance's Restricted security policy.

The operator and operand image, offline seeding and signed bundle resolution,
CNPG readiness and recovery integration, and an explicit data migration path
must be qualified before exposing this option through `zonctl`. CNPG
durability does not establish availability of singleton application workloads,
the message broker, blob storage, or ingress.
