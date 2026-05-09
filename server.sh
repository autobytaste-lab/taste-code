#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUNTIME_DIR="$ROOT_DIR/go"
WEB_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
API_BASE="${TASTECODE_API_BASE:-http://${WEB_HOST}:${WEB_PORT}}"
SERVER_LOG="$ROOT_DIR/.tastecode/server-control.log"
RUNTIME_BIN="$ROOT_DIR/.tastecode/tastecode-web"
ENABLE_TUNNEL=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --tunnel|--cloudflare-tunnel)
      ENABLE_TUNNEL=1
      shift
      ;;
    --host)
      if [[ $# -lt 2 ]]; then
        echo "server.sh: --host requires a value" >&2
        exit 1
      fi
      WEB_HOST="$2"
      API_BASE="http://${WEB_HOST}:${WEB_PORT}"
      shift 2
      ;;
    --host=*)
      WEB_HOST="${1#--host=}"
      API_BASE="http://${WEB_HOST}:${WEB_PORT}"
      shift
      ;;
    --port)
      if [[ $# -lt 2 ]]; then
        echo "server.sh: --port requires a value" >&2
        exit 1
      fi
      WEB_PORT="$2"
      API_BASE="http://${WEB_HOST}:${WEB_PORT}"
      shift 2
      ;;
    --port=*)
      WEB_PORT="${1#--port=}"
      API_BASE="http://${WEB_HOST}:${WEB_PORT}"
      shift
      ;;
    *)
      echo "server.sh: unknown option: $1" >&2
      echo "Usage: ./server.sh [--host HOST] [--port PORT] [--tunnel]" >&2
      exit 1
      ;;
  esac
done

if [[ ! -d "$RUNTIME_DIR" ]]; then
  echo "server.sh: Go runtime directory not found: $RUNTIME_DIR" >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "server.sh: go is not installed or not on PATH" >&2
  exit 1
fi

if [[ "$ENABLE_TUNNEL" == "1" ]] && ! command -v cloudflared >/dev/null 2>&1; then
  echo "server.sh: cloudflared is required for --tunnel but is not installed or not on PATH" >&2
  echo "Install it with: brew install cloudflared" >&2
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
  runtime_args+=(--cloudflare-tunnel)
fi

echo "Starting TasteCode runtime on ${WEB_HOST}:${WEB_PORT}"
if [[ "$ENABLE_TUNNEL" == "1" ]]; then
  echo "Cloudflare tunnel enabled; log: $SERVER_LOG"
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
    echo "server.sh: timed out waiting for Cloudflare tunnel URL. Log: $SERVER_LOG" >&2
    tail -120 "$SERVER_LOG" >&2 || true
    exit 1
  fi
fi

echo "TasteCode runtime is ready at $API_BASE"
echo "Press Ctrl+C to stop the server."
wait "$SERVER_PID"
