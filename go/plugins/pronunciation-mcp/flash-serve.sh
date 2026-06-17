#!/usr/bin/env bash
# ==============================================================================
# flash-serve.sh — DFlash MLX model server for pronunciation-mcp LLM backend
# ==============================================================================
# Starts/stops the DFlash speculative-decoding MLX server and configures the
# pronunciation plugin to use it as the chat model backend.
#
# DFlash uses a large target model + a small draft model for fast speculative
# decoding on Apple Silicon (MLX). The server provides an OpenAI-compatible
# /v1/chat/completions endpoint that the pronunciation plugin's
# LearningChatClient connects to.
#
# Usage:
#   ./flash-serve.sh start        # Start DFlash server + configure plugin
#   ./flash-serve.sh stop         # Stop DFlash server
#   ./flash-serve.sh status       # Check DFlash server status
#   ./flash-serve.sh restart      # Restart DFlash server
#   ./flash-serve.sh config       # Print current DFlash config
#
# Configuration (environment variables):
#   DFLASH_ROOT              Path to dflash repo (default: /Users/dev/autobytaste/dflash/repo)
#   DFLASH_VENV              Path to dflash venv (default: $DFLASH_ROOT/.venv)
#   DFLASH_MODEL             Target model path/id (default: mlx-community/Llama-3.1-8B-Instruct)
#   DFLASH_DRAFT_MODEL       Draft model ID (default: z-lab/LLaMA3.1-8B-Instruct-DFlash-UltraChat)
#   DFLASH_SERVED_MODEL_NAME Name exposed in API (default: flash)
#   DFLASH_PORT              Server port (default: 8090)
#   DFLASH_HOST              Server host (default: 127.0.0.1)
#   DFLASH_BLOCK_SIZE        DFlash block size (default: 0 = auto)
#   DFLASH_MAX_TOKENS        Default max tokens (default: 2048)
#   DFLASH_INSTANCES         Model instances (default: 1)
#   DFLASH_ENABLE_THINKING   Enable thinking/reasoning (default: 0)
#
# Notes:
#   - vLLM / SGLang are NOT available on Apple Silicon (require CUDA).
#   - This script uses the DFlash MLX server (dflash.server_mlx) which loads
#     MLX-format models via mlx-lm on Apple Silicon.
#   - The default target model (mlx-community/Llama-3.1-8B-Instruct) is the
#     MLX-converted version of meta-llama/Llama-3.1-8B-Instruct.
#   - The default draft model (z-lab/LLaMA3.1-8B-Instruct-DFlash-UltraChat)
#     uses MLX-compatible weight names published by the z-lab team.
#
# The script also exports LEARNING_CHAT_BASE_URL for use with ./dev.sh.
# ==============================================================================
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SERVE_DIR="$SCRIPT_DIR/.serve"
mkdir -p "$SERVE_DIR"

# ---- DFlash paths -----------------------------------------------------------
DFLASH_ROOT="${DFLASH_ROOT:-/Users/dev/autobytaste/dflash/repo}"
DFLASH_VENV="${DFLASH_VENV:-$DFLASH_ROOT/.venv}"
DFLASH_PYTHON="$DFLASH_VENV/bin/python"

# ---- Server settings --------------------------------------------------------
DFLASH_HOST="${DFLASH_HOST:-127.0.0.1}"
DFLASH_PORT="${DFLASH_PORT:-8090}"
# Target model for DFlash speculative decoding. This should be an MLX-format model
# supported by mlx-lm.  Set DFLASH_MODEL to your local path or HF model ID.
DFLASH_MODEL="${DFLASH_MODEL:-mlx-community/Llama-3.1-8B-Instruct}"
DFLASH_DRAFT_MODEL="${DFLASH_DRAFT_MODEL:-z-lab/LLaMA3.1-8B-Instruct-DFlash-UltraChat}"
DFLASH_SERVED_MODEL_NAME="${DFLASH_SERVED_MODEL_NAME:-flash}"
DFLASH_BLOCK_SIZE="${DFLASH_BLOCK_SIZE:-0}"
DFLASH_MAX_TOKENS="${DFLASH_MAX_TOKENS:-2048}"
DFLASH_ENABLE_THINKING="${DFLASH_ENABLE_THINKING:-0}"
DFLASH_INSTANCES="${DFLASH_INSTANCES:-1}"
DFLASH_QUEUE_TIMEOUT="${DFLASH_QUEUE_TIMEOUT:-300}"

