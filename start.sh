#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode runtime server and Flutter client together.
# Optionally start Grafana + Prometheus for runtime monitoring.
# Auto-activates dev license mode (TASTECODE_LICENSE_DISABLED=1) when no
# TASTECODE_LICENSE_SERVER_URL is set, so developers get in without needing a
# real license key.
#
# Usage:
#   ./start.sh [--host HOST] [--port PORT] [--client macos|web] [--tunnel|--no-tunnel] [--grafana|--no-grafana] [--] [extra client args]
#   ./start.sh --kill-port PORT  (kill only the tastecode-web process on a specific port)
#
# Examples:
#   ./start.sh
#   ./start.sh --port 9876
#   ./start.sh --client web
#   ./start.sh --grafana
#   ./start.sh -- --debug
#   ./start.sh --kill-port 8765  (kill port 8765 only)
#   ./start.sh --kill-port 8765 --port 9876  (kill 8765, launch on 9876)

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/tastecode-env.sh
source "$ROOT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$ROOT_DIR"
ROOT_DIR="$TASTECODE_SOURCE_DIR"
SERVER_SCRIPT="$ROOT_DIR/server.sh"
MACOS_CLIENT_SCRIPT="$ROOT_DIR/client.sh"
WEB_CLIENT_SCRIPT="$ROOT_DIR/web.sh"

HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
PORT="${TASTECODE_WEB_PORT:-8765}"
KILL_PORT="${PORT}"
HOST_EXPLICIT=0
PORT_EXPLICIT=0
CLIENT="${TASTECODE_START_CLIENT:-macos}"
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-off}"
GRAFANA_MODE="${TASTECODE_GRAFANA_MODE:-off}"
REUSE_SERVER="${TASTECODE_REUSE_SERVER:-false}"
SHOW_LOG="${TASTECODE_SERVER_LOG_ENABLED:-yes}"
SERVER_LOG="${TASTECODE_SERVER_LOG:-}"
COMPOSE_FILE="${TASTECODE_MONITOR_COMPOSE_FILE:-$ROOT_DIR/deploy/monitor/prometheus.compose.yml}"
GRAFANA_HOST="${TASTECODE_GRAFANA_HOST:-127.0.0.1}"
GRAFANA_PORT="${TASTECODE_GRAFANA_PORT:-3000}"
PROMETHEUS_HOST="${TASTECODE_PROMETHEUS_HOST:-127.0.0.1}"
PROMETHEUS_PORT="${TASTECODE_PROMETHEUS_PORT:-9090}"
SERVER_ARGS=()
CLIENT_ARGS=()
SERVER_PID=""
SERVER_RUNTIME_PID=""
LOG_TAIL_PID=""
SERVER_OWNED=0
CLEANUP_DONE=0
USED_KILL_PORT=0
AUTO_DEV_LICENSE=0
NO_LICENSE_FLAG=0

