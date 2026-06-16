#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
UI_DIR="$PLUGIN_DIR/ui"

command -v npm >/dev/null 2>&1 || fail "npm is required; install npm before running the UI"
[[ -f "$UI_DIR/package.json" ]] || fail "missing ui/package.json at $UI_DIR"
[[ -d "$UI_DIR/node_modules" ]] || fail "missing ui/node_modules; run scripts/setup_ui.sh first"

cd "$UI_DIR"
export VITE_PRONUNCIATION_API_URL="${VITE_PRONUNCIATION_API_URL:-http://127.0.0.1:18765}"
exec npm run dev -- --host 127.0.0.1