# Memory settings for auto-sizing (GiB)
DFLASH_MEMORY_PER_INSTANCE_GB="${DFLASH_MEMORY_PER_INSTANCE_GB:-32}"
DFLASH_MEMORY_RESERVE_GB="${DFLASH_MEMORY_RESERVE_GB:-8}"
DFLASH_MAX_INSTANCES="${DFLASH_MAX_INSTANCES:-4}"

# ---- Runtime files ----------------------------------------------------------
PIDFILE="$SERVE_DIR/dflash.pid"
LOGFILE="$SERVE_DIR/dflash.log"
PORTFILE="$SERVE_DIR/dflash.port"

# ---- Colors -----------------------------------------------------------------
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# ---- Helpers ----------------------------------------------------------------
fail()   { echo -e "${RED}error:${NC} $*" >&2; exit 1; }
warn()   { echo -e "${YELLOW}warning:${NC} $*"; }
info()   { echo -e "${BLUE}==>${NC} $*"; }
ok()     { echo -e "${GREEN}ok:${NC} $*"; }

check_prerequisites() {
    command -v python3 >/dev/null 2>&1 || fail "python3 is required"
    command -v curl >/dev/null 2>&1 || fail "curl is required"

    if [[ ! -d "$DFLASH_ROOT" ]]; then
        fail "DFlash root not found at $DFLASH_ROOT. Set DFLASH_ROOT or run setup."
    fi
    if [[ ! -x "$DFLASH_PYTHON" ]]; then
        fail "DFlash venv python not found at $DFLASH_PYTHON. Create the venv first: cd $DFLASH_ROOT && python3 -m venv .venv && .venv/bin/pip install -e '.[mlx]'"
    fi

    # Check that mlx is installed
    if ! "$DFLASH_PYTHON" -c "import mlx" 2>/dev/null; then
        fail "MLX not installed in dflash venv. Run: $DFLASH_VENV/bin/pip install -e '.[mlx]'"
    fi

    # Check model availability
    if [[ "$DFLASH_MODEL" != *"/"* ]] || [[ -d "$DFLASH_MODEL" ]]; then
        # Local path - check existence
        if [[ ! -d "$DFLASH_MODEL" ]]; then
            warn "Target model path not found: $DFLASH_MODEL"
            echo ""
            echo "  To download the models, run:"
            echo "    huggingface-cli download mlx-community/Llama-3.1-8B-Instruct"
            echo "    huggingface-cli download z-lab/LLaMA3.1-8B-Instruct-DFlash-UltraChat"
            echo ""
            echo "  Available MLX models locally:"
            find /Users/dev/.lmstudio/models/lmstudio-community/ -maxdepth 1 -type d 2>/dev/null | sed 's/^/    /' || true
            find /Users/dev/.cache/huggingface/hub/ -maxdepth 1 -type d -name 'models--*' 2>/dev/null | sed 's/.*models--//;s/--/\//g;s/^/    /' || true
            echo ""
            echo "  To use a different model, set DFLASH_MODEL=<path_or_id>"
        fi
    fi
}

is_running() {
    if [[ -f "$PIDFILE" ]]; then
        local pid
        pid="$(cat "$PIDFILE" 2>/dev/null || echo '')"
        if [[ -n "$pid" ]] && ps -p "$pid" >/dev/null 2>&1; then
            return 0
        fi
    fi
    return 1
}

check_port() {
    if lsof -nP -iTCP:"$DFLASH_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
        return 0
    fi
    return 1
}

# ---- Commands ---------------------------------------------------------------

