#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter client as a release web app.
#
# Usage:
#   ./web.sh [--tunnel|--remote] [extra flutter run args]
#
# Examples:
#   ./web.sh
#   ./web.sh --tunnel
#   TASTECODE_API_BASE=http://127.0.0.1:8765 ./web.sh --tunnel
#   TASTECODE_FLUTTER_WEB_HOST=127.0.0.1 TASTECODE_FLUTTER_WEB_PORT=8780 ./web.sh
#
# Remote access notes:
#   --tunnel/--remote starts a Cloudflare quick tunnel for the Flutter web app.
#   Install cloudflared first if needed: brew install cloudflared
#
#   The browser still calls the TasteCode runtime API from TASTECODE_API_BASE.
#   For off-LAN access, set TASTECODE_API_BASE to a reachable runtime URL
#   (for example a Tailscale URL or another tunnel to the runtime API).

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$SCRIPT_DIR/clients/flutter/tastecode_ui"

# Runtime API that the Flutter app talks to. These mirror client.sh defaults.
API_HOST="${TASTECODE_WEB_HOST:-192.168.100.214}"
API_PORT="${TASTECODE_WEB_PORT:-8765}"
API_BASE="${TASTECODE_API_BASE:-http://${API_HOST}:${API_PORT}}"

# HTTP address for serving the Flutter web app itself.
WEB_APP_HOST="${TASTECODE_FLUTTER_WEB_HOST:-0.0.0.0}"
WEB_APP_PORT="${TASTECODE_FLUTTER_WEB_PORT:-8780}"

TUNNEL_MODE="${TASTECODE_WEB_TUNNEL:-}"
FLUTTER_ARGS=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --tunnel|--remote|--cloudflare-tunnel)
      TUNNEL_MODE="cloudflare"
      shift
      ;;
    --no-tunnel|--local-only)
      TUNNEL_MODE=""
      shift
      ;;
    *)
      FLUTTER_ARGS+=("$1")
      shift
      ;;
  esac
done

if [[ ! -d "$APP_DIR" ]]; then
  echo "error: Flutter app directory not found: $APP_DIR" >&2
  exit 1
fi

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is not installed or not on PATH." >&2
  echo "Install Flutter, then run: flutter doctor" >&2
  exit 1
fi

wait_for_http() {
  local url="$1"
  local timeout_seconds="${2:-60}"
  local start
  start="$(date +%s)"
  while true; do
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      return 0
    fi
    if (( $(date +%s) - start >= timeout_seconds )); then
      return 1
    fi
    sleep 1
  done
}

start_cloudflare_tunnel() {
  local local_url="$1"
  if ! command -v cloudflared >/dev/null 2>&1; then
    echo "error: cloudflared is not installed or not on PATH." >&2
    echo "Install it with: brew install cloudflared" >&2
    return 1
  fi

  local log_file
  log_file="${TMPDIR:-/tmp}/tastecode-cloudflared-${WEB_APP_PORT}.log"
  : >"$log_file"

  local max_attempts="${TASTECODE_WEB_TUNNEL_RETRIES:-3}"
  local attempt=1
  while (( attempt <= max_attempts )); do
    if (( attempt > 1 )); then
      echo "Retrying Cloudflare tunnel (${attempt}/${max_attempts}) ..."
      sleep 2
    fi

    cloudflared tunnel --url "$local_url" >>"$log_file" 2>&1 &
    CLOUDFLARED_PID=$!

    local start
    start="$(date +%s)"
    local public_url=""
    while true; do
      public_url="$(grep -Eo 'https://[a-zA-Z0-9.-]+\.trycloudflare\.com' "$log_file" | tail -1 || true)"
      if [[ -n "$public_url" ]]; then
        echo
        echo "Cloudflare tunnel ready:"
        echo "  Web URL: $public_url"
        echo "  Local:   $local_url"
        echo "  Log:     $log_file"
        echo
        echo "Important: remote browsers must also reach the runtime API:"
        echo "  API:     $API_BASE"
        echo "If that API URL is private/LAN-only, start a runtime API tunnel or use Tailscale"
        echo "and rerun with TASTECODE_API_BASE set to the reachable API URL."
        echo
        return 0
      fi
      if ! kill -0 "$CLOUDFLARED_PID" >/dev/null 2>&1; then
        echo "cloudflared exited before publishing a tunnel URL (attempt ${attempt}/${max_attempts})." >&2
        break
      fi
      if (( $(date +%s) - start >= 30 )); then
        echo "cloudflared did not publish a tunnel URL within 30s (attempt ${attempt}/${max_attempts})." >&2
        kill "$CLOUDFLARED_PID" >/dev/null 2>&1 || true
        break
      fi
      sleep 1
    done
    attempt=$((attempt + 1))
  done

  echo "error: failed to create Cloudflare tunnel after ${max_attempts} attempt(s)." >&2
  echo "cloudflared log: $log_file" >&2
  tail -80 "$log_file" >&2 || true
  return 1
}
cleanup() {
  if [[ -n "${CLOUDFLARED_PID:-}" ]] && kill -0 "$CLOUDFLARED_PID" >/dev/null 2>&1; then
    kill "$CLOUDFLARED_PID" >/dev/null 2>&1 || true
  fi
  if [[ -n "${FLUTTER_PID:-}" ]] && kill -0 "$FLUTTER_PID" >/dev/null 2>&1; then
    kill "$FLUTTER_PID" >/dev/null 2>&1 || true
  fi
}

cd "$APP_DIR"

# Make sure web support is enabled for this Flutter SDK. This is idempotent.
flutter config --enable-web >/dev/null

# Resolve dependencies if needed or if pubspec changed.
flutter pub get

echo "Starting TasteCode Flutter web app in release mode:"
echo "  app: http://${WEB_APP_HOST}:${WEB_APP_PORT}"
echo "  api: ${API_BASE}"
if [[ "$TUNNEL_MODE" == "cloudflare" || "$TUNNEL_MODE" == "1" || "$TUNNEL_MODE" == "true" ]]; then
  echo "  tunnel: cloudflare quick tunnel"
fi

flutter_cmd=(
  flutter run
  -d web-server
  --release
  --web-hostname "$WEB_APP_HOST"
  --web-port "$WEB_APP_PORT"
  --dart-define=TASTECODE_API_BASE="$API_BASE"
)
if [[ ${#FLUTTER_ARGS[@]} -gt 0 ]]; then
  flutter_cmd+=("${FLUTTER_ARGS[@]}")
fi

if [[ "$TUNNEL_MODE" == "cloudflare" || "$TUNNEL_MODE" == "1" || "$TUNNEL_MODE" == "true" ]]; then
  trap cleanup EXIT INT TERM
  "${flutter_cmd[@]}" &
  FLUTTER_PID=$!

  local_probe_host="$WEB_APP_HOST"
  if [[ "$local_probe_host" == "0.0.0.0" || "$local_probe_host" == "::" ]]; then
    local_probe_host="127.0.0.1"
  fi
  local_url="http://${local_probe_host}:${WEB_APP_PORT}"

  echo "Waiting for Flutter web server at $local_url ..."
  if ! wait_for_http "$local_url" 120; then
    echo "error: Flutter web server did not become ready." >&2
    exit 1
  fi

  start_cloudflare_tunnel "$local_url"
  wait "$FLUTTER_PID"
else
  # No tunnel: replace the shell with flutter so Ctrl-C behaves normally.
  exec "${flutter_cmd[@]}"
fi