usage() {
  cat >&2 <<'EOF'
Usage: ./start.sh [options] [--] [extra client args]

Starts the TasteCode Go runtime API and then starts a Flutter client pointed at it.

Options:
  --host HOST          Runtime host. Default: 127.0.0.1
  --port PORT          Runtime port. Default: 8765
  --kill-port PORT     Kill an existing tastecode-web process on this port before starting.
                       Defaults to the value of --port (or 8765).
  --client macos       Start macOS Flutter client. Default.
  --client web         Start Flutter web client instead.
  --tunnel             Enable server.sh Cloudflare tunnel mode. Default: off.
  --no-tunnel          Disable server.sh tunnel mode.
  --log                Tail server log to stdout. Default: yes.
  --no-log             Do not tail server log to stdout.
  --grafana            Start Grafana + Prometheus via Docker Compose. Default: off.
  --no-grafana         Skip Grafana + Prometheus. Default.
  --reuse-server       Reuse an already-running API instead of rebuilding.
  --rebuild-server     Stop a managed running API and rebuild it. Default.
  --no-license         Do not auto-enable dev mode; keep any license gate active.
  -h, --help           Show this help.

Environment:
  TASTECODE_WEB_HOST            Default host override.
  TASTECODE_WEB_PORT            Default port override.
  TASTECODE_START_CLIENT        macos or web.
  TASTECODE_SERVER_LOG_ENABLED  Set to "no" to disable log tailing.
  TASTECODE_SERVER_LOG          Override server log path.
  TASTECODE_GRAFANA_MODE        auto, on, or off for Grafana/Prometheus.
  TASTECODE_REUSE_SERVER        true to reuse an already-running API.
  TASTECODE_GRAFANA_HOST        Grafana bind host. Default: 127.0.0.1
  TASTECODE_GRAFANA_PORT        Grafana bind port. Default: 3000
  TASTECODE_PROMETHEUS_HOST     Prometheus bind host. Default: 127.0.0.1
  TASTECODE_PROMETHEUS_PORT     Prometheus bind port. Default: 9090
  TASTECODE_LICENSE_DISABLED    Set to "1" to skip license enforcement entirely.
                                Auto-enabled by start.sh when no license server is
                                configured (unless --no-license is passed).

Any arguments after -- are forwarded to the selected client script.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host)
      [[ $# -ge 2 ]] || { echo "start.sh: --host requires a value" >&2; exit 1; }
      HOST="$2"
      HOST_EXPLICIT=1
      shift 2
      ;;
    --host=*)
      HOST="${1#--host=}"
      HOST_EXPLICIT=1
      shift
      ;;
    --port)
      [[ $# -ge 2 ]] || { echo "start.sh: --port requires a value" >&2; exit 1; }
      PORT="$2"
      PORT_EXPLICIT=1
      shift 2
      ;;
    --port=*)
      PORT="${1#--port=}"
      PORT_EXPLICIT=1
      shift
      ;;
    --kill-port)
      [[ $# -ge 2 ]] || { echo "start.sh: --kill-port requires a value" >&2; exit 1; }
      KILL_PORT="$2"
      USED_KILL_PORT=1
      shift 2
      ;;
    --kill-port=*)
      KILL_PORT="${1#--kill-port=}"
      USED_KILL_PORT=1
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
    --reuse-server)
      REUSE_SERVER="true"
      shift
      ;;
    --rebuild-server|--no-reuse-server)
      REUSE_SERVER="false"
      shift
      ;;
    --log)
      SHOW_LOG="yes"
      shift
      ;;
    --no-log)
      SHOW_LOG="no"
      shift
      ;;
    --no-license)
      NO_LICENSE_FLAG=1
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

case "$(printf '%s' "$REUSE_SERVER" | tr '[:upper:]' '[:lower:]')" in
  on|1|true|yes|enabled)
    REUSE_SERVER="1"
    ;;
  off|0|false|no|disabled|"")
    REUSE_SERVER="0"
    ;;
  *)
    echo "start.sh: invalid TASTECODE_REUSE_SERVER '$REUSE_SERVER'" >&2
    exit 1
    ;;
esac

API_HOST="$HOST"
if [[ "$API_HOST" == "0.0.0.0" || "$API_HOST" == "::" || "$API_HOST" == "[::]" ]]; then
  API_HOST="127.0.0.1"
fi
if [[ "$HOST_EXPLICIT" == "1" || "$PORT_EXPLICIT" == "1" ]]; then
  API_BASE="http://${API_HOST}:${PORT}"
else
  API_BASE="${TASTECODE_API_BASE:-http://${API_HOST}:${PORT}}"
fi

# Auto-dev-license: when no production license server is configured and the
# developer hasn't explicitly disabled it with --no-license, enable dev mode
# (TASTECODE_LICENSE_DISABLED=1) so the app starts without an activation gate.
if [[ "$NO_LICENSE_FLAG" == "0" ]] && [[ -z "${TASTECODE_LICENSE_SERVER_URL:-}" ]]; then
  if [[ -z "${TASTECODE_LICENSE_DISABLED:-}" ]]; then
    export TASTECODE_LICENSE_DISABLED=1
    AUTO_DEV_LICENSE=1
  fi
fi

if [[ "$AUTO_DEV_LICENSE" == "1" ]]; then
  echo "Auto-dev license: TASTECODE_LICENSE_DISABLED=1 (no license gate)"
fi

stop_runtime_pid() {
  local pid="$1"
  local message="${2:-}"

  if [[ -z "$pid" ]] || ! kill -0 "$pid" >/dev/null 2>&1; then
    return 0
  fi

  if [[ -n "$message" ]]; then
    echo
    echo "$message"
  fi

  kill "$pid" >/dev/null 2>&1 || true
  for _ in {1..50}; do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.1
  done
  kill -KILL "$pid" >/dev/null 2>&1 || true
}

