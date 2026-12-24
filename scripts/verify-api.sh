#!/usr/bin/env bash
# Standalone prerequisite-checked lane. Release/CI call make verify-api once.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
command -v initdb >/dev/null && command -v pg_ctl >/dev/null || {
  echo 'verify-api requires local PostgreSQL initdb and pg_ctl (no runtime DSN is used)' >&2; exit 1;
}
[[ $(id -u) != 0 ]] || { echo 'verify-api requires a non-root PostgreSQL test user' >&2; exit 1; }
mkdir -p .run/verification
run=$(mktemp -d "$repo/.run/verification/api-XXXXXX")
export COVERAGE_INDEX="$run/coverage-index.txt"
export API_CONTRACT_TRACE_FILE="$run/exchanges.jsonl"
echo "Full API gate reports: $run"
status=failed
trap 'printf "%s\n" "$status" > "$run/status.txt"' EXIT
# The platform verification installs the locked contract tools for exchange validation.
make verify COVERAGE_SUITE=integration
make test-api-workflows 2>&1 | tee "$run/workflows.log"
node scripts/api-contract.mjs exchanges "$API_CONTRACT_TRACE_FILE" --require-scenarios 2>&1 | tee "$run/exchanges-check.log"
python3 scripts/coverage-gate.py "$COVERAGE_INDEX"
status=passed
