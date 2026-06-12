#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUNTIME_DIR="$ROOT_DIR/go"
WEB_HOST="${TASTECODE_WEB_HOST:-0.0.0.0}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
SERVER_LOG="$ROOT_DIR/.tastecode/server-control.log"
MONITOR_LOG="$ROOT_DIR/.tastecode/monitor-control.log"
RUNTIME_BIN="$ROOT_DIR/.tastecode/tastecode-web"
MONITOR_STORE="${TASTECODE_MONITOR_STORE:-$ROOT_DIR/.tastecode/monitor.sqlite}"
LOCAL_SETTINGS="$ROOT_DIR/.tastecode/settings.local.json"
LOCAL_SETTINGS_BACKUP=""
LOCAL_SETTINGS_EXISTED=0
LOCAL_SETTINGS_WRITTEN=0
# Default to an automatic public tunnel for iPhone/mobile pairing. If cloudflared
# is not installed, the server still starts for localhost and LAN access.
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-auto}"
# Enable runtime monitoring by default so the local monitor/Grafana has data.
MONITOR_MODE="${TASTECODE_MONITOR_MODE:-auto}"
MONITOR_HOST="${TASTECODE_MONITOR_HOST:-127.0.0.1}"
MONITOR_PORT="${TASTECODE_MONITOR_PORT:-8775}"
MONITOR_TOKEN="${TASTECODE_MONITOR_TOKEN:-tastecode-local-monitor}"
MONITOR_RETENTION_DAYS="${TASTECODE_MONITOR_RETENTION_DAYS:-30}"
MONITOR_RUNTIME_ID="${TASTECODE_MONITOR_RUNTIME_ID:-local-runtime-api}"
MONITOR_RUNTIME_NAME="${TASTECODE_MONITOR_RUNTIME_NAME:-Local TasteCode runtime API}"
FIRECRAWL_HELPER="$ROOT_DIR/.tastecode/firecrawl-local.sh"
FIRECRAWL_LOG="$ROOT_DIR/.tastecode/firecrawl-local.log"
FIRECRAWL_MODE="${TASTECODE_FIRECRAWL_MODE:-}"
FIRECRAWL_API_URL="${FIRECRAWL_API_URL:-}"
FIRECRAWL_API_KEY_FILE="${FIRECRAWL_API_KEY_FILE:-$ROOT_DIR/.tastecode/firecrawl-api-key}"
FIRECRAWL_LOCAL_DEFAULT_API_URL="http://localhost:3002"
PUBLIC_BASE_URL="${TASTECODE_PUBLIC_BASE_URL:-}"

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

load_env_file "$RUNTIME_DIR/.env"

WEB_HOST="${TASTECODE_WEB_HOST:-$WEB_HOST}"
WEB_PORT="${TASTECODE_WEB_PORT:-$WEB_PORT}"
MONITOR_STORE="${TASTECODE_MONITOR_STORE:-$MONITOR_STORE}"
# Default to an automatic public tunnel for iPhone/mobile pairing. If cloudflared
# is not installed, the server still starts for localhost and LAN access.
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-$TUNNEL_MODE}"
# Enable runtime monitoring by default so the local monitor/Grafana has data.
MONITOR_MODE="${TASTECODE_MONITOR_MODE:-$MONITOR_MODE}"
MONITOR_HOST="${TASTECODE_MONITOR_HOST:-$MONITOR_HOST}"
MONITOR_PORT="${TASTECODE_MONITOR_PORT:-$MONITOR_PORT}"
MONITOR_TOKEN="${TASTECODE_MONITOR_TOKEN:-$MONITOR_TOKEN}"
MONITOR_RETENTION_DAYS="${TASTECODE_MONITOR_RETENTION_DAYS:-$MONITOR_RETENTION_DAYS}"
MONITOR_RUNTIME_ID="${TASTECODE_MONITOR_RUNTIME_ID:-$MONITOR_RUNTIME_ID}"
MONITOR_RUNTIME_NAME="${TASTECODE_MONITOR_RUNTIME_NAME:-$MONITOR_RUNTIME_NAME}"
FIRECRAWL_MODE="${TASTECODE_FIRECRAWL_MODE:-$FIRECRAWL_MODE}"
FIRECRAWL_API_URL="${FIRECRAWL_API_URL:-}"
FIRECRAWL_API_KEY_FILE="${FIRECRAWL_API_KEY_FILE:-$FIRECRAWL_API_KEY_FILE}"

