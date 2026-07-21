#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter desktop client on macOS.
# Usage:
#   ./client.sh [extra flutter run args]
# Examples:
#   ./client.sh
#   TASTECODE_API_BASE=http://127.0.0.1:9876 ./client.sh

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/tastecode-env.sh
source "$SCRIPT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$SCRIPT_DIR"
APP_DIR="$TASTECODE_FLUTTER_APP_DIR"
WEB_HOST="${TASTECODE_WEB_HOST:-127.0.0.1}"
WEB_PORT="${TASTECODE_WEB_PORT:-8765}"
API_BASE="${TASTECODE_API_BASE:-http://${WEB_HOST}:${WEB_PORT}}"
APP_VERSION="${TASTECODE_APP_VERSION:-}"
APP_COMMIT="${TASTECODE_APP_COMMIT:-}"
TRANSCRIBER_API_BASE="${TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE:-}"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: tastecode_ui macOS client must be started on macOS." >&2
  exit 1
fi

if [[ ! -d "$APP_DIR" ]]; then
  echo "error: Flutter app directory not found: $APP_DIR" >&2
  exit 1
fi

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is not installed or not on PATH." >&2
  echo "Install Flutter, then run: flutter doctor" >&2
  exit 1
fi

cd "$APP_DIR"

if [[ -z "$APP_VERSION" ]]; then
  APP_VERSION="$(awk '/^version:/ { print $2; exit }' pubspec.yaml)"
fi
if [[ -z "$APP_COMMIT" ]] && command -v git >/dev/null 2>&1; then
  APP_COMMIT="$(git -C "$SCRIPT_DIR" rev-parse --short=12 HEAD 2>/dev/null || true)"
fi

# Make sure desktop support is enabled for this Flutter SDK. This is idempotent.
flutter config --enable-macos-desktop >/dev/null

# Resolve dependencies if needed or if pubspec changed.
flutter pub get

# Run the macOS desktop app in release mode. Any arguments passed to client.sh are forwarded.
exec flutter run -d macos --release \
  --dart-define=TASTECODE_API_BASE="$API_BASE" \
  --dart-define=TASTECODE_APP_VERSION="$APP_VERSION" \
  --dart-define=TASTECODE_APP_COMMIT="$APP_COMMIT" \
  --dart-define=TASTECODE_VIETNAMESE_TRANSCRIBER_API_BASE="$TRANSCRIBER_API_BASE" \
  "$@"
