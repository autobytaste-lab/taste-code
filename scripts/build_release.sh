#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
ENV_FILE="$ROOT/.env.release"
APP_NAME="tastecode"

error() {
  echo "error: $*" >&2
  exit 1
}

require_value() {
  local name="$1"
  local value="${!name:-}"
  if [[ -z "$value" ]]; then
    error "$name is required"
  fi
}

if [[ "${TASTECODE_RELEASE_SKIP_ENV_FILE:-}" != "1" && -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
fi

required=(
  TASTECODE_RELEASE_KIND
  TASTECODE_RELEASE_PLATFORM
  TASTECODE_RELEASE_ARCH
  TASTECODE_RELEASE_PACKAGE
  TASTECODE_RELEASE_VERSION
  TASTECODE_RELEASE_OUTPUT_DIR
)
for name in "${required[@]}"; do
  require_value "$name"
done

case "$TASTECODE_RELEASE_KIND" in
  desktop) ;;
  *) error "unsupported TASTECODE_RELEASE_KIND \"$TASTECODE_RELEASE_KIND\"; expected: desktop" ;;
esac

case "$TASTECODE_RELEASE_PLATFORM" in
  windows|macos|ubuntu) ;;
  *) error "unsupported TASTECODE_RELEASE_PLATFORM \"$TASTECODE_RELEASE_PLATFORM\"; expected one of: windows, macos, ubuntu" ;;
esac

case "$TASTECODE_RELEASE_ARCH" in
  x64|arm64) ;;
  *) error "unsupported architecture \"$TASTECODE_RELEASE_ARCH\"; expected one of: x64, arm64" ;;
esac

case "$TASTECODE_RELEASE_PLATFORM:$TASTECODE_RELEASE_PACKAGE" in
  windows:installer) extension="exe" ;;
  macos:installer) extension="dmg" ;;
  ubuntu:deb) extension="deb" ;;
  windows:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"windows\"; expected \"installer\"" ;;
  macos:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"macos\"; expected \"installer\"" ;;
  ubuntu:*) error "invalid package \"$TASTECODE_RELEASE_PACKAGE\" for platform \"ubuntu\"; expected \"deb\"" ;;
  *) error "invalid release platform/package combination" ;;
esac

if [[ ! "$TASTECODE_RELEASE_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  error "invalid TASTECODE_RELEASE_VERSION \"$TASTECODE_RELEASE_VERSION\"; expected MAJOR.MINOR.PATCH"
fi

host="$(uname -s | tr '[:upper:]' '[:lower:]')"
if [[ "${TASTECODE_RELEASE_SKIP_HOST_CHECK:-}" != "1" ]]; then
  case "$TASTECODE_RELEASE_PLATFORM:$host" in
    windows:mingw*|windows:msys*|windows:cygwin*) ;;
    macos:darwin*) ;;
    ubuntu:linux*) ;;
    windows:*) error "target platform \"windows\" must be built on Windows host" ;;
    macos:*) error "target platform \"macos\" must be built on macOS host" ;;
    ubuntu:*) error "target platform \"ubuntu\" must be built on Ubuntu host" ;;
  esac
fi

output_dir="$TASTECODE_RELEASE_OUTPUT_DIR"
if [[ "$output_dir" != /* ]]; then
  output_dir="$ROOT/$output_dir"
fi
mkdir -p "$output_dir"

artifact_name="${APP_NAME}-${TASTECODE_RELEASE_VERSION}-${TASTECODE_RELEASE_PLATFORM}-${TASTECODE_RELEASE_ARCH}-${TASTECODE_RELEASE_PACKAGE}.${extension}"
artifact_path="$output_dir/$artifact_name"
rm -f "$artifact_path" "$artifact_path.sha256" "$output_dir/release.json"

export TASTECODE_RELEASE_OUTPUT_DIR="$output_dir"
export TASTECODE_RELEASE_ARTIFACT_NAME="$artifact_name"
export TASTECODE_RELEASE_ARTIFACT_PATH="$artifact_path"

helper_dir="${TASTECODE_RELEASE_HELPER_DIR:-$SCRIPT_DIR}"
helper="$helper_dir/build_${TASTECODE_RELEASE_PLATFORM}_desktop_release.sh"
if [[ ! -x "$helper" ]]; then
  error "release helper is missing or not executable: $helper"
fi

if ! "$helper"; then
  status=$?
  echo "error: release helper failed: $helper" >&2
  exit "$status"
fi

if [[ ! -f "$artifact_path" ]]; then
  error "expected release artifact was not created: $artifact_path"
fi

sha256=""
if command -v sha256sum >/dev/null 2>&1; then
  sha256="$(sha256sum "$artifact_path" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  sha256="$(shasum -a 256 "$artifact_path" | awk '{print $1}')"
else
  error "sha256sum or shasum is required to generate checksums"
fi
printf '%s  %s\n' "$sha256" "$artifact_name" > "$artifact_path.sha256"

python3 - "$output_dir/release.json" <<PY
import json
import sys

path = sys.argv[1]
data = {
    "kind": "$TASTECODE_RELEASE_KIND",
    "platform": "$TASTECODE_RELEASE_PLATFORM",
    "arch": "$TASTECODE_RELEASE_ARCH",
    "package": "$TASTECODE_RELEASE_PACKAGE",
    "version": "$TASTECODE_RELEASE_VERSION",
    "artifacts": [
        {
            "path": "$artifact_name",
            "sha256": "$sha256",
        }
    ],
}
with open(path, "w", encoding="utf-8") as fh:
    json.dump(data, fh, indent=2)
    fh.write("\n")
PY

echo "Release artifact: $artifact_path"
echo "Checksum:         $artifact_path.sha256"
echo "Metadata:         $output_dir/release.json"
