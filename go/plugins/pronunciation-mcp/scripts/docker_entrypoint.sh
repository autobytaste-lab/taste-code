#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="${PRONUNCIATION_PLUGIN_DIR:-/app}"
PY_DIR="$PLUGIN_DIR/python"
API_HOST="${PRONUNCIATION_API_HOST:-127.0.0.1}"
API_PORT="${PRONUNCIATION_API_PORT:-18765}"
HTTP_HOST="${PRONUNCIATION_HTTP_HOST:-0.0.0.0}"
HTTP_PORT="${PRONUNCIATION_HTTP_PORT:-18766}"

log() {
  printf '[pronunciation-container] %s\n' "$*" >&2
}

require_auth() {
  if [[ -z "${PRONUNCIATION_AUTH_USERNAME:-}" || -z "${PRONUNCIATION_AUTH_PASSWORD_SHA256:-}" ]]; then
    cat >&2 <<'MSG'
error: PRONUNCIATION_AUTH_USERNAME and PRONUNCIATION_AUTH_PASSWORD_SHA256 are required for container HTTP mode.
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

shutdown() {
  local code="${1:-0}"
  trap - TERM INT EXIT
  if [[ -n "${go_pid:-}" ]]; then kill "$go_pid" 2>/dev/null || true; fi
  if [[ -n "${api_pid:-}" ]]; then kill "$api_pid" 2>/dev/null || true; fi
  wait 2>/dev/null || true
  exit "$code"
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
