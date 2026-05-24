#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode runtime server and Flutter client together.
# Optionally start Grafana + Prometheus for runtime monitoring.
#
# Usage:
#   ./start.sh [--host HOST] [--port PORT] [--client macos|web] [--tunnel|--no-tunnel] [--grafana|--no-grafana] [--] [extra client args]
#
# Examples:
#   ./start.sh
#   ./start.sh --port 9876
#   ./start.sh --client web
#   ./start.sh --grafana
#   ./start.sh -- --debug

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVER_SCRIPT="$ROOT_DIR/server.sh"
MACOS_CLIENT_SCRIPT="$ROOT_DIR/client.sh"
WEB_CLIENT_SCRIPT="$ROOT_DIR/web.sh"

HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
PORT="${TASTECODE_WEB_PORT:-8765}"
CLIENT="${TASTECODE_START_CLIENT:-macos}"
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-off}"
GRAFANA_MODE="${TASTECODE_GRAFANA_MODE:-auto}"
COMPOSE_FILE="$ROOT_DIR/deploy/monitor/prometheus.compose.yml"
GRAFANA_HOST="${TASTECODE_GRAFANA_HOST:-127.0.0.1}"
GRAFANA_PORT="${TASTECODE_GRAFANA_PORT:-3000}"
PROMETHEUS_HOST="${TASTECODE_PROMETHEUS_HOST:-127.0.0.1}"
PROMETHEUS_PORT="${TASTECODE_PROMETHEUS_PORT:-9090}"
SERVER_ARGS=()
CLIENT_ARGS=()
SERVER_PID=""
SERVER_RUNTIME_PID=""
CLEANUP_DONE=0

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
  --grafana            Start Grafana + Prometheus via Docker Compose.
  --no-grafana         Skip Grafana + Prometheus.
  -h, --help           Show this help.

Environment:
  TASTECODE_WEB_HOST         Default host override.
  TASTECODE_WEB_PORT         Default port override.
  TASTECODE_START_CLIENT     macos or web.
  TASTECODE_GRAFANA_MODE     auto, on, or off for Grafana/Prometheus.
  TASTECODE_GRAFANA_HOST     Grafana bind host. Default: 127.0.0.1
  TASTECODE_GRAFANA_PORT     Grafana bind port. Default: 3000
  TASTECODE_PROMETHEUS_HOST  Prometheus bind host. Default: 127.0.0.1
  TASTECODE_PROMETHEUS_PORT  Prometheus bind port. Default: 9090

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
    --grafana)
      GRAFANA_MODE="on"
      shift
      ;;
    --no-grafana)
      GRAFANA_MODE="off"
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
  if [[ "$CLEANUP_DONE" == "1" ]]; then
    return 0
  fi
  CLEANUP_DONE=1
  trap - EXIT HUP INT TERM

  if [[ -z "$SERVER_RUNTIME_PID" ]]; then
    SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
  fi

  if [[ -n "$SERVER_RUNTIME_PID" ]] && kill -0 "$SERVER_RUNTIME_PID" >/dev/null 2>&1; then
    echo
    echo "Stopping TasteCode runtime..."
    kill "$SERVER_RUNTIME_PID" >/dev/null 2>&1 || true
    for _ in {1..50}; do
      if ! kill -0 "$SERVER_RUNTIME_PID" >/dev/null 2>&1; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$SERVER_RUNTIME_PID" >/dev/null 2>&1; then
      kill -KILL "$SERVER_RUNTIME_PID" >/dev/null 2>&1 || true
    fi
  fi

  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" >/dev/null 2>&1; then
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" >/dev/null 2>&1 || true
  fi
}

handle_signal() {
  cleanup
  exit 130
}

trap cleanup EXIT
trap handle_signal HUP INT TERM

find_tastecode_web_pid() {
  local pid
  local command
  while IFS= read -r pid; do
    [[ -n "$pid" ]] || continue
    command="$(ps -p "$pid" -o command= 2>/dev/null || true)"
    [[ "$command" == *"tastecode-web web"* ]] || continue
    case "$command" in
      *"--port $PORT"*|*"--port=$PORT"*)
        printf '%s\n' "$pid"
        return 0
        ;;
    esac
  done < <(pgrep -f '[t]astecode-web web' 2>/dev/null || true)
}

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

