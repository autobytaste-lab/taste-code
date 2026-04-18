#!/bin/bash
# Quick start script for TasteCode with OpenClaw
# Usage: ./start-tastecode.sh [command]
# Examples:
#   ./start-tastecode.sh              # Start interactive REPL
#   ./start-tastecode.sh "summarize"  # Run one-shot command

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TASTECODE_BIN="$SCRIPT_DIR/rust/target/debug/tastecode"

if [ ! -x "$TASTECODE_BIN" ]; then
    echo "❌ Error: TasteCode binary not found at $TASTECODE_BIN"
    echo "   Run 'cargo build --workspace' first in the rust/ directory"
    exit 1
fi

cd "$SCRIPT_DIR/rust"

# Check if API key is set
if [ -z "$ANTHROPIC_API_KEY" ]; then
    echo "⚠️  Warning: ANTHROPIC_API_KEY not set"
    echo ""
    echo "Choose one of these options:"
    echo "  A) Set environment variable: export ANTHROPIC_API_KEY='sk-ant-...'"
    echo "  B) Run interactive login:     $TASTECODE_BIN login"
    echo ""
    
    # If no command provided, start REPL anyway (will prompt for auth)
    if [ $# -eq 0 ]; then
        exec "$TASTECODE_BIN"
    fi
fi

# Check if running a one-shot command
if [ $# -gt 0 ] && [[ "$1" != "--"* ]]; then
    # One-shot mode: run command and exit
    echo "🦀 Running: $*"
    exec "$TASTECODE_BIN" "$@"
else
    # Interactive REPL mode
    if [ $# -eq 0 ]; then
        echo "🚀 Starting TasteCode interactive REPL..."
        echo ""
        echo "Once inside, run '/doctor' for your first health check!"
        echo ""
    else
        echo "⚙️  Running: $*"
    fi
    
    exec "$TASTECODE_BIN" "$@"
fi
