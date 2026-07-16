#!/usr/bin/env bash
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:$PATH"

ROOT_DIR="/Users/dev/autobytaste/taste-code"
cd "$ROOT_DIR"

mkdir -p logs tmp
LOG_FILE="logs/restart-tastecode-codes.log"
exec >> "$LOG_FILE" 2>&1

echo ""
echo "[$(date '+%Y-%m-%d %H:%M:%S %z')] restarting TasteCode web runtime + codes.autobytaste.uk tunnel"

if ! command -v screen >/dev/null 2>&1; then
  echo "error: screen is required but was not found on PATH"
  exit 1
fi

if ! command -v cloudflared >/dev/null 2>&1; then
  echo "error: cloudflared is required but was not found on PATH"
  exit 1
fi

stop_screen() {
  local name="$1"
  if (screen -ls 2>/dev/null || true) | grep -q "[.]${name}[[:space:]]"; then
    echo "Stopping screen session: $name"
    screen -S "$name" -X quit || true
  else
    echo "Screen session not running: $name"
  fi
}

stop_managed_processes() {
  echo "Stopping managed TasteCode child processes"
  pkill -TERM -f '/Users/dev/Library/Application Support/TasteCode/tastecode-web web .*--port 8765' || true
  pkill -TERM -f 'bash ./web.sh --no-tunnel --api-base=https://codes.autobytaste.uk' || true
  pkill -TERM -f 'cache-bust-server.py .*127[.]0[.]0[.]1 8780 ' || true
  pkill -TERM -f 'cache-bust-server.py .*0[.]0[.]0[.]0 8780 ' || true
  pkill -TERM -f 'cache-bust-server.py .*127[.]0[.]0[.]1 8782 ' || true
  pkill -TERM -f 'cloudflared tunnel --config tmp/cloudflared-tastecode-codes.yml run' || true
}

wait_port_closed() {
  local port="$1"
  local deadline=$((SECONDS + ${2:-30}))
  while lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1; do
    if (( SECONDS >= deadline )); then
      echo "warning: port $port still listening after wait"
      return 1
    fi
    sleep 1
  done
}

wait_http() {
  local url="$1"
  local deadline=$((SECONDS + ${2:-90}))
  while true; do
    if curl -fsS --max-time 3 "$url" >/dev/null 2>&1; then
      return 0
    fi
    if (( SECONDS >= deadline )); then
      echo "warning: timed out waiting for $url"
      return 1
    fi
    sleep 2
  done
}

# Stop only the managed TasteCode web/codes sessions. Do not touch unrelated tunnels.
stop_screen tastecode-codes-tunnel
stop_screen tastecode-codes-web
stop_screen tastecode-web-local
stop_managed_processes

# Give child processes a chance to exit and release ports.
wait_port_closed 8782 30 || true
wait_port_closed 8780 30 || true
wait_port_closed 8765 30 || true
sleep 2

# Start the local TasteCode web runtime. This rebuilds the Flutter web bundle and starts the
# runtime API on 127.0.0.1:8765 plus the local web UI on 127.0.0.1:8780.
echo "Starting TasteCode web runtime screen: tastecode-web-local"
screen -dmS tastecode-web-local bash -lc 'cd /Users/dev/autobytaste/taste-code && : > logs/tastecode-web-local.log && exec bash ./web.sh --no-tunnel --api-base=https://codes.autobytaste.uk > logs/tastecode-web-local.log 2>&1'

wait_http "http://127.0.0.1:8765/api/health" 180 || true
wait_http "http://127.0.0.1:8780/" 180 || true

# Expose the same built web app on the codes origin port used by tmp/cloudflared-tastecode-codes.yml.
echo "Starting codes web static screen: tastecode-codes-web"
screen -dmS tastecode-codes-web bash -lc 'cd /Users/dev/autobytaste/taste-code && exec python3 scripts/cache-bust-server.py 127.0.0.1 8782 clients/flutter/tastecode_ui/build/web > logs/tastecode-codes-web-static.log 2>&1'

wait_http "http://127.0.0.1:8782/" 60 || true

# Start the named Cloudflare tunnel for codes.autobytaste.uk.
echo "Starting codes tunnel screen: tastecode-codes-tunnel"
screen -dmS tastecode-codes-tunnel bash -lc 'cd /Users/dev/autobytaste/taste-code && exec cloudflared tunnel --config tmp/cloudflared-tastecode-codes.yml run > logs/cloudflared-tastecode-codes.log 2>&1'

sleep 8
if curl -fsS --max-time 10 "https://codes.autobytaste.uk/" >/dev/null 2>&1; then
  echo "codes.autobytaste.uk is reachable"
else
  echo "warning: codes.autobytaste.uk was not reachable yet; check logs/cloudflared-tastecode-codes.log"
fi

echo "Active TasteCode screen sessions:"
(screen -ls 2>/dev/null || true) | grep -E 'tastecode-(web-local|codes-web|codes-tunnel)' || true

echo "[$(date '+%Y-%m-%d %H:%M:%S %z')] restart complete"
