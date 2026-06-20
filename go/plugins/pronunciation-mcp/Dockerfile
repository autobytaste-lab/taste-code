# syntax=docker/dockerfile:1
# ==============================================================================
# pronunciation-mcp — Multi-stage build with security hardening
# ==============================================================================
# Build from repository root:
#
#   docker build -t pronunciation-mcp:local \
#     -f go/plugins/pronunciation-mcp/Dockerfile .
#
# Or use deploy.sh:
#
#   ./deploy.sh                    # Build:  pronunciation-mcp:local
#   ./deploy.sh build myrepo:v1    # Build:  myrepo:v1
#   ./deploy.sh push myrepo:v1     # Build + push
#
# Run:
#
#   docker run -p 18766:18766 \
#     -e PRONUNCIATION_AUTH_USERNAME=teacher \
#     -e PRONUNCIATION_AUTH_PASSWORD_SHA256=... \
#     pronunciation-mcp:local
#
# Security notes:
#   - Go toolchain and source code are NOT present in the final image.
#   - Binary is compiled with -trimpath and stripped of debug symbols.
#   - Apt packages (curl, ca-certificates, ffmpeg) are included at runtime
#     because the Python API needs ffmpeg and curl for health-check.
#   - Config file permissions are set to 600.
#   - The process runs as non-root user "appuser" (uid 10001).
#   - Python cache files (.pyc, __pycache__) are excluded.
# ==============================================================================

# ---- Stage 1: Go builder ----
FROM golang:1.22-bookworm AS go-builder
WORKDIR /src
COPY go/go.mod go/go.sum ./
RUN go mod download
COPY go/ ./
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags='-s -w' \
    -o /out/pronunciation-mcp \
    ./plugins/pronunciation-mcp

# ---- Stage 2: Runtime ----
FROM python:3.11-slim-bookworm AS runtime
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PRONUNCIATION_PLUGIN_DIR=/app \
    PRONUNCIATION_API_HOST=127.0.0.1 \
    PRONUNCIATION_API_PORT=18765 \
    PRONUNCIATION_HTTP_HOST=0.0.0.0 \
    PRONUNCIATION_HTTP_PORT=18766 \
    PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe \
    PRONUNCIATION_LOCAL_API_URL=http://127.0.0.1:18765/transcribe \
    PRONUNCIATION_FFMPEG_BIN=ffmpeg \
    PRONUNCIATION_DIAGNOSTICS=0 \
    PRONUNCIATION_READY_REQUIRES_MODEL=0 \
    PRONUNCIATION_PRELOAD_MODEL=0 \
    PRONUNCIATION_ENABLE_WARMUP_ENDPOINT=1 \
    HF_HOME=/app/.cache/huggingface \
    TRANSFORMERS_CACHE=/app/.cache/huggingface/transformers

# Install runtime deps: ffmpeg for audio codec support, ca-certificates + curl
# for health check and HTTPS. Remove apt lists to reduce image size.
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && apt-get clean

WORKDIR /app

# Copy Python dependencies first for layer caching
COPY go/plugins/pronunciation-mcp/python/requirements.txt /app/python/requirements.txt
RUN python -m pip install --no-cache-dir --upgrade pip \
    && python -m pip install --no-cache-dir -r /app/python/requirements.txt

# Copy Go binary from builder stage (source code NOT included)
COPY --from=go-builder /out/pronunciation-mcp /app/bin/pronunciation-mcp

# Copy application files
COPY go/plugins/pronunciation-mcp/plugin.json /app/plugin.json
COPY go/plugins/pronunciation-mcp/README.md /app/README.md
COPY go/plugins/pronunciation-mcp/STANDALONE.md /app/STANDALONE.md
COPY go/plugins/pronunciation-mcp/config.json /app/config.json
COPY go/plugins/pronunciation-mcp/python /app/python
COPY go/plugins/pronunciation-mcp/models /app/models
COPY go/plugins/pronunciation-mcp/ui/dist /app/ui/dist
COPY go/plugins/pronunciation-mcp/scripts/standalone_required_models.txt /app/scripts/standalone_required_models.txt
COPY go/plugins/pronunciation-mcp/scripts/standalone_optional_models.txt /app/scripts/standalone_optional_models.txt

# Remove Python cache files to reduce image size and prevent casual source reading
RUN find /app/python -type d -name '__pycache__' -exec rm -rf {} + 2>/dev/null || true \
    && find /app/python -name '*.pyc' -delete 2>/dev/null || true

# Generate the embedded docker_entrypoint.sh inline
RUN cat > /app/scripts/docker_entrypoint.sh << 'SCRIPT'
#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="${PRONUNCIATION_PLUGIN_DIR:-/app}"
PY_DIR="$PLUGIN_DIR/python"
API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
API_PORT="${PRONUNCIATION_API_PORT:-18765}"
HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-0.0.0.0}"
HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-18766}"

