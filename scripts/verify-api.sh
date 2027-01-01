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
trap 'printf "%s\n" "$status" > "$run/status.txt"' EXIT
# Reuse the outer toolchain for the platform checks and exchange validation.
make verify COVERAGE_SUITE=integration
make test-api-workflows 2>&1 | tee "$run/workflows.log"
node scripts/api-contract.mjs exchanges "$API_CONTRACT_TRACE_FILE" --require-scenarios 2>&1 | tee "$run/exchanges-check.log"
python3 scripts/coverage-gate.py "$COVERAGE_INDEX"
status=passed
