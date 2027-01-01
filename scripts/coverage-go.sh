#!/usr/bin/env bash
# One instrumented run includes unit + integration tests; profiles are never
# concatenated or averaged. Artifacts live outside all module clean paths.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd -P)
# The outer verification holds the report lock through any nested coverage gate.
if [[ ${VERIFICATION_RETENTION_ROOT:-} != "$repo" ]]; then
  exec python3 "$repo/scripts/verification-retention.py" run bash "$repo/scripts/coverage-go.sh" "$@"
fi
module=${1:?module directory required}
suite=${2:-unit}
case "$suite" in unit|integration) ;; *) echo "invalid coverage suite: $suite" >&2; exit 2;; esac
cd "$module"
export GOWORK=off
# Go 1.26.0's coverage worker invokes bare `go tool covdata`. When an older
# launcher auto-selects 1.26, that child otherwise uses the launcher's version
# against the selected GOROOT. Keep child tools on the already selected SDK.
# No SDK mutation, download, version override, or untested-package exclusion.
toolchain_root=$(go env GOROOT)
export PATH="$toolchain_root/bin:$PATH"
if [[ $suite == integration ]]; then
  command -v initdb >/dev/null && command -v pg_ctl >/dev/null || {
    echo 'full coverage requires local PostgreSQL initdb and pg_ctl' >&2; exit 1;
  }
fi
# Never point the existing auth SQL test at an inherited developer/runtime DSN.
unset AUTH_SERVICE_TEST_DATABASE_URL
mkdir -p "$repo/.run/verification"
report=$(mktemp -d "$repo/.run/verification/$(basename "$module")-$suite-XXXXXX")
printf '%s\n' "$report"
go version > "$report/toolchain.txt"
go env GOOS GOARCH CGO_ENABLED GOROOT >> "$report/toolchain.txt"
git -C "$repo" rev-parse HEAD > "$report/revision.txt"
git -C "$repo" diff --binary HEAD | git hash-object --stdin > "$report/tracked-diff.git-hash"
git -C "$repo" status --short > "$report/worktree.txt"
python3 "$repo/scripts/coverage_workspace.py" > "$report/workspace.json"
go list -json ./... > "$report/packages.json"
args=(-race -count=1 -timeout="${TEST_TIMEOUT:-5m}" -json -covermode=atomic -coverpkg=./... -coverprofile="$report/coverage.out")
if [[ $suite == integration ]]; then args+=(-tags=integration); fi
status=0
go test "${args[@]}" ./... > "$report/tests.jsonl" 2> "$report/stderr.log" || status=$?
python3 "$repo/scripts/coverage_workspace.py" "$report/workspace.json" || status=1
# Missing covdata/cover support is a failure, never a substitute plain test run.
if [[ $status == 0 ]]; then
  go tool cover -func="$report/coverage.out" > "$report/functions.txt" || status=$?
  go tool cover -html="$report/coverage.out" -o "$report/index.html" || status=$?
fi
python3 "$repo/scripts/coverage-report.py" "$report" "$suite" "$status"
printf '{"exit_code":%s}\n' "$status" > "$report/runner.json"
if [[ -n ${COVERAGE_INDEX:-} ]]; then printf '%s\n' "$report" >> "$COVERAGE_INDEX"; fi
if [[ $status != 0 ]]; then
  cat "$report/stderr.log" >&2
  echo "coverage failed; inspect $report/tests.jsonl" >&2
  exit "$status"
fi
cat "$report/packages.tsv"
