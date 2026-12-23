# Developer Container

Two Makefile targets (`make dev-shell`, `make dev-run`) give you a
container with a known, shared toolchain (Go, Node.js/npm, Buildah, Skopeo, etc.).
This is where the control-plane's release container image actually gets
built (`make -C services/controlplane image`, run from inside `make
dev-shell`), and it's also useful for reproducing a CI build failure
interactively in the exact same environment CI runs in. **It requires a
Linux host with Podman or Docker installed** (the Linux build server
itself, or a Linux dev machine) — see "Supported Hosts" below.

**The control-plane container image is built only on the Linux build
server/CI, inside this shared container — never directly on a developer
machine's host, and never on macOS at all**, regardless of what
container tooling happens to be installed there. Building it straight
on a bare host (even a Linux one) would lose the point of a known,
audited, reproducible toolchain; building it from macOS would additionally
mean no architecture or environment guarantees at all. Day to day, a
laptop only needs the local language toolchains for the thing being
worked on: Go for backend/service binaries, and Node.js/npm for the
React control-plane UI (see `services/controlplane-ui/README.md`).
No containers or Podman are needed for local UI development.

## Supported Hosts

`make dev-shell`/`make dev-run` are **Linux-only** (the build server or
a Linux dev machine). **macOS is not a supported host for any container
tooling in this repo** — do not install Podman/Docker on macOS for this
repo's sake; there is nothing here for it to build or run.

## What This Repository Owns vs. What It Doesn't

- **The dev-container image** (`development-container/dev-build`) is built and
  published from **`appliance-release/deps/development-container/`** (not this
  repo). This repository only *consumes* it — pulls an arch-suffixed tag
  (`latest-amd64` / `latest-arm64`), runs it, mounts this repo in. There is no
  Dockerfile for that image here, and there shouldn't be.
- Tags are always arch-suffixed. Bare `:latest` is rejected by composition:
  `DEV_IMAGE_TAG=latest` becomes `latest-<TOOLING_ARCH>`. `TOOLING_ARCH` is
  always the **host** Go arch so nested Buildah works; set `TARGET_ARCH` for
  product packaging (may differ — cross-arch uses host tooling +
  `GOARCH`/`buildah --arch`). Interactive `make dev-shell` uses the host arch.

## Prerequisites

- A **Linux** host (see "Supported Hosts" above).
- [Podman](https://podman.io/) (the default container engine; see
  `CONTAINER_ENGINE` below to use Docker instead).
- A persistent Podman auth file for the dev-container registry image.
  `ghcr.io/zoncaesaradmin/development-container` is **not** public; log
  in once non-interactively with `DEV_REGISTRY_USER`/`DEV_REGISTRY_TOKEN`
  (either via `make dev-registry-login` or the explicit `podman login
  --username ... --password-stdin ...` form), or point
  `DEV_REGISTRY_AUTH_FILE` at a different existing auth-file path.
  Creating the directory alone is not enough; `podman login` is what
  actually creates/populates the auth file.
- `DEV_REGISTRY_USER`/`DEV_REGISTRY_TOKEN` exported in the environment when you
  want to run `make -C services/controlplane image` inside the dev container.
  Those variables are for the image push step, not for the outer
  dev-container pull anymore.

## Usage

```
make dev-shell    # interactive shell in the dev container, this repo mounted at /workspace
make dev-run SCRIPT=path/to/script.sh   # run one script in the dev container, then exit
```

