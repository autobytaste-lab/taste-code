#!/bin/bash
# Quick start script for Claw Code with OpenClaw
# Usage: ./start-claw.sh [command]
# Examples:
#   ./start-claw.sh              # Start interactive REPL
#   ./start-claw.sh "summarize"  # Run one-shot command

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CLAW_BIN="$SCRIPT_DIR/rust/target/debug/claw"

if [ ! -x "$CLAW_BIN" ]; then
    echo "❌ Error: Claw Code binary not found at $CLAW_BIN"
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
    echo "  B) Run interactive login:     $CLAW_BIN login"
    echo ""
    
    # If no command provided, start REPL anyway (will prompt for auth)
    if [ $# -eq 0 ]; then
        exec "$CLAW_BIN"
    fi
fi

# Check if running a one-shot command
if [ $# -gt 0 ] && [[ "$1" != "--"* ]]; then
    # One-shot mode: run command and exit
    echo "🦀 Running: $*"
    exec "$CLAW_BIN" "$@"
else
    # Interactive REPL mode
    if [ $# -eq 0 ]; then
        echo "🚀 Starting Claw Code interactive REPL..."
        echo ""
        echo "Once inside, run '/doctor' for your first health check!"
        echo ""
    else
        echo "⚙️  Running: $*"
    fi
    
    exec "$CLAW_BIN" "$@"
fi
