#!/usr/bin/env bash
# ==============================================================================
# deploy.sh — Build Docker image and/or deploy to remote server
# ==============================================================================
# Usage:
#   ./deploy.sh                        # Build Docker image (pronunciation-mcp:local)
#   ./deploy.sh build myrepo:v1        # Build with custom tag
#   ./deploy.sh push myrepo:v1         # Build + push to registry
#   ./deploy.sh remote user@host       # Build Linux binary + scp + restart on remote
#   ./deploy.sh remote user@host --skip-build  # Deploy pre-built binary only
# ==============================================================================
set -euo pipefail

fail() { echo "error: $*" >&2; exit 1; }
info() { echo "==> $*"; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$SCRIPT_DIR"
REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
REPO_ROOT="$(cd "$REPO_GO_DIR/.." && pwd)"
REMOTE_DIR="~/pronunciation-mcp"

# ==============================================================================
# Docker build
# ==============================================================================
cmd_docker_build() {
  local tag="${1:-pronunciation-mcp:local}"
  command -v docker >/dev/null 2>&1 || fail "docker is not installed or not on PATH"
  [[ -f "$REPO_ROOT/go/go.mod" ]] || fail "could not locate repository root"

  info "Building Docker image: $tag"
  exec docker build \
    -f "$REPO_ROOT/go/plugins/pronunciation-mcp/Dockerfile" \
    -t "$tag" \
    "$REPO_ROOT"
}

# ==============================================================================
# Docker build + push
# ==============================================================================
cmd_docker_push() {
  local tag="${1:-}"
  [[ -n "$tag" ]] || fail "Usage: $0 push <image-tag>"
  cmd_docker_build "$tag"
  info "Pushing $tag..."
  docker push "$tag"
}

# ==============================================================================
# Remote deploy (scp binary + restart)
# ==============================================================================
cmd_remote() {
  local remote="${1:-}"
  local skip_build=false
  local args=("$@")

  # Re-parse to extract --skip-build
  for arg in "${args[@]}"; do
    [[ "$arg" == "--skip-build" ]] && skip_build=true
  done

  [[ -n "$remote" ]] || fail "Usage: $0 remote user@host [--skip-build]"

  local binary_src=""
  local binary_dst="pronunciation-mcp"

  # Determine remote architecture
  info "Detecting remote architecture..."
  local arch
  arch=$(ssh "$remote" "uname -m" 2>/dev/null || echo "x86_64")
  info "Remote architecture: $arch"

  case "$arch" in
    x86_64|amd64)
      binary_src="$PLUGIN_DIR/bin/pronunciation-mcp-linux"
      ;;
    aarch64|arm64)
      binary_src="$PLUGIN_DIR/bin/pronunciation-mcp-linux"
      ;;
    *)
      binary_src="$PLUGIN_DIR/bin/pronunciation-mcp-linux"
      warn "Unknown arch $arch, trying linux/amd64 binary"
      ;;
  esac

  # Build Linux binary if missing or --skip-build not set
  if [[ "$skip_build" == false ]] && [[ ! -x "$binary_src" ]]; then
    info "Building Linux binary..."
    (cd "$REPO_GO_DIR" && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build \
      -o "$binary_src" ./plugins/pronunciation-mcp)
  fi

  [[ -x "$binary_src" ]] || fail "missing binary: $binary_src"

  # SCP binary to remote
  info "Copying binary to $remote:$REMOTE_DIR/bin/..."
  ssh "$remote" "mkdir -p $REMOTE_DIR/bin"
  scp "$binary_src" "$remote:$REMOTE_DIR/bin/$binary_dst"

  # Stop old proxy, start new one
  info "Restarting proxy on $remote..."
  ssh "$remote" bash -s -- <<'REMOTE'
    set -euo pipefail
    cd ~/pronunciation-mcp

    # Kill old
    pkill -f 'pronunciation-mcp' 2>/dev/null || true
    sleep 1

    # Load auth from config.json if available, else use env defaults
    export PRONUNCIATION_VENV_DIR="${PRONUNCIATION_VENV_DIR:-$HOME/pronunciation-mcp/python/.venv}"
    export PRONUNCIATION_MCP_TRANSPORT=http
    export PRONUNCIATION_HTTP_SERVE_UI=1
    export PRONUNCIATION_HTTP_UI_DIR="${PRONUNCIATION_HTTP_UI_DIR:-$HOME/pronunciation-mcp/ui/dist}"

    # Load auth from config.json
    if [[ -f config.json ]]; then
      AUTH_USER=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('username', 'teacher'))" 2>/dev/null || echo "teacher")
      AUTH_PASS_HASH=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('password_sha256', ''))" 2>/dev/null || echo "")
      AUTH_MODE=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('mode', 'basic'))" 2>/dev/null || echo "basic")
      CF_DOMAIN=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('cloudflare', {}).get('access_auth_domain', ''))" 2>/dev/null || echo "")
      CF_AUD=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('cloudflare', {}).get('policy_audience', ''))" 2>/dev/null || echo "")
      CF_TOKEN_ID=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('cloudflare', {}).get('service_token_id', ''))" 2>/dev/null || echo "")
      CF_TOKEN_SECRET=$(python3 -c "import json; print(json.load(open('config.json')).get('auth', {}).get('cloudflare', {}).get('service_token_secret', ''))" 2>/dev/null || echo "")
      CF_TRUST=$(python3 -c "import json; print('1' if json.load(open('config.json')).get('auth', {}).get('cloudflare', {}).get('trust_proxy', False) else '0')" 2>/dev/null || echo "0")

      # Basic Auth
      [[ -n "$AUTH_USER" ]] && export PRONUNCIATION_AUTH_USERNAME="$AUTH_USER"
      [[ -n "$AUTH_PASS_HASH" ]] && export PRONUNCIATION_AUTH_PASSWORD_SHA256="$AUTH_PASS_HASH"
      # Auth mode
      [[ -n "$AUTH_MODE" ]] && export PRONUNCIATION_AUTH_MODE="$AUTH_MODE"
      # Cloudflare Zero Trust
      [[ -n "$CF_DOMAIN" ]] && export PRONUNCIATION_CF_ACCESS_AUTH_DOMAIN="$CF_DOMAIN"
      [[ -n "$CF_AUD" ]] && export PRONUNCIATION_CF_POLICY_AUDIENCE="$CF_AUD"
      [[ -n "$CF_TOKEN_ID" ]] && export PRONUNCIATION_CF_SERVICE_TOKEN_ID="$CF_TOKEN_ID"
      [[ -n "$CF_TOKEN_SECRET" ]] && export PRONUNCIATION_CF_SERVICE_TOKEN_SECRET="$CF_TOKEN_SECRET"
      [[ -n "$CF_TRUST" ]] && export PRONUNCIATION_CF_TRUST_PROXY="$CF_TRUST"
    fi

    nohup ./bin/pronunciation-mcp serve > /tmp/proxy.log 2>&1 &
    sleep 3

    echo "=== Verify ==="
    if curl -sf -o /dev/null http://127.0.0.1:18766/health 2>/dev/null; then
      echo "Health check: OK"
    else
      echo "Health check: FAILED (check /tmp/proxy.log)"
    fi
    echo "Done"
REMOTE

  info "Remote deployment complete: $remote"
}

# ==============================================================================
# Dispatch
# ==============================================================================
case "${1:-}" in
  build)
    shift
    cmd_docker_build "${1:-}"
    ;;
  push)
    shift
    cmd_docker_push "${1:-}"
    ;;
  remote)
    shift
    cmd_remote "$@"
    ;;
  -h|--help)
    sed -n '2,/^set -euo/p' "$0" | head -n -1
    exit 0
    ;;
  *)
    cmd_docker_build "$@"
    ;;
esac
