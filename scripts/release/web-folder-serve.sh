#!/usr/bin/env bash
set -euo pipefail

SELF="${BASH_SOURCE[0]}"
while [[ -L "$SELF" ]]; do
  DIR="$(cd "$(dirname "$SELF")" && pwd)"
  SELF="$(readlink "$SELF")"
  [[ "$SELF" != /* ]] && SELF="$DIR/$SELF"
done
RELEASE_DIR="$(cd "$(dirname "$SELF")" && pwd)"

usage() {
  cat <<'EOF'
Usage:
  ./serve.sh [options]

Start a packaged TasteCode web release from this folder.

This script is intended for end users who receive the released web folder. It:
  1. starts the bundled TasteCode runtime API
  2. serves the Flutter web app
  3. proxies /api to the runtime API, so the browser can use one origin
  4. optionally exposes the web app through a Cloudflare quick tunnel

Options:
  --host HOST              Web listen host. Default: 127.0.0.1
  --port PORT              Web listen port. Default: 8780
  --api-host HOST          Runtime API listen host. Default: 127.0.0.1
  --api-port PORT          Runtime API listen port. Default: 8765
  --tunnel                 Start a public Cloudflare tunnel for the web URL
  --cloudflare-tunnel      Same as --tunnel
  --no-runtime             Serve static files only; do not start bundled runtime
  --open                   Open the local web URL in the default browser
  --state-dir DIR          Directory for logs/runtime state. Default: ./.tastecode
  -h, --help               Show this help

Examples:
  ./serve.sh
  ./serve.sh --tunnel
  ./serve.sh --host 0.0.0.0 --port 8080

Tunnel requirement:
  --tunnel requires cloudflared to be installed and available on PATH.
  Install: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/downloads/
EOF
}

web_host="${TASTECODE_RELEASE_WEB_HOST:-127.0.0.1}"
web_port="${TASTECODE_RELEASE_WEB_PORT:-8780}"
api_host="${TASTECODE_RELEASE_API_HOST:-127.0.0.1}"
api_port="${TASTECODE_RELEASE_API_PORT:-8765}"
state_dir="${TASTECODE_STATE_DIR:-$RELEASE_DIR/.tastecode}"
start_runtime=1
start_tunnel=0
open_browser=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --host|--web-host) web_host="${2:?$1 requires a value}"; shift 2 ;;
    --port|--web-port) web_port="${2:?$1 requires a value}"; shift 2 ;;
    --api-host) api_host="${2:?--api-host requires a value}"; shift 2 ;;
    --api-port) api_port="${2:?--api-port requires a value}"; shift 2 ;;
    --state-dir) state_dir="${2:?--state-dir requires a value}"; shift 2 ;;
    --tunnel|--cloudflare-tunnel) start_tunnel=1; shift ;;
    --no-tunnel|--local-only) start_tunnel=0; shift ;;
    --no-runtime) start_runtime=0; shift ;;
    --open) open_browser=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "error: unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done

require_command() {
  local command_name="$1"
  local message="$2"
  if ! command -v "$command_name" >/dev/null 2>&1; then
    echo "error: required command not found: $command_name" >&2
    echo "$message" >&2
    exit 1
  fi
}

runtime_bin="$RELEASE_DIR/tastecode-runtime/tastecode"
if [[ ! -x "$runtime_bin" && -x "$RELEASE_DIR/tastecode-runtime/tastecode.exe" ]]; then
  runtime_bin="$RELEASE_DIR/tastecode-runtime/tastecode.exe"
fi

[[ -f "$RELEASE_DIR/index.html" ]] || { echo "error: index.html not found in $RELEASE_DIR" >&2; exit 1; }
require_command python3 "Install Python 3, then run this script again."
if [[ "$start_runtime" == "1" ]]; then
  [[ -x "$runtime_bin" ]] || { echo "error: bundled runtime executable not found or not executable: $runtime_bin" >&2; exit 1; }
fi
if [[ "$start_tunnel" == "1" ]]; then
  require_command cloudflared "Install cloudflared or run without --tunnel for local-only serving."
fi

mkdir -p "$state_dir"
api_log="$state_dir/runtime-api.log"
web_log="$state_dir/web.log"
tunnel_log="$state_dir/cloudflared.log"
proxy_script="$state_dir/web_proxy_server.py"
api_pid=""
web_pid=""
tunnel_pid=""

cat >"$proxy_script" <<'PY'
#!/usr/bin/env python3
import functools
import http.client
import http.server
import os
import posixpath
import socketserver
import sys
import urllib.parse
from pathlib import Path

WEB_HOST = sys.argv[1]
WEB_PORT = int(sys.argv[2])
ROOT = sys.argv[3]
API_HOST = sys.argv[4]
API_PORT = int(sys.argv[5])

DENIED_SEGMENTS = {
    ".git", ".hg", ".svn", ".env", ".tastecode", ".dart_tool",
    ".flutter-plugins", ".flutter-plugins-dependencies", ".packages",
    ".metadata", ".idea", ".vscode", "android", "ios", "macos",
    "linux", "windows", "go", "clients", "scripts", "logs", "tmp", "secrets",
}
DENIED_SUFFIXES = (".pem", ".key", ".crt", ".p12", ".pfx", ".sqlite", ".db", ".log")
ALLOWED_DOTFILES = {".well-known"}


def request_parts(raw_path):
    decoded = urllib.parse.unquote(urllib.parse.urlsplit(raw_path).path)
    normalized = posixpath.normpath(decoded)
    if decoded.startswith("/") and not normalized.startswith("/"):
        normalized = "/" + normalized
    parts = [part for part in normalized.split("/") if part and part != "."]
    if any(part == ".." for part in parts):
        return None
    return parts


def denied_path(raw_path):
    parts = request_parts(raw_path)
    if parts is None:
        return True
    for part in parts:
        lower = part.lower()
        if lower in ALLOWED_DOTFILES:
            continue
        if lower in DENIED_SEGMENTS or lower.startswith(".") or lower.endswith(DENIED_SUFFIXES):
            return True
    return False


class Handler(http.server.SimpleHTTPRequestHandler):
    extensions_map = {
        **http.server.SimpleHTTPRequestHandler.extensions_map,
        ".js": "application/javascript",
        ".mjs": "application/javascript",
        ".wasm": "application/wasm",
        ".json": "application/json",
    }

    def end_headers(self):
        self.send_header("Cache-Control", "no-store, max-age=0")
        super().end_headers()

    def do_GET(self):
        if self.path == "/api" or self.path.startswith("/api/"):
            return self.proxy_api()
        if denied_path(self.path):
            self.send_error(404)
            return
        return super().do_GET()

    def do_HEAD(self):
        if denied_path(self.path):
            self.send_error(404)
            return
        return super().do_HEAD()

    def list_directory(self, path):
        self.send_error(404)
        return None

    def translate_path(self, path):
        translated = Path(super().translate_path(path)).resolve()
        root = Path(self.directory).resolve()
        try:
            translated.relative_to(root)
        except ValueError:
            return str(root / "__blocked__")
        return str(translated)

    def do_POST(self): return self.proxy_api()
    def do_PUT(self): return self.proxy_api()
    def do_PATCH(self): return self.proxy_api()
    def do_DELETE(self): return self.proxy_api()
    def do_OPTIONS(self): return self.proxy_api()

    def proxy_api(self):
        parsed = urllib.parse.urlsplit(self.path)
        upstream_path = parsed.path
        if upstream_path == "/api":
            upstream_path = "/"
        elif upstream_path.startswith("/api/"):
            upstream_path = upstream_path[4:]
        if parsed.query:
            upstream_path += "?" + parsed.query

        length = int(self.headers.get("Content-Length", "0") or "0")
        body = self.rfile.read(length) if length else None
        headers = {k: v for k, v in self.headers.items() if k.lower() not in {
            "host", "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
            "te", "trailers", "transfer-encoding", "upgrade",
        }}
        headers["Host"] = f"{API_HOST}:{API_PORT}"
        try:
            conn = http.client.HTTPConnection(API_HOST, API_PORT, timeout=120)
            conn.request(self.command, upstream_path, body=body, headers=headers)
            resp = conn.getresponse()
            data = resp.read()
            self.send_response(resp.status, resp.reason)
            for k, v in resp.getheaders():
                if k.lower() not in {"connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailers", "transfer-encoding", "upgrade"}:
                    self.send_header(k, v)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Headers", "*")
            self.send_header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
            self.end_headers()
            self.wfile.write(data)
        except Exception as exc:
            self.send_response(502)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.end_headers()
            self.wfile.write(f"TasteCode runtime API proxy error: {exc}\n".encode())
        finally:
            try:
                conn.close()
            except Exception:
                pass

Handler.directory = ROOT
with socketserver.ThreadingTCPServer((WEB_HOST, WEB_PORT), Handler) as httpd:
    httpd.allow_reuse_address = True
    print(f"Serving {ROOT} at http://{WEB_HOST}:{WEB_PORT}; proxying /api to http://{API_HOST}:{API_PORT}", flush=True)
    httpd.serve_forever()
PY
chmod +x "$proxy_script"

port_open() {
  local host="$1"
  local port="$2"
  python3 - "$host" "$port" <<'PY'
import socket, sys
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
  local attempts="${6:-80}"
  for ((i=1; i<=attempts; i++)); do
    if ! kill -0 "$pid" >/dev/null 2>&1; then
      echo "error: $name exited early. Log: $log" >&2
      tail -80 "$log" >&2 || true
      exit 1
    fi
    if port_open "$host" "$port"; then
      return 0
    fi
    sleep 0.5
  done
  echo "error: timed out waiting for $name at ${host}:${port}. Log: $log" >&2
  tail -80 "$log" >&2 || true
  exit 1
}

cleanup() {
  echo "Shutting down TasteCode web release..."
  for pid in "$tunnel_pid" "$web_pid" "$api_pid"; do
    if [[ -n "$pid" ]] && kill -0 "$pid" >/dev/null 2>&1; then
      kill "$pid" >/dev/null 2>&1 || true
      wait "$pid" >/dev/null 2>&1 || true
    fi
  done
}
trap cleanup EXIT INT TERM

if [[ "$start_runtime" == "1" ]]; then
  echo "==> Starting bundled TasteCode runtime API at http://${api_host}:${api_port}"
  (
    cd "$RELEASE_DIR"
    exec "$runtime_bin" web --host "$api_host" --port "$api_port" --no-tunnel
  ) >"$api_log" 2>&1 &
  api_pid=$!
  wait_for_port "runtime API" "$api_host" "$api_port" "$api_pid" "$api_log" 100
fi

echo "==> Starting TasteCode web server at http://${web_host}:${web_port}"
python3 "$proxy_script" "$web_host" "$web_port" "$RELEASE_DIR" "$api_host" "$api_port" >"$web_log" 2>&1 &
web_pid=$!
wait_for_port "web server" "$web_host" "$web_port" "$web_pid" "$web_log" 80

local_url="http://127.0.0.1:${web_port}"
public_url=""

if [[ "$open_browser" == "1" ]]; then
  case "$(uname -s 2>/dev/null || true)" in
    Darwin) open "$local_url" >/dev/null 2>&1 || true ;;
    Linux) xdg-open "$local_url" >/dev/null 2>&1 || true ;;
  esac
fi

if [[ "$start_tunnel" == "1" ]]; then
  echo "==> Starting Cloudflare tunnel for $local_url"
  cloudflared tunnel --url "$local_url" --no-autoupdate >"$tunnel_log" 2>&1 &
  tunnel_pid=$!
  for _ in $(seq 1 80); do
    if ! kill -0 "$tunnel_pid" >/dev/null 2>&1; then
      echo "error: cloudflared exited early. Log: $tunnel_log" >&2
      tail -80 "$tunnel_log" >&2 || true
      exit 1
    fi
    public_url="$(grep -Eo 'https://[-a-zA-Z0-9.]+\.trycloudflare\.com' "$tunnel_log" | tail -1 || true)"
    [[ -n "$public_url" ]] && break
    sleep 0.5
  done
  if [[ -z "$public_url" ]]; then
    echo "warning: tunnel started, but public URL was not detected yet. Check: $tunnel_log" >&2
  fi
fi

cat <<EOF_READY

TasteCode web release is running:
  Local URL:   $local_url
  Release dir: $RELEASE_DIR
  Web log:     $web_log
EOF_READY
if [[ "$start_runtime" == "1" ]]; then
  cat <<EOF_API
  Runtime API: http://${api_host}:${api_port}
  API proxy:   ${local_url}/api
  API log:     $api_log
EOF_API
fi
if [[ "$start_tunnel" == "1" ]]; then
  cat <<EOF_TUNNEL
  Tunnel URL:  ${public_url:-starting; see $tunnel_log}
  Tunnel log:  $tunnel_log
EOF_TUNNEL
fi
cat <<'EOF_DONE'

Press Ctrl+C to stop.
EOF_DONE

while true; do
  if [[ -n "$api_pid" ]] && ! kill -0 "$api_pid" >/dev/null 2>&1; then
    echo "error: runtime API stopped. Log: $api_log" >&2
    tail -80 "$api_log" >&2 || true
    exit 1
  fi
  if ! kill -0 "$web_pid" >/dev/null 2>&1; then
    echo "error: web server stopped. Log: $web_log" >&2
    tail -80 "$web_log" >&2 || true
    exit 1
  fi
  if [[ -n "$tunnel_pid" ]] && ! kill -0 "$tunnel_pid" >/dev/null 2>&1; then
    echo "error: tunnel stopped. Log: $tunnel_log" >&2
    tail -80 "$tunnel_log" >&2 || true
    exit 1
  fi
  sleep 1
done