cmd_start() {
    check_prerequisites

    if is_running; then
        local pid
        pid="$(cat "$PIDFILE" 2>/dev/null || echo '')"
        ok "DFlash server is already running (pid=$pid, port=$DFLASH_PORT)"
        echo "  URL: http://$DFLASH_HOST:$DFLASH_PORT/v1"
        echo "  Log: $LOGFILE"
        return 0
    fi

    if check_port; then
        warn "Port $DFLASH_PORT is already in use by another process:"
        lsof -nP -iTCP:"$DFLASH_PORT" -sTCP:LISTEN >&2
        fail "Cannot start DFlash server on port $DFLASH_PORT"
    fi

    info "Starting DFlash MLX server..."
    info "  Target model:  $DFLASH_MODEL"
    info "  Draft model:   $DFLASH_DRAFT_MODEL"
    info "  Served name:   $DFLASH_SERVED_MODEL_NAME"
    info "  Port:          $DFLASH_PORT"
    info "  Instances:     $DFLASH_INSTANCES"

    cd "$DFLASH_ROOT"
    export PYTHONUNBUFFERED=1

    # Build command
    cmd=(
        "$DFLASH_PYTHON" -m dflash.server_mlx
        --host "$DFLASH_HOST"
        --port "$DFLASH_PORT"
        --model "$DFLASH_MODEL"
        --draft-model "$DFLASH_DRAFT_MODEL"
        --served-model-name "$DFLASH_SERVED_MODEL_NAME"
        --max-tokens "$DFLASH_MAX_TOKENS"
        --instances "$DFLASH_INSTANCES"
        --queue-timeout "$DFLASH_QUEUE_TIMEOUT"
    )

    # Optional flags
    if [[ "$DFLASH_BLOCK_SIZE" -gt 0 ]]; then
        cmd+=(--block-size "$DFLASH_BLOCK_SIZE")
    fi
    if [[ "$DFLASH_ENABLE_THINKING" == "1" ]]; then
        cmd+=(--enable-thinking)
    fi
    if [[ "$DFLASH_INSTANCES" == "auto" ]]; then
        cmd+=(--memory-per-instance-gb "$DFLASH_MEMORY_PER_INSTANCE_GB")
        cmd+=(--memory-reserve-gb "$DFLASH_MEMORY_RESERVE_GB")
        cmd+=(--max-instances "$DFLASH_MAX_INSTANCES")
    fi

    # Start server in background
    nohup "${cmd[@]}" > "$LOGFILE" 2>&1 &
    local pid=$!
    echo "$pid" > "$PIDFILE"
    echo "$DFLASH_PORT" > "$PORTFILE"

    # Wait for server to become ready
    local health_url="http://127.0.0.1:${DFLASH_PORT}/v1/health"
    info "Waiting for DFlash server to become ready..."
    local waited=0
    local max_wait=180  # 3 minutes max for model loading
    while [[ $waited -lt $max_wait ]]; do
        if curl -fsS "$health_url" >/dev/null 2>&1; then
            echo ""
            ok "DFlash server is ready (pid=$pid)"
            echo ""
            echo "  Chat API:   http://$DFLASH_HOST:$DFLASH_PORT/v1/chat/completions"
            echo "  Health:     http://$DFLASH_HOST:$DFLASH_PORT/v1/health"
            echo "  Model:      $DFLASH_SERVED_MODEL_NAME"
            echo "  Log:        $LOGFILE"
            echo ""
            echo "  To use with pronunciation plugin, set:"
            echo "    export LEARNING_CHAT_BASE_URL=http://127.0.0.1:$DFLASH_PORT"
            echo "    export LEARNING_CHAT_MODEL=$DFLASH_SERVED_MODEL_NAME"
            echo ""
            return 0
        fi
        if ! ps -p "$pid" >/dev/null 2>&1; then
            echo ""
            fail "DFlash server exited during startup. Check log: $LOGFILE"
            tail -20 "$LOGFILE" >&2 || true
        fi
        sleep 2
        waited=$((waited + 2))
        # Show progress
        if [[ $((waited % 10)) -eq 0 ]]; then
            echo -n "  (waited ${waited}s)..."
        fi
    done

    fail "DFlash server did not become ready within ${max_wait}s. Check log: $LOGFILE"
}

cmd_stop() {
    if ! is_running; then
        if [[ -f "$PIDFILE" ]]; then
            rm -f "$PIDFILE"
        fi
        info "DFlash server is not running."
        return 0
    fi

    local pid
    pid="$(cat "$PIDFILE" 2>/dev/null || echo '')"
    info "Stopping DFlash server (pid=$pid)..."
    kill "$pid" 2>/dev/null || true
    for i in $(seq 1 20); do
        if ! ps -p "$pid" >/dev/null 2>&1; then
            break
        fi
        sleep 0.25
    done
    if ps -p "$pid" >/dev/null 2>&1; then
        warn "Force-killing DFlash server (pid=$pid)..."
        kill -9 "$pid" 2>/dev/null || true
    fi
    rm -f "$PIDFILE"
    ok "DFlash server stopped."
}

cmd_restart() {
    cmd_stop
    sleep 1
    cmd_start
}

