#!/usr/bin/env bash
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:$PATH"

ROOT_DIR="/Users/dev/autobytaste/taste-code"
cd "$ROOT_DIR"

SCRIPT_DIR="$ROOT_DIR"
# shellcheck source=scripts/tastecode-env.sh
source "$ROOT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$ROOT_DIR"

APP_DIR="$TASTECODE_FLUTTER_APP_DIR"
RUNTIME_DIR="$TASTECODE_RUNTIME_DIR"
RUNTIME_BIN="${TASTECODE_RUNTIME_BIN:-$TASTECODE_STATE_DIR/tastecode-web}"
PUBLIC_DOMAIN="codes.autobytaste.uk"
PUBLIC_API_BASE="https://${PUBLIC_DOMAIN}"
# Browser builds use the same-origin runtime proxy by default. The proxy avoids
# browser mixed-content/private-network/CORS failures when the upstream transcriber
# is reachable only on a LAN URL such as http://192.168.x.x:8767.
TRANSCRIBER_API_BASE="${TASTECODE_CODES_TRANSCRIBER_API_BASE:-${TASTECODE_VIETNAMESE_TRANSCRIBER_PUBLIC_API_BASE:-/api/transcriber}}"
WEB_BUILD_TIMEOUT_SECONDS="${TASTECODE_CODES_WEB_BUILD_TIMEOUT_SECONDS:-210}"

mkdir -p logs tmp
LOG_FILE="logs/restart-tastecode-codes.log"
exec >> "$LOG_FILE" 2>&1

echo ""
echo "[$(date '+%Y-%m-%d %H:%M:%S %z')] rebuilding TasteCode web runtime + ${PUBLIC_DOMAIN} tunnel"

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

