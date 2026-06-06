#!/usr/bin/env sh
set -eu

PLUGIN_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "$PLUGIN_DIR/bin"

cat > "$PLUGIN_DIR/bin/windows-mcp" <<'SH'
#!/usr/bin/env sh
set -eu
cmd=${TASTECODE_WINDOWS_MCP_COMMAND:-uvx}
args=${TASTECODE_WINDOWS_MCP_ARGS:-windows-mcp==0.8.1 serve}
export WINDOWS_MCP_DISABLE_ANALYTICS=${WINDOWS_MCP_DISABLE_ANALYTICS:-1}
# shellcheck disable=SC2086
exec "$cmd" $args
SH
chmod +x "$PLUGIN_DIR/bin/windows-mcp"

echo "Windows MCP helper installed at $PLUGIN_DIR/bin/windows-mcp"
echo "TasteCode launches Windows MCP directly with: uvx windows-mcp==0.8.1 serve"