port_open() {
  local host="$1"
  local port="$2"
  python3 - "$host" "$port" <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET6 if ":" in host else socket.AF_INET, socket.SOCK_STREAM)
sock.settimeout(0.35)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
finally:
    sock.close()
PY
}

wait_for_grafana() {
  local timeout_seconds="${1:-90}"
  local deadline=$((SECONDS + timeout_seconds))

  while (( SECONDS < deadline )); do
    if port_open "$GRAFANA_HOST" "$GRAFANA_PORT"; then
      echo "Grafana is listening on $GRAFANA_HOST:$GRAFANA_PORT"
      return 0
    fi
    sleep 1
  done

  echo "start.sh: Grafana did not become ready on $GRAFANA_HOST:$GRAFANA_PORT within ${timeout_seconds}s" >&2
  return 1
}

start_grafana() {
  grafana_mode_normalized="$(printf '%s' "$GRAFANA_MODE" | tr '[:upper:]' '[:lower:]')"
  case "$grafana_mode_normalized" in
    off|0|false|no|disabled)
      return 0
      ;;
    on|1|true|yes|enabled)
      GRAFANA_MODE="on"
      ;;
    auto|"")
      GRAFANA_MODE="auto"
      ;;
    *)
      echo "start.sh: invalid TASTECODE_GRAFANA_MODE '$GRAFANA_MODE' (expected auto, on, or off)" >&2
      exit 1
      ;;
  esac

  if ! command -v docker >/dev/null 2>&1; then
    if [[ "$GRAFANA_MODE" == "on" ]]; then
      echo "start.sh: docker is required for --grafana but is not available." >&2
      exit 1
    fi
    echo "start.sh: docker not found; skipping Grafana + Prometheus."
    return 0
  fi

  if ! docker compose version >/dev/null 2>&1; then
    if [[ "$GRAFANA_MODE" == "on" ]]; then
      echo "start.sh: docker compose is required for --grafana but is not available." >&2
      exit 1
    fi
    echo "start.sh: docker compose not available; skipping Grafana + Prometheus."
    return 0
  fi

  if [[ ! -f "$COMPOSE_FILE" ]]; then
    if [[ "$GRAFANA_MODE" == "on" ]]; then
      echo "start.sh: compose file not found: $COMPOSE_FILE" >&2
      exit 1
    fi
    echo "start.sh: compose file $COMPOSE_FILE not found; skipping Grafana + Prometheus."
    return 0
  fi

  if port_open "$GRAFANA_HOST" "$GRAFANA_PORT"; then
    echo "Grafana already running at http://${GRAFANA_HOST}:${GRAFANA_PORT}"
    return 0
  fi

  echo "Starting Grafana + Prometheus via Docker Compose..."
  if ! docker compose -f "$COMPOSE_FILE" up -d; then
    echo "start.sh: Docker Compose failed to start Grafana/Prometheus." >&2
    if [[ "$GRAFANA_MODE" == "on" ]]; then
      exit 1
    fi
    echo "start.sh: continuing without Grafana + Prometheus."
    return 0
  fi

  wait_for_grafana || true
}

echo "Starting Grafana + Prometheus for monitoring..."
start_grafana

echo "Starting TasteCode server on ${HOST}:${PORT} ..."
if curl -fsS --max-time 2 "${API_BASE}/api/session" >/dev/null 2>&1; then
  echo "TasteCode server already running at ${API_BASE}; reusing it."
  SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
else
  (
    cd "$ROOT_DIR"
    TASTECODE_WEB_HOST="$HOST" TASTECODE_WEB_PORT="$PORT" "$SERVER_SCRIPT" --host "$HOST" --port "$PORT" ${SERVER_ARGS[@]+"${SERVER_ARGS[@]}"}
  ) &
  SERVER_PID="$!"

  wait_for_api
  SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
fi

echo "Starting TasteCode ${CLIENT} client with API ${API_BASE} ..."
(
  cd "$ROOT_DIR"
  TASTECODE_WEB_HOST="$API_HOST" \
  TASTECODE_WEB_PORT="$PORT" \
  TASTECODE_API_BASE="$API_BASE" \
  "$CLIENT_SCRIPT" ${CLIENT_ARGS[@]+"${CLIENT_ARGS[@]}"}
)
