#!/usr/bin/env bash
# deploy-fix.sh — Copy updated binary and restart the pronunciation proxy
# on the remote server. Run this from the local development machine.
#
# Usage:
#   SSH_HOST=user@server-ip-or-host ./deploy-fix.sh
#
# Or just run the commands below on the remote server directly.

set -euo pipefail

REMOTE="${SSH_HOST:-}"
BINARY="bin/pronunciation-mcp-linux-amd64"
REMOTE_DIR="~/pronunciation-mcp"

if [ -z "$REMOTE" ]; then
  echo "Usage: SSH_HOST=user@host ./deploy-fix.sh"
  echo ""
  echo "Or run these commands directly on the remote server:"
  echo ""
  echo "  # 1. Build locally, or just use the pre-built binary"
  echo "  cd ~/pronunciation-mcp"
  echo ""
  echo "  # 2. Stop the old proxy"
  echo "  pkill -f 'pronunciation-mcp' 2>/dev/null || true"
  echo "  sleep 1"
  echo ""
  echo "  # 3. Replace the binary (copy from local machine)" 
  echo "  # scp bin/pronunciation-mcp-linux-amd64 \$REMOTE:~/pronunciation-mcp/bin/pronunciation-mcp"
  echo ""
  echo "  # 4. Start with all fixes"
  echo '  cd ~/pronunciation-mcp'
  echo '  pkill -f pronunciation-mcp 2>/dev/null || true'
  echo '  sleep 1'
  echo '  export PRONUNCIATION_VENV_DIR="$HOME/pronunciation-mcp/python/.venv"'
  echo '  export PRONUNCIATION_MCP_TRANSPORT=http'
  echo '  export PRONUNCIATION_HTTP_SERVE_UI=1'
  echo '  export PRONUNCIATION_HTTP_UI_DIR="$HOME/pronunciation-mcp/ui/dist"'
  echo '  export PRONUNCIATION_AUTH_USERNAME=teacher'
  echo '  export PRONUNCIATION_AUTH_PASSWORD_SHA256=808239727725960f0905042c0198369fdc5a3de2aeb853d297d7fc0b9cce121e'
  echo '  nohup ./bin/pronunciation-mcp serve > /tmp/proxy.log 2>&1 &'
  echo '  sleep 3'
  echo '  echo "=== Verify ==="'
  echo '  curl -sf -u teacher:test http://127.0.0.1:18766/health'
  echo '  echo ""'
  echo '  echo "Done"'
  exit 1
fi

echo "=== Deploying fixed binary to $REMOTE ==="

# Determine remote architecture
ARCH=$(ssh "$REMOTE" "uname -m" 2>/dev/null || echo "x86_64")
echo "Remote architecture: $ARCH"

case "$ARCH" in
  x86_64|amd64)
    BINARY="bin/pronunciation-mcp-linux-amd64"
    ;;
  aarch64|arm64)
    BINARY="bin/pronunciation-mcp-linux-arm64"
    ;;
  *)
    echo "Unknown arch: $ARCH, trying amd64"
    BINARY="bin/pronunciation-mcp-linux-amd64"
    ;;
esac

echo "Using binary: $BINARY"

# Copy binary
scp "$BINARY" "$REMOTE:$REMOTE_DIR/bin/pronunciation-mcp"

# Restart
ssh "$REMOTE" << 'EOF'
  set -euo pipefail
  cd ~/pronunciation-mcp
  pkill -f pronunciation-mcp 2>/dev/null || true
  sleep 1
  export PRONUNCIATION_VENV_DIR="$HOME/pronunciation-mcp/python/.venv"
  export PRONUNCIATION_MCP_TRANSPORT=http
  export PRONUNCIATION_HTTP_SERVE_UI=1
  export PRONUNCIATION_HTTP_UI_DIR="$HOME/pronunciation-mcp/ui/dist"
  export PRONUNCIATION_AUTH_USERNAME=teacher
  export PRONUNCIATION_AUTH_PASSWORD_SHA256=808239727725960f0905042c0198369fdc5a3de2aeb853d297d7fc0b9cce121e
  nohup ./bin/pronunciation-mcp serve > /tmp/proxy.log 2>&1 &
  sleep 3
  echo "=== Verify ==="
  curl -sf -u teacher:test http://127.0.0.1:18766/health || echo "Health check failed"
  echo ""
  echo "Done"
EOF

echo "=== Deployment complete ==="
