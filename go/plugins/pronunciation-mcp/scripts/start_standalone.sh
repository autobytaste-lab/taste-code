#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

warn() {
  echo "warning: $*" >&2
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
PY_DIR="$PLUGIN_DIR/python"
VENV_DIR="${PRONUNCIATION_VENV_DIR:-$PY_DIR/.venv}"
API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
API_PORT="${PRONUNCIATION_API_PORT:-18765}"
HEALTH_URL="http://$API_HOST:$API_PORT/health"

command -v python3 >/dev/null 2>&1 || fail "python3 is required; install Python 3 before starting standalone mode"
python3 -m pip --version >/dev/null 2>&1 || fail "python3 -m pip is required; install pip for Python 3"
command -v ffmpeg >/dev/null 2>&1 || fail "ffmpeg is required for phone audio normalization"
command -v node >/dev/null 2>&1 || warn "node is not on PATH; browser UI setup will not work until Node.js is installed"
command -v npm >/dev/null 2>&1 || warn "npm is not on PATH; browser UI setup will not work until npm is installed"

[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp"
[[ -f "$PLUGIN_DIR/.env.example" ]] || fail "missing .env.example"
if [[ ! -f "$PLUGIN_DIR/.env" ]]; then
  cp "$PLUGIN_DIR/.env.example" "$PLUGIN_DIR/.env"
  echo "Created $PLUGIN_DIR/.env from .env.example"
fi

"$SCRIPT_DIR/verify_standalone.sh" "$PLUGIN_DIR"

if [[ ! -x "$VENV_DIR/bin/python" ]]; then
  fail "missing Python virtualenv at $VENV_DIR; run scripts/setup_local_api.sh first"
fi

cat <<INFO
Pronunciation MCP standalone bundle is ready.

Local API health URL:
  $HEALTH_URL

MCP stdio command for clients:
  $PLUGIN_DIR/bin/pronunciation-mcp

Browser UI commands:
  $PLUGIN_DIR/scripts/setup_ui.sh
  $PLUGIN_DIR/scripts/run_ui.sh

Optional local services not started by this launcher:
  Chat/LLM endpoint: ${LEARNING_CHAT_BASE_URL:-http://127.0.0.1:1234}
  TTS endpoint: ${LEARNING_TTS_BASE_URL:-http://127.0.0.1:8000}

Starting FastAPI service now. Press Ctrl-C to stop it.
INFO

exec "$SCRIPT_DIR/run_local_api.sh"
