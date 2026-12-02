#!/usr/bin/env bash
# Shared helpers for packaging scripts that prefetch docker:// images with skopeo.
# Source from scripts/package/*.sh — not a standalone CLI.
#
# Honors DEV_REGISTRY + DEV_REGISTRY_TLS_VERIFY + DEV_REGISTRY_USER/TOKEN when the
# source host is the LAN Artifact Server (offline build-cache pulls).

oci_registry_host() {
  local registry="${1:-${DEV_REGISTRY:-}}"
  registry="$(printf '%s' "${registry}" | tr -d '[:space:]')"
  registry="${registry#https://}"
  registry="${registry#http://}"
  registry="${registry%/}"
  printf '%s' "${registry}"
}

# True when bare image ref (no docker://) is on DEV_REGISTRY.
oci_ref_is_dev_registry() {
  local bare="$1"
  local host
  host="$(oci_registry_host)"
  [[ -n "${host}" ]] || return 1
  [[ "${bare}" == "${host}/"* || "${bare}" == "${host}:"* ]]
}

# Skopeo accepts a digest-pinned Docker reference, but some supported Skopeo
# versions reject a reference that combines a tag and a digest. Keep the
# operator-visible pin unchanged while normalizing only the source passed to
# the transport layer: image:tag@sha256:digest becomes image@sha256:digest.
oci_normalize_source_ref() {
  local reference="$1"
  local repository
  local digest
  local last_component
  if [[ "${reference}" == *@sha256:* ]]; then
    repository="${reference%%@*}"
    digest="${reference##*@}"
    last_component="${repository##*/}"
    if [[ "${last_component}" == *:* ]]; then
      repository="${repository%:*}"
    fi
    printf '%s@%s' "${repository}" "${digest}"
  else
    printf '%s' "${reference}"
  fi
}

# skopeo copy docker://BARE -> containers-storage:DEST for a target architecture.
# Architecture is required (3rd arg or TARGET_ARCH) — no amd64 default.
# LAN Artifact Server pulls get --src-tls-verify=false / --src-creds as needed.
oci_skopeo_prefetch_docker() {
  local bare="$1"
  local dest_storage_ref="$2"
  local architecture="${3-}"
  local source_ref
  source_ref="$(oci_normalize_source_ref "${bare}")"
  if [[ -z "${architecture}" ]]; then
    architecture="${TARGET_ARCH-}"
  fi
  if [[ -z "${architecture}" ]]; then
    echo "oci-pull: architecture required (pass 3rd arg or set TARGET_ARCH)" >&2
    return 2
  fi
  case "${architecture}" in
    amd64|arm64) ;;
    *)
      echo "oci-pull: unsupported architecture ${architecture} (want amd64|arm64)" >&2
      return 2
      ;;
  esac
  local -a args=(copy --override-os linux --override-arch "${architecture}")

  if oci_ref_is_dev_registry "${bare}"; then
    case "$(printf '%s' "${DEV_REGISTRY_TLS_VERIFY:-true}" | tr '[:upper:]' '[:lower:]')" in
      0|false|no|off) args+=(--src-tls-verify=false) ;;
    esac
    if [[ -n "${DEV_REGISTRY_USER:-}" && -n "${DEV_REGISTRY_TOKEN:-}" ]]; then
      args+=(--src-creds "${DEV_REGISTRY_USER}:${DEV_REGISTRY_TOKEN}")
    fi
  fi

  if ! skopeo "${args[@]}" "docker://${source_ref}" "containers-storage:${dest_storage_ref}"; then
    echo "oci-pull: failed to prefetch docker://${bare} (arch=${architecture})" >&2
    if oci_ref_is_dev_registry "${bare}"; then
      echo "oci-pull: OFFLINE_BUILD expects this LAN build-cache tag to already exist" >&2
      echo "oci-pull: seed the missing image (example: TARGET_ARCH=${architecture} make -C deps/<pkg> release), then retry" >&2
    fi
    return 1
  fi
  # Fail closed if the stored image is the wrong arch (LAN tags that collided
  # across amd64/arm64 used to make skopeo warn and still copy, then buildah
  # --arch <want> --pull-never reported "image not known").
  local got_arch
  got_arch="$(skopeo inspect "containers-storage:${dest_storage_ref}" --format '{{.Architecture}}' 2>/dev/null || true)"
  if [[ "${got_arch}" != "${architecture}" ]]; then
    echo "oci-pull: prefetched ${bare} as containers-storage:${dest_storage_ref} has architecture ${got_arch:-<empty>}, want ${architecture}" >&2
    echo "oci-pull: re-seed the LAN build-cache image for TARGET_ARCH=${architecture} (arch-suffixed tags required)" >&2
    return 1
  fi
}
