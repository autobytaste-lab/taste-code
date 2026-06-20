#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GO_DIR="$ROOT_DIR/go"
COMPOSE_FILE="$ROOT_DIR/deploy/monitor/prometheus.compose.yml"
STACK_DIR="${TASTECODE_MONITOR_STACK_DIR:-$ROOT_DIR/.tastecode/monitor-stack}"
BIN_DIR="$STACK_DIR/bin"
LOG_DIR="$STACK_DIR/logs"
PID_DIR="$STACK_DIR/pids"

TOKEN="${TASTECODE_MONITOR_TOKEN:-tastecode-local-monitor}"
MONITOR_HOST="${TASTECODE_MONITOR_HOST:-127.0.0.1}"
MONITOR_PORT="${TASTECODE_MONITOR_PORT:-8775}"
WEB_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
RUNTIME_ID="${TASTECODE_MONITOR_RUNTIME_ID:-local-web-runtime}"
RUNTIME_NAME="${TASTECODE_MONITOR_RUNTIME_NAME:-Local TasteCode web runtime}"
STORE_PATH="${TASTECODE_MONITOR_STORE:-$ROOT_DIR/.tastecode/monitor.sqlite}"
RETENTION_DAYS="${TASTECODE_MONITOR_RETENTION_DAYS:-30}"

START_INFRA=1
START_MONITOR=1
START_WEB=1
KEEP_MONITOR_CONFIG=0
MODE="start"

LOCAL_SETTINGS="$ROOT_DIR/.tastecode/settings.local.json"
LOCAL_SETTINGS_BACKUP=""
LOCAL_SETTINGS_EXISTED=0
LOCAL_SETTINGS_WRITTEN=0

usage() {
  cat <<'EOF'
Usage: scripts/start_monitor_stack.sh [options]

Starts the local TasteCode monitor stack:
  - monitor coordinator on 127.0.0.1:8775
  - Prometheus on 127.0.0.1:9090
  - Grafana on 127.0.0.1:3000
  - TasteCode web on 127.0.0.1:8765 with monitor telemetry enabled

Options:
  --no-infra             Skip Docker Compose Prometheus/Grafana.
  --no-monitor           Skip the TasteCode monitor coordinator.
  --no-web               Skip the TasteCode web runtime.
  --keep-monitor-config  Leave generated .tastecode/settings.local.json changes in place.
  --stop                 Stop processes started by this script and stop Prometheus/Grafana.
  -h, --help             Show this help.

Environment overrides:
  TASTECODE_MONITOR_TOKEN=tastecode-local-monitor
  TASTECODE_MONITOR_HOST=127.0.0.1
  TASTECODE_MONITOR_PORT=8775
  TASTECODE_WEB_HOST=127.0.0.1
  TASTECODE_WEB_PORT=8765
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-infra)
      START_INFRA=0
      ;;
    --no-monitor)
      START_MONITOR=0
      ;;
    --no-web)
      START_WEB=0
      ;;
    --keep-monitor-config)
      KEEP_MONITOR_CONFIG=1
      ;;
    --stop)
      MODE="stop"
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift
done

require_command() {
  local name="$1"
  if ! command -v "$name" >/dev/null 2>&1; then
    echo "Missing required command: $name" >&2
    exit 1
  fi
}

local_check_host() {
  case "$1" in
    ""|"0.0.0.0"|"::")
      printf '127.0.0.1'
      ;;
    *)
      printf '%s' "$1"
      ;;
  esac
}

port_open() {
  local host="$1"
  local port="$2"
  python3 - "$host" "$port" <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
sock.settimeout(0.35)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
finally:
    sock.close()
PY
}

wait_for_port() {
  local name="$1"
  local host="$2"
  local port="$3"
  local timeout_seconds="${4:-45}"
  local deadline=$((SECONDS + timeout_seconds))

  while (( SECONDS < deadline )); do
    if port_open "$host" "$port"; then
      echo "$name is listening on $host:$port"
      return 0
    fi
    sleep 1
  done

  echo "$name did not start listening on $host:$port within ${timeout_seconds}s" >&2
  return 1
}

