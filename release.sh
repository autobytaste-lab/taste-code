#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter desktop client on macOS in release mode.
# Usage:
#   ./release.sh [extra flutter run args]
# Examples:
#   ./release.sh
#   TASTECODE_WEB_PORT=8080 ./release.sh

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$SCRIPT_DIR/clients/flutter/tastecode_ui"
RUNTIME_DIR="$SCRIPT_DIR/go"
WEB_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
API_BASE="${TASTECODE_API_BASE:-http://${WEB_HOST}:${WEB_PORT}}"
SERVER_LOG="$SCRIPT_DIR/.tastecode/release-client.log"
RUNTIME_BIN="$SCRIPT_DIR/.tastecode/tastecode-web"
SERVER_PID=""

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: tastecode_ui macOS client must be started on macOS." >&2
  exit 1
fi

if [[ ! -d "$APP_DIR" ]]; then
  echo "error: Flutter app directory not found: $APP_DIR" >&2
  exit 1
fi

if [[ ! -d "$RUNTIME_DIR" ]]; then
  echo "error: Go runtime directory not found: $RUNTIME_DIR" >&2
  exit 1
fi

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is not installed or not on PATH." >&2
  echo "Install Flutter, then run: flutter doctor" >&2
  exit 1
fi

if ! command -v go >/dev/null 2>&1; then
  echo "error: go is not installed or not on PATH." >&2
  exit 1
fi

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" >/dev/null 2>&1; then
    kill "$SERVER_PID" >/dev/null 2>&1 || true
    wait "$SERVER_PID" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT INT TERM

mkdir -p "$(dirname "$SERVER_LOG")"
echo "Building TasteCode runtime"
(
  cd "$RUNTIME_DIR"
  go build -o "$RUNTIME_BIN" ./cmd/tastecode
)

echo "Starting TasteCode runtime on ${WEB_HOST}:${WEB_PORT}"
echo "Runtime log: $SERVER_LOG"
(
  cd "$SCRIPT_DIR"
  exec "$RUNTIME_BIN" web --host "$WEB_HOST" --port "$WEB_PORT"
) >"$SERVER_LOG" 2>&1 &
SERVER_PID="$!"

if command -v curl >/dev/null 2>&1; then
  server_ready=0
  for _ in {1..60}; do
    if ! kill -0 "$SERVER_PID" >/dev/null 2>&1; then
      echo "error: TasteCode runtime exited early. Log: $SERVER_LOG" >&2
      tail -120 "$SERVER_LOG" >&2 || true
      exit 1
    fi
    if curl -fsS "${API_BASE}/api/session" >/dev/null 2>&1; then
      server_ready=1
      break
    fi
    sleep 0.5
  done
  if [[ "$server_ready" != "1" ]]; then
    echo "error: timed out waiting for TasteCode runtime at $API_BASE" >&2
    tail -120 "$SERVER_LOG" >&2 || true
    exit 1
  fi
fi

cd "$APP_DIR"

# Make sure desktop support is enabled for this Flutter SDK. This is idempotent.
flutter config --enable-macos-desktop >/dev/null

# Resolve dependencies if needed or if pubspec changed.
flutter pub get

# Run the macOS desktop app in release mode. Any arguments passed to release.sh are forwarded.
exec flutter run --release -d macos --dart-define=TASTECODE_API_BASE="$API_BASE" "$@"
