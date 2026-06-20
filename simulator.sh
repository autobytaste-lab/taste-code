#!/usr/bin/env bash
set -euo pipefail

# Start the TasteCode Flutter client on an iOS Simulator.
#
# Usage:
#   ./simulator.sh [extra flutter run args]
#
# Environment overrides:
#   SIMULATOR_NAME="TasteCode iPhone 16"  # preferred simulator name
#   SIMULATOR_ID="<device-udid>"          # exact simulator UDID, overrides name
#
# Examples:
#   ./simulator.sh
#   SIMULATOR_NAME="iPhone 16 Pro" ./simulator.sh
#   ./simulator.sh --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=scripts/tastecode-env.sh
source "$SCRIPT_DIR/scripts/tastecode-env.sh"
init_tastecode_paths "$SCRIPT_DIR"
APP_DIR="$TASTECODE_FLUTTER_APP_DIR"
DEFAULT_SIMULATOR_NAME="TasteCode iPhone 16"
SIMULATOR_NAME="${SIMULATOR_NAME:-$DEFAULT_SIMULATOR_NAME}"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "error: iOS Simulator can only run on macOS." >&2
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

if ! command -v xcrun >/dev/null 2>&1; then
  echo "error: xcrun is not installed or not on PATH." >&2
  echo "Install Xcode command line tools, then run: xcode-select --install" >&2
  exit 1
fi

resolve_simulator_id() {
  if [[ -n "${SIMULATOR_ID:-}" ]]; then
    echo "$SIMULATOR_ID"
    return 0
  fi

  # Prefer an already-created simulator with the requested name.
  local id
  id="$($(/usr/bin/which xcrun) simctl list devices available | awk -v name="$SIMULATOR_NAME" '
    $0 ~ name " \\(" {
      if (match($0, /\([0-9A-Fa-f-]{36}\)/)) {
        print substr($0, RSTART + 1, RLENGTH - 2)
        exit
      }
    }
  ')"

  if [[ -n "$id" ]]; then
    echo "$id"
    return 0
  fi

  # Fall back to the first available iPhone simulator.
  id="$($(/usr/bin/which xcrun) simctl list devices available | awk '
    /iPhone/ {
      if (match($0, /\([0-9A-Fa-f-]{36}\)/)) {
        print substr($0, RSTART + 1, RLENGTH - 2)
        exit
      }
    }
  ')"

  if [[ -n "$id" ]]; then
    echo "$id"
    return 0
  fi

  return 1
}

DEVICE_ID="$(resolve_simulator_id || true)"
if [[ -z "$DEVICE_ID" ]]; then
  echo "error: no available iOS simulator was found." >&2
  echo "Open Xcode once or create a simulator with: xcrun simctl create \"$SIMULATOR_NAME\" <device-type> <runtime>" >&2
  exit 1
fi

echo "Using simulator: $DEVICE_ID"

# Booting an already-booted simulator returns a non-zero code, so ignore that case.
xcrun simctl boot "$DEVICE_ID" >/dev/null 2>&1 || true
open -a Simulator

# Wait until the simulator is ready before starting Flutter.
xcrun simctl bootstatus "$DEVICE_ID" -b

cd "$APP_DIR"
flutter pub get

exec flutter run -d "$DEVICE_ID" "$@"
