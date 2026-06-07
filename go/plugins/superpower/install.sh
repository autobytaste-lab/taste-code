#!/usr/bin/env sh
set -eu

PLUGIN_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_GO_DIR="$(CDPATH= cd -- "$PLUGIN_DIR/../.." && pwd)"

GOOS_VALUE="$(go env GOOS)"
GOARCH_VALUE="$(go env GOARCH)"
PLATFORM="${GOOS_VALUE}-${GOARCH_VALUE}"
BIN_DIR="$PLUGIN_DIR/bin/$PLATFORM"

mkdir -p "$BIN_DIR"
cd "$REPO_GO_DIR"

go build -o "$BIN_DIR/tastecode-superpower-skills-mcp" ./plugins/superpower/cmd/tastecode-superpower-skills-mcp
go build -o "$BIN_DIR/superpower-tool" ./plugins/superpower/cmd/superpower-tool

# Backward-compatible convenience links for older manifests/manual invocations.
if ln -sf "$BIN_DIR/tastecode-superpower-skills-mcp" "$PLUGIN_DIR/bin/tastecode-superpower-skills-mcp" 2>/dev/null; then
  ln -sf "$BIN_DIR/superpower-tool" "$PLUGIN_DIR/bin/superpower-tool" 2>/dev/null || true
else
  cp "$BIN_DIR/tastecode-superpower-skills-mcp" "$PLUGIN_DIR/bin/tastecode-superpower-skills-mcp"
  cp "$BIN_DIR/superpower-tool" "$PLUGIN_DIR/bin/superpower-tool"
fi

printf 'built superpower plugin tools for %s in %s\n' "$PLATFORM" "$BIN_DIR"
