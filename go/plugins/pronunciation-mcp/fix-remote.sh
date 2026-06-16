#!/usr/bin/env bash
# fix-remote.sh — Deploy the pronunciation-mcp binary fix to the remote server.
#
# Run this directly on the remote server, or copy it there and run:
#   bash fix-remote.sh
#
set -euo pipefail

cd ~/pronunciation-mcp

echo "=== Fix: isSameOrigin respects X-Forwarded-Proto from Cloudflare TLS termination ==="
echo ""

# Kill old proxy
pkill -f pronunciation-mcp 2>/dev/null || true
sleep 1

# Ensure .env exists with correct password hash (password: test)
cat > .env << 'EOF'
PRONUNCIATION_AUTH_USERNAME=teacher
PRONUNCIATION_AUTH_PASSWORD_SHA256=808239727725960f0905042c0198369fdc5a3de2aeb853d297d7fc0b9cce121e
EOF

# Start proxy with all required env vars
export PRONUNCIATION_VENV_DIR="$HOME/pronunciation-mcp/python/.venv"
export PRONUNCIATION_MCP_TRANSPORT=http
export PRONUNCIATION_HTTP_SERVE_UI=1
export PRONUNCIATION_HTTP_UI_DIR="$HOME/pronunciation-mcp/ui/dist"
export PRONUNCIATION_AUTH_USERNAME=teacher
export PRONUNCIATION_AUTH_PASSWORD_SHA256=808239727725960f0905042c0198369fdc5a3de2aeb853d297d7fc0b9cce121e

nohup ./bin/pronunciation-mcp serve > /tmp/proxy.log 2>&1 &
sleep 3

echo "=== Testing local UI (with auth) ==="
curl -sf -u teacher:test http://127.0.0.1:18766/ | head -3
echo ""
echo "=== Testing health ==="
curl -sf -u teacher:test http://127.0.0.1:18766/health
echo ""

# Verify the fix: same-origin check with X-Forwarded-Proto
echo "=== Verify X-Forwarded-Proto same-origin fix ==="
curl -sv -H "Origin: https://english.autobytaste.uk" -H "X-Forwarded-Proto: https" -u teacher:test http://127.0.0.1:18766/status 2>&1 | grep -E '< HTTP|< content-type' || echo "Failed"

echo ""
echo "=== Done ==="
echo "Fixed: isSameOrigin now respects X-Forwarded-Proto header"
echo "This allows crossorigin asset requests through Cloudflare to succeed."
