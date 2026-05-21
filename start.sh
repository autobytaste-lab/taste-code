#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode runtime server and Flutter client together.
#
# Usage:
#   ./start.sh [--host HOST] [--port PORT] [--client macos|web] [--tunnel|--no-tunnel] [--] [extra client args]
#
# Examples:
#   ./start.sh
#   ./start.sh --port 9876
#   ./start.sh --client web
#   ./start.sh -- --debug

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVER_SCRIPT="$ROOT_DIR/server.sh"
MACOS_CLIENT_SCRIPT="$ROOT_DIR/client.sh"
WEB_CLIENT_SCRIPT="$ROOT_DIR/web.sh"

HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
PORT="${TASTECODE_WEB_PORT:-8765}"
CLIENT="${TASTECODE_START_CLIENT:-macos}"
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-off}"
SERVER_ARGS=()
CLIENT_ARGS=()
SERVER_PID=""

usage() {
  cat >&2 <<'EOF'
Usage: ./start.sh [options] [--] [extra client args]

Starts the TasteCode Go runtime API and then starts a Flutter client pointed at it.

Options:
  --host HOST          Runtime host. Default: 127.0.0.1
  --port PORT          Runtime port. Default: 8765
  --client macos       Start macOS Flutter client. Default.
  --client web         Start Flutter web client instead.
  --tunnel             Enable server.sh Cloudflare tunnel mode.
  --no-tunnel          Disable server.sh tunnel mode. Default.
  -h, --help           Show this help.

Environment:
  TASTECODE_WEB_HOST       Default host override.
  TASTECODE_WEB_PORT       Default port override.
  TASTECODE_START_CLIENT   macos or web.

Any arguments after -- are forwarded to the selected client script.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host)
      [[ $# -ge 2 ]] || { echo "start.sh: --host requires a value" >&2; exit 1; }
      HOST="$2"
      shift 2
      ;;
    --host=*)
      HOST="${1#--host=}"
      shift
      ;;
    --port)
      [[ $# -ge 2 ]] || { echo "start.sh: --port requires a value" >&2; exit 1; }
      PORT="$2"
      shift 2
      ;;
    --port=*)
      PORT="${1#--port=}"
      shift
      ;;
    --client)
      [[ $# -ge 2 ]] || { echo "start.sh: --client requires macos or web" >&2; exit 1; }
      CLIENT="$2"
      shift 2
      ;;
    --client=*)
      CLIENT="${1#--client=}"
      shift
      ;;
    --tunnel|--cloudflare-tunnel)
      TUNNEL_MODE="on"
      shift
      ;;
    --no-tunnel|--local-only)
      TUNNEL_MODE="off"
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    --)
      shift
      CLIENT_ARGS+=("$@")
      break
      ;;
    *)
      CLIENT_ARGS+=("$1")
      shift
      ;;
  esac
done

case "$(printf '%s' "$CLIENT" | tr '[:upper:]' '[:lower:]')" in
  macos|desktop)
    CLIENT="macos"
    CLIENT_SCRIPT="$MACOS_CLIENT_SCRIPT"
    ;;
  web)
    CLIENT="web"
    CLIENT_SCRIPT="$WEB_CLIENT_SCRIPT"
    ;;
  *)
    echo "start.sh: unsupported client '$CLIENT' (expected macos or web)" >&2
    exit 1
    ;;
esac

if [[ ! -x "$SERVER_SCRIPT" ]]; then
  echo "start.sh: server script is missing or not executable: $SERVER_SCRIPT" >&2
  exit 1
fi

if [[ ! -x "$CLIENT_SCRIPT" ]]; then
  echo "start.sh: client script is missing or not executable: $CLIENT_SCRIPT" >&2
  exit 1
fi

case "$(printf '%s' "$TUNNEL_MODE" | tr '[:upper:]' '[:lower:]')" in
  on|1|true|yes|enabled)
    SERVER_ARGS+=(--tunnel)
    ;;
  off|0|false|no|disabled|"")
    SERVER_ARGS+=(--no-tunnel)
    ;;
  auto)
    # Let server.sh auto-detect tunnel support.
    ;;
  *)
    echo "start.sh: invalid TASTECODE_TUNNEL_MODE '$TUNNEL_MODE'" >&2
    exit 1
    ;;
esac

API_HOST="$HOST"
if [[ "$API_HOST" == "0.0.0.0" || "$API_HOST" == "::" || "$API_HOST" == "[::]" ]]; then
  API_HOST="127.0.0.1"
fi
API_BASE="${TASTECODE_API_BASE:-http://${API_HOST}:${PORT}}"

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" >/dev/null 2>&1; then
    echo
    echo "Stopping TasteCode server..."
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

wait_for_api() {
  local start
  start="$(date +%s)"
  while true; do
    if curl -fsS --max-time 2 "${API_BASE}/api/session" >/dev/null 2>&1; then
      return 0
    fi
    if [[ -n "$SERVER_PID" ]] && ! kill -0 "$SERVER_PID" >/dev/null 2>&1; then
      echo "start.sh: server exited before the API became ready." >&2
      return 1
    fi
    if (( $(date +%s) - start >= 90 )); then
      echo "start.sh: timed out waiting for API at ${API_BASE}" >&2
      return 1
    fi
    sleep 1
  done
}

echo "Starting TasteCode server on ${HOST}:${PORT} ..."
if curl -fsS --max-time 2 "${API_BASE}/api/session" >/dev/null 2>&1; then
  echo "TasteCode server already running at ${API_BASE}; reusing it."
else
  (
    cd "$ROOT_DIR"
    TASTECODE_WEB_HOST="$HOST" TASTECODE_WEB_PORT="$PORT" "$SERVER_SCRIPT" --host "$HOST" --port "$PORT" ${SERVER_ARGS[@]+"${SERVER_ARGS[@]}"}
  ) &
  SERVER_PID="$!"

  wait_for_api
fi

echo "Starting TasteCode ${CLIENT} client with API ${API_BASE} ..."
(
  cd "$ROOT_DIR"
  TASTECODE_WEB_HOST="$API_HOST" \
  TASTECODE_WEB_PORT="$PORT" \
  TASTECODE_API_BASE="$API_BASE" \
  "$CLIENT_SCRIPT" ${CLIENT_ARGS[@]+"${CLIENT_ARGS[@]}"}
)
