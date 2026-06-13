#!/usr/bin/env bash
# Shared helpers for TasteCode release scripts.

release_script_dir() {
  cd "$(dirname "${BASH_SOURCE[0]}")" && pwd
}

release_repo_root() {
  local dir
  dir="$(release_script_dir)"
  cd "$dir/../.." && pwd
}

release_error() {
  echo "error: $*" >&2
  exit 1
}

release_require_command() {
  local command_name="$1"
  local install_hint="${2:-}"
  if ! command -v "$command_name" >/dev/null 2>&1; then
    if [[ -n "$install_hint" ]]; then
      release_error "$command_name is required. $install_hint"
    fi
    release_error "$command_name is required"
  fi
}

release_host_os() {
  case "$(uname -s 2>/dev/null | tr '[:upper:]' '[:lower:]')" in
    darwin*) printf '%s\n' macos ;;
    linux*) printf '%s\n' linux ;;
    mingw*|msys*|cygwin*) printf '%s\n' windows ;;
    *) printf '%s\n' unknown ;;
  esac
}

release_default_arch() {
  case "$(uname -m 2>/dev/null)" in
    arm64|aarch64) printf '%s\n' arm64 ;;
    x86_64|amd64) printf '%s\n' x64 ;;
    *) uname -m 2>/dev/null || printf '%s\n' x64 ;;
  esac
}

release_version() {
  local root="$1"
  if [[ -n "${TASTECODE_RELEASE_VERSION:-}" ]]; then
    printf '%s\n' "$TASTECODE_RELEASE_VERSION"
  elif [[ -f "$root/clients/flutter/tastecode_ui/pubspec.yaml" ]]; then
    awk '/^version:/ {print $2; exit}' "$root/clients/flutter/tastecode_ui/pubspec.yaml" | sed 's/+.*//'
  else
    printf '%s\n' dev
  fi
}

release_usage_common_options() {
  cat <<'EOF_USAGE'
Common environment overrides:
  TASTECODE_RELEASE_VERSION      Release version. Defaults to Flutter pubspec version.
  TASTECODE_RELEASE_ARCH         x64 or arm64. Defaults to host arch.
  TASTECODE_RELEASE_OUTPUT_DIR   Output directory. Defaults under dist/releases.
EOF_USAGE
}
