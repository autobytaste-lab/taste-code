#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
mkdir -p "$PLUGIN_DIR/bin"

(
  cd "$GO_DIR"
  go build -o "$PLUGIN_DIR/bin/voice-tool" ./plugins/voice/cmd/voice-tool
  go build -o "$PLUGIN_DIR/bin/tastecode-voice-mcp" ./plugins/voice/cmd/tastecode-voice-mcp
)
