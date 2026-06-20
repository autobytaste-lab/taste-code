#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP_DIR="${ROOT_DIR}/clients/flutter/tastecode_ui"
BUILD_MODE="${BUILD_MODE:-release}"
CONFIGURATION="${CONFIGURATION:-Release}"
APP_NAME="${APP_NAME:-tastecode_ui}"
VOLUME_NAME="${VOLUME_NAME:-TasteCode}"
OUTPUT_DIR="${OUTPUT_DIR:-${ROOT_DIR}/dist}"

if [[ "${BUILD_MODE}" != "release" ]]; then
  CONFIGURATION="$(tr '[:lower:]' '[:upper:]' <<< "${BUILD_MODE:0:1}")${BUILD_MODE:1}"
fi

command -v flutter >/dev/null 2>&1 || {
  echo "error: flutter is required to build the macOS app" >&2
  exit 1
}
command -v hdiutil >/dev/null 2>&1 || {
  echo "error: hdiutil is required to create a DMG and is only available on macOS" >&2
  exit 1
}

VERSION="$(awk '/^version:/ {print $2; exit}' "${APP_DIR}/pubspec.yaml")"
VERSION="${VERSION%%+*}"
if [[ -z "${VERSION}" ]]; then
  VERSION="dev"
fi

APP_BUNDLE="${APP_DIR}/build/macos/Build/Products/${CONFIGURATION}/${APP_NAME}.app"
DMG_STAGING_DIR="$(mktemp -d "${TMPDIR:-/tmp}/tastecode-dmg.XXXXXX")"
DMG_NAME="${APP_NAME}-${VERSION}-macos.dmg"
TMP_DMG="${OUTPUT_DIR}/${APP_NAME}-${VERSION}-macos.tmp.dmg"
FINAL_DMG="${OUTPUT_DIR}/${DMG_NAME}"

cleanup() {
  rm -rf "${DMG_STAGING_DIR}"
  rm -f "${TMP_DMG}"
}
trap cleanup EXIT

mkdir -p "${OUTPUT_DIR}"

echo "Building Flutter macOS app (${BUILD_MODE})..."
(
  cd "${APP_DIR}"
  flutter build macos --"${BUILD_MODE}" \
    --dart-define=TASTECODE_APP_VERSION="${VERSION}"
)

if [[ ! -d "${APP_BUNDLE}" ]]; then
  echo "error: expected app bundle was not found: ${APP_BUNDLE}" >&2
  exit 1
fi

echo "Preparing DMG staging directory..."
cp -R "${APP_BUNDLE}" "${DMG_STAGING_DIR}/"
ln -s /Applications "${DMG_STAGING_DIR}/Applications"

rm -f "${FINAL_DMG}" "${TMP_DMG}"

echo "Creating compressed installer DMG..."
hdiutil create \
  -volname "${VOLUME_NAME}" \
  -srcfolder "${DMG_STAGING_DIR}" \
  -ov \
  -format UDZO \
  "${TMP_DMG}" >/dev/null

mv "${TMP_DMG}" "${FINAL_DMG}"

echo "Created ${FINAL_DMG}"