pid_running() {
  local pid_file="$1"
  [[ -f "$pid_file" ]] || return 1
  local pid
  pid="$(cat "$pid_file" 2>/dev/null || true)"
  [[ -n "$pid" ]] || return 1
  kill -0 "$pid" >/dev/null 2>&1
}

start_background() {
  local name="$1"
  local pid_file="$2"
  local log_file="$3"
  shift 3

  if pid_running "$pid_file"; then
    echo "$name already running with PID $(cat "$pid_file")"
    return 0
  fi

  rm -f "$pid_file"
  echo "Starting $name; logs: $log_file"
  nohup "$@" >"$log_file" 2>&1 &
  echo "$!" >"$pid_file"
}

stop_pid() {
  local name="$1"
  local pid_file="$2"

  if ! pid_running "$pid_file"; then
    rm -f "$pid_file"
    echo "$name is not running"
    return 0
  fi

  local pid
  pid="$(cat "$pid_file")"
  echo "Stopping $name PID $pid"
  kill "$pid" >/dev/null 2>&1 || true

  for _ in {1..10}; do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      rm -f "$pid_file"
      return 0
    fi
    sleep 1
  done

  echo "$name PID $pid is still running; leaving it in place" >&2
}

restore_local_settings() {
  if [[ "$LOCAL_SETTINGS_WRITTEN" != "1" || "$KEEP_MONITOR_CONFIG" == "1" ]]; then
    return 0
  fi

  if [[ "$LOCAL_SETTINGS_EXISTED" == "1" ]]; then
    cp "$LOCAL_SETTINGS_BACKUP" "$LOCAL_SETTINGS"
  else
    rm -f "$LOCAL_SETTINGS"
  fi
}

trap restore_local_settings EXIT

write_local_monitor_settings() {
  mkdir -p "$ROOT_DIR/.tastecode" "$STACK_DIR"
  LOCAL_SETTINGS_BACKUP="$STACK_DIR/settings.local.backup.$(date +%Y%m%d%H%M%S).json"

  if [[ -f "$LOCAL_SETTINGS" ]]; then
    LOCAL_SETTINGS_EXISTED=1
    cp "$LOCAL_SETTINGS" "$LOCAL_SETTINGS_BACKUP"
  else
    LOCAL_SETTINGS_EXISTED=0
    : >"$LOCAL_SETTINGS_BACKUP"
  fi

  local coordinator_host
  coordinator_host="$(local_check_host "$MONITOR_HOST")"
  local coordinator_url="ws://${coordinator_host}:${MONITOR_PORT}/admin/monitor/v1/runtime-stream"

  python3 - "$LOCAL_SETTINGS" "$coordinator_url" "$TOKEN" "$RUNTIME_ID" "$RUNTIME_NAME" "$WEB_HOST" "$WEB_PORT" <<'PY'
import json
import os
import sys

path, coordinator_url, token, runtime_id, runtime_name, web_host, web_port = sys.argv[1:8]
data = {}
if os.path.exists(path) and os.path.getsize(path) > 0:
    with open(path, "r", encoding="utf-8") as handle:
        data = json.load(handle)
        if not isinstance(data, dict):
            raise SystemExit(f"{path} must contain a JSON object")

data["monitor"] = {
    "enabled": True,
    "coordinatorURL": coordinator_url,
    "token": token,
    "runtimeID": runtime_id,
    "name": runtime_name,
    "snapshotIntervalMs": 5000,
    "queueSize": 256,
    "labels": {
        "env": "local",
        "entrypoint": "scripts/start_monitor_stack.sh",
    },
}

web_ui = data.get("webUI", {})
if not isinstance(web_ui, dict):
    web_ui = {}
web_ui["host"] = web_host
web_ui["port"] = int(web_port)
data["webUI"] = web_ui

tmp_path = f"{path}.tmp"
with open(tmp_path, "w", encoding="utf-8") as handle:
    json.dump(data, handle, indent=2, sort_keys=True)
    handle.write("\n")
os.replace(tmp_path, path)
PY

  LOCAL_SETTINGS_WRITTEN=1
}

build_tastecode() {
  mkdir -p "$BIN_DIR"
  echo "Building TasteCode binary"
  (cd "$GO_DIR" && go build -o "$BIN_DIR/tastecode" ./cmd/tastecode)
}

