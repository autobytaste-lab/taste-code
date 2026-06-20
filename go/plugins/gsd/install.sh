#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
mkdir -p "$PLUGIN_DIR/bin"

(
  cd "$GO_DIR"
  go build -o "$PLUGIN_DIR/bin/gsd-tool" ./plugins/gsd/cmd/gsd-tool
  go build -o "$PLUGIN_DIR/bin/tastecode-gsd-mcp" ./plugins/gsd/cmd/tastecode-gsd-mcp
)
