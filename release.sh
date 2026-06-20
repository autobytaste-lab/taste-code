#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
  cat <<'EOF_USAGE'
Usage:
  ./release.sh <web|desktop|mobile> [target/options]

Release families:
  web                   Build Flutter web release
  web-serve             Serve built Flutter web release locally with bundled runtime
  desktop               Build installable desktop release for macOS, Windows, or Ubuntu
  mobile                Build Android or iOS release

Shortcuts:
  ./release.sh macos    Same as: ./release.sh desktop macos
  ./release.sh windows  Same as: ./release.sh desktop windows
  ./release.sh ubuntu   Same as: ./release.sh desktop ubuntu
  ./release.sh android  Same as: ./release.sh mobile android
  ./release.sh ios      Same as: ./release.sh mobile ios

Examples:
  ./release.sh web --api-base https://tastecode.dev
  ./release.sh desktop macos --arch arm64 --version 1.2.3
  ./release.sh desktop ubuntu --output-dir dist/releases
  ./release.sh mobile android --aab

For family-specific options:
  ./release.sh web --help
  ./release.sh desktop --help
  ./release.sh mobile --help
EOF_USAGE
}

if [[ $# -eq 0 ]]; then
  usage
  exit 0
fi

command="$1"
shift
case "$command" in
  web)
    exec "$ROOT/scripts/release/web.sh" "$@"
    ;;
  web-serve|serve-web)
    exec "$ROOT/scripts/release/web-serve.sh" "$@"
    ;;
  desktop)
    exec "$ROOT/scripts/release/desktop.sh" "$@"
    ;;
  mobile)
    exec "$ROOT/scripts/release/mobile.sh" "$@"
    ;;
  macos|windows|ubuntu|linux|host)
    exec "$ROOT/scripts/release/desktop.sh" "$command" "$@"
    ;;
  android|ios)
    exec "$ROOT/scripts/release/mobile.sh" "$command" "$@"
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    echo "error: unknown release family or target: $command" >&2
    echo >&2
    usage >&2
    exit 1
    ;;
esac
