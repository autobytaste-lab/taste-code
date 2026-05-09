#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUNTIME_DIR="$ROOT_DIR/go"
WEB_HOST="${TASTECODE_WEB_HOST:-0.0.0.0}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
SERVER_LOG="$ROOT_DIR/.tastecode/server-control.log"
RUNTIME_BIN="$ROOT_DIR/.tastecode/tastecode-web"
# Default to an automatic public tunnel for iPhone/mobile pairing. If cloudflared
# is not installed, the server still starts for localhost and LAN access.
TUNNEL_MODE="${TASTECODE_TUNNEL_MODE:-auto}"

usage() {
  cat >&2 <<'EOF'
Usage: ./server.sh [--host HOST] [--port PORT] [--tunnel|--no-tunnel]

Defaults:
  --host 0.0.0.0       Listen on localhost and LAN interfaces for iPhone access
  --port 8765
  tunnel auto          Start a Cloudflare quick tunnel when cloudflared is installed

Environment:
  TASTECODE_WEB_HOST     Override default host
  TASTECODE_WEB_PORT     Override default port
  TASTECODE_TUNNEL_MODE  auto, on, or off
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
API_BASE="${TASTECODE_API_BASE:-http://${health_host}:${WEB_PORT}}"
DISPLAY_BASE="http://${health_host}:${WEB_PORT}"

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

mkdir -p "$(dirname "$SERVER_LOG")"
echo "Building TasteCode runtime"
(
  cd "$RUNTIME_DIR"
  go build -o "$RUNTIME_BIN" ./cmd/tastecode
)

runtime_args=(web --host "$WEB_HOST" --port "$WEB_PORT")
if [[ "$ENABLE_TUNNEL" == "1" ]]; then
  if [[ "$TUNNEL_MODE" == "auto" ]]; then
    runtime_args+=(--auto-tunnel)
  else
    runtime_args+=(--cloudflare-tunnel)
  fi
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
    if curl -fsS "${API_BASE}/api/session" >/dev/null 2>&1; then
      server_ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$server_ready" != "1" ]]; then
    echo "server.sh: timed out waiting for TasteCode runtime at $API_BASE" >&2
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
