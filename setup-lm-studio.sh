#!/bin/bash
# Setup script to configure TasteCode with LM Studio local API server
# No API key required - uses LM Studio's built-in authentication

set -e

LM_STUDIO_HOST="${LM_STUDIO_HOST:-localhost}"
LM_STUDIO_PORT="${LM_STUDIO_PORT:-1234}"
TASTECODE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "🦀 Configuring TasteCode for LM Studio Local Server"
echo "=================================================="
echo ""
echo "Endpoint: http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1"
echo ""

# Create config directory if needed
mkdir -p "$TASTECODE_DIR/rust/.tastecode"

# Write the local configuration with increased timeouts
cat > "$TASTECODE_DIR/rust/.tastecode/settings.local.json" <<EOF
{
  "anthropic": {
    "base_url": "http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1",
    "api_key": "",
    "timeout_seconds": 300,
    "max_retries": 3,
    "retry_delay_ms": 1000
  },
  "tools": {
    "default_timeout_seconds": 300,
    "tool_all_timeout_seconds": 600,
    "timeout_multiplier": 2.0,
    "max_concurrent_tools": 5
  },
  "model": {
    "name": "auto",
    "temperature": 0.7,
    "top_p": 0.9,
    "max_tokens": 8192
  },
  "permissions": {
    "default_mode": "read-only",
    "sandbox_enabled": false
  },
  "logging": {
    "level": "info",
    "include_tool_calls": true,
    "include_response_data": true
  }
}
EOF

echo "✅ Configuration saved to: $TASTECODE_DIR/rust/.tastecode/settings.local.json"
echo ""
echo "Environment variables set for this session:"
export ANTHROPIC_BASE_URL="http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1"
echo "  export ANTHROPIC_BASE_URL=\"http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1\""
echo ""

# Check if LM Studio server is running
echo "🔍 Checking if LM Studio server is running..."
if curl -s --max-time 2 "http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1/models" > /dev/null 2>&1; then
    echo "✅ LM Studio API server is RUNNING at http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}"
else
    echo "⚠️  WARNING: LM Studio server not responding on port ${LM_STUDIO_PORT}"
    echo ""
    echo "To start the LM Studio server:"
    echo "  1. Open LM Studio app"
    echo "  2. Go to 'Developer' tab"
    echo "  3. Toggle 'Start server' switch"
    echo "  OR run: lms server start"
    echo ""
    echo "You can change the port in LM Studio settings if needed."
fi

echo ""
echo "=================================================="
echo "🚀 Ready to use!"
echo ""
echo "Quick start:"
echo "  cd $TASTECODE_DIR/rust"
echo "  ./target/debug/tastecode"
echo ""
echo "Or run a one-shot command:"
echo "  cd $TASTECODE_DIR/rust"
echo "  ANTHROPIC_BASE_URL=\"http://${LM_STUDIO_HOST}:${LM_STUDIO_PORT}/v1\" \\"
echo "  ./target/debug/tastecode 'summarize this repository'"
echo ""