log() { printf '[pronunciation-container] %s\n' "$*" >&2; }

require_auth() {
  if [[ -z "${PRONUNCIATION_AUTH_USERNAME:-}" || -z "${PRONUNCIATION_AUTH_PASSWORD_SHA256:-}" ]]; then
    cat >&2 <<'MSG'
error: PRONUNCIATION_AUTH_USERNAME and PRONUNCIATION_AUTH_PASSWORD_SHA256 are required.
Generate a password hash with:
  printf '%s' 'change-me' | sha256sum | awk '{print $1}'
Then run with:
  -e PRONUNCIATION_AUTH_USERNAME=teacher
  -e PRONUNCIATION_AUTH_PASSWORD_SHA256=<hash>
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
      log "local model API is ready"
      return 0
    fi
    if ! kill -0 "$api_pid" 2>/dev/null; then
      log "local model API exited before becoming ready"
      wait "$api_pid" || true
      return 1
    fi
    sleep "$sleep_seconds"
  done
  log "timed out waiting for local model API"
  return 1
}

require_auth
cd "$PLUGIN_DIR"
export PYTHONPATH="$PY_DIR${PYTHONPATH:+:$PYTHONPATH}"
export PRONUNCIATION_API_HOST="$API_HOST"
export PRONUNCIATION_API_PORT="$API_PORT"
export PRONUNCIATION_HTTP_HOST="$HTTP_HOST"
export PRONUNCIATION_HTTP_PORT="$HTTP_PORT"
export PRONUNCIATION_HTTP_SERVE_UI="${PRONUNCIATION_HTTP_SERVE_UI:-1}"
export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$PLUGIN_DIR/ui/dist}"
export PRONUNCIATION_MCP_TRANSPORT=http
export PRONUNCIATION_MODEL_URL="${PRONUNCIATION_MODEL_URL:-http://${API_HOST}:${API_PORT}/transcribe}"
export PRONUNCIATION_LOCAL_API_URL="${PRONUNCIATION_LOCAL_API_URL:-$PRONUNCIATION_MODEL_URL}"
export PRONUNCIATION_FFMPEG_BIN="${PRONUNCIATION_FFMPEG_BIN:-ffmpeg}"
export PRONUNCIATION_DIAGNOSTICS="${PRONUNCIATION_DIAGNOSTICS:-0}"
export PRONUNCIATION_READY_REQUIRES_MODEL="${PRONUNCIATION_READY_REQUIRES_MODEL:-0}"
export PRONUNCIATION_PRELOAD_MODEL="${PRONUNCIATION_PRELOAD_MODEL:-0}"
export PRONUNCIATION_ENABLE_WARMUP_ENDPOINT="${PRONUNCIATION_ENABLE_WARMUP_ENDPOINT:-1}"
export HF_HOME="${HF_HOME:-/app/.cache/huggingface}"
export TRANSFORMERS_CACHE="${TRANSFORMERS_CACHE:-/app/.cache/huggingface/transformers}"

trap 'shutdown 143' TERM INT
trap 'shutdown $?' EXIT

shutdown() {
  local code="${1:-0}"
  trap - TERM INT EXIT
  if [[ -n "${go_pid:-}" ]]; then kill "$go_pid" 2>/dev/null || true; fi
  if [[ -n "${api_pid:-}" ]]; then kill "$api_pid" 2>/dev/null || true; fi
  wait 2>/dev/null || true
  exit "$code"
}

log "starting local model API on ${API_HOST}:${API_PORT}"
python -m pronunciation_api.app &
api_pid=$!
wait_for_api

log "starting Go HTTP service on ${HTTP_HOST}:${HTTP_PORT}"
/app/bin/pronunciation-mcp serve &
go_pid=$!

wait -n "$api_pid" "$go_pid"
status=$?
log "one service exited with status $status; stopping container"
shutdown "$status"
SCRIPT
RUN chmod +x /app/scripts/docker_entrypoint.sh

# --- Security hardening ---
RUN chmod 600 /app/config.json \
    && chmod 700 /app/models \
    && chmod 700 /app/python \
    && chmod 755 /app/bin/pronunciation-mcp \
    && useradd --create-home --uid 10001 --shell /usr/sbin/nologin appuser \
    && chown -R appuser:appuser /app \
    && mkdir -p /app/.cache/huggingface \
    && chown -R appuser:appuser /app/.cache

USER appuser
EXPOSE 18766
HEALTHCHECK --interval=30s --timeout=5s --start-period=90s --retries=3 \
  CMD curl -fsS http://127.0.0.1:${PRONUNCIATION_HTTP_PORT:-18766}/health || exit 1

ENTRYPOINT ["/app/scripts/docker_entrypoint.sh"]
