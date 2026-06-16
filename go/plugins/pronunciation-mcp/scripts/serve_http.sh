#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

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
export PRONUNCIATION_MCP_TRANSPORT=http
export PRONUNCIATION_HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-127.0.0.1}"
export PRONUNCIATION_HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-18766}"
export PRONUNCIATION_HTTP_SERVE_UI="${PRONUNCIATION_HTTP_SERVE_UI:-1}"
export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$PLUGIN_DIR/ui/dist}"
cd "$PLUGIN_DIR"
exec "$PLUGIN_DIR/bin/pronunciation-mcp" serve
