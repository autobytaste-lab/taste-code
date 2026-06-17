#!/usr/bin/env bash
# ==============================================================================
# dev.sh — Unified development script for pronunciation-mcp
# ==============================================================================
# Single entry point for developing, running, and managing the plugin from
# source code. Configuration is read from config.json (plugin root); env vars
# override config.json at runtime.
#
# Usage:
#   ./dev.sh              # Full start: setup (if needed) + API + proxy + UI
#   ./dev.sh setup        # Set up venv, models, UI deps, build Go binary
#   ./dev.sh api          # Start only the Python FastAPI
#   ./dev.sh proxy        # Start only the Go HTTP proxy
#   ./dev.sh flash        # Start the DFlash MLX model server (llm backend)
#   ./dev.sh flash stop   # Stop the DFlash MLX model server
#   ./dev.sh flash status # Check DFlash server status
#   ./dev.sh ui           # Start only the Vite dev server (needs: ./dev.sh api)
#   ./dev.sh stop         # Kill all running pronunciation services
#   ./dev.sh status       # Check which services are running
#
# Environment overrides:
#   CLOUDFLARE_TOKEN=xxxx ./dev.sh    # with Cloudflare tunnel
#   NO_TUNNEL=1 ./dev.sh              # skip tunnel
#   NO_UI=1 ./dev.sh                  # skip UI build check
#   NO_SETUP=1 ./dev.sh               # skip setup checks
# ==============================================================================
set -euo pipefail

# ---- Constants --------------------------------------------------------------
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$SCRIPT_DIR"
PY_DIR="$PLUGIN_DIR/python"
VENV_DIR="${PRONUNCIATION_VENV_DIR:-$PY_DIR/.venv}"
CONFIG_FILE="$PLUGIN_DIR/config.json"

# ---- Helpers ----------------------------------------------------------------
fail() { echo "error: $*" >&2; exit 1; }
warn() { echo "warning: $*" >&2; }
info() { echo "==> $*"; }

json_get() {
  local path="$1"
  local fallback="${2:-}"
  [[ -f "$CONFIG_FILE" ]] || { echo "$fallback"; return; }
  python3 -c "
import json, sys
try:
    cfg = json.load(open('$CONFIG_FILE'))
except Exception:
    sys.exit(0)
parts = '$path'.split('.')
val = cfg
for p in parts:
    if isinstance(val, dict):
        val = val.get(p)
    else:
        val = None
        break
if val is None or val == '':
    sys.exit(0)
if isinstance(val, bool):
    print('1' if val else '0')
elif isinstance(val, (int, float)):
    print(int(val))
else:
    print(str(val))
" 2>/dev/null || echo "$fallback"
}

# ---- Load config ------------------------------------------------------------
API_HOST="${PRONUNCIATION_API_HOST:-$(json_get 'api.host' '127.0.0.1')}"
API_PORT="${PRONUNCIATION_API_PORT:-$(json_get 'api.port' '18765')}"
HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-$(json_get 'http.host' '127.0.0.1')}"
HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-$(json_get 'http.port' '18766')}"
HEALTH_URL="http://$API_HOST:$API_PORT/health"

# Auth
AUTH_USER="${PRONUNCIATION_AUTH_USERNAME:-$(json_get 'auth.username' '')}"
AUTH_PASS_SHA256="${PRONUNCIATION_AUTH_PASSWORD_SHA256:-$(json_get 'auth.password_sha256' '')}"
AUTH_GENERATED=0