start_monitor() {
  local host
  host="$(local_check_host "$MONITOR_HOST")"
  if port_open "$host" "$MONITOR_PORT"; then
    echo "Monitor coordinator already listening on $host:$MONITOR_PORT"
    return 0
  fi

  start_background \
    "monitor coordinator" \
    "$PID_DIR/monitor.pid" \
    "$LOG_DIR/monitor.log" \
    "$BIN_DIR/tastecode" monitor \
      --host "$MONITOR_HOST" \
      --port "$MONITOR_PORT" \
      --token "$TOKEN" \
      --store "$STORE_PATH" \
      --retention-days "$RETENTION_DAYS"

  wait_for_port "Monitor coordinator" "$host" "$MONITOR_PORT" 45
}

start_infra() {
  if [[ "$TOKEN" != "tastecode-local-monitor" ]]; then
    echo "Warning: deploy/monitor/prometheus.yml is configured for token tastecode-local-monitor." >&2
    echo "Prometheus will not scrape the monitor unless its bearer_token matches TASTECODE_MONITOR_TOKEN." >&2
  fi

  echo "Starting Prometheus and Grafana"
  docker compose -f "$COMPOSE_FILE" up -d
}

start_web() {
  local host
  host="$(local_check_host "$WEB_HOST")"
  if port_open "$host" "$WEB_PORT"; then
    echo "TasteCode web already listening on $host:$WEB_PORT; not starting another web process."
    echo "If this existing web process was not started with monitor config, restart it with this script." >&2
    return 0
  fi

  write_local_monitor_settings
  # shellcheck disable=SC2016
  local web_command='cd "$1" && exec "$2" web --host "$3" --port "$4" --no-tunnel'
  start_background \
    "TasteCode web" \
    "$PID_DIR/web.pid" \
    "$LOG_DIR/web.log" \
    bash -lc "$web_command" \
      bash "$ROOT_DIR" "$BIN_DIR/tastecode" "$WEB_HOST" "$WEB_PORT"

  wait_for_port "TasteCode web" "$host" "$WEB_PORT" 60
}

stop_stack() {
  mkdir -p "$PID_DIR"
  if [[ "$START_WEB" == "1" ]]; then
    stop_pid "TasteCode web" "$PID_DIR/web.pid"
  fi
  if [[ "$START_MONITOR" == "1" ]]; then
    stop_pid "monitor coordinator" "$PID_DIR/monitor.pid"
  fi

  if [[ "$START_INFRA" == "1" ]]; then
    if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
      echo "Stopping Prometheus and Grafana"
      docker compose -f "$COMPOSE_FILE" down
    else
      echo "Docker Compose not available; skipping Prometheus/Grafana stop"
    fi
  fi
}

main() {
  mkdir -p "$BIN_DIR" "$LOG_DIR" "$PID_DIR" "$(dirname "$STORE_PATH")"

  if [[ "$MODE" == "stop" ]]; then
    stop_stack
    return 0
  fi

  require_command python3
  if [[ "$START_MONITOR" == "1" || "$START_WEB" == "1" ]]; then
    require_command go
    build_tastecode
  fi
  if [[ "$START_INFRA" == "1" ]]; then
    require_command docker
    docker compose version >/dev/null
  fi

  if [[ "$START_MONITOR" == "1" ]]; then
    start_monitor
  fi
  if [[ "$START_INFRA" == "1" ]]; then
    start_infra
  fi
  if [[ "$START_WEB" == "1" ]]; then
    start_web
  fi

  local monitor_host
  monitor_host="$(local_check_host "$MONITOR_HOST")"
  local web_host
  web_host="$(local_check_host "$WEB_HOST")"
  local monitor_url="http://${monitor_host}:${MONITOR_PORT}/admin/monitor"
  local web_url="http://${web_host}:${WEB_PORT}"

  cat <<EOF

Monitor stack started.
  Web:        $web_url
  Prometheus: http://127.0.0.1:9090
  Grafana:    http://127.0.0.1:3000  (admin / tastecode-local-monitor)
  Monitor:    $monitor_url
  Logs:       $LOG_DIR

Stop it with:
  scripts/start_monitor_stack.sh --stop
EOF
}

main "$@"
