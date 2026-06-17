#!/usr/bin/env bash
# ==============================================================================
# release.sh — Build a standalone pronunciation-mcp release bundle
# ==============================================================================
# Creates a self-contained folder with the Go MCP binary, Python API source +
# bundled dependencies, model assets, UI, and all runtime scripts. The result
# has zero external runtime dependencies.
#
# Usage:
#   ./release.sh /path/to/output-dir         # Full standalone bundle
#   ./release.sh --docker /path/to/output    # Docker-ready bundle (includes linux binary)
#
# Environment:
#   PRONUNCIATION_DOWNLOAD_MODE=all  pass through to model downloader
# ==============================================================================
set -euo pipefail

fail() { echo "error: $*" >&2; exit 1; }
warn() { echo "warning: $*" >&2; }
info() { echo "==> $*"; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$SCRIPT_DIR"
REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
DOCKER_MODE=0

# ---- Parse args -------------------------------------------------------------
ARGS=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --docker) DOCKER_MODE=1; shift ;;
    -h|--help)
      sed -n '2,/^set -euo/p' "$0" | head -n -1
      exit 0
      ;;
    *) ARGS+=("$1"); shift ;;
  esac
done

DEST="${ARGS[0]:-}"
[[ -n "$DEST" ]] || { echo "Usage: $0 [--docker] <destination-dir>" >&2; exit 2; }

# --- Resolve absolute destination ---
DEST_PARENT="$(dirname "$DEST")"
mkdir -p "$DEST_PARENT"
DEST_PARENT="$(cd "$DEST_PARENT" && pwd)"
DEST_BASE="$(basename "$DEST")"
DEST="$DEST_PARENT/$DEST_BASE"