auto_auth() {
  # Check if Cloudflare Zero Trust mode is configured
  local cf_mode
  cf_mode="$(json_get 'auth.mode' '')"
  local cf_enabled
  cf_enabled="$(json_get 'auth.cloudflare.enabled' 'false')"
  local cf_domain
  cf_domain="$(json_get 'auth.cloudflare.access_auth_domain' '')"

  # In Cloudflare or hybrid mode, don't auto-generate credentials
  if [[ "$cf_mode" == "cloudflare" ]] || [[ "$cf_mode" == "hybrid" ]]; then
    export PRONUNCIATION_AUTH_MODE="$cf_mode"
    # Export Cloudflare config from config.json if not already set via env
    if [[ -z "${PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN:-}" && -n "$cf_domain" ]]; then
      export PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN="$cf_domain"
    fi
    return
  fi
  if [[ "$cf_enabled" == "1" || "$cf_enabled" == "true" || -n "$cf_domain" ]]; then
    export PRONUNCIATION_AUTH_MODE="${PRONUNCIATION_AUTH_MODE:-hybrid}"
    return
  fi

  if [[ -z "$AUTH_USER" || -z "$AUTH_PASS_SHA256" ]]; then
    AUTH_USER="${AUTH_USER:-teacher}"
    AUTH_PASS="$(openssl rand -base64 12 2>/dev/null || echo "pronunciation-$(date +%s)")"
    AUTH_PASS_SHA256="$(printf '%s' "$AUTH_PASS" | shasum -a 256 | awk '{print $1}')"
    export PRONUNCIATION_AUTH_USERNAME="$AUTH_USER"
    export PRONUNCIATION_AUTH_PASSWORD_SHA256="$AUTH_PASS_SHA256"
    AUTH_GENERATED=1
    echo "=== Generated development credentials ==="
    echo "  Username: $AUTH_USER"
    echo "  Password: $AUTH_PASS"
    echo ""
    echo "  Save these to config.json for reuse:"
    echo '    "auth": { "username": "'"$AUTH_USER"'", "password_sha256": "'"$AUTH_PASS_SHA256"'" }'
    echo ""
  fi
}

# ---- Subcommand: setup ------------------------------------------------------
cmd_setup() {
  info "Setting up pronunciation-mcp development environment..."

  # Prerequisites
  command -v python3 >/dev/null 2>&1 || fail "python3 is required"
  python3 -m pip --version >/dev/null 2>&1 || fail "python3 -m pip is required"
  command -v ffmpeg >/dev/null 2>&1 || warn "ffmpeg not found; M4A/AAC phone recordings will fail"
  command -v go >/dev/null 2>&1 || fail "go is required to build the MCP binary"
  command -v node >/dev/null 2>&1 || warn "node not found; run 'brew install node' for the browser UI"

  # Python venv + deps
  if [[ -x "$VENV_DIR/bin/python" ]]; then
    info "Python venv exists at $VENV_DIR"
    # Quick dep check
    if "$VENV_DIR/bin/python" -c "import fastapi, uvicorn, torch, transformers" 2>/dev/null; then
      info "Python dependencies are satisfied"
    else
      info "Updating Python dependencies..."
      "$VENV_DIR/bin/python" -m pip install -r "$PY_DIR/requirements.txt"
    fi
  else
    info "Creating Python venv at $VENV_DIR..."
    python3 -m venv "$VENV_DIR"
    "$VENV_DIR/bin/python" -m pip install --upgrade pip
    "$VENV_DIR/bin/python" -m pip install -r "$PY_DIR/requirements.txt"
  fi

  # Models
  info "Checking required models..."
  PYTHONPATH="$PY_DIR" "$VENV_DIR/bin/python" -m pronunciation_api.download_model

  # Go binary
  if [[ ! -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]]; then
    info "Building Go MCP binary..."
    REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
    (cd "$REPO_GO_DIR" && go build -o "$PLUGIN_DIR/bin/pronunciation-mcp" ./plugins/pronunciation-mcp)
  else
    info "Go MCP binary found at bin/pronunciation-mcp"
  fi

  # UI dependencies
  if [[ -d "$PLUGIN_DIR/ui" && -f "$PLUGIN_DIR/ui/package.json" ]]; then
    if [[ ! -d "$PLUGIN_DIR/ui/node_modules" ]]; then
      if command -v npm >/dev/null 2>&1; then
        info "Installing UI dependencies..."
        (cd "$PLUGIN_DIR/ui" && npm install)
      else
        warn "npm not found; skipping UI dependency install"
      fi
    else
      info "UI dependencies found at ui/node_modules"
    fi
    # Build dist if missing
    if [[ ! -d "$PLUGIN_DIR/ui/dist" ]]; then
      if command -v npm >/dev/null 2>&1; then
        info "Building UI dist..."
        (cd "$PLUGIN_DIR/ui" && npm run build)
      fi
    fi
  fi

  info "Setup complete. Run ./dev.sh to start all services."
}