cleanup() {
  if [[ "$CLEANUP_DONE" == "1" ]]; then
    return 0
  fi
  CLEANUP_DONE=1
  trap - EXIT HUP INT TERM

  if [[ "$SERVER_OWNED" == "1" && -z "$SERVER_RUNTIME_PID" ]]; then
    SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
  fi

  if [[ "$SERVER_OWNED" == "1" ]]; then
    stop_runtime_pid "$SERVER_RUNTIME_PID" "Stopping TasteCode runtime..."
  fi

  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" >/dev/null 2>&1; then
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" >/dev/null 2>&1 || true
  fi

  if [[ -n "$LOG_TAIL_PID" ]] && kill -0 "$LOG_TAIL_PID" >/dev/null 2>&1; then
    kill "$LOG_TAIL_PID" >/dev/null 2>&1 || true
  fi
}

handle_signal() {
  cleanup
  exit 130
}

trap cleanup EXIT
trap handle_signal HUP INT TERM

kill_old_tastecode_runtime() {
  # Kill any existing tastecode-web processes (especially on the target port) before starting a new one.
  local port="$1"
  local pids
  pids=""
  if command -v lsof >/dev/null 2>&1; then
    pids="$(lsof -nP -iTCP:"${port}" -sTCP:LISTEN -t 2>/dev/null || true)"
  fi
  if [[ -z "$pids" ]]; then
    pids="$(pgrep -f '[t]astecode-web' 2>/dev/null || true)"
  fi
  if [[ -z "$pids" ]]; then
    return 0
  fi

  for pid in $pids; do
    if kill -0 "$pid" >/dev/null 2>&1; then
      local cmd
      cmd="$(ps -p "$pid" -o command= 2>/dev/null || true)"
      [[ "$cmd" == *"tastecode-web"* ]] || continue
      # Only kill if this process is listening on the specified port
      local is_target_port=0
      case "$cmd" in
        *"--port $port"*|*"--port=$port"*)
          is_target_port=1
          ;;
      esac
      # If no port match found in command args, check with lsof/fuser as fallback
      if [[ "$is_target_port" == "0" ]]; then
        if command -v lsof >/dev/null 2>&1; then
          if lsof -nP -iTCP:"${port}" -sTCP:LISTEN -t 2>/dev/null | grep -qw "$pid"; then
            is_target_port=1
          fi
        elif command -v fuser >/dev/null 2>&1; then
          if fuser "${port}/tcp" 2>/dev/null | grep -qw "$pid"; then
            is_target_port=1
          fi
        fi
      fi

      if [[ "$is_target_port" == "1" ]]; then
        local msg="Stopping old TasteCode runtime process $pid (port $port, cmd: $cmd)"
        echo "$msg"
        kill "$pid" >/dev/null 2>&1 || true
        for _ in {1..50}; do
          if ! kill -0 "$pid" >/dev/null 2>&1; then
            break
          fi
          sleep 0.1
        done
        if kill -0 "$pid" >/dev/null 2>&1; then
          kill -KILL "$pid" >/dev/null 2>&1 || true
          wait "$pid" >/dev/null 2>&1 || true
        fi
      fi
    fi
  done

  # Wait a moment for the port to free up.
  sleep 1
}

find_tastecode_web_pid() {
  local pid
  local command
  local pids
  pids=""

  # Prefer the process actually listening on the configured port. On macOS,
  # pgrep -f can miss the full command line for binaries under paths with
  # spaces (for example, "Application Support"), even though ps/lsof can see it.
  if command -v lsof >/dev/null 2>&1; then
    pids="$(lsof -nP -iTCP:"${PORT}" -sTCP:LISTEN -t 2>/dev/null || true)"
  fi

  if [[ -z "$pids" ]]; then
    pids="$(pgrep -f '[t]astecode-web' 2>/dev/null || true)"
  fi

  if [[ -z "$pids" ]]; then
    pids="$(ps ax -o pid= -o command= 2>/dev/null | awk '/[t]astecode-web/ { print $1 }' || true)"
  fi

  for pid in $pids; do
    [[ -n "$pid" ]] || continue
    command="$(ps -p "$pid" -o command= 2>/dev/null || true)"
    [[ "$command" == *"tastecode-web"* ]] || continue
    [[ "$command" == *" web "* || "$command" == *" web" ]] || continue
    case "$command" in
      *"--port $PORT"*|*"--port=$PORT"*)
        printf '%s\n' "$pid"
        return 0
        ;;
    esac
  done
}

