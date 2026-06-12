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

go build -o "$BIN_DIR/tastecode-AutoByTaste-skills-mcp" ./plugins/AutoByTaste/cmd/tastecode-AutoByTaste-skills-mcp
go build -o "$BIN_DIR/AutoByTaste-tool" ./plugins/AutoByTaste/cmd/AutoByTaste-tool

# Backward-compatible convenience links for older manifests/manual invocations.
if ln -sf "$BIN_DIR/tastecode-AutoByTaste-skills-mcp" "$PLUGIN_DIR/bin/tastecode-AutoByTaste-skills-mcp" 2>/dev/null; then
  ln -sf "$BIN_DIR/AutoByTaste-tool" "$PLUGIN_DIR/bin/AutoByTaste-tool" 2>/dev/null || true
else
  cp "$BIN_DIR/tastecode-AutoByTaste-skills-mcp" "$PLUGIN_DIR/bin/tastecode-AutoByTaste-skills-mcp"
  cp "$BIN_DIR/AutoByTaste-tool" "$PLUGIN_DIR/bin/AutoByTaste-tool"
fi

printf 'built AutoByTaste plugin tools for %s in %s\n' "$PLATFORM" "$BIN_DIR"
