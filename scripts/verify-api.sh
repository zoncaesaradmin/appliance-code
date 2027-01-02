#!/usr/bin/env bash
# Standalone prerequisite-checked lane. Release/CI call make verify-api once.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd -P)
# The outer verification holds the report lock through any nested coverage gate.
if [[ ${VERIFICATION_RETENTION_ROOT:-} != "$repo" ]]; then
  exec python3 "$repo/scripts/verification-retention.py" run bash "$repo/scripts/verify-api.sh" "$@"
fi
cd "$repo"
command -v initdb >/dev/null && command -v pg_ctl >/dev/null || {
  echo 'verify-api requires local PostgreSQL initdb and pg_ctl (no runtime DSN is used)' >&2; exit 1;
}
[[ $(id -u) != 0 ]] || { echo 'verify-api requires a non-root PostgreSQL test user' >&2; exit 1; }
# Use the local qualification fixture directory for ordinary developer and
# release-loop invocations. Explicit paths still support other installations.
export ZON_TEST_MINIO="${ZON_TEST_MINIO:-$repo/.run/qualification-fixtures/minio}"
export ZON_TEST_NATS_SERVER="${ZON_TEST_NATS_SERVER:-$repo/.run/qualification-fixtures/nats-server}"
for fixture in ZON_TEST_MINIO ZON_TEST_NATS_SERVER; do
  if ! command -v "${!fixture}" >/dev/null; then
    echo "verify-api requires the pinned local executable $fixture=${!fixture}; install the qualification fixture or set $fixture to its executable path" >&2
    exit 1
  fi
done
# Keep the same installed toolchain through the nested verify and exchange gate.
if [[ ${ZON_API_TOOLCHAIN_ROOT:-} != "$repo" ]]; then
  exec python3 "$repo/scripts/run-api-contract-tools.py" bash "$repo/scripts/verify-api.sh" "$@"
fi
mkdir -p .run/verification
run=$(mktemp -d "$repo/.run/verification/api-XXXXXX")
export COVERAGE_INDEX="$run/coverage-index.txt"
export API_CONTRACT_TRACE_FILE="$run/exchanges.jsonl"
echo "Full API gate reports: $run"
status=failed
fixture_dir=
minio_pid=
cleanup() {
  if [[ -n $minio_pid ]]; then
    kill "$minio_pid" 2>/dev/null || true
    wait "$minio_pid" 2>/dev/null || true
  fi
  if [[ -n $fixture_dir ]]; then rm -rf -- "$fixture_dir"; fi
  printf "%s\n" "$status" > "$run/status.txt"
}
trap cleanup EXIT
# Each HA test owns its PostgreSQL cluster. The app/automation tests share
# this disposable object store, with distinct durable operation identifiers.
# The distributed MinIO test starts its own cluster from the pinned binary.
if [[ -z ${ZON_TEST_MINIO_ENDPOINT:-} ]]; then
  fixture_dir=$(mktemp -d "${TMPDIR:-/tmp}/zon-api-minio.XXXXXX")
  read -r api_port console_port < <(python3 - <<'PYPORT'
import socket
with socket.socket() as a, socket.socket() as b:
    a.bind(('127.0.0.1', 0))
    b.bind(('127.0.0.1', 0))
    print(a.getsockname()[1], b.getsockname()[1])
PYPORT
  )
  export ZON_TEST_MINIO_ENDPOINT="http://127.0.0.1:$api_port"
  MINIO_ROOT_USER=zon-test-user MINIO_ROOT_PASSWORD=zon-test-secret-local \
    MINIO_BROWSER=off MINIO_UPDATE=off MINIO_ROOTDISK_THRESHOLD_SIZE=1B \
    "$ZON_TEST_MINIO" server --address "127.0.0.1:$api_port" \
    --console-address "127.0.0.1:$console_port" "$fixture_dir" > "$run/minio.log" 2>&1 &
  minio_pid=$!
  ready=0
  for ((attempt=0; attempt<100; attempt++)); do
    if curl --fail --silent --max-time 1 "$ZON_TEST_MINIO_ENDPOINT/minio/health/live" >/dev/null; then
      ready=1
      break
    fi
    kill -0 "$minio_pid" 2>/dev/null || break
    sleep 0.2
  done
  if [[ $ready != 1 ]]; then
    echo "verify-api: local MinIO fixture failed; inspect $run/minio.log" >&2
    exit 1
  fi
fi
# Reuse the outer toolchain for the platform checks and exchange validation.
make verify COVERAGE_SUITE=integration
make test-api-workflows 2>&1 | tee "$run/workflows.log"
node scripts/api-contract.mjs exchanges "$API_CONTRACT_TRACE_FILE" --require-scenarios 2>&1 | tee "$run/exchanges-check.log"
python3 scripts/coverage-gate.py "$COVERAGE_INDEX"
status=passed