# ---- DFlash auto-start helper ------------------------------------------------
auto_start_dflash() {
  local enabled
  enabled="$(json_get 'learning.dflash.auto_start' 'false')"
  if [[ "$enabled" != "1" ]]; then
    return
  fi
  if ! command -v python3 &>/dev/null; then
    warn "python3 not found; skipping DFlash auto-start"
    return
  fi
  info "DFlash auto-start enabled — launching model server..."
  # Export dflash config values as env vars for flash-serve.sh
  export DFLASH_HOST="$(json_get 'learning.dflash.host' '127.0.0.1')"
  export DFLASH_PORT="$(json_get 'learning.dflash.port' '8090')"
  local model draft
  model="$(json_get 'learning.dflash.model' '')"
  draft="$(json_get 'learning.dflash.draft_model' '')"
  [[ -n "$model" ]] && export DFLASH_MODEL="$model"
  [[ -n "$draft" ]] && export DFLASH_DRAFT_MODEL="$draft"
  if [[ ! -x "$PLUGIN_DIR/flash-serve.sh" ]]; then
    warn "flash-serve.sh not found; skipping DFlash auto-start"
    return
  fi
  # Start in background (no exec) so the caller continues
  "$PLUGIN_DIR/flash-serve.sh" start &
  DFLASH_PID=$!
  info "DFlash server starting (PID $DFLASH_PID)..."
}

# ---- Subcommand: api --------------------------------------------------------
cmd_api() {
  [[ -x "$VENV_DIR/bin/python" ]] || fail "missing venv — run './dev.sh setup' first"
  auto_auth
  auto_start_dflash
  info "Starting Python FastAPI on $API_HOST:$API_PORT..."
  cd "$PLUGIN_DIR"
  export PYTHONPATH="$PY_DIR${PYTHONPATH:+:$PYTHONPATH}"
  export PRONUNCIATION_API_HOST="$API_HOST"
  export PRONUNCIATION_API_PORT="$API_PORT"
  exec "$VENV_DIR/bin/python" -m pronunciation_api.app
}