cmd_status() {
    echo "=== DFlash Server Status ==="
    echo ""

    if is_running; then
        local pid
        pid="$(cat "$PIDFILE" 2>/dev/null || echo '')"
        local port="${DFLASH_PORT:-$(cat "$PORTFILE" 2>/dev/null || echo '8090')}"
        echo -e "  Status:  ${GREEN}RUNNING${NC}"
        echo "  PID:     $pid"
        echo "  Port:    $port"
        echo "  URL:     http://$DFLASH_HOST:$port/v1"
        echo "  Model:   $DFLASH_SERVED_MODEL_NAME"
        echo "  Log:     $LOGFILE"

        # Fetch health info
        if curl -fsS "http://127.0.0.1:${port}/v1/health" >/dev/null 2>&1; then
            echo ""
            echo "  Health check:"
            curl -s "http://127.0.0.1:${port}/v1/health" | python3 -m json.tool 2>/dev/null | sed 's/^/    /' || true
        fi
    else
        echo -e "  Status:  ${RED}STOPPED${NC}"
        if [[ -f "$PIDFILE" ]]; then
            echo "  (stale PID file: $(cat "$PIDFILE" 2>/dev/null || echo '?'))"
        fi
        if check_port; then
            echo ""
            echo -e "  ${YELLOW}Port $DFLASH_PORT is in use by another process:${NC}"
            lsof -nP -iTCP:"$DFLASH_PORT" -sTCP:LISTEN | sed 's/^/    /' || true
        fi
    fi

    echo ""
    echo "--- DFlash Configuration ---"
    echo "  DFLASH_ROOT:       $DFLASH_ROOT"
    echo "  DFLASH_MODEL:      $DFLASH_MODEL"
    echo "  DFLASH_DRAFT_MODEL: $DFLASH_DRAFT_MODEL"
    echo "  DFLASH_PORT:       $DFLASH_PORT"
    echo "  DFLASH_INSTANCES:  $DFLASH_INSTANCES"
    echo ""
    echo "--- Plugin Integration ---"
    echo "  LEARNING_CHAT_BASE_URL=http://127.0.0.1:${DFLASH_PORT:-8090}"
    echo "  LEARNING_CHAT_MODEL=$DFLASH_SERVED_MODEL_NAME"
}

cmd_config() {
    echo "=== DFlash Configuration ==="
    echo ""
    echo "# Server"
    echo "DFLASH_ROOT=$DFLASH_ROOT"
    echo "DFLASH_VENV=$DFLASH_VENV"
    echo "DFLASH_HOST=$DFLASH_HOST"
    echo "DFLASH_PORT=$DFLASH_PORT"
    echo ""
    echo "# Models"
    echo "DFLASH_MODEL=$DFLASH_MODEL"
    echo "DFLASH_DRAFT_MODEL=$DFLASH_DRAFT_MODEL"
    echo "DFLASH_SERVED_MODEL_NAME=$DFLASH_SERVED_MODEL_NAME"
    echo ""
    echo "# Inference"
    echo "DFLASH_BLOCK_SIZE=$DFLASH_BLOCK_SIZE"
    echo "DFLASH_MAX_TOKENS=$DFLASH_MAX_TOKENS"
    echo "DFLASH_ENABLE_THINKING=$DFLASH_ENABLE_THINKING"
    echo ""
    echo "# Scaling"
    echo "DFLASH_INSTANCES=$DFLASH_INSTANCES"
    echo "DFLASH_MEMORY_PER_INSTANCE_GB=$DFLASH_MEMORY_PER_INSTANCE_GB"
    echo "DFLASH_MEMORY_RESERVE_GB=$DFLASH_MEMORY_RESERVE_GB"
    echo "DFLASH_MAX_INSTANCES=$DFLASH_MAX_INSTANCES"
    echo "DFLASH_QUEUE_TIMEOUT=$DFLASH_QUEUE_TIMEOUT"
    echo ""
    echo "# Plugin Integration"
    echo "export LEARNING_CHAT_BASE_URL=http://127.0.0.1:$DFLASH_PORT"
    echo "export LEARNING_CHAT_MODEL=$DFLASH_SERVED_MODEL_NAME"
}

# ---- Dispatch ---------------------------------------------------------------
case "${1:-}" in
    start)    cmd_start ;;
    stop)     cmd_stop ;;
    restart)  cmd_restart ;;
    status)   cmd_status ;;
    config)   cmd_config ;;
    -h|--help)
        sed -n '2,/^set -euo/p' "$0" | head -n -1
        exit 0
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|config}"
        echo ""
        echo "  start   Start DFlash MLX server for pronunciation plugin"
        echo "  stop    Stop DFlash server"
        echo "  restart Restart DFlash server"
        echo "  status  Check DFlash server and integration status"
        echo "  config  Print current configuration"
        exit 1
        ;;
esac
