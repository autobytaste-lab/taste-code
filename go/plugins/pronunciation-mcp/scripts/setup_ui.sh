#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
UI_DIR="$PLUGIN_DIR/ui"

command -v node >/dev/null 2>&1 || fail "Node.js is required; install node before running UI setup"
command -v npm >/dev/null 2>&1 || fail "npm is required; install npm before running UI setup"
[[ -f "$UI_DIR/package.json" ]] || fail "missing ui/package.json at $UI_DIR"

cd "$UI_DIR"
if [[ -f package-lock.json ]]; then
  npm ci
else
  npm install
fi

echo "UI dependencies installed in $UI_DIR"