# ---- Subcommand: proxy ------------------------------------------------------
cmd_proxy() {
  [[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing bin/pronunciation-mcp — run './dev.sh setup' first"
  auto_auth
  info "Starting Go HTTP proxy on $HTTP_HOST:$HTTP_PORT..."
  cd "$PLUGIN_DIR"
  export PRONUNCIATION_MCP_TRANSPORT=http
  export PRONUNCIATION_HTTP_HOST="$HTTP_HOST"
  export PRONUNCIATION_HTTP_PORT="$HTTP_PORT"
  export PRONUNCIATION_HTTP_SERVE_UI="${PRONUNCIATION_HTTP_SERVE_UI:-$(json_get 'http.serve_ui' '1')}"
  export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$PLUGIN_DIR/ui/dist}"
  exec "$PLUGIN_DIR/bin/pronunciation-mcp" serve
}

# ---- Subcommand: ui ---------------------------------------------------------
cmd_ui() {
  command -v npm >/dev/null 2>&1 || fail "npm is required"
  [[ -f "$PLUGIN_DIR/ui/package.json" ]] || fail "missing ui/package.json"
  [[ -d "$PLUGIN_DIR/ui/node_modules" ]] || fail "missing ui/node_modules — run './dev.sh setup' first"
  info "Starting Vite dev server..."
  cd "$PLUGIN_DIR/ui"
  # Use https with auto-generated cert from @vitejs/plugin-basic-ssl
  # so LAN devices get a secure context (required for getUserMedia / MediaRecorder).
  # API requests are proxied through Vite to http://127.0.0.1:$API_PORT,
  # avoiding mixed-content issues.
  export VITE_PRONUNCIATION_API_URL="${VITE_PRONUNCIATION_API_URL:-http://127.0.0.1:$API_PORT}"
  exec npm run dev -- --host 0.0.0.0
}

# ---- Subcommand: stop -------------------------------------------------------
cmd_stop() {
  info "Stopping all pronunciation services..."
  pkill -f 'pronunciation_api\.app' 2>/dev/null || true
  pkill -f 'pronunciation-mcp.*serve' 2>/dev/null || true
  pkill -f 'cloudflared.*tunnel' 2>/dev/null || true
  pkill -f 'vite.*pronunciation' 2>/dev/null || true
  # Stop DFlash if running
  if [[ -x "$PLUGIN_DIR/flash-serve.sh" ]]; then
    "$PLUGIN_DIR/flash-serve.sh" stop 2>/dev/null || true
  fi
  pkill -f 'flash-serve' 2>/dev/null || true
  info "All services stopped."
}

# ---- Subcommand: status -----------------------------------------------------
cmd_status() {
  local any=0
  if pgrep -f 'pronunciation_api\.app' >/dev/null 2>&1; then
    echo "  [RUNNING] Python API          http://$API_HOST:$API_PORT"
    any=1
  else
    echo "  [STOPPED] Python API"
  fi
  if pgrep -f 'pronunciation-mcp.*serve' >/dev/null 2>&1; then
    echo "  [RUNNING] Go HTTP proxy       http://$HTTP_HOST:$HTTP_PORT"
    any=1
  else
    echo "  [STOPPED] Go HTTP proxy"
  fi
  if pgrep -f 'cloudflared.*tunnel' >/dev/null 2>&1; then
    echo "  [RUNNING] Cloudflare tunnel"
    any=1
  else
    echo "  [STOPPED] Cloudflare tunnel"
  fi
  if pgrep -f 'vite.*pronunciation' >/dev/null 2>&1; then
    echo "  [RUNNING] Vite dev server"
    any=1
  else
    echo "  [STOPPED] Vite dev server"
  fi
  # DFlash status
  if [[ -x "$PLUGIN_DIR/flash-serve.sh" ]]; then
    "$PLUGIN_DIR/flash-serve.sh" status 2>/dev/null && any=1 || true
  fi
  [[ "$any" -eq 0 ]] && echo "  No pronunciation services running."
}

# ---- Subcommand: start (default) --------------------------------------------
cmd_start() {
  [[ -z "${NO_SETUP:-}" ]] || cmd_setup

  # Prerequisite checks
  command -v python3 >/dev/null 2>&1 || fail "python3 is required"
  python3 -m pip --version >/dev/null 2>&1 || fail "python3 -m pip is required"
  command -v ffmpeg >/dev/null 2>&1 || warn "ffmpeg not found; M4A/AAC phone recordings will fail"
  [[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing bin/pronunciation-mcp — run './dev.sh setup' first"
  [[ -x "$VENV_DIR/bin/python" ]] || fail "missing venv — run './dev.sh setup' first"
  [[ -z "${NO_UI:-}" ]] && [[ ! -d "$PLUGIN_DIR/ui/dist" ]] && warn "ui/dist not found — run './dev.sh setup' to build"

  auto_auth

  CLEANUP_PIDS=()
  cleanup() {
    echo ""
    echo "Shutting down all services..."
    for pid in "${CLEANUP_PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
    wait 2>/dev/null || true
    echo "All services stopped."
  }
  trap cleanup EXIT INT TERM

  # 0. Auto-start DFlash if configured
  auto_start_dflash

  # 1. Start Python FastAPI
  info "Starting Python FastAPI on $API_HOST:$API_PORT..."
  cd "$PLUGIN_DIR"
  export PYTHONPATH="$PY_DIR${PYTHONPATH:+:$PYTHONPATH}"
  export PRONUNCIATION_API_HOST="$API_HOST"
  export PRONUNCIATION_API_PORT="$API_PORT"
  "$VENV_DIR/bin/python" -m pronunciation_api.app &
  API_PID=$!
  CLEANUP_PIDS+=("$API_PID")

  # Wait for health
  info "Waiting for API to become healthy..."
  for i in $(seq 1 30); do
    if curl -sf "$HEALTH_URL" >/dev/null 2>&1; then
      info "API is healthy."
      break
    fi
    if [[ $i -eq 30 ]]; then fail "API did not become healthy after 30s"; fi
    sleep 1
  done

  # 2. Start Go HTTP proxy
  info "Starting Go HTTP proxy on $HTTP_HOST:$HTTP_PORT..."
  export PRONUNCIATION_MCP_TRANSPORT=http
  export PRONUNCIATION_HTTP_HOST="$HTTP_HOST"
  export PRONUNCIATION_HTTP_PORT="$HTTP_PORT"
  export PRONUNCIATION_HTTP_SERVE_UI="${PRONUNCIATION_HTTP_SERVE_UI:-$(json_get 'http.serve_ui' '1')}"
  export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$PLUGIN_DIR/ui/dist}"
  "$PLUGIN_DIR/bin/pronunciation-mcp" serve &
  PROXY_PID=$!
  CLEANUP_PIDS+=("$PROXY_PID")
  sleep 2

  # 3. Optional Cloudflare tunnel
  if [[ -z "${NO_TUNNEL:-}" && -n "${CLOUDFLARE_TOKEN:-}" ]]; then
    info "Starting Cloudflare tunnel -> http://127.0.0.1:$HTTP_PORT..."
    if command -v cloudflared >/dev/null 2>&1; then
      cloudflared tunnel --url "http://127.0.0.1:$HTTP_PORT" --no-autoupdate &
      TUNNEL_PID=$!
      CLEANUP_PIDS+=("$TUNNEL_PID")
      sleep 3
      info "Cloudflare tunnel started (PID $TUNNEL_PID)."
    elif command -v tunnelto >/dev/null 2>&1; then
      tunnelto --port "$HTTP_PORT" &
      TUNNEL_PID=$!
      CLEANUP_PIDS+=("$TUNNEL_PID")
      sleep 3
      info "tunnelto started (PID $TUNNEL_PID)."
    else
      warn "CLOUDFLARE_TOKEN set but neither cloudflared nor tunnelto found on PATH"
    fi
  elif [[ -z "${NO_TUNNEL:-}" ]]; then
    echo "  (set CLOUDFLARE_TOKEN for a public tunnel, or NO_TUNNEL=1 to silence)"
  fi

  # Summary
  echo ""
  echo "============================================================"
  echo " Pronunciation MCP — All Services Running"
  echo "============================================================"
  echo ""
  echo "  Model API:      http://$API_HOST:$API_PORT"
  echo "  HTTP Proxy:     http://$HTTP_HOST:$HTTP_PORT"
  echo "  Web UI:         http://$HTTP_HOST:$HTTP_PORT/"
  echo "  Health:         http://$API_HOST:$API_PORT/health"
  echo ""
  if [[ "$AUTH_GENERATED" -eq 1 ]]; then
    echo "  Auth:           $AUTH_USER / $AUTH_PASS"
    echo "  Example:        curl -u $AUTH_USER:$AUTH_PASS http://127.0.0.1:$HTTP_PORT/"
  fi
  echo ""
  echo "  Press Ctrl-C to stop all services."
  echo "============================================================"

  wait
}

# ---- Subcommand: flash (DFlash model server) ---------------------------------
cmd_flash() {
  info "Managing DFlash MLX model server for pronunciation plugin..."
  local action="${2:-start}"
  cd "$PLUGIN_DIR"
  if [[ ! -x "$PLUGIN_DIR/flash-serve.sh" ]]; then
    fail "flash-serve.sh not found — is the plugin directory complete?"
  fi
  # Export config from dev.sh environment
  export DFLASH_HOST="${DFLASH_HOST:-127.0.0.1}"
  export DFLASH_PORT="${DFLASH_PORT:-8090}"
  export DFLASH_MODEL="${DFLASH_MODEL:-}"
  export DFLASH_DRAFT_MODEL="${DFLASH_DRAFT_MODEL:-}"
  if [[ -n "$DFLASH_MODEL" ]]; then
    export DFLASH_MODEL
  fi
  if [[ -n "$DFLASH_DRAFT_MODEL" ]]; then
    export DFLASH_DRAFT_MODEL
  fi
  # Run flash-serve.sh with the specified action
  exec "$PLUGIN_DIR/flash-serve.sh" "$action"
}

# ---- Dispatch ---------------------------------------------------------------
case "${1:-}" in
  setup)    cmd_setup ;;
  api)      cmd_api ;;
  proxy)    cmd_proxy ;;
  ui)       cmd_ui ;;
  flash)    cmd_flash ;;
  stop)     cmd_stop ;;
  status)   cmd_status ;;
  -h|--help)
    sed -n '2,/^set -euo/p' "$0" | head -n -1
    exit 0
    ;;
  *)        cmd_start ;;
esac
