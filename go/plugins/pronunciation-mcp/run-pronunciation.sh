#!/usr/bin/env bash
set -euo pipefail

cd "$HOME/pronunciation-mcp"

# Clean up any existing processes
pkill -f 'pronunciation_api' 2>/dev/null || true
pkill -f 'pronunciation-mcp' 2>/dev/null || true
pkill -f 'cloudflared' 2>/dev/null || true
sleep 1

# Setup .env with fixed credentials (password: test)
cat > .env << EOF
PRONUNCIATION_AUTH_USERNAME=teacher
PRONUNCIATION_AUTH_PASSWORD_SHA256=1ce07f583a313ef706fea6f0257a93d10766d4687c3732d4df2551d437afe0d7
EOF

# Start services with NO_TUNNEL - we'll add cloudflare tunnel separately
PRONUNCIATION_VENV_DIR="$HOME/pronunciation-mcp/python/.venv" \
NO_TUNNEL=1 \
PRONUNCIATION_DOWNLOAD_MODE=all \
bash start.sh > /tmp/pronunciation-services.log 2>&1 &
SERVICES_PID=$!
echo "Services PID: $SERVICES_PID"

# Wait for API to be healthy
echo "Waiting for API..."
for i in $(seq 1 60); do
  if curl -sf http://127.0.0.1:18765/health > /dev/null 2>&1; then
    echo "API healthy"
    break
  fi
  if [[ $i -eq 60 ]]; then
    echo "API failed to start"
    exit 1
  fi
  sleep 2
done

# Wait for HTTP proxy
echo "Waiting for HTTP proxy..."
for i in $(seq 1 15); do
  if curl -sf -o /dev/null http://127.0.0.1:18766/health 2>&1; then
    echo "HTTP proxy healthy"
    break
  fi
  sleep 1
done

# Start Cloudflare tunnel
echo "Starting Cloudflare tunnel..."
cloudflared tunnel --url http://127.0.0.1:18766 --no-autoupdate > /tmp/cloudflared.log 2>&1 &
TUNNEL_PID=$!
echo "Tunnel PID: $TUNNEL_PID"

# Wait for tunnel URL
sleep 5
if [[ -f /tmp/cloudflared.log ]]; then
  TUNNEL_URL=$(grep -o 'https://[a-zA-Z0-9.-]*\.trycloudflare.com' /tmp/cloudflared.log | head -1)
  echo "Tunnel URL: ${TUNNEL_URL:-still starting...}"
fi

echo ""
echo "=== All Services Running ==="
echo "API:  http://127.0.0.1:18765"
echo "HTTP: http://127.0.0.1:18766"
echo "Auth: teacher / test"
echo "Tunnel: ${TUNNEL_URL:-check /tmp/cloudflared.log}"
echo "Log:  /tmp/pronunciation-services.log"

# Save PIDs
echo "$SERVICES_PID" > /tmp/pronunciation-pids
echo "$TUNNEL_PID" >> /tmp/pronunciation-pids