usage() {
  cat >&2 <<'EOF'
Usage: ./server.sh [--host HOST] [--port PORT] [--tunnel|--no-tunnel] [--monitor|--no-monitor] [--firecrawl|--no-firecrawl]

Defaults:
  --host 0.0.0.0       Listen on localhost and LAN interfaces for iPhone access
  --port 8765
  tunnel auto          Start a Cloudflare quick tunnel when cloudflared is installed
  monitor auto         Start/use local runtime monitor telemetry by default
  firecrawl auto       Start local Firecrawl when webUI.autoStartFirecrawlLocal is true

Environment:
  TASTECODE_WEB_HOST       Override default host
  TASTECODE_WEB_PORT       Override default port
  TASTECODE_TUNNEL_MODE    auto, on, or off
  TASTECODE_MONITOR_MODE   auto, on, or off
  TASTECODE_MONITOR_PORT   8775
  TASTECODE_MONITOR_TOKEN  tastecode-local-monitor
  TASTECODE_FIRECRAWL_MODE auto, on, or off
  FIRECRAWL_SERVICE_DIR    Firecrawl checkout, default ~/.tastecode/services/firecrawl
  FIRECRAWL_API_URL        Local Firecrawl API URL used only with --firecrawl/TASTECODE_FIRECRAWL_MODE, default http://localhost:3002
  FIRECRAWL_API_KEY        Local/hosted Firecrawl key for firecrawl-mcp
  FIRECRAWL_API_KEY_FILE   Auto-generated local key file, default .tastecode/firecrawl-api-key
  TASTECODE_PUBLIC_BASE_URL  Public domain for the backend API, e.g. https://backend.autobytaste.uk
  TASTECODE_CLOUDFLARE_URL   Alternative public domain for the backend API (Cloudflare-tunneled)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tunnel|--cloudflare-tunnel)
      TUNNEL_MODE="on"
      shift
      ;;
    --no-tunnel|--local-only)
      TUNNEL_MODE="off"
      shift
      ;;
    --monitor)
      MONITOR_MODE="on"
      shift
      ;;
    --no-monitor)
      MONITOR_MODE="off"
      shift
      ;;
    --firecrawl)
      FIRECRAWL_MODE="on"
      shift
      ;;
    --no-firecrawl)
      FIRECRAWL_MODE="off"
      shift
      ;;
    --host)
      if [[ $# -lt 2 ]]; then
        echo "server.sh: --host requires a value" >&2
        exit 1
      fi
      WEB_HOST="$2"
      shift 2
      ;;
    --host=*)
      WEB_HOST="${1#--host=}"
      shift
      ;;
    --port)
      if [[ $# -lt 2 ]]; then
        echo "server.sh: --port requires a value" >&2
        exit 1
      fi
      WEB_PORT="$2"
      shift 2
      ;;
    --port=*)
      WEB_PORT="${1#--port=}"
      shift
      ;;
    --public-url)
      if [[ $# -lt 2 ]]; then
        echo "server.sh: --public-url requires a value" >&2
        exit 1
      fi
      PUBLIC_BASE_URL="$2"
      shift 2
      ;;
    --public-url=*)
      PUBLIC_BASE_URL="${1#--public-url=}"
      shift
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      echo "server.sh: unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

tunnel_mode_normalized="$(printf '%s' "$TUNNEL_MODE" | tr '[:upper:]' '[:lower:]')"
case "$tunnel_mode_normalized" in
  auto|on|off) TUNNEL_MODE="$tunnel_mode_normalized" ;;
  1|true|yes|enabled) TUNNEL_MODE="on" ;;
  0|false|no|disabled) TUNNEL_MODE="off" ;;
  *)
    echo "server.sh: invalid TASTECODE_TUNNEL_MODE '$TUNNEL_MODE' (expected auto, on, or off)" >&2
    exit 1
    ;;
