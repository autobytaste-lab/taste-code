#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter desktop client on macOS.
# Usage:
#   ./client.sh [extra flutter run args]
# Examples:
#   ./client.sh
#   ./client.sh --dart-define=TASTECODE_API_URL=http://127.0.0.1:8080

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$SCRIPT_DIR/clients/flutter/tastecode_ui"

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

# Make sure desktop support is enabled for this Flutter SDK. This is idempotent.
flutter config --enable-macos-desktop >/dev/null

# Resolve dependencies if needed or if pubspec changed.
flutter pub get

# Run the macOS desktop app. Any arguments passed to client.sh are forwarded.
exec flutter run -d macos "$@"
