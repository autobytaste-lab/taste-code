#!/usr/bin/env bash
set -euo pipefail

# Start TasteCode Web with embedded Tailscale remote runtime access.
#
# Required:
#   export TASTECODE_TAILSCALE_AUTHKEY=tskey-auth-...
#
# Usage:
#   ./tailscale-web.sh [extra flutter args]
#
# Useful overrides:
#   TASTECODE_WEB_PORT=18765
#   TASTECODE_FLUTTER_WEB_PORT=18781
#   TASTECODE_TAILSCALE_HOSTNAME=tastecode-web
#   TASTECODE_TAILSCALE_STATE_DIR=.tastecode/tailscale/tastecode-web
#   TASTECODE_TAILSCALE_ALLOW_FUNNEL=true
#   TASTECODE_TAILSCALE_WEB_API_MODE=auto|tailnet|wifi|local
#   TASTECODE_TAILSCALE_WEB_REQUIRE_ONLINE=1

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GO_DIR="$SCRIPT_DIR/go"
BIN="$SCRIPT_DIR/.tastecode/tastecode-web"

RUNTIME_HOST="${TASTECODE_WEB_HOST:-0.0.0.0}"
RUNTIME_PORT="${TASTECODE_WEB_PORT:-18765}"
FLUTTER_HOST="${TASTECODE_FLUTTER_WEB_HOST:-0.0.0.0}"
FLUTTER_PORT="${TASTECODE_FLUTTER_WEB_PORT:-18781}"
TAILSCALE_WAIT_SECONDS="${TASTECODE_TAILSCALE_WAIT_SECONDS:-45}"
TAILSCALE_WEB_API_MODE="${TASTECODE_TAILSCALE_WEB_API_MODE:-auto}"

sanitize_name() {
  printf '%s' "$1" \
    | tr '[:upper:]' '[:lower:]' \
    | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//'
}

default_hostname="$(sanitize_name "$(hostname 2>/dev/null || echo runtime)")"
if [[ -z "$default_hostname" ]]; then
  default_hostname="runtime"
fi
TAILSCALE_HOSTNAME="${TASTECODE_TAILSCALE_HOSTNAME:-tastecode-${default_hostname}}"
TAILSCALE_STATE_DIR="${TASTECODE_TAILSCALE_STATE_DIR:-$SCRIPT_DIR/.tastecode/tailscale/$TAILSCALE_HOSTNAME}"

if [[ -z "${TASTECODE_TAILSCALE_AUTHKEY:-}" ]]; then
  echo "error: TASTECODE_TAILSCALE_AUTHKEY is required." >&2
  echo "Set it in your shell, then run: ./tailscale-web.sh" >&2
  exit 1
fi

for tool in go flutter curl; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: $tool is not installed or not on PATH." >&2
    exit 1
  fi
done

port_in_use() {
  local port="$1"
  if command -v lsof >/dev/null 2>&1; then
    lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1
  else
    return 1
  fi
}

if port_in_use "$RUNTIME_PORT"; then
  echo "error: runtime port $RUNTIME_PORT is already in use." >&2
  echo "Stop the existing process or set TASTECODE_WEB_PORT to another port." >&2
  exit 1
fi

if port_in_use "$FLUTTER_PORT"; then
  echo "error: Flutter web port $FLUTTER_PORT is already in use." >&2
  echo "Stop the existing process or set TASTECODE_FLUTTER_WEB_PORT to another port." >&2
  exit 1
fi

probe_host="$RUNTIME_HOST"
if [[ "$probe_host" == "0.0.0.0" || "$probe_host" == "::" ]]; then
  probe_host="127.0.0.1"
fi
LOCAL_API_BASE="http://${probe_host}:${RUNTIME_PORT}"

wifi_host="${TASTECODE_WIFI_HOST:-}"
if [[ -z "$wifi_host" ]]; then
  wifi_host="$(ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null || true)"
fi
if [[ -n "$wifi_host" ]]; then
  WIFI_API_BASE="http://${wifi_host}:${RUNTIME_PORT}"
else
  WIFI_API_BASE="$LOCAL_API_BASE"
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

json_string_field() {
  local json="$1"
  local field="$2"
  printf '%s' "$json" | sed -n "s/.*\"$field\":\"\\([^\"]*\\)\".*/\\1/p"
}

truthy() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on|enabled) return 0 ;;
    *) return 1 ;;
  esac
}

mkdir -p "$SCRIPT_DIR/.tastecode"
echo "Building TasteCode runtime binary ..."
(cd "$GO_DIR" && go build -o "$BIN" ./cmd/tastecode)