esac

monitor_mode_normalized="$(printf '%s' "$MONITOR_MODE" | tr '[:upper:]' '[:lower:]')"
case "$monitor_mode_normalized" in
  auto|on|off) MONITOR_MODE="$monitor_mode_normalized" ;;
  1|true|yes|enabled) MONITOR_MODE="on" ;;
  0|false|no|disabled) MONITOR_MODE="off" ;;
  *)
    echo "server.sh: invalid TASTECODE_MONITOR_MODE '$MONITOR_MODE' (expected auto, on, or off)" >&2
    exit 1
    ;;
esac

read_firecrawl_auto_setting() {
  python3 - "$ROOT_DIR/.tastecode/settings.json" "$LOCAL_SETTINGS" <<'PY'
import json
import os
import sys

value = False
for path in sys.argv[1:]:
    if not os.path.exists(path) or os.path.getsize(path) == 0:
        continue
    try:
        with open(path, "r", encoding="utf-8") as handle:
            data = json.load(handle)
    except Exception:
        continue
    if not isinstance(data, dict):
        continue
    web_ui = data.get("webUI")
    if isinstance(web_ui, dict) and "autoStartFirecrawlLocal" in web_ui:
        value = bool(web_ui.get("autoStartFirecrawlLocal"))
print("true" if value else "false")
PY
}

firecrawl_mode_normalized="$(printf '%s' "${FIRECRAWL_MODE:-auto}" | tr '[:upper:]' '[:lower:]')"
case "$firecrawl_mode_normalized" in
  auto|"")
    if [[ "$(read_firecrawl_auto_setting)" == "true" ]]; then
      FIRECRAWL_MODE="auto"
    else
      FIRECRAWL_MODE="off"
    fi
    ;;
  on|1|true|yes|enabled) FIRECRAWL_MODE="on" ;;
  off|0|false|no|disabled) FIRECRAWL_MODE="off" ;;
  *)
    echo "server.sh: invalid TASTECODE_FIRECRAWL_MODE '$FIRECRAWL_MODE' (expected auto, on, or off)" >&2
    exit 1
    ;;
esac

firecrawl_check_host_port() {
  python3 - "$FIRECRAWL_API_URL" <<'PY'
from urllib.parse import urlparse
import sys

parsed = urlparse(sys.argv[1])
host = parsed.hostname or "127.0.0.1"
port = parsed.port or (443 if parsed.scheme == "https" else 80)
print(host)
print(port)
PY
}

firecrawl_http_ready() {
  if ! command -v curl >/dev/null 2>&1; then
    return 1
  fi
  curl -fsS -m 5 "$FIRECRAWL_API_URL" >/dev/null 2>&1
}

ensure_firecrawl_api_key() {
  if [[ -n "${FIRECRAWL_API_KEY:-}" ]]; then
    export FIRECRAWL_API_KEY
    return 0
  fi

  mkdir -p "$(dirname "$FIRECRAWL_API_KEY_FILE")"
  if [[ -s "$FIRECRAWL_API_KEY_FILE" ]]; then
    FIRECRAWL_API_KEY="$(tr -d '\r\n' <"$FIRECRAWL_API_KEY_FILE")"
  else
    if command -v openssl >/dev/null 2>&1; then
      FIRECRAWL_API_KEY="fc-local-$(openssl rand -hex 24)"
    else
      FIRECRAWL_API_KEY="$(python3 - <<'PY'
import secrets
print("fc-local-" + secrets.token_hex(24))
PY
)"
    fi
    umask 077
    printf '%s\n' "$FIRECRAWL_API_KEY" >"$FIRECRAWL_API_KEY_FILE"
  fi

  export FIRECRAWL_API_KEY
  echo "Firecrawl local API key is set from $FIRECRAWL_API_KEY_FILE"
}

