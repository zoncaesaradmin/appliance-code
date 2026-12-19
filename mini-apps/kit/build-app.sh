#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'HELP'
Usage: bash build-app.sh [test|run|preview|package] [options]

Run from the root of the Go app checkout.

  --target ARCH          Package for amd64 or arm64 (default: TARGET_ARCH or amd64)
  --app-version VERSION  Override the app version for this local package
  --kit-dir DIR          Use a specific extracted kit (default: KIT or ZON_WS/zonapp-kit)

The default command is package. ZON_WS defaults to $HOME/ws.
Packages are written under release/<architecture>/ in the app directory.
Preview starts the app and gateway on loopback. Set ZONAPP_PREVIEW_PORT to
keep the browser URL stable, or ZON_APP_DATA_DIR to keep app data after exit.
HELP
}

fail() {
  printf 'build-app: %s\n' "$*" >&2
  exit 1
}

command=package
case "${1:-}" in test|run|preview|package) command="$1"; shift ;; esac

workspace="${ZON_WS:-$HOME/ws}"
kit_dir="${KIT:-}"
target_arch="${TARGET_ARCH:-amd64}"
app_version=
while (( $# )); do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --target|--app-version|--kit-dir)
      [[ $# -ge 2 && -n "${2:-}" && "$2" != -* ]] || fail "$1 requires a value"
      case "$1" in
        --target) [[ "$command" = package ]] || fail "$1 requires the package command"; target_arch="$2" ;;
        --app-version) [[ "$command" = package ]] || fail "$1 requires the package command"; app_version="$2" ;;
        --kit-dir) kit_dir="$2" ;;
      esac
      shift 2
      ;;
    *) fail "unknown argument $1 (see --help)" ;;
  esac
done

if [[ -z "$kit_dir" ]]; then
  [[ "$workspace" = /* ]] || fail 'set ZON_WS to an absolute workspace path'
fi
kit_dir="${kit_dir:-$workspace/zonapp-kit}"
[[ -f "$kit_dir/kit.mjs" && -f "$kit_dir/go/go.mod" && -f "$kit_dir/VERSION" ]] ||
  fail "expected an extracted kit and its Go SDK at $kit_dir"
kit_dir="$(cd "$kit_dir" && pwd -P)"
cd -P -- .
[[ -f go.mod && -f openapi.json ]] || fail 'run from the app root containing go.mod and openapi.json'

source_file=openapi.json
contract_file=openapi.json
if [[ -f app.json ]]; then source_file=app.json; fi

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

if [[ -n "$app_version" ]]; then
  [[ "$app_version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] ||
    fail '--app-version must be MAJOR.MINOR.PATCH'
  node - "$work_dir" "$source_file" "$app_version" <<'JS'
const { readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const [workDir, sourceFile, version] = process.argv.slice(2);
function copyWithVersion(name, setVersion) {
  const document = JSON.parse(readFileSync(name, 'utf8'));
  setVersion(document);
  writeFileSync(join(workDir, name), JSON.stringify(document, null, 2) + '\n');
}
copyWithVersion('openapi.json', document => { document.info.version = version; });
if (sourceFile === 'app.json') copyWithVersion('app.json', document => { document.version = version; });
JS
  source_file="$work_dir/$source_file"
  contract_file="$work_dir/$contract_file"
fi

GOWORK=off go -C "$work_dir" work init "$PWD" "$kit_dir/go"
export GOWORK="$work_dir/go.work"

test_app() {
  local validation_args=("$source_file")
  if [[ "$source_file" != "$contract_file" ]]; then validation_args+=("$contract_file"); fi
  node "$kit_dir/kit.mjs" validate "${validation_args[@]}"
  go test ./...
  go vet ./...
  local script
  for script in web/*.js fixture.mjs; do
    if [[ -f "$script" ]]; then node --check "$script"; fi
  done
}

package_app() {
  local arch="$target_arch" kit_version kit_commit
  case "$arch" in amd64|arm64) ;; *) fail '--target must be amd64 or arm64' ;; esac
  [[ -f Containerfile ]] || fail 'package requires a Containerfile'
  kit_version="$(cat "$kit_dir/VERSION")"
  kit_commit="$(cat "$kit_dir/SOURCE_COMMIT")"
  test_app

  local metadata app_id app_uid package_version image submission output staged workspace_lock
  metadata="$(node "$kit_dir/kit.mjs" manifest "$source_file" |
    node -p 'const app = JSON.parse(require("node:fs").readFileSync(0)); [app.id, app.runAsUser, app.version].join(" ")')"
  read -r app_id app_uid package_version <<< "$metadata"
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
    --label "org.opencontainers.image.version=$package_version" \
    --label "miniapp.kit.version=$kit_version" --label "miniapp.kit.source-commit=$kit_commit" \
    --tag "$image" "$work_dir/image"
  podman save --format oci-archive --output "$staged.oci.tar" "$image"
  if [[ "$source_file" != "$contract_file" ]]; then
    cp "$contract_file" "$staged.openapi.json"
  else
    node "$kit_dir/kit.mjs" contract "$contract_file" > "$staged.openapi.json"
  fi
  node "$kit_dir/kit.mjs" package "$source_file" "$staged.oci.tar" "$arch" "$staged.release.json" "$(<"$work_dir/image-id")"
  [[ "$(cat "$kit_dir/VERSION")" = "$kit_version" && "$(cat "$kit_dir/SOURCE_COMMIT")" = "$kit_commit" ]] ||
    fail 'the kit changed during packaging; rerun with the refreshed kit'

  # Install the descriptor last so an interrupted replacement cannot leave it pointing at mixed assets.
  rm -f "$output.release.json"
  mv -f "$staged.oci.tar" "$output.oci.tar"
  mv -f "$staged.openapi.json" "$output.openapi.json"
  mv -f "$staged.release.json" "$output.release.json"
  printf 'Packaged %s %s for %s using kit %s in %s\n' "$app_id" "$package_version" "$arch" "$kit_version" "$submission"
}

case "$command" in
  test) test_app ;;
  run) go run . ;;
  preview)
    if [[ "$source_file" != "$contract_file" ]]; then
      node "$kit_dir/kit.mjs" validate "$source_file" "$contract_file" > /dev/null
    fi
    go build -o "$work_dir/app" .
    export ZON_APP_DATA_DIR="${ZON_APP_DATA_DIR:-$work_dir/data}"
    mkdir -p "$ZON_APP_DATA_DIR"
    node "$kit_dir/preview.mjs" "$source_file" "$work_dir/app"
    ;;
  package) package_app ;;
esac
