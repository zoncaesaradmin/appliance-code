#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=/dev/null
source "${ROOT}/scripts/package/oci-pull.sh"

digest="sha256:c493152a135059753aef4d8db20c9c55a11aaeae0768e8d7710c23df47be89f2"
tagged="docker.io/postgis/postgis:16-3.7@${digest}"
normalized="docker.io/postgis/postgis@${digest}"

[[ "$(oci_normalize_source_ref "${tagged}")" == "${normalized}" ]]
[[ "$(oci_normalize_source_ref "docker.io/nats:2.10.26")" == "docker.io/nats:2.10.26" ]]
[[ "$(oci_normalize_source_ref "registry.example:5000/postgis/postgis:16-3.7@${digest}")" == "registry.example:5000/postgis/postgis@${digest}" ]]

calls="$(mktemp)"
trap 'rm -f "${calls}"' EXIT
skopeo() {
  printf '%s\n' "$*" >>"${calls}"
  if [[ "${1:-}" == "inspect" ]]; then
    printf 'amd64\n'
  fi
}

TARGET_ARCH=amd64 oci_skopeo_prefetch_docker "${tagged}" "localhost/test:bundled" amd64
grep -F "docker://${normalized}" "${calls}" >/dev/null
if grep -F "docker://${tagged}" "${calls}" >/dev/null; then
  echo "oci source normalization: tag+digest reference reached skopeo" >&2
  exit 1
fi

echo "oci source normalization: ok"
