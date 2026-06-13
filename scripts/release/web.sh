#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"
ROOT="$(release_repo_root)"
APP_DIR="$ROOT/clients/flutter/tastecode_ui"

usage() {
  cat <<EOF_USAGE
Usage:
  $0 [options] [extra flutter build web args]

Options:
  --api-base URL        Dart define TASTECODE_API_BASE. Default: /api
  --platform NAME       Runtime target to bundle: macos, windows, ubuntu, or host. Default: host
  --arch ARCH           Runtime architecture to bundle: x64 or arm64. Default: host arch
  --output-dir DIR      Directory for copied web release. Default: dist/releases/web
  --no-copy             Leave artifact only in Flutter build/web
  -h, --help            Show this help

Examples:
  /Users/dev/autobytaste/taste-code/release.sh web
  /Users/dev/autobytaste/taste-code/release.sh web --api-base https://tastecode.dev
EOF_USAGE
}

api_base="${TASTECODE_API_BASE:-/api}"
output_dir="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/releases/web}"
release_arch="${TASTECODE_RELEASE_ARCH:-$(release_default_arch)}"
release_platform="${TASTECODE_RELEASE_PLATFORM:-$(release_host_os)}"
release_version="${TASTECODE_RELEASE_VERSION:-$(release_version "$ROOT")}"
[[ "$release_platform" == "linux" ]] && release_platform="ubuntu"
copy_output=1
flutter_args=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --api-base) api_base="${2:?--api-base requires a value}"; shift 2 ;;
    --platform) release_platform="${2:?--platform requires a value}"; shift 2 ;;
    --arch) release_arch="${2:?--arch requires a value}"; shift 2 ;;
    --output-dir) output_dir="${2:?--output-dir requires a value}"; shift 2 ;;
    --no-copy) copy_output=0; shift ;;
    -h|--help) usage; exit 0 ;;
    --) shift; flutter_args+=("$@"); break ;;
    *) flutter_args+=("$1"); shift ;;
  esac
done

if [[ "$release_platform" == "host" ]]; then
  release_platform="$(release_host_os)"
fi
[[ "$release_platform" == "linux" ]] && release_platform="ubuntu"

release_require_command flutter "Install Flutter, then run: flutter doctor"
[[ -d "$APP_DIR" ]] || release_error "Flutter app directory not found: $APP_DIR"

echo "==> Building TasteCode Flutter web release"
(
  cd "$APP_DIR"
  flutter pub get
  flutter build web --release \
    --dart-define=TASTECODE_API_BASE="$api_base" \
    --dart-define=TASTECODE_APP_VERSION="$release_version" \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1 \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765 \
    ${flutter_args[@]+"${flutter_args[@]}"}
)

if [[ "$copy_output" == "1" ]]; then
  rm -rf "$output_dir"
  mkdir -p "$output_dir"
  cp -R "$APP_DIR/build/web/." "$output_dir/"
  cp "$ROOT/scripts/release/web-folder-serve.sh" "$output_dir/serve.sh"
  chmod +x "$output_dir/serve.sh"
  "$ROOT/scripts/stage_runtime_bundle.sh" \
    --platform "$release_platform" \
    --arch "$release_arch" \
    --output "$output_dir/tastecode-runtime"
  echo "Web release: $output_dir"
else
  cp "$ROOT/scripts/release/web-folder-serve.sh" "$APP_DIR/build/web/serve.sh"
  chmod +x "$APP_DIR/build/web/serve.sh"
  "$ROOT/scripts/stage_runtime_bundle.sh" \
    --platform "$release_platform" \
    --arch "$release_arch" \
    --output "$APP_DIR/build/web/tastecode-runtime"
  echo "Web release: $APP_DIR/build/web"
fi