wait_for_api() {
  local start
  start="$(date +%s)"
  while true; do
    if curl -fsS --max-time 2 "${API_BASE}/api/health" >/dev/null 2>&1; then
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

wait_for_docker_socket() {
  local timeout_seconds="${1:-30}"
  local deadline=$((SECONDS + timeout_seconds))

  while (( SECONDS < deadline )); do
    if docker info >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done

  return 1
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

  if ! wait_for_docker_socket 30; then
    if [[ "$GRAFANA_MODE" == "on" ]]; then
      echo "start.sh: Docker is not ready for --grafana, but it is required." >&2
      exit 1
    fi
    echo "start.sh: Docker not ready after 30s; skipping Grafana + Prometheus."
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

# Determine which port to kill
KILL_TARGET_PORT="${KILL_PORT}"
if [[ "$USED_KILL_PORT" == "0" && "$PORT_EXPLICIT" == "1" ]]; then
  KILL_TARGET_PORT="${PORT}"
fi

if [[ "$USED_KILL_PORT" == "1" && "$KILL_PORT" != "$PORT" ]]; then
  echo "Killing existing TasteCode runtime on port ${KILL_PORT} (launch will use port ${PORT})..."
elif [[ "$USED_KILL_PORT" == "1" || "$PORT_EXPLICIT" == "1" ]]; then
  echo "Killing existing TasteCode runtime on port ${KILL_PORT}..."
fi
kill_old_tastecode_runtime "$KILL_TARGET_PORT"

echo "Starting Grafana + Prometheus for monitoring..."
start_grafana

echo "Starting TasteCode server on ${HOST}:${PORT} ..."
START_SERVER=1
if curl -fsS --max-time 2 "${API_BASE}/api/health" >/dev/null 2>&1; then
  SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
  if [[ "$REUSE_SERVER" == "1" ]]; then
    echo "TasteCode server already running at ${API_BASE}; reusing it."
    START_SERVER=0
  elif [[ -n "$SERVER_RUNTIME_PID" ]]; then
    stop_runtime_pid "$SERVER_RUNTIME_PID" "Stopping existing TasteCode runtime before rebuild..."
    SERVER_RUNTIME_PID=""
  else
    echo "start.sh: API already responds at ${API_BASE}, but no managed TasteCode runtime process was found." >&2
    echo "start.sh: stop the process using port ${PORT}, or rerun with --reuse-server to use it without rebuilding." >&2
    exit 1
  fi
fi

if [[ "$START_SERVER" == "1" ]]; then
  SERVER_OWNED=1
  (
    cd "$ROOT_DIR"
    TASTECODE_WEB_HOST="$HOST" \
    TASTECODE_WEB_PORT="$PORT" \
    TASTECODE_SESSION_PERSISTENCE_BADGER_PATH="${TASTECODE_SESSION_PERSISTENCE_BADGER_PATH:-$TASTECODE_STATE_DIR/badger-sessions-web-${PORT}}" \
    "$SERVER_SCRIPT" --host "$HOST" --port "$PORT" ${SERVER_ARGS[@]+"${SERVER_ARGS[@]}"}
  ) &
  SERVER_PID="$!"

  wait_for_api
  SERVER_RUNTIME_PID="$(find_tastecode_web_pid || true)"
fi

# Resolve server log path and tail it to stdout
if [[ "$(printf '%s' "$SHOW_LOG" | tr '[:upper:]' '[:lower:]')" =~ ^(yes|on|1|true)$ ]] && [[ "$START_SERVER" == "1" ]]; then
  if [[ -z "$SERVER_LOG" ]]; then
    SERVER_LOG="${TASTECODE_STATE_DIR}/server-control.log"
  fi
  if [[ -f "$SERVER_LOG" ]]; then
    echo "Tailing server log: $SERVER_LOG"
    tail -f "$SERVER_LOG" 2>/dev/null &
    LOG_TAIL_PID="$!"
  else
    echo "start.sh: server log not found yet: $SERVER_LOG" >&2
  fi
fi

echo "Starting TasteCode ${CLIENT} client with API ${API_BASE} ..."
(
  cd "$ROOT_DIR"
  TASTECODE_WEB_HOST="$API_HOST" \
  TASTECODE_WEB_PORT="$PORT" \
  TASTECODE_API_BASE="$API_BASE" \
  "$CLIENT_SCRIPT" ${CLIENT_ARGS[@]+"${CLIENT_ARGS[@]}"})