`make dev-shell` is for manual work: reproducing a CI failure, poking
around the toolchain, running ad hoc commands against the mounted tree
in the same environment CI uses. Type `exit` (or
Ctrl-D) to leave — the container is ephemeral (`--rm`), so that's the
entire teardown; there's nothing else to clean up. `vim` is ensured
present on entry (installed on first use via whatever package manager
the image has, if it isn't already there).

`make dev-run SCRIPT=...` is the non-interactive/automation counterpart:
it runs the given script — a path under this repo, since the whole repo
is mounted at `/workspace` and that's the container's working directory
— inside the same container image, then exits. Use this for scripted
reproduction/debugging steps you don't want to babysit interactively.

Both mount the repo read-write at `/workspace` and persist durable caches
under `$(DEV_CACHE_DIR)` on the host so repeated invocations do not start
from an empty nested filesystem:

- Go build/module caches (`go-build`, `go-mod`)
- Nested containers-storage for Buildah/Podman/Skopeo
  (`containers/$(DEV_STORAGE_DRIVER)/user` →
  `/home/devcontainer/.local/share/containers`, and
  `containers/$(DEV_STORAGE_DRIVER)/system` → `/var/lib/containers`)

Without the containers-storage mounts, graphroot lived only in the outer
container writable layer and large nested image builds (for example a
vLLM-based inference runtime) could exhaust nested disk even when the
host still had free space.

`DEV_RUN` always passes `--privileged` and `--device /dev/fuse`, and
defaults `STORAGE_DRIVER` / `DEV_STORAGE_DRIVER` to `overlay` so nested
builds share layers instead of copying them with `vfs`. If overlay fails
on a given host, fall back with `DEV_STORAGE_DRIVER=vfs` (host paths are
driver-specific, so the two layouts never mix). The image itself still
defaults to `vfs` for non-privileged consumers.

### Git over SSH from inside the container

`make dev-shell` / `make dev-run` forward host SSH credentials when present:

- if `SSH_AUTH_SOCK` points at a live agent socket, it is mounted into the
  container as `/ssh-agent`
- if `~/.ssh` exists on the host, it is mounted read-only at
  `/home/devcontainer/.ssh`

That is why host `git pull` can work while an older container shell failed
with `Permission denied (publickey)`: the workspace was mounted, but SSH
keys were not.

On the host, before entering the shell, make sure GitHub auth is available:

```bash
# Preferred: agent (needed if your key has a passphrase)
eval "$(ssh-agent -s)"
ssh-add -l || ssh-add   # add your GitHub key if the agent is empty
ssh -T git@github.com   # should succeed on the host first

make dev-shell
# inside:
ssh -T git@github.com
git pull
```

If `ssh-add -l` is empty and you do not use an agent, a non-passphrase key
under `~/.ssh` is enough via the read-only mount. Passphrase-protected keys
still need `ssh-add` on the host.

## Configuration

Every setting below is a Makefile variable — override per-invocation
(`make dev-shell DEV_IMAGE_TAG=v0.1.0`), export it in your shell, or copy
[`dev-container/env.example`](../dev-container/env.example) to
`dev-container/env` (gitignored) for a persistent per-developer default.

| Variable | Default | Purpose |
| --- | --- | --- |
| `CONTAINER_ENGINE` | `podman` | Container engine binary (`docker` also works for `dev-shell`/`dev-run`). |
| `SUDO` | `sudo -n` | Non-interactive prefix used to run the outer container rootful when Podman is rootless on the host. |
| `DEV_REGISTRY` | `ghcr.io/zoncaesaradmin/development-container` | Registry host, or legacy host/repo path. |
| `DEV_IMAGE_REPO` | *(empty)* | Optional repo path between host and name (e.g. `development-container`). |
| `DEV_IMAGE_NAME` | `dev-build` | Image name within the registry/repo. |
| `DEV_IMAGE_TAG` | `latest` | Base tag; composed to `latest-<arch>` (`amd64`/`arm64` from `TARGET_ARCH` or host). Pin e.g. `v0.1.0` → `v0.1.0-amd64`. |
| `TARGET_ARCH` | *(host Go arch)* | Product/tooling arch for `dev-run` (`--arch`) and tag composition. |
| `DEV_REGISTRY_TLS_VERIFY` | `true` | TLS verify for outer podman login/pull and for service-image push. Set `false` for LAN registries with host-mismatch certs. |
| `SERVICE_IMAGE_REGISTRY` | host of `DEV_REGISTRY` (required) | Push registry host for `make -C services/<svc> image`. No hardcoded fallback — set `DEV_REGISTRY` or override with env / `make … SERVICE_IMAGE_REGISTRY=…`. |
| `SERVICE_IMAGE_REPO` | `appliance-images` | Repo path for all service-image pushes. Override with env or make CLI. |
| `SERVICE_IMAGE_NAME` | per-service Makefile, else directory name | Image name (e.g. `appliance-control-plane`). Set in the service Makefile or pass on the make CLI. |
| `DEV_IMAGE` | composed from registry[/repo]/name:tag | Full image reference; set directly to bypass the composed variables above. |
| `DEV_REGISTRY_AUTH_FILE` | `$(HOME)/.config/containers/auth.json` | Persistent auth file Podman uses to pull the private dev-container image. |
| `DEV_CACHE_DIR` | `$(HOME)/.cache/appliance-code-dev` | Host directory for Go caches and nested containers-storage bind mounts. |
| `DEV_STORAGE_DRIVER` | `overlay` | Nested Buildah/Podman storage driver (`overlay` or `vfs`). Requires privileged+/dev/fuse for overlay (already true for `DEV_RUN`). |
| `DEV_CONTAINER_HOME` | `/home/devcontainer` | Home path inside the image for Go cache and user containers-storage bind-mounts (matches image `USERNAME`). |
| `DEV_VOLUME_OPTS` | *(empty)* | Suffix appended to every bind-mount flag. Set to `:Z` on SELinux-enforcing hosts (Fedora, RHEL, CentOS) so Podman can relabel the mounted directories. |

## Developer Workstation Setup

### Linux

**One-time setup:**

```bash
# install Podman via your distro's package manager
export DEV_REGISTRY_USER=<github-username>
export DEV_REGISTRY_TOKEN=<PAT with read:packages>
make dev-registry-login
```

`make dev-registry-login` is intentionally non-interactive: it creates
the auth-file directory if needed, then runs `podman login` with
`--username "$DEV_REGISTRY_USER"` and `--password-stdin` so the command does
not stop and prompt for credentials.

You do *not* need a separate `podman pull` step — `make
dev-shell`/`make dev-run` use Podman `--pull=newer`, so a mutable tag
such as `latest` is refreshed when the registry has a newer digest.
Pin a digest or immutable tag when you need a frozen image. Podman talks
to the kernel directly on Linux, so there's no VM/machine step to manage.

### macOS

**Not supported.** Do not install Podman/Docker on macOS for this repo
— `make dev-shell`/`make dev-run` are Linux-only, and the control-plane
or UI images are only ever built on the Linux build server, never here.
Use local Go commands for backend work and local Node.js/npm commands for
the React UI instead (see `services/controlplane-ui/README.md`); for
anything needing the shared container toolchain, use a Linux dev machine
or the build server itself.

### Windows (untested)

Podman Desktop for Windows manages a WSL2-backed machine. The gap is
`make`/`bash` themselves — run these commands from inside a WSL2 distro
(where both are native) with Podman Desktop's WSL2 integration enabled,
rather than from PowerShell directly.

## Building the Control-Plane Image

On the Linux build server (or a Linux dev machine), this repo alone is
enough — no sibling checkout of `platformkit` is needed. `platformkit`
is a normal versioned `go.mod` dependency
(`github.com/zoncaesaradmin/platformkit`), and `services/controlplane/vendor/`
already carries its exact pinned source, so the image build never
touches the network.

### Building the image

There are two different concerns here:

1. One-time host bootstrap.
2. Normal day-to-day use of `make dev-shell` and `make image`.

Only the first of those is a one-time setup.

#### One-time host bootstrap

Do these only once per Linux host:

```bash
export DEV_REGISTRY_USER=<github-username>
export DEV_REGISTRY_TOKEN=<PAT with read:packages>
make dev-registry-login
```

Then, the first time you ever run `make dev-shell` or `make dev-run` on
that host, enter your sudo password once if prompted. That one prompt is
for `dev-sudo-setup` to install the scoped sudoers rule for `podman`.
After that, later `make dev-shell` and `make dev-run` calls should not
ask for the sudo password again on that host.

If you already completed that bootstrap once, do not repeat it just
because you changed a config value or because you are opening the dev
container again.

If the registry token rotates, refresh only the auth file with another
non-interactive login using the same environment variables:

```bash
export DEV_REGISTRY_USER=<github-username>
export DEV_REGISTRY_TOKEN=<new-PAT with read:packages>
make dev-registry-login
```

That does not mean you need to redo the one-time sudo bootstrap.

#### Normal service-image build flow

Shared [`build/service-image.mk`](../build/service-image.mk) defaults
`SERVICE_IMAGE_REGISTRY` to the host of `DEV_REGISTRY`, `SERVICE_IMAGE_REPO` to
`appliance-images`, and `SERVICE_IMAGE_NAME` to the service Makefile value (or
the service directory name). Outer `DEV_IMAGE_*` vars only name the
development-container pull for `make dev-shell` and never the service image.
That means a build server that already points `DEV_REGISTRY` at the artifact
registry can build and push service images without setting any
`SERVICE_IMAGE_*` variables.

```bash
git clone <appliance-code-remote> appliance-code
cd appliance-code

export DEV_REGISTRY_USER=<github-username>
export DEV_REGISTRY_TOKEN=<PAT with write:packages (also covers read)>
export DEV_REGISTRY=artifact-dns-1.appliance.internal
export DEV_IMAGE_REPO=development-container
export DEV_IMAGE_NAME=dev-build
export DEV_IMAGE_TAG=latest
export DEV_REGISTRY_TLS_VERIFY=false
make dev-shell

# now inside the container:
make -C services/controlplane image-local   # local storage only
make -C services/controlplane image         # build + push
# → ${DEV_REGISTRY}/appliance-images/appliance-control-plane:<git-describe>

make -C services/controlplane-ui image      # same pattern; name is appliance-ui
# → ${DEV_REGISTRY}/appliance-images/appliance-ui:<git-describe>
exit
```

`make image` requires `DEV_REGISTRY_USER`/`DEV_REGISTRY_TOKEN` and uses
`DEV_REGISTRY_TLS_VERIFY` for push TLS. If `DEV_REGISTRY` is already the
artifact registry host, `SERVICE_IMAGE_REGISTRY` is not required. Override the
service image destination on the make CLI only when it must differ from the
default:
`make -C services/controlplane image SERVICE_IMAGE_REGISTRY=… SERVICE_IMAGE_REPO=… SERVICE_IMAGE_NAME=… SERVICE_IMAGE_TAG=v0.1.0`.
Do not set `DEV_IMAGE_NAME` hoping to rename the service image — that variable
is for `development-container/dev-build`.

`DEV_RUN` forwards pull `DEV_*` vars plus `SERVICE_IMAGE_REGISTRY` /
`SERVICE_IMAGE_REPO` / `SERVICE_IMAGE_NAME` / `SERVICE_IMAGE_TAG` into the
container; `dev-sudo-setup` keeps those names in sudo `env_keep`.
`DEV_RUN` also passes `--entrypoint ""` so a wrongly tagged service image
(whose entrypoint does `mkdir /data/zon/logs/…`) cannot hijack `dev-shell`.

For offline builds, the build host resolves the LAN registry and the hostname
in its HTTPS token challenge before starting the tooling container. Podman adds
those addresses to the container's hosts file so split DNS on a multihomed
build host works for nested image pulls. Both names must resolve on the build
host. The challenge probe follows the configured registry TLS verification
setting.

If `make dev-shell` still lacks `go`/`buildah` after a pull, inspect the
tag — `development-container/dev-build` may have been overwritten by a
service push. Set `ZON_WS` to the absolute workspace, then republish with
`make -C "$ZON_WS/appliance-release/deps/development-container" release TARGET_ARCH=amd64`
or select `arm64` for that architecture. Pull the resulting image again.

The outer `podman run` that pulls and starts the shared dev-container
image no longer depends on a separate rootful login. Instead, it uses
Podman's `--authfile` support to point rootful Podman at the build
user's persistent auth file (`DEV_REGISTRY_AUTH_FILE`, default
`~/.config/containers/auth.json`).

