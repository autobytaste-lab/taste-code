#!/usr/bin/env sh
set -eu
PLUGIN_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "$PLUGIN_DIR/bin"
cat > "$PLUGIN_DIR/bin/windows-mcp" <<'SH'
#!/usr/bin/env sh
set -eu
cmd=${TASTECODE_WINDOWS_MCP_COMMAND:-uvx}
args=${TASTECODE_WINDOWS_MCP_ARGS:-windows-mcp serve}
# shellcheck disable=SC2086
exec "$cmd" $args
SH
chmod +x "$PLUGIN_DIR/bin/windows-mcp"
echo "Windows MCP wrapper installed at $PLUGIN_DIR/bin/windows-mcp"