start_firecrawl_if_enabled() {
  if [[ "$FIRECRAWL_MODE" == "off" ]]; then
    return 0
  fi

  if [[ -z "${FIRECRAWL_API_URL:-}" ]]; then
    FIRECRAWL_API_URL="$FIRECRAWL_LOCAL_DEFAULT_API_URL"
  fi
  export FIRECRAWL_API_URL
  ensure_firecrawl_api_key
  if firecrawl_http_ready; then
    echo "Firecrawl local API already reachable at $FIRECRAWL_API_URL"
    return 0
  fi

  if [[ ! -x "$FIRECRAWL_HELPER" ]]; then
    echo "server.sh: Firecrawl helper is missing or not executable: $FIRECRAWL_HELPER" >&2
    [[ "$FIRECRAWL_MODE" == "on" ]] && exit 1
    return 0
  fi
  if ! command -v docker >/dev/null 2>&1; then
    echo "server.sh: docker is required to auto-start self-hosted Firecrawl" >&2
    [[ "$FIRECRAWL_MODE" == "on" ]] && exit 1
    return 0
  fi

  echo "Starting self-hosted Firecrawl local API at $FIRECRAWL_API_URL; log: $FIRECRAWL_LOG"
  if [[ "$FIRECRAWL_MODE" == "auto" ]]; then
    (
      if ! "$FIRECRAWL_HELPER" start >"$FIRECRAWL_LOG" 2>&1; then
        {
          echo
          echo "server.sh: Firecrawl local background start failed. See log above."
        } >>"$FIRECRAWL_LOG"
      fi
    ) &
    FIRECRAWL_START_PID="$!"
    echo "Firecrawl local startup is running in the background; TasteCode will continue starting."
    return 0
  fi

  if ! "$FIRECRAWL_HELPER" start >"$FIRECRAWL_LOG" 2>&1; then
    echo "server.sh: Firecrawl local start failed. Log: $FIRECRAWL_LOG" >&2
    tail -120 "$FIRECRAWL_LOG" >&2 || true
    [[ "$FIRECRAWL_MODE" == "on" ]] && exit 1
    return 0
  fi

  local firecrawl_host_port firecrawl_host firecrawl_port
  firecrawl_host_port="$(firecrawl_check_host_port)"
  firecrawl_host="$(printf '%s\n' "$firecrawl_host_port" | sed -n '1p')"
  firecrawl_port="$(printf '%s\n' "$firecrawl_host_port" | sed -n '2p')"
  for _ in {1..60}; do
    if firecrawl_http_ready || port_open "$firecrawl_host" "$firecrawl_port"; then
      echo "Firecrawl local API is starting/reachable at $FIRECRAWL_API_URL"
      return 0
    fi
    sleep 1
  done

  echo "server.sh: timed out waiting for Firecrawl local API at $FIRECRAWL_API_URL. Log: $FIRECRAWL_LOG" >&2
  tail -120 "$FIRECRAWL_LOG" >&2 || true
  [[ "$FIRECRAWL_MODE" == "on" ]] && exit 1
}

local_check_host() {
  case "$1" in
    ""|"0.0.0.0"|"::"|"[::]")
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

restore_local_settings() {
  if [[ "$LOCAL_SETTINGS_WRITTEN" != "1" ]]; then
    return 0
  fi

  if [[ "$LOCAL_SETTINGS_EXISTED" == "1" ]]; then
    cp "$LOCAL_SETTINGS_BACKUP" "$LOCAL_SETTINGS"
  else
    rm -f "$LOCAL_SETTINGS"
  fi
}

