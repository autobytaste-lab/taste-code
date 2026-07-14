#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode API server and Flutter Web UI with Cloudflare domain-published tunnels.
#
# This script:
#   1. Builds and starts the Go runtime API on port 8765 (backend.autobytaste.uk)
#   2. Builds and serves the Flutter web app on port 8780 (code.autobytaste.uk)
#   3. Starts cloudflared with domain-published tunnels for both domains
#
# Usage:
#   ./web.sh [--tunnel|--no-tunnel] [extra flutter run args]
#
# Examples:
#   ./web.sh              # Start API + Web UI with Cloudflare tunnels (default)
#   ./web.sh --no-tunnel  # Start API + Web UI locally only
#   ./web.sh --tunnel     # Explicitly enable Cloudflare tunnels
#
# Prerequisites:
#   - cloudflared installed: brew install cloudflared
#   - Flutter SDK on PATH
#   - Go compiler on PATH (for building the API server)
#   - Cloudflare tunnel configured for domains:
#       backend.autobytaste.uk → localhost:8765 (Go API)
#       code.autobytaste.uk    → localhost:8780 (Flutter Web UI)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/tastecode-env.sh
source "$SCRIPT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$SCRIPT_DIR"
ROOT_DIR="$TASTECODE_SOURCE_DIR"
APP_DIR="$TASTECODE_FLUTTER_APP_DIR"
RUNTIME_DIR="$TASTECODE_RUNTIME_DIR"
RUNTIME_BIN="${TASTECODE_RUNTIME_BIN:-$TASTECODE_STATE_DIR/tastecode-web}"

# Mirror the runtime environment before deriving web/admin settings so the
# printed local credentials match what the Go API process actually accepts.
load_env_file "$RUNTIME_DIR/.env"

# --- Configuration ---
# Bind to 127.0.0.1 by default (tunnel-accessible, LAN-blocked).
# Override with TASTECODE_WEB_HOST=0.0.0.0 for full LAN access.
API_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
API_PORT="${TASTECODE_WEB_PORT:-8765}"
WEB_APP_HOST="${TASTECODE_FLUTTER_WEB_HOST:-127.0.0.1}"
WEB_APP_PORT="${TASTECODE_FLUTTER_WEB_PORT:-8780}"
API_BASE="${TASTECODE_API_BASE:-}"

# Admin password auth (required for public/tunnel access).
# The password is generated and stored in $TASTECODE_CONFIG_DIR/admin-password
# if it doesn't already exist. Use `cat $TASTECODE_CONFIG_DIR/admin-password`
# to retrieve the current password after each restart.
mkdir -p "$TASTECODE_CONFIG_DIR"
if [[ -z "${TASTECODE_ADMIN_PASSWORD:-}" ]]; then
  if [[ ! -f "$TASTECODE_CONFIG_DIR/admin-password" ]]; then
    openssl rand -base64 24 > "$TASTECODE_CONFIG_DIR/admin-password"
  fi
  export TASTECODE_ADMIN_PASSWORD="$(cat "$TASTECODE_CONFIG_DIR/admin-password")"
fi
export TASTECODE_ADMIN_USER="${TASTECODE_ADMIN_USER:-admin}"
echo "Admin login: TASTECODE_ADMIN_USER=$TASTECODE_ADMIN_USER, TASTECODE_ADMIN_PASSWORD=$TASTECODE_ADMIN_PASSWORD"

# Shared secret header for tunnel-level authentication.
# All /api/ requests must include: X-TasteCode-Secret: <value>
# (except /api/health, /api/pairing*, /api/auth/*)
export TASTECODE_SHARED_SECRET=""

# Cloudflare Access service token authentication.
# When Cloudflare Access is configured on a domain (e.g. code.autobytaste.uk),
# requests through the Access proxy include CF-Access-Client-Id and
# CF-Access-Client-Secret headers. The server validates these against the
# configured values to authenticate service-to-service requests.
export TASTECODE_CF_ACCESS_CLIENT_ID="${TASTECODE_CF_ACCESS_CLIENT_ID:-}"
export TASTECODE_CF_ACCESS_CLIENT_SECRET="${TASTECODE_CF_ACCESS_CLIENT_SECRET:-}"

