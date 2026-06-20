#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"
ROOT="$(release_repo_root)"

usage() {
  cat <<EOF_USAGE
Usage:
  $0 [platform] [options]

Platforms:
  macos                 Build macOS DMG installer artifact
  windows               Build Windows installer artifact
  ubuntu | linux        Build Ubuntu .deb artifact
  host                  Build the desktop artifact for this host OS (default)

Options:
  --platform NAME       Same as positional platform
  --arch ARCH           x64 or arm64
  --version VERSION     MAJOR.MINOR.PATCH or dev-style version
  --output-dir DIR      Release output directory
  -h, --help            Show this help

Examples:
  /Users/dev/autobytaste/taste-code/release.sh desktop
  /Users/dev/autobytaste/taste-code/release.sh desktop macos --arch arm64 --version 1.2.3
  ./scripts/release/desktop.sh ubuntu --output-dir dist/releases

EOF_USAGE
  release_usage_common_options
}

platform="host"
while [[ $# -gt 0 ]]; do
  case "$1" in
    --platform) platform="${2:?--platform requires a value}"; shift 2 ;;
    --arch) export TASTECODE_RELEASE_ARCH="${2:?--arch requires a value}"; shift 2 ;;
    --version) export TASTECODE_RELEASE_VERSION="${2:?--version requires a value}"; shift 2 ;;
    --output-dir) export TASTECODE_RELEASE_OUTPUT_DIR="${2:?--output-dir requires a value}"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    macos|windows|ubuntu|linux|host) platform="$1"; shift ;;
    *) release_error "unknown desktop release argument: $1" ;;
  esac
done

if [[ "$platform" == "host" ]]; then
  case "$(release_host_os)" in
    macos) platform="macos" ;;
    linux) platform="ubuntu" ;;
    windows) platform="windows" ;;
    *) release_error "cannot infer desktop release platform for this host" ;;
  esac
fi
[[ "$platform" == "linux" ]] && platform="ubuntu"

export TASTECODE_RELEASE_KIND="desktop"
export TASTECODE_RELEASE_SKIP_ENV_FILE="1"
export TASTECODE_RELEASE_PLATFORM="$platform"
export TASTECODE_RELEASE_ARCH="${TASTECODE_RELEASE_ARCH:-$(release_default_arch)}"
export TASTECODE_RELEASE_VERSION="${TASTECODE_RELEASE_VERSION:-$(release_version "$ROOT")}"
export TASTECODE_RELEASE_OUTPUT_DIR="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/releases}"

case "$platform" in
  macos) export TASTECODE_RELEASE_PACKAGE="installer" ;;
  windows) export TASTECODE_RELEASE_PACKAGE="installer" ;;
  ubuntu) export TASTECODE_RELEASE_PACKAGE="deb" ;;
  *) release_error "unsupported desktop release platform: $platform" ;;
esac

exec "$ROOT/scripts/build_release.sh"
