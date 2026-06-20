#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PS_SCRIPT="$SCRIPT_DIR/build_windows_desktop_release.ps1"

: "${TASTECODE_RELEASE_ARCH:?TASTECODE_RELEASE_ARCH is required}"
: "${TASTECODE_RELEASE_VERSION:?TASTECODE_RELEASE_VERSION is required}"
: "${TASTECODE_RELEASE_OUTPUT_DIR:?TASTECODE_RELEASE_OUTPUT_DIR is required}"
: "${TASTECODE_RELEASE_ARTIFACT_PATH:?TASTECODE_RELEASE_ARTIFACT_PATH is required}"

case "$(uname -s | tr '[:upper:]' '[:lower:]')" in
  mingw*|msys*|cygwin*) ;;
  *) echo "error: Windows desktop release helper must run on Windows" >&2; exit 1 ;;
esac

if [[ ! -f "$PS_SCRIPT" ]]; then
  echo "error: expected PowerShell script was not found: $PS_SCRIPT" >&2
  exit 1
fi

powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$PS_SCRIPT" \
  -Arch "$TASTECODE_RELEASE_ARCH" \
  -OutputDir "$TASTECODE_RELEASE_OUTPUT_DIR" \
  -Version "$TASTECODE_RELEASE_VERSION"

installer="$TASTECODE_RELEASE_OUTPUT_DIR/installer/TasteCode-$TASTECODE_RELEASE_VERSION-windows-$TASTECODE_RELEASE_ARCH-setup.exe"
if [[ ! -f "$installer" ]]; then
  echo "error: expected Windows installer was not found: $installer" >&2
  exit 1
fi

cp -f "$installer" "$TASTECODE_RELEASE_ARTIFACT_PATH"
echo "Windows release artifact: $TASTECODE_RELEASE_ARTIFACT_PATH"
