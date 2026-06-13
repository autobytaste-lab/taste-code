#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=common.sh
source "$SCRIPT_DIR/common.sh"
ROOT="$(release_repo_root)"

usage() {
  cat <<EOF_USAGE
Usage:
  $0 [options]

Serve a built TasteCode web release locally, including the bundled runtime API.
If the release output directory does not exist, it is built first via release.sh web.

Options:
  --release-dir DIR     Web release directory to serve. Default: dist/releases/web
  --api-host HOST       Runtime API listen host. Default: 127.0.0.1
  --api-port PORT       Runtime API listen port. Default: 8765
  --web-host HOST       Static web listen host. Default: 127.0.0.1
  --web-port PORT       Static web listen port. Default: 8780
  --api-base URL        API base to embed if a build is needed. Default: http://127.0.0.1:8765
  --rebuild             Always rebuild the web release before serving
  --no-runtime          Serve only static web files; do not start bundled runtime API
  -- [build args]       Extra args passed to release.sh web when building
  -h, --help            Show this help

Examples:
  ./release.sh web-serve
  ./release.sh web-serve --rebuild
  ./release.sh web-serve --web-host 0.0.0.0 --web-port 8080
EOF_USAGE
}

release_dir="${TASTECODE_RELEASE_WEB_DIR:-$ROOT/dist/releases/web}"
api_host="${TASTECODE_RELEASE_API_HOST:-127.0.0.1}"
api_port="${TASTECODE_RELEASE_API_PORT:-8765}"
web_host="${TASTECODE_RELEASE_WEB_HOST:-127.0.0.1}"
web_port="${TASTECODE_RELEASE_WEB_PORT:-8780}"
api_base="${TASTECODE_API_BASE:-}"
rebuild=0
start_runtime=1
build_args=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --release-dir) release_dir="${2:?--release-dir requires a value}"; shift 2 ;;
    --api-host) api_host="${2:?--api-host requires a value}"; shift 2 ;;
    --api-port) api_port="${2:?--api-port requires a value}"; shift 2 ;;
    --web-host) web_host="${2:?--web-host requires a value}"; shift 2 ;;
    --web-port) web_port="${2:?--web-port requires a value}"; shift 2 ;;
    --api-base) api_base="${2:?--api-base requires a value}"; shift 2 ;;
    --rebuild) rebuild=1; shift ;;
    --no-runtime) start_runtime=0; shift ;;
    -h|--help) usage; exit 0 ;;
    --) shift; build_args+=("$@"); break ;;
    *) build_args+=("$1"); shift ;;
  esac
done

if [[ -z "$api_base" ]]; then
  api_base="http://127.0.0.1:${api_port}"
fi

release_require_command python3 "Install Python 3 to serve static release files."

if [[ "$rebuild" == "1" || ! -f "$release_dir/index.html" ]]; then
  echo "==> Building TasteCode web release for local serving"
  "$ROOT/release.sh" web \
    --api-base "$api_base" \
    --output-dir "$release_dir" \
    ${build_args[@]+"${build_args[@]}"}
fi

[[ -f "$release_dir/index.html" ]] || release_error "web release index.html not found: $release_dir/index.html"

runtime_bin="$release_dir/tastecode-runtime/tastecode"
if [[ "$start_runtime" == "1" ]]; then
  [[ -x "$runtime_bin" ]] || release_error "bundled runtime executable not found or not executable: $runtime_bin"
fi

port_open() {
  local host="$1"
  local port="$2"
  python3 - "$host" "$port" <<'PY'
import socket
import sys

host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET6 if ":" in host else socket.AF_INET, socket.SOCK_STREAM)
sock.settimeout(0.35)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
finally:
    sock.close()
PY
}

wait_for_port() {
  local name="$1"
  local host="$2"
  local port="$3"
  local pid="$4"
  local log="$5"
  local attempts="${6:-60}"
  for ((i=1; i<=attempts; i++)); do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      echo "error: $name exited early. Log: $log" >&2
      tail -50 "$log" >&2 || true
      exit 1
    fi
    if port_open "$host" "$port"; then
      return 0
    fi
    sleep 0.5
  done
  echo "error: timed out waiting for $name at ${host}:${port}. Log: $log" >&2
  tail -50 "$log" >&2 || true
  exit 1
}

state_dir="${TASTECODE_STATE_DIR:-$ROOT/.tastecode}"
mkdir -p "$state_dir"
api_log="$state_dir/release-web-api.log"
web_log="$state_dir/release-web-static.log"
api_pid=""
web_pid=""

cleanup() {
  echo "Shutting down release web serve..."
  if [[ -n "$web_pid" ]] && kill -0 "$web_pid" >/dev/null 2>&1; then
    kill "$web_pid" >/dev/null 2>&1 || true
    wait "$web_pid" >/dev/null 2>&1 || true
  fi
  if [[ -n "$api_pid" ]] && kill -0 "$api_pid" >/dev/null 2>&1; then
    kill "$api_pid" >/dev/null 2>&1 || true
    wait "$api_pid" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

if [[ "$start_runtime" == "1" ]]; then
  echo "==> Starting bundled TasteCode runtime API"
  echo "    ${api_host}:${api_port}"
  (
    cd "$ROOT"
    exec "$runtime_bin" web \
      --host "$api_host" \
      --port "$api_port" \
      --no-tunnel
  ) >"$api_log" 2>&1 &
  api_pid=$!
  wait_for_port "runtime API" "127.0.0.1" "$api_port" "$api_pid" "$api_log" 80
fi

cache_bust_server="$ROOT/.tastecode/cache-bust-server.py"
if [[ ! -f "$cache_bust_server" ]]; then
  cache_bust_server="$ROOT/scripts/cache-bust-server.py"
fi

if [[ -f "$cache_bust_server" ]]; then
  echo "==> Starting release web static server"
  echo "    http://${web_host}:${web_port}"
  python3 "$cache_bust_server" "$web_host" "$web_port" "$release_dir" >"$web_log" 2>&1 &
else
  echo "==> Starting release web static server with python -m http.server"
  echo "    http://${web_host}:${web_port}"
  (
    cd "$release_dir"
    exec python3 -m http.server "$web_port" --bind "$web_host"
  ) >"$web_log" 2>&1 &
fi
web_pid=$!
wait_for_port "web static server" "127.0.0.1" "$web_port" "$web_pid" "$web_log" 60

cat <<EOF_READY

TasteCode web release is running:
  Web UI:      http://127.0.0.1:${web_port}
  Release dir: $release_dir
EOF_READY

if [[ "$start_runtime" == "1" ]]; then
  cat <<EOF_RUNTIME
  Runtime API: http://127.0.0.1:${api_port}
  API log:     $api_log
EOF_RUNTIME
fi

cat <<EOF_LOGS
  Web log:     $web_log

Press Ctrl+C to stop.
EOF_LOGS

while true; do
  if [[ -n "$api_pid" ]] && ! kill -0 "$api_pid" >/dev/null 2>&1; then
    echo "error: runtime API stopped. Log: $api_log" >&2
    tail -50 "$api_log" >&2 || true
    exit 1
  fi
  if ! kill -0 "$web_pid" >/dev/null 2>&1; then
    echo "error: web static server stopped. Log: $web_log" >&2
    tail -50 "$web_log" >&2 || true
    exit 1
  fi
  sleep 1
done
