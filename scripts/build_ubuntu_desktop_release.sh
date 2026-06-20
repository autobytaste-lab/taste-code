#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FLUTTER_APP="$ROOT/clients/flutter/tastecode_ui"
GO_APP="$ROOT/go"
DIST="${TASTECODE_RELEASE_OUTPUT_DIR:-$ROOT/dist/releases}"
ARCH="${TASTECODE_RELEASE_ARCH:?TASTECODE_RELEASE_ARCH is required}"
VERSION="${TASTECODE_RELEASE_VERSION:?TASTECODE_RELEASE_VERSION is required}"
ARTIFACT_PATH="${TASTECODE_RELEASE_ARTIFACT_PATH:?TASTECODE_RELEASE_ARTIFACT_PATH is required}"
PACKAGE_ROOT="$ROOT/dist/ubuntu-package/tastecode-$VERSION-$ARCH"
APP_PAYLOAD="$PACKAGE_ROOT/opt/tastecode"

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  linux*) ;;
  *) echo "error: Ubuntu desktop release helper must run on Linux" >&2; exit 1 ;;
esac

case "$ARCH" in
  x64) GOARCH=amd64; FLUTTER_TARGET="linux-x64"; DEB_ARCH="amd64" ;;
  arm64) GOARCH=arm64; FLUTTER_TARGET="linux-arm64"; DEB_ARCH="arm64" ;;
  *) echo "Unsupported Ubuntu arch: $ARCH" >&2; exit 1 ;;
esac

if ! command -v flutter >/dev/null 2>&1; then
  echo "error: flutter is required to build the Ubuntu desktop app" >&2
  exit 1
fi
if ! command -v dpkg-deb >/dev/null 2>&1; then
  echo "error: dpkg-deb is required to build the Ubuntu .deb package" >&2
  exit 1
fi

runtime_dir="$FLUTTER_APP/linux/runner/resources/tastecode-runtime"
mkdir -p "$runtime_dir"

echo "==> Staging TasteCode runtime bundle for Ubuntu"
"$ROOT/scripts/stage_runtime_bundle.sh" \
  --platform ubuntu \
  --arch "$ARCH" \
  --output "$runtime_dir"

echo "==> Building Flutter Linux release"
flutter_args=(
  build linux --release
  --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
  --dart-define=TASTECODE_APP_VERSION="$VERSION"
  --dart-define=TASTECODE_BUNDLED_RUNTIME_HOST=127.0.0.1
  --dart-define=TASTECODE_BUNDLED_RUNTIME_PORT=8765
)
if flutter build linux -h 2>&1 | grep -q -- '--target-platform'; then
  flutter_args+=(--target-platform "$FLUTTER_TARGET")
elif [[ "$ARCH" == "arm64" ]]; then
  echo "error: this Flutter SDK does not support linux arm64 target-platform builds" >&2
  exit 1
fi
(
  cd "$FLUTTER_APP"
  flutter "${flutter_args[@]}"
)

build_bundle="$FLUTTER_APP/build/linux/x64/release/bundle"
if [[ "$ARCH" == "arm64" && -d "$FLUTTER_APP/build/linux/arm64/release/bundle" ]]; then
  build_bundle="$FLUTTER_APP/build/linux/arm64/release/bundle"
fi
if [[ ! -d "$build_bundle" ]]; then
  echo "error: expected Flutter Linux bundle was not found: $build_bundle" >&2
  exit 1
fi

rm -rf "$PACKAGE_ROOT"
mkdir -p "$APP_PAYLOAD" "$PACKAGE_ROOT/DEBIAN" "$PACKAGE_ROOT/usr/bin"
cp -R "$build_bundle/." "$APP_PAYLOAD/"
"$ROOT/scripts/verify_desktop_bundle.sh" --platform ubuntu --bundle "$APP_PAYLOAD"

cat > "$PACKAGE_ROOT/DEBIAN/control" <<EOF
Package: tastecode
Version: $VERSION
Section: utils
Priority: optional
Architecture: $DEB_ARCH
Maintainer: TasteCode <dev@tastecode.ai>
Description: TasteCode desktop application
 TasteCode desktop application with bundled runtime.
EOF

cat > "$PACKAGE_ROOT/DEBIAN/postinst" <<'EOF'
#!/usr/bin/env sh
set -e
if [ -x /opt/tastecode/tastecode-runtime/install_runtime_dependencies.sh ]; then
  /opt/tastecode/tastecode-runtime/install_runtime_dependencies.sh || true
fi
exit 0
EOF
chmod 0755 "$PACKAGE_ROOT/DEBIAN/postinst"

cat > "$PACKAGE_ROOT/usr/bin/tastecode" <<'EOF'
#!/usr/bin/env sh
exec /opt/tastecode/tastecode_ui "$@"
EOF
chmod 0755 "$PACKAGE_ROOT/usr/bin/tastecode"

mkdir -p "$DIST"
rm -f "$ARTIFACT_PATH"
dpkg-deb --build "$PACKAGE_ROOT" "$ARTIFACT_PATH"
echo "Ubuntu release artifact: $ARTIFACT_PATH"