# Domain-published tunnel configuration
BACKEND_DOMAIN="backend.autobytaste.uk"
WEBUI_DOMAIN="code.autobytaste.uk"
CLOUDFLARED_CONFIG="${TASTECODE_CLOUDFLARED_CONFIG:-$TASTECODE_CONFIG_DIR/cloudflared-tastecode.yml}"
CLOUDFLARED_LOG="${TASTECODE_CLOUDFLARED_LOG:-$TASTECODE_STATE_DIR/cloudflared.log}"

USER_HOME_DIR="$(platform_home_dir)"
CLOUDFLARED_CREDENTIALS_FILE="${TASTECODE_CLOUDFLARED_CREDENTIALS_FILE:-$USER_HOME_DIR/.cloudflared/0544b173-a247-4d2a-a431-a65a0c5bd95b.json}"

# Tunnel mode: auto, on, or off
TUNNEL_MODE="${TASTECODE_WEB_TUNNEL:-auto}"
PUBLIC_MODE="${TASTECODE_WEB_PUBLIC:-}"
FLUTTER_ARGS=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --public)
      PUBLIC_MODE="1"
      TUNNEL_MODE="on"
      shift
      ;;
    --tunnel|--remote|--cloudflare-tunnel)
      TUNNEL_MODE="on"
      shift
      ;;
    --no-tunnel|--local-only)
      TUNNEL_MODE="off"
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
      sed -n '4,30p' "$0" | sed -E 's/^# ?//'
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
  TUNNEL_MODE="on"
fi

# Normalize tunnel mode
tunnel_mode_normalized="$(printf '%s' "$TUNNEL_MODE" | tr '[:upper:]' '[:lower:]')"
case "$tunnel_mode_normalized" in
  auto|on|off) TUNNEL_MODE="$tunnel_mode_normalized" ;;
  1|true|yes|enabled) TUNNEL_MODE="on" ;;
  0|false|no|disabled) TUNNEL_MODE="off" ;;
  *)
    echo "error: invalid TUNNEL_MODE '$TUNNEL_MODE' (expected auto, on, or off)" >&2
    exit 1
    ;;
esac

# --- Helper functions ---