`make dev-shell`/`make dev-run` depend on a `dev-sudo-setup` step (see
its comment in the root `Makefile`) that, only the first time it's
needed on a given host, does one thing:

1. Writes a NOPASSWD sudoers rule scoped to exactly the `podman` binary
   path (never a blanket sudo grant), validating it with `visudo -c`
   before it takes effect and rolling back if validation fails. Writing
   this needs one interactive `sudo` authentication — unavoidably, since
   nothing can grant itself root the very first time.

That check is idempotent: on every run after the first, it detects the
sudoers rule already exists and skips it, so no later `make
dev-shell`/`dev-run`/`image` invocation should prompt for a sudo
password again on that host. Keep `DEV_REGISTRY_USER`/`DEV_REGISTRY_TOKEN`
exported when you plan to run `make image` inside the container (e.g. in
the shell profile that runs these commands, or your CI job's secret env
vars).

If a host is already rootful, or only ever uses `dev-shell` for plain
interactive debugging and you don't want this bootstrap to touch
`/etc/sudoers.d` at all, set `SUDO=` (empty) — see
`dev-container/env.example`; `dev-sudo-setup` is a no-op whenever `SUDO`
is empty.

### Why rootful?

A rootless outer container only gets a single, fully-consumed
user-namespace mapping. Buildah building the control-plane image inside
that container needs to create *another*, independent mapping (for the
image layers it extracts, which need real multi-UID/GID ownership, e.g.
`/etc/gshadow` owned by `gid 42`) — and the kernel refuses that second
nested mapping no matter which build tool is used (`podman build` and
`buildah bud` both hit the same wall; `buildah bud` is still preferred
over `podman build` once running rootful, since Buildah's chroot
isolation, `BUILDAH_ISOLATION=chroot`, needs no build-time namespace at
all). Rootful `podman run` gives the outer container a real, unrestricted
namespace, so the nested build inside it just works.

