#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_APP="$ROOT/clients/flutter/tastecode_ui"
GO_APP="$ROOT/go"
DIST="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/macos}"
APP_NAME="TasteCode.app"
APP_BUILD_PATH="$FLUTTER_APP/build/macos/Build/Products/Release/tastecode_ui.app"
APP_DIST_PATH="$DIST/$APP_NAME"
ARCH="${TASTECODE_RELEASE_ARCH:-$(uname -m)}"
VERSION="${TASTECODE_RELEASE_VERSION:-dev}"
ARTIFACT_PATH="${TASTECODE_RELEASE_ARTIFACT_PATH:-$DIST/tastecode-$VERSION-macos-$ARCH-app.zip}"

case "$ARCH" in
  arm64|aarch64) GOARCH=arm64 ;;
  x64|x86_64|amd64) GOARCH=amd64 ;;
  *) echo "Unsupported macOS arch: $ARCH" >&2; exit 1 ;;
esac

echo "==> Building TasteCode runtime for darwin/$GOARCH"
mkdir -p "$FLUTTER_APP/macos/Runner/Resources/tastecode-runtime"
(
  cd "$GO_APP"
  GOOS=darwin GOARCH="$GOARCH" CGO_ENABLED=1 \
    go build -trimpath -ldflags="-s -w" \
    -o "$FLUTTER_APP/macos/Runner/Resources/tastecode-runtime/tastecode" \
    ./cmd/tastecode
)
chmod +x "$FLUTTER_APP/macos/Runner/Resources/tastecode-runtime/tastecode"

if ! command -v flutter >/dev/null 2>&1; then
  echo "flutter is required to build the desktop app" >&2
  exit 1
fi

echo "==> Building Flutter macOS release"
(
  cd "$FLUTTER_APP"
  flutter build macos --release \
    --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765 \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1 \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765
)

rm -rf "$DIST"
mkdir -p "$DIST"
cp -R "$APP_BUILD_PATH" "$APP_DIST_PATH"

# Friendly app name for install/release zip while keeping Xcode product untouched.
rm -f "$ARTIFACT_PATH"
/usr/bin/ditto -c -k --keepParent "$APP_DIST_PATH" "$ARTIFACT_PATH"

echo "Release app: $APP_DIST_PATH"
echo "Release zip: $ARTIFACT_PATH"
