#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_APP="$ROOT/clients/flutter/tastecode_ui"
DIST="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/macos}"
APP_NAME="TasteCode.app"
APP_BUILD_PATH="$FLUTTER_APP/build/macos/Build/Products/Release/tastecode_ui.app"
ARCH="${TASTECODE_RELEASE_ARCH:-$(uname -m)}"
VERSION="${TASTECODE_RELEASE_VERSION:-dev}"
ARTIFACT_PATH="${TASTECODE_RELEASE_ARTIFACT_PATH:-$DIST/tastecode-$VERSION-macos-$ARCH-installer.dmg}"
VOLUME_NAME="${TASTECODE_MACOS_VOLUME_NAME:-TasteCode}"

case "$ARCH" in
  arm64|aarch64) ;;
  x64|x86_64|amd64) ;;
  *) echo "Unsupported macOS arch: $ARCH" >&2; exit 1 ;;
esac

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  darwin*) ;;
  *) echo "error: macOS desktop release helper must run on macOS" >&2; exit 1 ;;
esac

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is required to build the desktop app" >&2
  exit 1
fi
if ! command -v hdiutil >/dev/null 2>&1; then
  echo "error: hdiutil is required to create the macOS installer DMG" >&2
  exit 1
fi

staging_root="$(mktemp -d "${TMPDIR:-/tmp}/tastecode-macos-release.XXXXXX")"
dmg_src="$staging_root/dmg"
app_payload="$dmg_src/$APP_NAME"
tmp_dmg="$staging_root/$(basename "$ARTIFACT_PATH").tmp.dmg"
cleanup() {
  rm -rf "$staging_root"
}
trap cleanup EXIT

mkdir -p "$dmg_src" "$(dirname "$ARTIFACT_PATH")"

runtime_bundle_src="$FLUTTER_APP/macos/Runner/Resources/tastecode-runtime"

echo "==> Staging TasteCode runtime bundle for macOS"
"$ROOT/scripts/stage_runtime_bundle.sh" \
  --platform macos \
  --arch "$ARCH" \
  --output "$runtime_bundle_src"

echo "==> Building Flutter macOS release"
(
  cd "$FLUTTER_APP"
  flutter build macos --release \
    --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765 \
    --dart-define=TASTECODE_APP_VERSION="$VERSION" \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1 \
    --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765
)

if [[ ! -d "$APP_BUILD_PATH" ]]; then
  echo "error: expected app bundle was not found: $APP_BUILD_PATH" >&2
  exit 1
fi

cp -R "$APP_BUILD_PATH" "$app_payload"
mkdir -p "$app_payload/Contents/Resources"
rm -rf "$app_payload/Contents/Resources/tastecode-runtime"
cp -R "$runtime_bundle_src" "$app_payload/Contents/Resources/tastecode-runtime"
"$ROOT/scripts/verify_desktop_bundle.sh" --platform macos --bundle "$app_payload"

release_app_copy="$DIST/$APP_NAME"
rm -rf "$release_app_copy"
cp -R "$app_payload" "$release_app_copy"
"$ROOT/scripts/verify_desktop_bundle.sh" --platform macos --bundle "$release_app_copy"

# The DMG contains only the installable app and an Applications shortcut.
# Build products and temporary staging stay outside the release output and are removed.
ln -s /Applications "$dmg_src/Applications"
rm -f "$ARTIFACT_PATH" "$tmp_dmg"

echo "==> Creating macOS installer DMG"
hdiutil create \
  -volname "$VOLUME_NAME" \
  -srcfolder "$dmg_src" \
  -ov \
  -format UDZO \
  "$tmp_dmg" >/dev/null

mv "$tmp_dmg" "$ARTIFACT_PATH"

echo "Release installer: $ARTIFACT_PATH"