write_local_monitor_settings() {
  mkdir -p "$ROOT_DIR/.tastecode"
  LOCAL_SETTINGS_BACKUP="$ROOT_DIR/.tastecode/settings.local.backup.$(date +%Y%m%d%H%M%S).json"

  if [[ -f "$LOCAL_SETTINGS" ]]; then
    LOCAL_SETTINGS_EXISTED=1
    cp "$LOCAL_SETTINGS" "$LOCAL_SETTINGS_BACKUP"
  else
    LOCAL_SETTINGS_EXISTED=0
    : >"$LOCAL_SETTINGS_BACKUP"
  fi

  local monitor_connect_host
  monitor_connect_host="$(local_check_host "$MONITOR_HOST")"
  local coordinator_url="ws://${monitor_connect_host}:${MONITOR_PORT}/admin/monitor/v1/runtime-stream"

  local session_badger_path="${TASTECODE_SESSION_PERSISTENCE_BADGER_PATH:-$ROOT_DIR/.tastecode/badger-sessions-web}"

  python3 - "$LOCAL_SETTINGS" "$coordinator_url" "$MONITOR_TOKEN" "$MONITOR_RUNTIME_ID" "$MONITOR_RUNTIME_NAME" "$WEB_HOST" "$WEB_PORT" "$session_badger_path" <<'PY'
import json
import os
import sys

path, coordinator_url, token, runtime_id, runtime_name, web_host, web_port, session_badger_path = sys.argv[1:9]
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
        "entrypoint": "server.sh",
    },
}

web_ui = data.get("webUI", {})
if not isinstance(web_ui, dict):
    web_ui = {}
web_ui["host"] = web_host
web_ui["port"] = int(web_port)
data["webUI"] = web_ui

session_persistence = data.get("sessionPersistence", {})
if not isinstance(session_persistence, dict):
    session_persistence = {}
if not session_persistence.get("backend"):
    session_persistence["backend"] = "badger"
session_persistence["badgerPath"] = session_badger_path
data["sessionPersistence"] = session_persistence

tmp_path = f"{path}.tmp"
with open(tmp_path, "w", encoding="utf-8") as handle:
    json.dump(data, handle, indent=2, sort_keys=True)
    handle.write("\n")
os.replace(tmp_path, path)
PY

  LOCAL_SETTINGS_WRITTEN=1
}

start_monitor_if_enabled() {
  if [[ "$MONITOR_MODE" == "off" ]]; then
    return 0
  fi

  local monitor_connect_host
  monitor_connect_host="$(local_check_host "$MONITOR_HOST")"
  write_local_monitor_settings

  if port_open "$monitor_connect_host" "$MONITOR_PORT"; then
    echo "Runtime monitor already listening on ${monitor_connect_host}:${MONITOR_PORT}"
    return 0
  fi

  echo "Starting runtime monitor on ${MONITOR_HOST}:${MONITOR_PORT}; log: $MONITOR_LOG"
  (
    cd "$ROOT_DIR"
    exec "$RUNTIME_BIN" monitor \
      --host "$MONITOR_HOST" \
      --port "$MONITOR_PORT" \
      --token "$MONITOR_TOKEN" \
      --store "$MONITOR_STORE" \
      --retention-days "$MONITOR_RETENTION_DAYS"
  ) >"$MONITOR_LOG" 2>&1 &
  MONITOR_PID="$!"

  for _ in {1..45}; do
    if ! kill -0 "$MONITOR_PID" >/dev/null 2>&1; then
      echo "server.sh: runtime monitor exited early. Log: $MONITOR_LOG" >&2
      tail -120 "$MONITOR_LOG" >&2 || true
      if [[ "$MONITOR_MODE" == "on" ]]; then
        exit 1
      fi
      return 0
    fi
    if port_open "$monitor_connect_host" "$MONITOR_PORT"; then
      echo "Runtime monitor is ready at http://${monitor_connect_host}:${MONITOR_PORT}/admin/monitor"
      return 0
    fi
    sleep 0.5
  done

  echo "server.sh: timed out waiting for runtime monitor at ${monitor_connect_host}:${MONITOR_PORT}" >&2
  tail -120 "$MONITOR_LOG" >&2 || true
  if [[ "$MONITOR_MODE" == "on" ]]; then
    exit 1
  fi
}

if [[ ! -d "$RUNTIME_DIR" ]]; then
  echo "server.sh: Go runtime directory not found: $RUNTIME_DIR" >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "server.sh: go is not installed or not on PATH" >&2
  exit 1
fi

