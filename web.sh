#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter client as a release web app.
#
# Usage:
#   ./web.sh [--public|--tunnel|--remote|--no-tunnel] [extra flutter run args]
#
# Examples:
#   ./web.sh
#   ./web.sh --public
#   ./web.sh --tunnel
#   ./web.sh --public --api-base https://runtime.example.trycloudflare.com
#   TASTECODE_API_BASE=https://runtime.example.trycloudflare.com ./web.sh --public
#   TASTECODE_FLUTTER_WEB_HOST=127.0.0.1 TASTECODE_FLUTTER_WEB_PORT=8780 ./web.sh
#
# Remote access notes:
#   --public/--tunnel/--remote starts a Cloudflare quick tunnel for the Flutter web app.
#   Install cloudflared first if needed: brew install cloudflared
#
#   The browser still calls the TasteCode runtime API from TASTECODE_API_BASE.
#   For off-LAN access, set TASTECODE_API_BASE to a reachable runtime URL
#   (for example a Tailscale URL or another tunnel to the runtime API). You can
#   also pass --api-base URL.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$SCRIPT_DIR/clients/flutter/tastecode_ui"

# Runtime API that the Flutter app talks to. These mirror client.sh defaults.
API_HOST="${TASTECODE_WEB_HOST:-192.168.100.214}"
API_PORT="${TASTECODE_WEB_PORT:-8765}"
DEFAULT_API_BASE="http://${API_HOST}:${API_PORT}"
# When building for a Cloudflare-tunneled deployment, default to the backend domain.
if truthy "${TASTECODE_WEB_TUNNEL:-}" || truthy "${TASTECODE_WEB_PUBLIC:-}" || truthy "${TASTECODE_USE_BACKEND_DOMAIN:-}"; then
  DEFAULT_API_BASE="https://backend.autobytaste.uk"
fi
API_BASE="${TASTECODE_API_BASE:-${DEFAULT_API_BASE}}"

# HTTP address for serving the Flutter web app itself.
WEB_APP_HOST="${TASTECODE_FLUTTER_WEB_HOST:-0.0.0.0}"
WEB_APP_PORT="${TASTECODE_FLUTTER_WEB_PORT:-8780}"
CLOUDFLARED_PROTOCOL="${TASTECODE_CLOUDFLARED_PROTOCOL:-http2}"

TUNNEL_MODE="${TASTECODE_WEB_TUNNEL:-}"
PUBLIC_MODE="${TASTECODE_WEB_PUBLIC:-}"
FLUTTER_ARGS=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --public)
      PUBLIC_MODE="1"
      TUNNEL_MODE="cloudflare"
      shift
      ;;
    --tunnel|--remote|--cloudflare-tunnel)
      TUNNEL_MODE="cloudflare"
      shift
      ;;
    --no-tunnel|--local-only)
      TUNNEL_MODE=""
      shift
      ;;
    --api-base)
      if [[ $# -lt 2 ]]; then
        echo "error: --api-base requires a URL" >&2
        exit 1
      fi
      API_BASE="$2"
      shift 2
      ;;
    --api-base=*)
      API_BASE="${1#--api-base=}"
      shift
      ;;
    --help|-h)
      sed -n '4,25p' "$0" | sed -E 's/^# ?//'
      exit 0
      ;;
    *)
      FLUTTER_ARGS+=("$1")
      shift
      ;;
  esac
done

truthy() {
  case "$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on|enabled) return 0 ;;
    *) return 1 ;;
  esac
}

if truthy "$PUBLIC_MODE"; then
  TUNNEL_MODE="cloudflare"
