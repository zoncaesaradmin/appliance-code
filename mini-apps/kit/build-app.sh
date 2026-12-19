#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'HELP'
Usage: bash build-app.sh test | run | package

Run from a Go app directory. Set ZON_WS to the absolute workspace path
containing zonapp-kit, or set KIT to an extracted kit for a standalone build.
For package, set TARGET_ARCH to amd64 or arm64. The submission is written
under release/<architecture>/.
HELP
}

fail() {
  printf 'build-app: %s\n' "$*" >&2
  exit 1
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
  test|run|package) [[ $# -eq 1 ]] || fail 'expected one command' ;;
  *) usage >&2; exit 2 ;;
esac

if [[ -z "${KIT:-}" ]]; then
  [[ "${ZON_WS:-}" = /* ]] || fail 'set ZON_WS to an absolute workspace path, or set KIT to an extracted kit'
  KIT="$ZON_WS/zonapp-kit"
fi
[[ -f "$KIT/kit.mjs" && -f "$KIT/go/go.mod" ]] || fail "expected the kit and its Go SDK at $KIT"
kit_dir="$(cd "$KIT" && pwd -P)"
cd -P .
app_dir="$PWD"
[[ -f go.mod && -f openapi.json ]] || fail 'run from an app directory containing go.mod and openapi.json'

source_file=openapi.json
validation_args=(openapi.json)
if [[ -f app.json ]]; then
  source_file=app.json
  validation_args=(app.json openapi.json)
fi

work_dir="$(mktemp -d)"
submission_lock=
submission_work=
cleanup() {
  if [[ -n "$submission_work" ]]; then rm -rf "$submission_work"; fi
  if [[ -n "$submission_lock" ]]; then rmdir "$submission_lock"; fi
  rm -rf "$work_dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

GOWORK=off go -C "$work_dir" work init "$app_dir" "$kit_dir/go"
export GOWORK="$work_dir/go.work"

test_app() {
  node "$kit_dir/kit.mjs" validate "${validation_args[@]}"
  go test ./...
  go vet ./...
  local script
  for script in web/*.js fixture.mjs; do
    if [[ -f "$script" ]]; then node --check "$script"; fi
  done
}

package_app() {
  local arch="${TARGET_ARCH:-}" kit_version kit_commit
  case "$arch" in amd64|arm64) ;; *) fail 'set TARGET_ARCH to amd64 or arm64' ;; esac
  [[ -f Containerfile ]] || fail 'package requires a Containerfile'
  kit_version="$(cat "$kit_dir/VERSION")"
  kit_commit="$(cat "$kit_dir/SOURCE_COMMIT")"
  test_app

  local metadata app_id app_uid image submission output staged workspace_lock
  metadata="$(node "$kit_dir/kit.mjs" manifest "$source_file" |
    node -p 'const app = JSON.parse(require("node:fs").readFileSync(0)); [app.id, app.runAsUser].join(" ")')"
  read -r app_id app_uid <<< "$metadata"
  image="registry.local/mini-app-$app_id:bundled"
  submission="release/$arch"
  output="$submission/$app_id"
  mkdir -p "$submission"

  workspace_lock="$submission/.package-$app_id"
  mkdir "$workspace_lock" 2>/dev/null || fail "another package is using $submission, or a previous run left $workspace_lock"
  submission_lock="$workspace_lock"
  submission_work="$(mktemp -d "$submission/.build.XXXXXX")"
  staged="$submission_work/$app_id"

  mkdir "$work_dir/image"
  cp Containerfile "$work_dir/image/"
  CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -o "$work_dir/image/app" .

  podman build --network=none --platform "linux/$arch" --build-arg "APP_UID=$app_uid" --iidfile "$work_dir/image-id" \
    --label "miniapp.kit.version=$kit_version" --label "miniapp.kit.source-commit=$kit_commit" \
    --tag "$image" "$work_dir/image"
  podman save --format oci-archive --output "$staged.oci.tar" "$image"
  if [[ "$source_file" = app.json ]]; then
    cp openapi.json "$staged.openapi.json"
  else
    node "$kit_dir/kit.mjs" contract openapi.json > "$staged.openapi.json"
  fi
  node "$kit_dir/kit.mjs" package "$source_file" "$staged.oci.tar" "$arch" "$staged.release.json" "$(<"$work_dir/image-id")"
  [[ "$(cat "$kit_dir/VERSION")" = "$kit_version" && "$(cat "$kit_dir/SOURCE_COMMIT")" = "$kit_commit" ]] ||
    fail 'the kit changed during packaging; rerun with the refreshed kit'

  # Install the descriptor last so an interrupted replacement cannot leave it pointing at mixed assets.
  rm -f "$output.release.json"
  mv -f "$staged.oci.tar" "$output.oci.tar"
  mv -f "$staged.openapi.json" "$output.openapi.json"
  mv -f "$staged.release.json" "$output.release.json"
  printf 'Packaged %s for %s in %s\n' "$app_id" "$arch" "$submission"
}

case "$1" in
  test) test_app ;;
  run) go run . ;;
  package) package_app ;;
esac