ENABLE_TUNNEL=0
if [[ "$TUNNEL_MODE" == "on" || "$TUNNEL_MODE" == "auto" ]]; then
  if command -v cloudflared >/dev/null 2>&1; then
    ENABLE_TUNNEL=1
  elif [[ "$TUNNEL_MODE" == "on" ]]; then
    echo "server.sh: cloudflared is required for --tunnel but is not installed or not on PATH" >&2
    echo "Install it with: brew install cloudflared" >&2
    exit 1
  else
    echo "server.sh: cloudflared not found; continuing with localhost + LAN only." >&2
    echo "Install it with: brew install cloudflared" >&2
  fi
fi

health_host="$WEB_HOST"
case "$health_host" in
  ""|"0.0.0.0"|"::"|"[::]") health_host="127.0.0.1" ;;
esac
SERVER_API_BASE="http://${health_host}:${WEB_PORT}"
DISPLAY_BASE="$SERVER_API_BASE"

if command -v python3 >/dev/null 2>&1; then
  if ! bind_error="$(python3 - "$WEB_HOST" "$WEB_PORT" 2>&1 <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET6 if ":" in host else socket.AF_INET, socket.SOCK_STREAM)
sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
if hasattr(socket, "SO_REUSEPORT"):
    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEPORT, 1)
try:
    sock.bind((host, port))
except OSError as exc:
    print(exc, file=sys.stderr)
    sys.exit(1)
finally:
    sock.close()
PY
)"; then
    echo "server.sh: ${WEB_HOST}:${WEB_PORT} is not available: $bind_error" >&2
    if command -v lsof >/dev/null 2>&1; then
      lsof -nP -iTCP:"$WEB_PORT" -sTCP:LISTEN >&2 || true
    fi
    exit 1
  fi
elif command -v lsof >/dev/null 2>&1 && lsof -nP -iTCP:"$WEB_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  echo "server.sh: port ${WEB_PORT} already has a listening process. Set TASTECODE_WEB_PORT or pass --port to use another port." >&2
  lsof -nP -iTCP:"$WEB_PORT" -sTCP:LISTEN >&2 || true
  exit 1
fi

mkdir -p "$(dirname "$SERVER_LOG")" "$(dirname "$MONITOR_STORE")"
echo "Building TasteCode runtime"
(
  cd "$RUNTIME_DIR"
  go build -o "$RUNTIME_BIN" ./cmd/tastecode
)

start_monitor_if_enabled
start_firecrawl_if_enabled

export TASTECODE_SESSION_PERSISTENCE_BADGER_PATH="${TASTECODE_SESSION_PERSISTENCE_BADGER_PATH:-$ROOT_DIR/.tastecode/badger-sessions-web}"
runtime_args=(web --host "$WEB_HOST" --port "$WEB_PORT")
if [[ -n "$PUBLIC_BASE_URL" ]]; then
  runtime_args+=(--public-url "$PUBLIC_BASE_URL")
fi
if [[ "$MONITOR_MODE" != "off" ]]; then
  monitor_display_host="$(local_check_host "$MONITOR_HOST")"
  echo "Runtime monitor: http://${monitor_display_host}:${MONITOR_PORT}/admin/monitor"
fi
if [[ "$ENABLE_TUNNEL" == "1" ]]; then
  if [[ "$TUNNEL_MODE" == "auto" ]]; then
    runtime_args+=(--auto-tunnel)
  else
    runtime_args+=(--cloudflare-tunnel)
  fi
else
  runtime_args+=(--no-tunnel)
fi

echo "Starting TasteCode runtime on ${WEB_HOST}:${WEB_PORT}"
echo "Local URL: ${DISPLAY_BASE}"
if [[ "$WEB_HOST" == "0.0.0.0" || "$WEB_HOST" == "::" || "$WEB_HOST" == "[::]" ]]; then
  if command -v ipconfig >/dev/null 2>&1; then
    for iface in en0 en1; do
      lan_ip="$(ipconfig getifaddr "$iface" 2>/dev/null || true)"
      if [[ -n "$lan_ip" ]]; then
        echo "LAN URL (${iface}): http://${lan_ip}:${WEB_PORT}"
      fi
    done
  elif command -v hostname >/dev/null 2>&1; then
    hostname -I 2>/dev/null | tr ' ' '\n' | while read -r lan_ip; do
      [[ -n "$lan_ip" ]] && echo "LAN URL: http://${lan_ip}:${WEB_PORT}"
    done
  fi