fi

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

    cloudflared tunnel --protocol "$CLOUDFLARED_PROTOCOL" --url "$local_url" >>"$log_file" 2>&1 &
    CLOUDFLARED_PID=$!

    local start
    start="$(date +%s)"
    local public_url=""
    while true; do
      public_url="$(grep -Eo 'https://[a-zA-Z0-9.-]+\.trycloudflare\.com' "$log_file" | tail -1 || true)"
      if [[ -n "$public_url" ]]; then
        # Cloudflare sometimes prints a quick-tunnel URL before that hostname is
        # actually routed to this connector. Verify the public URL before
        # showing it as ready; otherwise users see an empty/404 page.
        local verify_start
        verify_start="$(date +%s)"
        local verify_status
        while true; do
          verify_status="$(curl -L -sS -o /tmp/tastecode-tunnel-verify.out -w '%{http_code}' --max-time 8 "$public_url/flutter_bootstrap.js" 2>/dev/null || true)"
          if [[ "$verify_status" == "200" ]]; then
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
            echo "cloudflared exited before $public_url served app assets (last HTTP ${verify_status:-none})." >&2
            break
          fi
          if (( $(date +%s) - verify_start >= 45 )); then
            echo "Cloudflare printed $public_url but it did not serve app assets within 45s (last HTTP ${verify_status:-none}); retrying ..." >&2
            break
          fi
          sleep 2
        done
        kill "$CLOUDFLARED_PID" >/dev/null 2>&1 || true
        break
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
  if [[ -n "${STATIC_SERVER_PID:-}" ]] && kill -0 "$STATIC_SERVER_PID" >/dev/null 2>&1; then
    kill "$STATIC_SERVER_PID" >/dev/null 2>&1 || true
  fi
}

cd "$APP_DIR"

# Make sure web support is enabled for this Flutter SDK. This is idempotent.
flutter config --enable-web >/dev/null

# Resolve dependencies if needed or if pubspec changed.
flutter pub get

web_app_display_host="$WEB_APP_HOST"
if [[ "$web_app_display_host" == "0.0.0.0" || "$web_app_display_host" == "::" || "$web_app_display_host" == "[::]" ]]; then
  web_app_display_host="127.0.0.1"
fi

echo "Starting TasteCode Flutter web app in release mode:"
echo "  app: http://${web_app_display_host}:${WEB_APP_PORT}"
echo "  bind: ${WEB_APP_HOST}:${WEB_APP_PORT}"
echo "  api: ${API_BASE}"
if [[ "$TUNNEL_MODE" == "cloudflare" || "$TUNNEL_MODE" == "1" || "$TUNNEL_MODE" == "true" ]]; then
  echo "  tunnel: cloudflare quick tunnel"
  echo "  mode: public web app"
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
  if ! command -v python3 >/dev/null 2>&1; then
    echo "error: python3 is required to serve the built web app in tunnel mode." >&2
    exit 1
  fi

  echo "Building Flutter web release for tunnel mode ..."
  build_cmd=(
    flutter build web
    --release
    --dart-define=TASTECODE_API_BASE="$API_BASE"
  )
  if [[ ${#FLUTTER_ARGS[@]} -gt 0 ]]; then
    build_cmd+=("${FLUTTER_ARGS[@]}")
  fi
  "${build_cmd[@]}"

  static_bind_host="$WEB_APP_HOST"
  static_probe_host="$WEB_APP_HOST"
  if [[ "$static_probe_host" == "0.0.0.0" || "$static_probe_host" == "::" ]]; then
    static_probe_host="127.0.0.1"
  fi
  local_url="http://${static_probe_host}:${WEB_APP_PORT}"

  python3 -m http.server "$WEB_APP_PORT" --bind "$static_bind_host" --directory "$APP_DIR/build/web" >/tmp/tastecode-web-static-${WEB_APP_PORT}.log 2>&1 &
  STATIC_SERVER_PID=$!

  echo "Waiting for static Flutter web server at $local_url ..."
  if ! wait_for_http "$local_url" 60; then
    echo "error: static Flutter web server did not become ready." >&2
    echo "log: /tmp/tastecode-web-static-${WEB_APP_PORT}.log" >&2
    exit 1
  fi

  start_cloudflare_tunnel "$local_url"
  wait "$STATIC_SERVER_PID"
else
  # No tunnel: replace the shell with flutter so Ctrl-C behaves normally.
  exec "${flutter_cmd[@]}"
fi
