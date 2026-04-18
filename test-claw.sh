#!/bin/bash
# Quick test script for TasteCode with LM Studio

export ANTHROPIC_BASE_URL="http://localhost:1234"
export ANTHROPIC_AUTH_TOKEN="lmstudio"

cd rust

echo "🦀 Testing TasteCode with LM Studio..."
echo ""
echo "Configuration:"
echo "  Base URL: $ANTHROPIC_BASE_URL"
echo "  Auth Token: ${ANTHROPIC_AUTH_TOKEN:0:10}..."
echo ""

# Test simple command first
./target/debug/tastecode --permission-mode read-only "what directories are in this repo?" 2>&1 | head -30

