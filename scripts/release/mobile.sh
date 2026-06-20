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
  $0 [android|ios|host] [options] [extra flutter build args]

Targets:
  android               Build Android APK release
  ios                   Build iOS release without codesign by default
  host                  macOS => ios, other hosts => android

Options:
  --api-base URL        Dart define TASTECODE_API_BASE. Default: /api
  --aab                 Android: build appbundle instead of apk
  --codesign            iOS: allow codesigning
  --output-dir DIR      Copy built artifact(s) to this directory
  -h, --help            Show this help

Examples:
  /Users/dev/autobytaste/taste-code/release.sh mobile android
  /Users/dev/autobytaste/taste-code/release.sh mobile ios --codesign
EOF_USAGE
}

target="host"
api_base="${TASTECODE_API_BASE:-/api}"
android_kind="apk"
ios_codesign=0
output_dir="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/releases/mobile}"
flutter_args=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    android|ios|host) target="$1"; shift ;;
    --api-base) api_base="${2:?--api-base requires a value}"; shift 2 ;;
    --aab) android_kind="appbundle"; shift ;;
    --codesign) ios_codesign=1; shift ;;
    --output-dir) output_dir="${2:?--output-dir requires a value}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    --) shift; flutter_args+=("$@"); break ;;
    *) flutter_args+=("$1"); shift ;;
  esac
done

if [[ "$target" == "host" ]]; then
  if [[ "$(release_host_os)" == "macos" ]]; then
    target="ios"
  else
    target="android"
  fi
fi

release_require_command flutter "Install Flutter, then run: flutter doctor"
[[ -d "$APP_DIR" ]] || release_error "Flutter app directory not found: $APP_DIR"
mkdir -p "$output_dir"

case "$target" in
  android)
    echo "==> Building TasteCode Android $android_kind release"
    (
      cd "$APP_DIR"
      flutter pub get
      flutter build "$android_kind" --release \
        --dart-define=TASTECODE_API_BASE="$api_base" \
        "${flutter_args[@]}"
    )
    if [[ "$android_kind" == "appbundle" ]]; then
      cp -f "$APP_DIR/build/app/outputs/bundle/release/app-release.aab" "$output_dir/" 2>/dev/null || true
    else
      cp -f "$APP_DIR/build/app/outputs/flutter-apk/app-release.apk" "$output_dir/" 2>/dev/null || true
    fi
    echo "Mobile release output: $output_dir"
    ;;
  ios)
    [[ "$(release_host_os)" == "macos" ]] || release_error "iOS releases must be built on macOS"
    echo "==> Building TasteCode iOS release"
    build_args=(build ios --release --dart-define=TASTECODE_API_BASE="$api_base")
    if [[ "$ios_codesign" != "1" ]]; then
      build_args+=(--no-codesign)
    fi
    (
      cd "$APP_DIR"
      flutter pub get
      flutter "${build_args[@]}" "${flutter_args[@]}"
    )
    echo "iOS release build: $APP_DIR/build/ios/iphoneos"
    ;;
  *) release_error "unsupported mobile release target: $target" ;;
esac
