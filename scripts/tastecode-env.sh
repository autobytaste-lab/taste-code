#!/usr/bin/env bash
# Shared environment/path helpers for TasteCode launch scripts.
# Shell scripts should source this file after setting SCRIPT_DIR or ROOT_DIR.

platform_os_name() {
  case "$(uname -s 2>/dev/null || printf 'unknown')" in
    Darwin) printf '%s\n' macos ;;
    Linux) printf '%s\n' linux ;;
    MINGW*|MSYS*|CYGWIN*) printf '%s\n' windows ;;
    *) printf '%s\n' unknown ;;
  esac
}

platform_home_dir() {
  case "$(platform_os_name)" in
    windows)
      printf '%s\n' "${USERPROFILE:-${HOME:?USERPROFILE or HOME is required to locate user-scoped config}}"
      ;;
    *)
      printf '%s\n' "${HOME:?HOME is required to locate user-scoped config}"
      ;;
  esac
}

platform_config_dir() {
  local home
  home="$(platform_home_dir)"
  case "$(platform_os_name)" in
    macos) printf '%s\n' "${TASTECODE_CONFIG_HOME:-$home/Library/Application Support/TasteCode}" ;;
    linux) printf '%s\n' "${TASTECODE_CONFIG_HOME:-${XDG_CONFIG_HOME:-$home/.config}/tastecode}" ;;
    windows) printf '%s\n' "${TASTECODE_CONFIG_HOME:-${APPDATA:-$home/AppData/Roaming}/TasteCode}" ;;
    *) printf '%s\n' "${TASTECODE_CONFIG_HOME:-$home/.tastecode}" ;;
  esac
}

platform_state_dir() {
  local home
  home="$(platform_home_dir)"
  case "$(platform_os_name)" in
    macos) printf '%s\n' "${TASTECODE_STATE_HOME:-$home/Library/Application Support/TasteCode}" ;;
    linux) printf '%s\n' "${TASTECODE_STATE_HOME:-${XDG_STATE_HOME:-$home/.local/state}/tastecode}" ;;
    windows) printf '%s\n' "${TASTECODE_STATE_HOME:-${LOCALAPPDATA:-$home/AppData/Local}/TasteCode}" ;;
    *) printf '%s\n' "${TASTECODE_STATE_HOME:-$home/.tastecode}" ;;
  esac
}

load_env_file() {
  local env_file="$1"
  [[ -f "$env_file" ]] || return 0
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%"${line##*[![:space:]]}"}"
    [[ -z "$line" || "$line" == \#* ]] && continue
    if [[ "$line" == export[[:space:]]* ]]; then
      line="${line#export }"
      line="${line#"${line%%[![:space:]]*}"}"
    fi
    [[ "$line" == *"="* ]] || continue
    local key="${line%%=*}"
    local value="${line#*=}"
    key="${key%"${key##*[![:space:]]}"}"
    value="${value#"${value%%[![:space:]]*}"}"
    value="${value%"${value##*[![:space:]]}"}"
    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
    [[ -n "${!key:-}" || -z "$value" ]] && continue
    if [[ ${#value} -ge 2 ]]; then
      local first="${value:0:1}"
      local last="${value: -1}"
      if [[ "$first" == "$last" && ( "$first" == "\"" || "$first" == "'" ) ]]; then
        value="${value:1:${#value}-2}"
      fi
    fi
    export "$key=$value"
  done < "$env_file"
}

init_tastecode_paths() {
  local script_dir="${1:-${SCRIPT_DIR:-${ROOT_DIR:-$(pwd)}}}"

  # Load repo-local env first so TASTECODE_SOURCE_DIR / *_DIR overrides can be declared there.
  load_env_file "$script_dir/.env"

  export TASTECODE_SOURCE_DIR="${TASTECODE_SOURCE_DIR:-$script_dir}"
  export TASTECODE_CONFIG_DIR="${TASTECODE_CONFIG_DIR:-$(platform_config_dir)}"
  export TASTECODE_STATE_DIR="${TASTECODE_STATE_DIR:-$(platform_state_dir)}"
  export TASTECODE_FLUTTER_APP_DIR="${TASTECODE_FLUTTER_APP_DIR:-$TASTECODE_SOURCE_DIR/clients/flutter/tastecode_ui}"
  export TASTECODE_RUNTIME_DIR="${TASTECODE_RUNTIME_DIR:-$TASTECODE_SOURCE_DIR/go}"

  # Load source/runtime env after path overrides are resolved. Pre-existing env vars still win.
  load_env_file "$TASTECODE_SOURCE_DIR/.env"
  load_env_file "$TASTECODE_RUNTIME_DIR/.env"

  export TASTECODE_SOURCE_DIR="${TASTECODE_SOURCE_DIR:-$script_dir}"
  export TASTECODE_CONFIG_DIR="${TASTECODE_CONFIG_DIR:-$(platform_config_dir)}"
  export TASTECODE_STATE_DIR="${TASTECODE_STATE_DIR:-$(platform_state_dir)}"
  export TASTECODE_FLUTTER_APP_DIR="${TASTECODE_FLUTTER_APP_DIR:-$TASTECODE_SOURCE_DIR/clients/flutter/tastecode_ui}"
  export TASTECODE_RUNTIME_DIR="${TASTECODE_RUNTIME_DIR:-$TASTECODE_SOURCE_DIR/go}"

  mkdir -p "$TASTECODE_CONFIG_DIR" "$TASTECODE_STATE_DIR"
}