wait_for_http() {
  local url="$1"
  local timeout_seconds="${2:-60}"
  local start
  start="$(date +%s)"
  while true; do
    if curl -fsS --max-time 2 "$url" > /dev/null 2>&1; then
      return 0
    fi
    if (( $(date +%s) - start >= timeout_seconds )); then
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

runtime_needs_build() {
  if [[ ! -f "$RUNTIME_BIN" ]]; then
    return 0
  fi
  if [[ "$RUNTIME_DIR/go.mod" -nt "$RUNTIME_BIN" ]] || [[ "$RUNTIME_DIR/go.sum" -nt "$RUNTIME_BIN" ]]; then
    return 0
  fi
  [[ -n "$(find "$RUNTIME_DIR/cmd" "$RUNTIME_DIR/internal" "$RUNTIME_DIR/plugins" -type f -name '*.go' -newer "$RUNTIME_BIN" -print -quit)" ]]
}

# --- Cleanup ---

API_PID=""
FLUTTER_STATIC_PID=""
CLOUDFLARED_PID=""

cleanup() {
  echo "Shutting down..."
  
  if [[ -n "$CLOUDFLARED_PID" ]] && kill -0 "$CLOUDFLARED_PID" > /dev/null 2>&1; then
    echo "Stopping cloudflared (PID: $CLOUDFLARED_PID)..."
    kill "$CLOUDFLARED_PID" > /dev/null 2>&1 || true
    wait "$CLOUDFLARED_PID" > /dev/null 2>&1 || true
  fi
  
  if [[ -n "$FLUTTER_STATIC_PID" ]] && kill -0 "$FLUTTER_STATIC_PID" > /dev/null 2>&1; then
    echo "Stopping Flutter web server (PID: $FLUTTER_STATIC_PID)..."
    kill "$FLUTTER_STATIC_PID" > /dev/null 2>&1 || true
    wait "$FLUTTER_STATIC_PID" > /dev/null 2>&1 || true
  fi
  
  if [[ -n "$API_PID" ]] && kill -0 "$API_PID" > /dev/null 2>&1; then
    echo "Stopping API server (PID: $API_PID)..."
    kill "$API_PID" > /dev/null 2>&1 || true
    wait "$API_PID" > /dev/null 2>&1 || true
  fi
  
  echo "All services stopped."
}

trap cleanup EXIT INT TERM

# --- Validation ---

if [[ ! -d "$APP_DIR" ]]; then
  echo "error: Flutter app directory not found: $APP_DIR" >&2
  exit 1
fi

if ! command -v flutter > /dev/null 2>&1; then
  echo "error: flutter is not installed or not on PATH." >&2
  echo "Install Flutter, then run: flutter doctor" >&2
  exit 1
fi

# --- Cleanup any existing tastecode processes ---

# Kill any existing tastecode processes that hold the Badger session lock.
# The session database (Badger) uses an exclusive file lock, so only one
# tastecode process can access it at a time.
EXISTING_PIDS=$(ps -eo pid,comm | awk '/tastecode$/ {print $1}' 2>/dev/null || true)
if [[ -n "$EXISTING_PIDS" ]]; then
  echo "Found existing tastecode process(es): $EXISTING_PIDS"
  for pid in $EXISTING_PIDS; do
    if [[ "$pid" != "$$" ]] && [[ "$pid" != "$PPID" ]]; then
      echo "Stopping tastecode process PID $pid..."
      kill "$pid" 2>/dev/null || true
    fi
  done
  # Wait for processes to exit and release the Badger lock
  sleep 2
  # Force kill any stragglers
  for pid in $EXISTING_PIDS; do
    if kill -0 "$pid" 2>/dev/null; then
      echo "Force stopping tastecode process PID $pid..."
      kill -9 "$pid" 2>/dev/null || true
    fi
  done
  sleep 1
fi

# --- Build and start API server ---

echo "=== Starting TasteCode API Server ==="
echo "  Host: ${API_HOST}"
echo "  Port: ${API_PORT}"

mkdir -p "$TASTECODE_STATE_DIR"

# Build the Go runtime when source files are newer than the cached binary.
if runtime_needs_build; then
  echo "Building TasteCode runtime..."
  (
    cd "$RUNTIME_DIR"
    go build -o "$RUNTIME_BIN" ./cmd/tastecode
  )
fi

# Start the API server in background
echo "Starting API server on ${API_HOST}:${API_PORT}..."
(
  cd "$ROOT_DIR"
  exec "$RUNTIME_BIN" web \
    --host "$API_HOST" \
    --port "$API_PORT" \
    --no-tunnel
) > "$TASTECODE_STATE_DIR/api-server.log" 2>&1 &
API_PID=$!

# Wait for API server to be ready
echo "Waiting for API server to start..."
api_ready=0
for _ in {1..60}; do
  if ! kill -0 "$API_PID" > /dev/null 2>&1; then
    echo "error: API server exited early. Log: $TASTECODE_STATE_DIR/api-server.log" >&2
    tail -50 "$TASTECODE_STATE_DIR/api-server.log" >&2 || true
    exit 1
  fi
  if port_open "127.0.0.1" "$API_PORT"; then
    api_ready=1
    break
  fi
  sleep 0.5
done

if [[ "$api_ready" != "1" ]]; then
  echo "error: timed out waiting for API server at http://127.0.0.1:${API_PORT}" >&2
  tail -50 "$TASTECODE_STATE_DIR/api-server.log" >&2 || true
  exit 1
fi

# Verify health endpoint
if command -v curl > /dev/null 2>&1; then
  if ! curl -fsS "http://127.0.0.1:${API_PORT}/api/health" > /dev/null 2>&1; then
    echo "warning: API server is listening but health check failed" >&2
  else
    echo "API server is ready at http://127.0.0.1:${API_PORT}"
  fi
fi

# --- Build and serve Flutter Web UI ---

echo ""
echo "=== Building TasteCode Flutter Web UI ==="

cd "$APP_DIR"

# Make sure web support is enabled
flutter config --enable-web > /dev/null 2>&1 || true

# Get dependencies
flutter pub get

# Build for production
echo "Building Flutter web release..."
if [[ -n "$API_BASE" ]]; then
  _api_base="$API_BASE"
elif [[ "$TUNNEL_MODE" != "off" ]]; then
  _api_base="https://${BACKEND_DOMAIN}"
else
  _api_base="http://127.0.0.1:${API_PORT}"
fi
build_cmd=(
  flutter build web
  --release
  --dart-define=TASTECODE_API_BASE="$_api_base"
)
if [[ ${#FLUTTER_ARGS[@]} -gt 0 ]]; then
  build_cmd+=("${FLUTTER_ARGS[@]}")
fi

"${build_cmd[@]}"

echo "Flutter web app built successfully."

# Start static file server for the Flutter web UI
echo ""
echo "=== Starting Flutter Web UI ==="
echo "  Host: ${WEB_APP_HOST}"
echo "  Port: ${WEB_APP_PORT}"

# Use hardened cache-busting server to prevent stale UI and block dotfiles/internal paths
CACHE_BUST_SERVER="$ROOT_DIR/scripts/cache-bust-server.py"
python3 "$CACHE_BUST_SERVER" "$WEB_APP_HOST" "$WEB_APP_PORT" "$APP_DIR/build/web" \
  > "$TASTECODE_STATE_DIR/flutter-web.log" 2>&1 &
FLUTTER_STATIC_PID=$!

# Wait for Flutter web server to be ready
echo "Waiting for Flutter web server to start..."
flutter_ready=0
for _ in {1..30}; do
  if ! kill -0 "$FLUTTER_STATIC_PID" > /dev/null 2>&1; then
    echo "error: Flutter web server exited early. Log: $TASTECODE_STATE_DIR/flutter-web.log" >&2
    tail -50 "$TASTECODE_STATE_DIR/flutter-web.log" >&2 || true
    exit 1
  fi
  if port_open "127.0.0.1" "$WEB_APP_PORT"; then
    flutter_ready=1
    break
  fi
  sleep 0.5
done

if [[ "$flutter_ready" != "1" ]]; then
  echo "error: timed out waiting for Flutter web server at http://127.0.0.1:${WEB_APP_PORT}" >&2
  tail -50 "$TASTECODE_STATE_DIR/flutter-web.log" >&2 || true
  exit 1
fi

echo "Flutter web UI is ready at http://127.0.0.1:${WEB_APP_PORT}"

# --- Configure and start Cloudflare tunnels ---

if [[ "$TUNNEL_MODE" == "off" ]]; then
  echo ""
  echo "=== Local Mode (no Cloudflare tunnels) ==="
  echo ""
  echo "Services running:"
  echo "  API Server: http://127.0.0.1:${API_PORT}"
  echo "  Web UI:     http://127.0.0.1:${WEB_APP_PORT}"
  echo ""
  echo "To access from other devices on your LAN, use your machine's IP address."
  echo "Press Ctrl+C to stop all services."
  
  # Monitor both local services; cleanup is handled by the global trap.
  while kill -0 "$API_PID" > /dev/null 2>&1 &&
    kill -0 "$FLUTTER_STATIC_PID" > /dev/null 2>&1; do
    sleep 1
  done
else
  # Domain-published tunnel mode
  if ! command -v cloudflared > /dev/null 2>&1; then
    echo "error: cloudflared is not installed or not on PATH." >&2
    echo "Install it with: brew install cloudflared" >&2
    exit 1
  fi

  echo ""
  echo "=== Configuring Cloudflare Domain-Published Tunnels ==="
  
  # Update the cloudflared configuration file for domain-published tunnels
  cat > "$CLOUDFLARED_CONFIG" <<EOF
tunnel: 0544b173-a247-4d2a-a431-a65a0c5bd95b
credentials-file: ${CLOUDFLARED_CREDENTIALS_FILE}

ingress:
  # Backend API - routes to Go runtime on port 8765
  - hostname: ${BACKEND_DOMAIN}
    service: http://127.0.0.1:${API_PORT}
    originRequest:
      connectTimeout: 10s
      tlsTimeout: 10s
      tcpKeepAlive: 30s
      noHappyEyeballs: true
      httpHostHeader: ${BACKEND_DOMAIN}

  # Web UI - routes to Flutter web app on port 8780
  - hostname: ${WEBUI_DOMAIN}
    service: http://127.0.0.1:${WEB_APP_PORT}
    originRequest:
      connectTimeout: 10s
      tlsTimeout: 10s
      tcpKeepAlive: 30s
      noHappyEyeballs: true
      httpHostHeader: ${WEBUI_DOMAIN}

  # Default rule - return 404 for unmatched routes
  - service: http_status:404
EOF

  echo "Cloudflare tunnel config written to: $CLOUDFLARED_CONFIG"
  
  # Verify credentials file exists
  CREDENTIALS_FILE="$CLOUDFLARED_CREDENTIALS_FILE"
  if [[ ! -f "$CREDENTIALS_FILE" ]]; then
    echo "error: Cloudflare tunnel credentials not found at $CREDENTIALS_FILE" >&2
    echo "Run 'cloudflared tunnel login' to authenticate and create the credentials file." >&2
    exit 1
  fi

  # Start cloudflared with domain-published tunnels
  echo ""
  echo "Starting Cloudflare tunnel..."
  
  : > "$CLOUDFLARED_LOG"
  
  cloudflared tunnel --config "$CLOUDFLARED_CONFIG" run \
    >> "$CLOUDFLARED_LOG" 2>&1 &
  CLOUDFLARED_PID=$!

  # Wait for tunnels to be ready
  echo "Waiting for Cloudflare tunnels to become active..."
  tunnel_ready=0
  max_attempts=90
  
  for ((i=1; i<=max_attempts; i++)); do
    if ! kill -0 "$CLOUDFLARED_PID" > /dev/null 2>&1; then
      echo "error: cloudflared exited early. Log: $CLOUDFLARED_LOG" >&2
      tail -50 "$CLOUDFLARED_LOG" >&2 || true
      exit 1
    fi
    
    # Check if both domains are resolving through Cloudflare
    backend_ok=0
    webui_ok=0
    
    # Try to reach each domain (Cloudflare will respond even before origin is ready)
    if curl -fsS --max-time 3 "https://${BACKEND_DOMAIN}/api/health" > /dev/null 2>&1; then
      backend_ok=1
    fi
    
    if curl -fsS --max-time 3 "https://${WEBUI_DOMAIN}" > /dev/null 2>&1; then
      webui_ok=1
    fi
    
    if [[ "$backend_ok" == "1" ]] && [[ "$webui_ok" == "1" ]]; then
      tunnel_ready=1
      break
    fi
    
    # Also check logs for successful connections
    if grep -q "connected" "$CLOUDFLARED_LOG" 2>/dev/null; then
      echo "Cloudflare tunnel connected (waiting for HTTP readiness)..."
    fi
    
    sleep 1
  done
  
  if [[ "$tunnel_ready" != "1" ]]; then
    echo "warning: tunnels may not be fully ready yet. Check logs at $CLOUDFLARED_LOG" >&2
    tail -30 "$CLOUDFLARED_LOG" >&2 || true
  fi

  # --- Summary ---
  echo ""
  echo "=========================================="
  echo "  TasteCode is running with Cloudflare tunnels!"
  echo "=========================================="
  echo ""
  echo "  Backend API: https://${BACKEND_DOMAIN}"
  echo "  Web UI:      https://${WEBUI_DOMAIN}"
  echo ""
  echo "  Local API:   http://127.0.0.1:${API_PORT}"
  echo "  Local Web:   http://127.0.0.1:${WEB_APP_PORT}"
  echo ""
  echo "  Config:      $CLOUDFLARED_CONFIG"
  echo "  Cloudflare log: $CLOUDFLARED_LOG"
  echo ""
  echo "Press Ctrl+C to stop all services."
  echo "=========================================="

  trap cleanup INT TERM
  
  # Monitor until user interrupts or a required process exits.
  while kill -0 "$API_PID" > /dev/null 2>&1 \
    && kill -0 "$FLUTTER_STATIC_PID" > /dev/null 2>&1 \
    && kill -0 "$CLOUDFLARED_PID" > /dev/null 2>&1; do
    sleep 1
  done
fi