fi
if [[ "$ENABLE_TUNNEL" == "1" ]]; then
  if [[ "$TUNNEL_MODE" == "auto" ]]; then
    echo "Cloudflare tunnel auto mode enabled; log: $SERVER_LOG"
  else
    echo "Cloudflare tunnel enabled; log: $SERVER_LOG"
  fi
else
  echo "Runtime log: $SERVER_LOG"
fi

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]] && kill -0 "$SERVER_PID" >/dev/null 2>&1; then
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" >/dev/null 2>&1 || true
  fi
  if [[ -n "${MONITOR_PID:-}" ]] && kill -0 "$MONITOR_PID" >/dev/null 2>&1; then
    kill "$MONITOR_PID" >/dev/null 2>&1 || true
    wait "$MONITOR_PID" >/dev/null 2>&1 || true
  fi
  restore_local_settings
}
trap cleanup EXIT INT TERM

(
  cd "$ROOT_DIR"
  exec "$RUNTIME_BIN" "${runtime_args[@]}"
) >"$SERVER_LOG" 2>&1 &
SERVER_PID="$!"

if command -v curl >/dev/null 2>&1; then
  server_ready=0
  for _ in {1..60}; do
    if ! kill -0 "$SERVER_PID" >/dev/null 2>&1; then
      echo "server.sh: TasteCode runtime exited early. Log: $SERVER_LOG" >&2
      tail -120 "$SERVER_LOG" >&2 || true
      exit 1
    fi
    if curl -fsS "${SERVER_API_BASE}/api/health" >/dev/null 2>&1; then
      server_ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$server_ready" != "1" ]]; then
    echo "server.sh: timed out waiting for TasteCode runtime at $SERVER_API_BASE" >&2
    tail -120 "$SERVER_LOG" >&2 || true
    exit 1
  fi
fi

if [[ "$ENABLE_TUNNEL" == "1" ]]; then
  tunnel_ready=0
  for _ in {1..80}; do
    if ! kill -0 "$SERVER_PID" >/dev/null 2>&1; then
      echo "server.sh: TasteCode runtime exited before Cloudflare tunnel was ready. Log: $SERVER_LOG" >&2
      tail -120 "$SERVER_LOG" >&2 || true
      exit 1
    fi
    if grep -Eo 'https://[a-zA-Z0-9.-]+\.trycloudflare\.com' "$SERVER_LOG" >/dev/null 2>&1; then
      tunnel_url="$(grep -Eo 'https://[a-zA-Z0-9.-]+\.trycloudflare\.com' "$SERVER_LOG" | tail -1)"
      echo "Cloudflare tunnel URL: $tunnel_url"
      tunnel_ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$tunnel_ready" != "1" ]]; then
    if [[ "$TUNNEL_MODE" == "auto" ]]; then
      echo "server.sh: Cloudflare tunnel was not ready; continuing with localhost + LAN only. Log: $SERVER_LOG" >&2
      tail -120 "$SERVER_LOG" >&2 || true
    else
      echo "server.sh: timed out waiting for Cloudflare tunnel URL. Log: $SERVER_LOG" >&2
      tail -120 "$SERVER_LOG" >&2 || true
      exit 1
    fi
  fi
fi

echo "TasteCode runtime is ready at $DISPLAY_BASE"
if [[ "$ENABLE_TUNNEL" == "1" && "${tunnel_ready:-0}" == "1" ]]; then
  echo "Use a LAN URL on the same Wi-Fi, or the Cloudflare URL for public network access."
else
  echo "Use a LAN URL on the same Wi-Fi for mobile access."
fi
echo "Press Ctrl+C to stop the server."
wait "$SERVER_PID"