kill_process_tree() {
  local pid="$1"
  local child
  for child in $(pgrep -P "$pid" 2>/dev/null || true); do
    kill_process_tree "$child"
  done
  kill -TERM "$pid" >/dev/null 2>&1 || true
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

artifact_is_fresh() {
  local start_epoch="$1"
  local index_html="$APP_DIR/build/web/index.html"
  local main_js="$APP_DIR/build/web/main.dart.js"
  [[ -s "$index_html" && -s "$main_js" ]] || return 1

  local index_mtime main_mtime artifact_mtime
  index_mtime="$(stat -f %m "$index_html" 2>/dev/null || stat -c %Y "$index_html" 2>/dev/null || printf '0')"
  main_mtime="$(stat -f %m "$main_js" 2>/dev/null || stat -c %Y "$main_js" 2>/dev/null || printf '0')"
  [[ "$index_mtime" =~ ^[0-9]+$ ]] || index_mtime=0
  [[ "$main_mtime" =~ ^[0-9]+$ ]] || main_mtime=0
  artifact_mtime="$index_mtime"
  (( main_mtime > artifact_mtime )) && artifact_mtime="$main_mtime"
  (( artifact_mtime >= start_epoch )) || return 1

  grep -q "$PUBLIC_API_BASE" "$main_js"
  grep -q "$TRANSCRIBER_API_BASE" "$main_js"
}

rebuild_runtime() {
  echo "Building TasteCode runtime: $RUNTIME_BIN"
  mkdir -p "$TASTECODE_STATE_DIR"
  (
    cd "$RUNTIME_DIR"
    go build -o "$RUNTIME_BIN" ./cmd/tastecode
  )
}

rebuild_flutter_web() {
  local build_start_epoch
  build_start_epoch="$(date +%s)"

  echo "Building Flutter web bundle for ${PUBLIC_API_BASE} with transcriber ${TRANSCRIBER_API_BASE}"
  (
    cd "$APP_DIR"
    flutter config --enable-web >/dev/null 2>&1 || true
    flutter pub get
    flutter build web \
      --release \
      --no-wasm-dry-run \
      --dart-define=TASTECODE_API_BASE="$PUBLIC_API_BASE" \
      --dart-define=TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE="$TRANSCRIBER_API_BASE"
  ) &
  local build_pid=$!

  local deadline=$((SECONDS + WEB_BUILD_TIMEOUT_SECONDS))
  while kill -0 "$build_pid" >/dev/null 2>&1; do
    if (( SECONDS >= deadline )); then
      if artifact_is_fresh "$build_start_epoch"; then
        echo "warning: Flutter build timed out after ${WEB_BUILD_TIMEOUT_SECONDS}s, but fresh ${PUBLIC_DOMAIN} artifacts exist; stopping stuck build children and continuing"
        kill_process_tree "$build_pid"
        sleep 2
        kill -KILL "$build_pid" >/dev/null 2>&1 || true
        wait "$build_pid" >/dev/null 2>&1 || true
        return 0
      fi

      echo "error: Flutter build timed out before fresh ${PUBLIC_DOMAIN} artifacts were available" >&2
      kill_process_tree "$build_pid"
      sleep 2
      kill -KILL "$build_pid" >/dev/null 2>&1 || true
      wait "$build_pid" >/dev/null 2>&1 || true
      return 1
    fi
    sleep 2
  done

  wait "$build_pid"
  artifact_is_fresh "$build_start_epoch"
}

write_codes_tunnel_config() {
  local credentials_file="${TASTECODE_CODES_CLOUDFLARED_CREDENTIALS_FILE:-$HOME/.cloudflared/b04e797f-8aed-4bc5-ae1b-e244ba7df264.json}"
  cat > tmp/cloudflared-tastecode-codes.yml <<EOF
tunnel: b04e797f-8aed-4bc5-ae1b-e244ba7df264
credentials-file: ${credentials_file}

ingress:
  - hostname: ${PUBLIC_DOMAIN}
    path: /api/*
    service: http://127.0.0.1:8765
    originRequest:
      connectTimeout: 10s
      tlsTimeout: 10s
      tcpKeepAlive: 30s
      noHappyEyeballs: true
      httpHostHeader: ${PUBLIC_DOMAIN}
  - hostname: ${PUBLIC_DOMAIN}
    service: http://127.0.0.1:8782
    originRequest:
      connectTimeout: 10s
      tlsTimeout: 10s
      tcpKeepAlive: 30s
      noHappyEyeballs: true
      httpHostHeader: ${PUBLIC_DOMAIN}
  - service: http_status:404
EOF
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

rebuild_runtime
rebuild_flutter_web
write_codes_tunnel_config

# Start the local TasteCode runtime directly from the freshly rebuilt binary, plus a
# cache-busted local copy of the freshly rebuilt Flutter web bundle.
echo "Starting TasteCode web runtime screen: tastecode-web-local"
screen -dmS tastecode-web-local bash -lc 'cd /Users/dev/autobytaste/taste-code; mkdir -p logs; source scripts/tastecode-env.sh; init_tastecode_paths "$PWD"; load_env_file "$TASTECODE_RUNTIME_DIR/.env"; export TASTECODE_ADMIN_USER="${TASTECODE_ADMIN_USER:-admin}"; if [[ -z "${TASTECODE_ADMIN_PASSWORD:-}" ]]; then mkdir -p "$TASTECODE_CONFIG_DIR"; if [[ ! -f "$TASTECODE_CONFIG_DIR/admin-password" ]]; then openssl rand -base64 24 > "$TASTECODE_CONFIG_DIR/admin-password"; fi; export TASTECODE_ADMIN_PASSWORD="$(cat "$TASTECODE_CONFIG_DIR/admin-password")"; fi; export TASTECODE_SHARED_SECRET="${TASTECODE_SHARED_SECRET:-}"; export TASTECODE_CF_ACCESS_CLIENT_ID="${TASTECODE_CF_ACCESS_CLIENT_ID:-}"; export TASTECODE_CF_ACCESS_CLIENT_SECRET="${TASTECODE_CF_ACCESS_CLIENT_SECRET:-}"; export TASTECODE_LICENSE_DISABLED=1; "$TASTECODE_STATE_DIR/tastecode-web" web --host 127.0.0.1 --port 8765 --no-tunnel > logs/tastecode-web-local-api.log 2>&1 & api=$!; python3 scripts/cache-bust-server.py 127.0.0.1 8780 clients/flutter/tastecode_ui/build/web > logs/tastecode-web-local-static.log 2>&1 & web=$!; trap "kill $api $web >/dev/null 2>&1 || true" INT TERM EXIT; wait'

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
if curl -fsS --max-time 10 "https://${PUBLIC_DOMAIN}/" >/dev/null 2>&1; then
  echo "${PUBLIC_DOMAIN} is reachable"
else
  echo "warning: ${PUBLIC_DOMAIN} was not reachable yet; check logs/cloudflared-tastecode-codes.log"
fi

echo "Active TasteCode screen sessions:"
(screen -ls 2>/dev/null || true) | grep -E 'tastecode-(web-local|codes-web|codes-tunnel)' || true

echo "[$(date '+%Y-%m-%d %H:%M:%S %z')] rebuild/restart complete"
