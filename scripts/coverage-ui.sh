#!/usr/bin/env bash
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
mkdir -p "$repo/.run/verification"
report=$(mktemp -d "$repo/.run/verification/react-XXXXXX")
cd "$repo/services/controlplane-ui"
git rev-parse HEAD > "$report/revision.txt"
node --version > "$report/toolchain.txt"
python3 "$repo/scripts/coverage_workspace.py" > "$report/workspace.json"
status=0
UI_COVERAGE_DIR="$report" npm run coverage:ui -- --reporter=default --reporter=json --outputFile="$report/tests.json" > "$report/tests.log" 2>&1 || status=$?
python3 "$repo/scripts/coverage_workspace.py" "$report/workspace.json" || status=1
printf '{"exit_code":%s}\n' "$status" > "$report/runner.json"
cat "$report/tests.log"
if [[ -n ${COVERAGE_INDEX:-} ]]; then printf '%s\n' "$report" >> "$COVERAGE_INDEX"; fi
echo "React coverage: $report"
exit "$status"
