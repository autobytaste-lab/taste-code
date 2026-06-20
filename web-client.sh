#!/usr/bin/env bash
set -euo pipefail

# Open the existing TasteCode Flutter client in web mode using Chrome.
#
# This script never starts a Flutter web server. It only opens/reuses the
# configured web URL when something is already listening on that port.
#
# Usage:
#   ./web-client.sh [--no-open]
#
# Examples:
#   ./web-client.sh
#   ./web-client.sh --no-open
#   TASTECODE_FLUTTER_WEB_PORT=8888 ./web-client.sh
#   TASTECODE_API_BASE=http://127.0.0.1:8765 ./web-client.sh

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/tastecode-env.sh
source "$SCRIPT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$SCRIPT_DIR"

# Runtime API that the Flutter app talks to. These mirror client.sh/web.sh defaults.
API_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
API_PORT="${TASTECODE_WEB_PORT:-8765}"
API_BASE="${TASTECODE_API_BASE:-http://${API_HOST}:${API_PORT}}"

# Chrome/web debug server port for the Flutter web app itself.
WEB_APP_PORT="${TASTECODE_FLUTTER_WEB_PORT:-8888}"
WEB_APP_HOST="${TASTECODE_FLUTTER_WEB_HOST:-localhost}"
OPEN_BROWSER="${TASTECODE_WEB_OPEN_BROWSER:-1}"

truthy() {
  case "$(printf '%s' "${1:-}" | tr '[:upper:]' '[:lower:]')" in
    1|true|yes|on|enabled) return 0 ;;
    *) return 1 ;;
  esac
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --open-only|--open|--reuse)
      # Kept for backwards compatibility; this script is always open-only now.
      shift
      ;;
    --no-open)
      OPEN_BROWSER="0"
      shift
      ;;
    --help|-h)
      sed -n '4,14p' "$0" | sed -E 's/^# ?//'
      exit 0
      ;;
    *)
      echo "error: unsupported argument: $1" >&2
      echo "Run './web-client.sh --help' for usage." >&2
      exit 2
      ;;
  esac
done

port_in_use() {
  local host="$1"
  local port="$2"
  if command -v lsof >/dev/null 2>&1; then
    lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1
  else
    python3 - "$host" "$port" <<'PY'
import socket
import sys
host = sys.argv[1]
port = int(sys.argv[2])
sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
sock.settimeout(0.35)
try:
    sock.connect((host, port))
except OSError:
    sys.exit(1)
finally:
    sock.close()
PY
  fi
}

open_web_client() {
  local url="http://${WEB_APP_HOST}:${WEB_APP_PORT}"
  echo "Opening TasteCode web client:"
  echo "  app: $url"
  echo "  api: ${API_BASE}"

  if ! truthy "$OPEN_BROWSER"; then
    return 0
  fi

  if command -v open >/dev/null 2>&1; then
    open "$url"
  else
    echo "Open this URL in your browser: $url"
  fi
}

if port_in_use "$WEB_APP_HOST" "$WEB_APP_PORT"; then
  open_web_client
  exit 0
fi

echo "TasteCode web client is not listening on ${WEB_APP_HOST}:${WEB_APP_PORT}; not starting a server." >&2
echo "Start the Flutter web client separately, then rerun this script to open it." >&2
exit 1
