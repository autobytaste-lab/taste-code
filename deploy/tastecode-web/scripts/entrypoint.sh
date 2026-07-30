#!/usr/bin/env bash
set -euo pipefail

: "${TASTECODE_WEB_HOST:=127.0.0.1}"
: "${TASTECODE_WEB_PORT:=8765}"
: "${TASTECODE_CONFIG_DIR:=/etc/tastecode}"
: "${TASTECODE_STATE_DIR:=/var/lib/tastecode}"
: "${TASTECODE_RUNTIME_DIR:=/var/lib/tastecode/runtime}"
: "${TASTECODE_TUNNEL_MODE:=off}"
: "${TASTECODE_MONITOR_MODE:=off}"
: "${TASTECODE_FIRECRAWL_MODE:=off}"
: "${TASTECODE_LICENSE_DISABLED:=0}"
: "${TASTECODE_CONFIG_HOME:=${TASTECODE_CONFIG_DIR}}"
: "${TASTECODE_SESSION_PERSISTENCE_BACKEND:=badger}"
: "${TASTECODE_SESSION_PERSISTENCE_BADGER_PATH:=${TASTECODE_STATE_DIR}/badger-sessions-web}"
: "${TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH:=${TASTECODE_STATE_DIR}/sessions.sqlite}"

export HOME="$TASTECODE_STATE_DIR"
export TASTECODE_WEB_HOST TASTECODE_WEB_PORT TASTECODE_CONFIG_DIR TASTECODE_CONFIG_HOME TASTECODE_STATE_DIR
export TASTECODE_RUNTIME_DIR TASTECODE_TUNNEL_MODE TASTECODE_MONITOR_MODE TASTECODE_FIRECRAWL_MODE
export TASTECODE_LICENSE_DISABLED TASTECODE_SESSION_PERSISTENCE_BACKEND
export TASTECODE_SESSION_PERSISTENCE_BADGER_PATH TASTECODE_SESSION_PERSISTENCE_SQLITE_PATH

mkdir -p "$TASTECODE_CONFIG_DIR" "$TASTECODE_STATE_DIR" "$TASTECODE_RUNTIME_DIR"
mkdir -p /run/nginx /var/cache/nginx/client_temp /var/cache/nginx/proxy_temp /var/cache/nginx/fastcgi_temp /var/cache/nginx/uwsgi_temp /var/cache/nginx/scgi_temp
cd "$TASTECODE_STATE_DIR"

if [[ -z "${TASTECODE_ADMIN_PASSWORD:-}" ]]; then
  if [[ ! -f "$TASTECODE_CONFIG_DIR/admin-password" ]]; then
    umask 077
    if command -v openssl >/dev/null 2>&1; then
      openssl rand -base64 32 > "$TASTECODE_CONFIG_DIR/admin-password"
    else
      tr -dc 'A-Za-z0-9' </dev/urandom | head -c 48 > "$TASTECODE_CONFIG_DIR/admin-password"
      printf '\n' >> "$TASTECODE_CONFIG_DIR/admin-password"
    fi
  fi
  export TASTECODE_ADMIN_PASSWORD="$(cat "$TASTECODE_CONFIG_DIR/admin-password")"
fi
export TASTECODE_ADMIN_USER="${TASTECODE_ADMIN_USER:-admin}"

# Keep the API private to this container. nginx is the only public listener.
tastecode-web web \
  --host "$TASTECODE_WEB_HOST" \
  --port "$TASTECODE_WEB_PORT" \
  --no-tunnel \
  > "$TASTECODE_STATE_DIR/api-server.log" 2>&1 &
api_pid="$!"

cleanup() {
  nginx -s quit >/dev/null 2>&1 || true
  kill "$api_pid" >/dev/null 2>&1 || true
  wait "$api_pid" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

for _ in $(seq 1 80); do
  if ! kill -0 "$api_pid" >/dev/null 2>&1; then
    echo "tastecode-web API exited early" >&2
    tail -100 "$TASTECODE_STATE_DIR/api-server.log" >&2 || true
    exit 1
  fi
  if curl -fsS "http://127.0.0.1:${TASTECODE_WEB_PORT}/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

nginx -g 'daemon off;' &
nginx_pid="$!"
wait -n "$api_pid" "$nginx_pid"