[[ "$DEST" != "$PLUGIN_DIR" ]] || fail "destination must not be the source plugin directory"
[[ "$DEST" != "$PLUGIN_DIR"/* ]] || fail "destination must not be inside the source plugin directory"
[[ ! -e "$DEST" ]] || fail "destination already exists: $DEST"

# ==============================================================================
# Pre-flight
# ==============================================================================
info "Pre-flight checks..."

[[ -f "$PLUGIN_DIR/plugin.json" ]] || fail "missing plugin.json"
[[ -f "$PLUGIN_DIR/main.go" ]] || fail "missing main.go"
[[ -f "$PLUGIN_DIR/config.json" ]] || fail "missing config.json"
[[ -f "$PLUGIN_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"
[[ -f "$PLUGIN_DIR/README.md" ]] || fail "missing README.md"
[[ -d "$PLUGIN_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -f "$PLUGIN_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -f "$PLUGIN_DIR/Dockerfile" ]] || fail "missing Dockerfile"
[[ -f "$PLUGIN_DIR/Dockerfile.dockerignore" ]] || fail "missing Dockerfile.dockerignore"
[[ -f "$PLUGIN_DIR/.dockerignore" ]] || fail "missing .dockerignore"
[[ -f "$PLUGIN_DIR/docker-compose.cloudflare-tunnel.yml" ]] || fail "missing docker-compose.cloudflare-tunnel.yml"

# Model files
REQUIRED_MODELS="$PLUGIN_DIR/scripts/standalone_required_models.txt"
OPTIONAL_MODELS="$PLUGIN_DIR/scripts/standalone_optional_models.txt"
[[ -f "$REQUIRED_MODELS" ]] || fail "missing scripts/standalone_required_models.txt"
[[ -f "$OPTIONAL_MODELS" ]] || fail "missing scripts/standalone_optional_models.txt"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$PLUGIN_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$REQUIRED_MODELS"

# UI dist
if [[ ! -d "$PLUGIN_DIR/ui/dist" ]]; then
  if command -v npm &>/dev/null && [[ -f "$PLUGIN_DIR/ui/package.json" ]]; then
    info "Building UI dist..."
    (cd "$PLUGIN_DIR/ui" && npm install && npm run build)
  else
    warn "UI dist not found and cannot be built; bundle will skip ui/dist"
  fi
fi

# Python .venv
HAVE_VENV=false
if [[ -x "$PLUGIN_DIR/python/.venv/bin/python" ]]; then
  HAVE_VENV=true
  info "Found Python .venv at python/.venv"
else
  warn "No python/.venv found. Bundle will include requirements.txt only (pip install required at runtime)."
fi

# ==============================================================================
# Build Go binaries
# ==============================================================================
info "Building Go binaries..."

mkdir -p "$PLUGIN_DIR/bin"

# macOS binary (host platform)
if [[ ! -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]]; then
  info "  Building macOS binary..."
  (cd "$REPO_GO_DIR" && CGO_ENABLED=0 go build -trimpath \
    -ldflags='-s -w' \
    -o "$PLUGIN_DIR/bin/pronunciation-mcp" \
    ./plugins/pronunciation-mcp)
fi
[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "macOS binary not built"

# Linux binary (for Docker)
if [[ ! -x "$PLUGIN_DIR/bin/pronunciation-mcp-linux" ]]; then
  info "  Building Linux binary (linux/amd64)..."
  (cd "$REPO_GO_DIR" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath \
    -ldflags='-s -w' \
    -o "$PLUGIN_DIR/bin/pronunciation-mcp-linux" \
    ./plugins/pronunciation-mcp)
fi
[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp-linux" ]] || fail "Linux binary not built"

info "  macOS binary: $(du -sh "$PLUGIN_DIR/bin/pronunciation-mcp" | cut -f1)"
info "  Linux binary: $(du -sh "$PLUGIN_DIR/bin/pronunciation-mcp-linux" | cut -f1)"

# ==============================================================================
# Create bundle
# ==============================================================================
info "Creating bundle at: $DEST"
mkdir -p "$DEST"/{bin,python,models,ui,scripts}

# --- Manifest + docs ---
info "Copying manifest and documentation..."
cp "$PLUGIN_DIR/plugin.json" "$DEST/plugin.json"
cp "$PLUGIN_DIR/README.md" "$DEST/README.md"
cp "$PLUGIN_DIR/STANDALONE.md" "$DEST/STANDALONE.md"
cp "$PLUGIN_DIR/config.json" "$DEST/config.json"
cp "$PLUGIN_DIR/Dockerfile" "$DEST/Dockerfile" 2>/dev/null || true
cp "$PLUGIN_DIR/Dockerfile.dockerignore" "$DEST/Dockerfile.dockerignore" 2>/dev/null || true
cp "$PLUGIN_DIR/.dockerignore" "$DEST/.dockerignore" 2>/dev/null || true
cp "$PLUGIN_DIR/docker-compose.cloudflare-tunnel.yml" "$DEST/docker-compose.cloudflare-tunnel.yml" 2>/dev/null || true

# Optional: rewrite Dockerfile to use bundle path if exporting with --docker
if [[ "$DOCKER_MODE" -eq 1 ]]; then
  # Create a Dockerfile that references binaries from the bundle structure
  cat > "$DEST/Dockerfile" << 'DOCKERFILE'
# syntax=docker/dockerfile:1
FROM python:3.11-slim-bookworm

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates curl ffmpeg \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY . .

RUN if [ -f python/requirements.txt ]; then \
      pip install --no-cache-dir --upgrade pip && \
      pip install --no-cache-dir -r python/requirements.txt; \
    fi

RUN chmod +x bin/pronunciation-mcp-linux start.sh scripts/*.sh \
    && mkdir -p /app/.cache/huggingface \
    && useradd --create-home --uid 10001 --shell /usr/sbin/nologin appuser \
    && chown -R appuser:appuser /app

USER appuser

ENV PRONUNCIATION_PLUGIN_DIR=/app \
    PRONUNCIATION_API_HOST=127.0.0.1 \
    PRONUNCIATION_API_PORT=18765 \
    PRONUNCIATION_HTTP_HOST=0.0.0.0 \
    PRONUNCIATION_HTTP_PORT=18766 \
    PRONUNCIATION_FFMPEG_BIN=ffmpeg \
    PRONUNCIATION_DIAGNOSTICS=0 \
    PRONUNCIATION_READY_REQUIRES_MODEL=0 \
    PRONUNCIATION_PRELOAD_MODEL=0 \
    PRONUNCIATION_ENABLE_WARMUP_ENDPOINT=1 \
    HF_HOME=/app/.cache/huggingface \
    TRANSFORMERS_CACHE=/app/.cache/huggingface/transformers

EXPOSE 18765 18766

CMD ["./start.sh", "docker"]
DOCKERFILE
fi

# --- Go binaries ---
info "Copying Go binaries..."
cp "$PLUGIN_DIR/bin/pronunciation-mcp" "$DEST/bin/pronunciation-mcp"
chmod +x "$DEST/bin/pronunciation-mcp"

if [[ "$DOCKER_MODE" -eq 1 ]]; then
  cp "$PLUGIN_DIR/bin/pronunciation-mcp-linux" "$DEST/bin/pronunciation-mcp-linux"
  chmod +x "$DEST/bin/pronunciation-mcp-linux"
  ln -sf "pronunciation-mcp-linux" "$DEST/bin/pronunciation-mcp.default"
fi

# --- Python API ---
info "Copying Python API source..."
rsync -a --delete \
  --exclude='__pycache__' \
  --exclude='.pytest_cache' \
  --exclude='*.pyc' \
  --exclude='.venv' \
  "$PLUGIN_DIR/python/pronunciation_api/" "$DEST/python/pronunciation_api/"

cp "$PLUGIN_DIR/python/requirements.txt" "$DEST/python/requirements.txt"

# Bundle .venv if available
if [[ "$HAVE_VENV" == true ]]; then
  info "Bundling Python .venv..."
  rsync -a --delete \
    --exclude='__pycache__' \
    --exclude='*.pyc' \
    "$PLUGIN_DIR/python/.venv/" "$DEST/python/.venv/"
  [[ -x "$DEST/python/.venv/bin/python" ]] || warn ".venv copy may be incomplete"
fi

# --- Models ---
info "Copying model assets..."
rsync -a --delete "$PLUGIN_DIR/models/" "$DEST/models/"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$DEST/models/$model" ]] || fail "required model was not copied: models/$model"
done < "$REQUIRED_MODELS"

# --- UI ---
if [[ -d "$PLUGIN_DIR/ui/dist" ]]; then
  info "Copying UI static assets..."
  rsync -a --delete "$PLUGIN_DIR/ui/dist/" "$DEST/ui/"
  [[ -f "$DEST/ui/index.html" ]] || warn "ui/index.html not found after copy"
fi

# --- Runtime scripts ---
info "Generating runtime scripts..."

# Determine which binary to use in generated scripts
if [[ "$DOCKER_MODE" -eq 1 ]]; then
  BINARY_NAME="pronunciation-mcp-linux"
else
  BINARY_NAME="pronunciation-mcp"
fi

# path_setup.sh
cat > "$DEST/python/path_setup.sh" << 'SETUP'
# shellcheck shell=bash
# path_setup.sh — sourced by start.sh to set up Python runtime
BUNDLE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
API_DIR="$BUNDLE_DIR/python"
if [[ -x "$API_DIR/.venv/bin/python" ]]; then
  VENV_PYTHON="$API_DIR/.venv/bin/python"
  export PYTHONPATH="$API_DIR${PYTHONPATH:+:$PYTHONPATH}"
elif command -v python3 &>/dev/null; then
  VENV_PYTHON="$(command -v python3)"
  export PYTHONPATH="$API_DIR${PYTHONPATH:+:$PYTHONPATH}"
else
  echo "error: no Python runtime found" >&2
  exit 1
fi
SETUP

# start.sh (unified entry point)
cat > "$DEST/start.sh" << 'START'
#!/usr/bin/env bash
# ==============================================================================
# start.sh — Unified entry point for the pronunciation-mcp bundle
# ==============================================================================
# Usage:
#   ./start.sh                  # Starts both services (default)
#   ./start.sh api              # Starts only the Python API
#   ./start.sh mcp              # Starts only the Go MCP service
#   ./start.sh docker           # Docker entrypoint mode (both services)
# ==============================================================================
set -euo pipefail

BUNDLE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$BUNDLE_DIR/python"
GO_BINARY="$BUNDLE_DIR/bin/BINARY_PLACEHOLDER"
API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
API_PORT="${PRONUNCIATION_API_PORT:-18765}"
HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-0.0.0.0}"
HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-18766}"
HEALTH_URL="http://${API_HOST}:${API_PORT}/health"

log() { printf '[pronunciation] %s\n' "$*" >&2; }
fail() { log "error: $*"; exit 1; }

# Pick the right binary based on platform
if [[ "$(uname -s)" == "Linux" ]]; then
  GO_BINARY="$BUNDLE_DIR/bin/pronunciation-mcp-linux"
elif [[ ! -x "$GO_BINARY" ]]; then
  GO_BINARY="$BUNDLE_DIR/bin/pronunciation-mcp-linux"
  if [[ ! -x "$GO_BINARY" ]]; then
    fail "no executable Go binary found for $(uname -s)"
  fi
fi

# Source Python runtime
source "$API_DIR/path_setup.sh"

wait_for_api() {
  local url="$1"
  local attempts="${2:-60}"
  log "waiting for Python API at $url ..."
  for i in $(seq 1 "$attempts"); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      log "Python API is ready"
      return 0
    fi
    if ! kill -0 "$api_pid" 2>/dev/null; then
      wait "$api_pid" 2>/dev/null || true
      return 1
    fi
    sleep 1
  done
  log "timed out waiting for Python API"
  return 1
}

shutdown() {
  local code="${1:-0}"
  trap - TERM INT EXIT
  kill "$api_pid" 2>/dev/null || true
  kill "$mcp_pid" 2>/dev/null || true
  wait 2>/dev/null || true
  exit "$code"
}

case "${1:-}" in
  api)
    log "starting Python API on ${API_HOST}:${API_PORT}..."
    export PRONUNCIATION_API_HOST="$API_HOST"
    export PRONUNCIATION_API_PORT="$API_PORT"
    exec "$VENV_PYTHON" -m pronunciation_api.app
    ;;
  mcp)
    log "starting MCP service on ${HTTP_HOST}:${HTTP_PORT}..."
    exec "$GO_BINARY" serve
    ;;
  docker)
    trap 'shutdown 143' TERM INT
    trap 'shutdown $?' EXIT
    log "starting Python API on ${API_HOST}:${API_PORT}..."
    export PRONUNCIATION_API_HOST="$API_HOST"
    export PRONUNCIATION_API_PORT="$API_PORT"
    "$VENV_PYTHON" -m pronunciation_api.app &
    api_pid=$!
    wait_for_api "$HEALTH_URL" "${PRONUNCIATION_CONTAINER_API_WAIT_ATTEMPTS:-120}"
    log "starting MCP service on ${HTTP_HOST}:${HTTP_PORT}..."
    "$GO_BINARY" serve &
    mcp_pid=$!
    wait -n "$api_pid" "$mcp_pid" || true
    shutdown $?
    ;;
  *)
    trap 'shutdown 143' TERM INT
    trap 'shutdown $?' EXIT
    log "starting Python API on ${API_HOST}:${API_PORT}..."
    export PRONUNCIATION_API_HOST="$API_HOST"
    export PRONUNCIATION_API_PORT="$API_PORT"
    "$VENV_PYTHON" -m pronunciation_api.app &
    api_pid=$!
    wait_for_api "$HEALTH_URL"
    log "starting MCP service..."
    "$GO_BINARY" serve &
    mcp_pid=$!
    wait -n "$api_pid" "$mcp_pid" || true
    shutdown $?
    ;;
esac
START
# Substitute the binary placeholder
sed -i '' "s/BINARY_PLACEHOLDER/$BINARY_NAME/" "$DEST/start.sh"
chmod +x "$DEST/start.sh"

# docker_entrypoint.sh (for Docker container)
cat > "$DEST/scripts/docker_entrypoint.sh" << 'DOCKER_ENTRY'
#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="${PRONUNCIATION_PLUGIN_DIR:-/app}"
PY_DIR="$PLUGIN_DIR/python"
CONFIG_FILE="$PLUGIN_DIR/config.json"

json_get() {
  local path="$1" fallback="${2:-}"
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
    if isinstance(val, dict): val = val.get(p)
    else: val = None; break
if val is None or val == '': sys.exit(0)
if isinstance(val, bool): print('1' if val else '0')
elif isinstance(val, (int, float)): print(int(val))
else: print(str(val))
" 2>/dev/null || echo "$fallback"
}

API_HOST="${PRONUNCIATION_API_HOST:-$(json_get 'api.host' '127.0.0.1')}"
API_PORT="${PRONUNCIATION_API_PORT:-$(json_get 'api.port' '18765')}"
HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-0.0.0.0}"
HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-18766}"

log() { printf '[pronunciation-container] %s\n' "$*" >&2; }

require_auth() {
  if [[ -z "${PRONUNCIATION_AUTH_USERNAME:-}" || -z "${PRONUNCIATION_AUTH_PASSWORD_SHA256:-}" ]]; then
    cat >&2 <<'MSG'
error: PRONUNCIATION_AUTH_USERNAME and PRONUNCIATION_AUTH_PASSWORD_SHA256 are required.
MSG
    exit 2
  fi
}

wait_for_api() {
  local url="http://${API_HOST}:${API_PORT}/ready"
  local attempts="${PRONUNCIATION_CONTAINER_API_WAIT_ATTEMPTS:-120}"
  local sleep_seconds="${PRONUNCIATION_CONTAINER_API_WAIT_SECONDS:-1}"
  log "waiting for local model API at $url"
  for i in $(seq 1 "$attempts"); do
    if curl -fsS "$url" >/dev/null 2>&1; then
      log "local model API is ready"; return 0
    fi
    if ! kill -0 "$api_pid" 2>/dev/null; then
      log "local model API exited"; wait "$api_pid" || true; return 1
    fi
    sleep "$sleep_seconds"
  done
  log "timed out waiting for local model API"; return 1
}

shutdown() {
  local code="${1:-0}"
  trap - TERM INT EXIT
  [[ -n "${go_pid:-}" ]] && kill "$go_pid" 2>/dev/null || true
  [[ -n "${api_pid:-}" ]] && kill "$api_pid" 2>/dev/null || true
  wait 2>/dev/null || true
  exit "$code"
}

require_auth
cd "$PLUGIN_DIR"
export PYTHONPATH="$PY_DIR${PYTHONPATH:+:$PYTHONPATH}"
export PRONUNCIATION_API_HOST="$API_HOST" PRONUNCIATION_API_PORT="$API_PORT"
export PRONUNCIATION_HTTP_HOST="$HTTP_HOST" PRONUNCIATION_HTTP_PORT="$HTTP_PORT"
export PRONUNCIATION_HTTP_SERVE_UI="${PRONUNCIATION_HTTP_SERVE_UI:-1}"
export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$PLUGIN_DIR/ui/dist}"
export PRONUNCIATION_MCP_TRANSPORT=http
export PRONUNCIATION_MODEL_URL="http://${API_HOST}:${API_PORT}/transcribe"
export PRONUNCIATION_LOCAL_API_URL="$PRONUNCIATION_MODEL_URL"
export PRONUNCIATION_FFMPEG_BIN="${PRONUNCIATION_FFMPEG_BIN:-ffmpeg}"
export PRONUNCIATION_DIAGNOSTICS="${PRONUNCIATION_DIAGNOSTICS:-0}"
export PRONUNCIATION_READY_REQUIRES_MODEL="${PRONUNCIATION_READY_REQUIRES_MODEL:-0}"
export PRONUNCIATION_PRELOAD_MODEL="${PRONUNCIATION_PRELOAD_MODEL:-0}"
export PRONUNCIATION_ENABLE_WARMUP_ENDPOINT="${PRONUNCIATION_ENABLE_WARMUP_ENDPOINT:-1}"
export HF_HOME="${HF_HOME:-/app/.cache/huggingface}"
export TRANSFORMERS_CACHE="${TRANSFORMERS_CACHE:-/app/.cache/huggingface/transformers}"

trap 'shutdown 143' TERM INT
trap 'shutdown $?' EXIT

log "starting local model API on ${API_HOST}:${API_PORT}"
python -m pronunciation_api.app &
api_pid=$!
wait_for_api
log "starting Go HTTP service on ${HTTP_HOST}:${HTTP_PORT}"
/app/bin/pronunciation-mcp-linux serve &
go_pid=$!
wait -n "$api_pid" "$go_pid"
status=$?
log "one service exited with status $status; stopping container"
shutdown "$status"
DOCKER_ENTRY
chmod +x "$DEST/scripts/docker_entrypoint.sh"

# verify.sh (standalone verification)
cat > "$DEST/scripts/verify.sh" << 'VERIFY'
#!/usr/bin/env bash
set -euo pipefail
fail() { echo "error: $*" >&2; exit 1; }
warn() { echo "warning: $*" >&2; }
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUNDLE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

[[ -d "$BUNDLE_DIR" ]] || fail "bundle directory does not exist: $BUNDLE_DIR"
[[ -f "$BUNDLE_DIR/plugin.json" ]] || fail "missing plugin.json"
[[ -f "$BUNDLE_DIR/config.json" ]] || fail "missing config.json"
[[ -f "$BUNDLE_DIR/README.md" ]] || fail "missing README.md"
[[ -f "$BUNDLE_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"

if [[ -x "$BUNDLE_DIR/bin/pronunciation-mcp" ]]; then
  :  # macOS
elif [[ -x "$BUNDLE_DIR/bin/pronunciation-mcp-linux" ]]; then
  :  # Linux/Docker
else
  fail "missing executable Go binary (checked bin/pronunciation-mcp and bin/pronunciation-mcp-linux)"
fi

[[ -f "$BUNDLE_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -d "$BUNDLE_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -f "$BUNDLE_DIR/ui/index.html" ]] || warn "missing ui/index.html (UI not bundled)"

for script in docker_entrypoint.sh verify.sh; do
  [[ -x "$BUNDLE_DIR/scripts/$script" ]] || fail "missing executable scripts/$script"
done

for f in standalone_required_models.txt standalone_optional_models.txt; do
  [[ -f "$BUNDLE_DIR/scripts/$f" ]] || fail "missing scripts/$f"
done

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$BUNDLE_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$BUNDLE_DIR/scripts/standalone_required_models.txt"

for cmd in python3 ffmpeg; do
  command -v "$cmd" >/dev/null 2>&1 || warn "host prerequisite not found on PATH: $cmd"
done

echo "standalone verification passed: $BUNDLE_DIR"
VERIFY
chmod +x "$DEST/scripts/verify.sh"

# Copy model lists
cp "$REQUIRED_MODELS" "$DEST/scripts/standalone_required_models.txt"
cp "$OPTIONAL_MODELS" "$DEST/scripts/standalone_optional_models.txt"

# --- Standalone manifest ---
cat > "$DEST/STANDALONE_MANIFEST.json" <<JSON
{
  "name": "pronunciation-mcp-standalone",
  "platform": "$(uname -s | tr '[:upper:]' '[:lower:]')",
  "source_plugin": "pronunciation-mcp",
  "generated_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "mcp_command": "./bin/$BINARY_NAME",
  "local_api_url": "http://127.0.0.1:18765",
  "model_url": "http://127.0.0.1:18765/transcribe",
  "docker_ready": $DOCKER_MODE
}
JSON

# --- Cleanup ---
find "$DEST" -name '.DS_Store' -delete

# --- Size info ---
info "Bundle sizes:"
du -sh "$DEST/bin/"* 2>/dev/null || true
[[ -d "$DEST/python/.venv" ]] && info "  python/.venv: $(du -sh "$DEST/python/.venv" | cut -f1)"
[[ -d "$DEST/models" ]] && info "  models/: $(du -sh "$DEST/models" | cut -f1)"
[[ -d "$DEST/ui" ]] && info "  ui/: $(du -sh "$DEST/ui" | cut -f1)"

# --- Verify ---
info "Verifying bundle..."
"$DEST/scripts/verify.sh"

echo ""
echo "============================================================"
echo " Release bundle created at: $DEST"
echo "============================================================"
echo ""
echo "  Start:  cd $DEST && ./start.sh"
echo "  Verify: cd $DEST && ./scripts/verify.sh"
if [[ "$DOCKER_MODE" -eq 1 ]]; then
  echo "  Docker: cd $DEST && docker build -t pronunciation-mcp:release ."
fi
echo ""