runtime_log="${TMPDIR:-/tmp}/tastecode-tailscale-runtime-${RUNTIME_PORT}.log"
: >"$runtime_log"

cleanup() {
  if [[ -n "${RUNTIME_PID:-}" ]] && kill -0 "$RUNTIME_PID" >/dev/null 2>&1; then
    kill "$RUNTIME_PID" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

echo "Starting TasteCode runtime with embedded Tailscale:"
echo "  local api:  $LOCAL_API_BASE"
echo "  wifi api:   $WIFI_API_BASE"
echo "  hostname:   $TAILSCALE_HOSTNAME"
echo "  state dir:  $TAILSCALE_STATE_DIR"
echo "  log:        $runtime_log"

(
  export TASTECODE_TAILSCALE_ENABLED=true
  export TASTECODE_TAILSCALE_HOSTNAME="$TAILSCALE_HOSTNAME"
  export TASTECODE_TAILSCALE_STATE_DIR="$TAILSCALE_STATE_DIR"
  export TASTECODE_TAILSCALE_AUTHKEY
  export TASTECODE_TAILSCALE_ALLOW_FUNNEL="${TASTECODE_TAILSCALE_ALLOW_FUNNEL:-false}"
  exec "$BIN" web --host "$RUNTIME_HOST" --port "$RUNTIME_PORT" --no-tunnel
) >>"$runtime_log" 2>&1 &
RUNTIME_PID=$!

if ! wait_for_http "$LOCAL_API_BASE/api/health" 60; then
  echo "error: runtime API did not become healthy." >&2
  tail -80 "$runtime_log" >&2 || true
  exit 1
fi

tailnet_state=""
tailnet_remote_url=""
tailnet_auth_url=""
start="$(date +%s)"
while true; do
  status_json="$(curl -fsS --max-time 3 "$LOCAL_API_BASE/api/tailscale/status" 2>/dev/null || true)"
  tailnet_state="$(json_string_field "$status_json" state)"
  tailnet_remote_url="$(json_string_field "$status_json" remoteUrl)"
  tailnet_auth_url="$(json_string_field "$status_json" authUrl)"
  if [[ "$tailnet_state" == "online" && -n "$tailnet_remote_url" ]]; then
    break
  fi
  if (( $(date +%s) - start >= TAILSCALE_WAIT_SECONDS )); then
    break
  fi
  sleep 2
done

case "$TAILSCALE_WEB_API_MODE" in
  tailnet)
    if [[ "$tailnet_state" != "online" || -z "$tailnet_remote_url" ]]; then
      echo "error: Tailscale runtime did not become online." >&2
      [[ -n "$tailnet_auth_url" ]] && echo "Open Tailscale auth URL: $tailnet_auth_url" >&2
      tail -80 "$runtime_log" >&2 || true
      exit 1
    fi
    API_BASE="$tailnet_remote_url"
    ;;
  wifi)
    API_BASE="$WIFI_API_BASE"
    ;;
  local)
    API_BASE="$LOCAL_API_BASE"
    ;;
  auto|"")
    if [[ "$tailnet_state" == "online" && -n "$tailnet_remote_url" ]]; then
      API_BASE="$tailnet_remote_url"
    else
      API_BASE="$WIFI_API_BASE"
    fi
    ;;
  *)
    echo "error: unsupported TASTECODE_TAILSCALE_WEB_API_MODE=$TAILSCALE_WEB_API_MODE" >&2
    exit 1
    ;;
esac

if [[ "$tailnet_state" != "online" ]]; then
  echo "Tailscale is not online yet: ${tailnet_state:-unknown}"
  [[ -n "$tailnet_auth_url" ]] && echo "  auth URL: $tailnet_auth_url"
  if truthy "${TASTECODE_TAILSCALE_WEB_REQUIRE_ONLINE:-}"; then
    exit 1
  fi
else
  echo "Tailscale runtime API: $tailnet_remote_url"
fi

echo "Starting Flutter web UI:"
echo "  web: http://${FLUTTER_HOST}:${FLUTTER_PORT}"
echo "  api: $API_BASE"

TASTECODE_WEB_HOST="$probe_host" \
TASTECODE_WEB_PORT="$RUNTIME_PORT" \
TASTECODE_FLUTTER_WEB_HOST="$FLUTTER_HOST" \
TASTECODE_FLUTTER_WEB_PORT="$FLUTTER_PORT" \
TASTECODE_API_BASE="$API_BASE" \
exec "$SCRIPT_DIR/web.sh" --no-tunnel --api-base "$API_BASE" "$@"