If `platformkit` (or any other dependency) gets bumped, refresh the
vendored tree once — this does need network access and read access to
the private `platformkit` repo, one-time per machine:

```bash
git config --global url."ssh://git@github.com/".insteadOf "https://github.com/"
go env -w 'GOPRIVATE=github.com/zoncaesaradmin/*'
```

Then, whenever a dependency actually changes:

```bash
cd services/controlplane
make vendor    # go mod tidy && go mod vendor
git add go.mod go.sum vendor
```

From here, the remaining release-engineering steps (SBOM via Syft,
vulnerability scan via Grype, signing via Cosign, `skopeo copy` export
to `control-plane.oci.tar.zst`) are the build server's CI pipeline's job,
not something this repo's Makefile automates — see
[docs/repository-boundary.md](repository-boundary.md) for the full
release-input artifact contract.

## Why Ephemeral (`--rm`) Instead of a Persistent Container

Each `make dev-shell`/`make dev-run` is a fresh container that's removed
on exit, rather than one long-lived container you start/stop separately.
That keeps this down to two targets with no separate lifecycle to manage
or forget about — the tradeoff is that nothing installed into the
container beyond the image and the mounted caches survives past one
invocation, so anything that needs to persist has to live under
`/workspace` or `DEV_CACHE_DIR`.

### Nested containers-storage growth

Because nested Buildah storage is now bind-mounted into
`$(DEV_CACHE_DIR)/containers/…`, layers persist across runs (helpful for
rebuilds) and can grow on the host. When disk is tight, prune from
inside `make dev-shell`:

```bash
buildah rm --all || true
buildah rmi --all || true
# or:
podman system prune -af
```

Or remove a host cache tree outright (safe; the next `dev-shell`/`dev-run`
recreates empty dirs):

```bash
rm -rf "${HOME}/.cache/appliance-code-dev/containers"
```
