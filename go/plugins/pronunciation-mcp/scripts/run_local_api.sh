#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PY_DIR="$PLUGIN_DIR/python"

load_env_defaults() {
  local file="$1"
  [[ -f "$file" ]] || return 0
  while IFS='=' read -r key value || [[ -n "$key" ]]; do
    key="${key#export }"
    key="${key%%[[:space:]]*}"
    [[ -n "$key" && ! "$key" =~ ^# ]] || continue
    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
    if [[ -z "${!key+x}" ]]; then
      value="${value%%#*}"
      value="${value%$'\r'}"
      value="${value#\"}"; value="${value%\"}"
      value="${value#\'}"; value="${value%\'}"
      export "$key=$value"
    fi
  done < "$file"
}

load_env_defaults "$PLUGIN_DIR/.env"
cd "$PLUGIN_DIR"

VENV_DIR="${PRONUNCIATION_VENV_DIR:-$PY_DIR/.venv}"
if [[ ! -x "$VENV_DIR/bin/python" ]]; then
  echo "Missing local venv at $VENV_DIR. Run scripts/setup_local_api.sh first." >&2
  exit 1
fi

# shellcheck source=/dev/null
source "$VENV_DIR/bin/activate"
export PYTHONPATH="$PY_DIR${PYTHONPATH:+:$PYTHONPATH}"
export PRONUNCIATION_API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
export PRONUNCIATION_API_PORT="${PRONUNCIATION_API_PORT:-18765}"
exec python -m pronunciation_api.app
