#!/bin/bash

# TasteCode Runtime and Web UI Restart Script
# This script stops any running instances and restarts both the Go runtime and Flutter web UI

echo "=== TasteCode Runtime and Web UI Restart ==="

# Get the absolute path to the script's directory
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

# Stop any running processes
echo "Stopping any running processes..."
pkill -f "go run.*cmd/tastecode" 2>/dev/null || true
pkill -f "flutter run -d chrome" 2>/dev/null || true
pkill -f "dart.*run.*web" 2>/dev/null || true
sleep 2

# Start Go runtime backend
echo "Starting Go runtime backend..."
cd "$SCRIPT_DIR/go"

# Check if .env file exists
if [ ! -f .env ]; then
    echo "Warning: .env file not found in go/ directory"
    echo "Creating basic .env if needed..."
fi

# Start Go runtime in background with logging
nohup go run cmd/tastecode/main.go web --port 8765 --no-tunnel > "${SCRIPT_DIR}/logs/tastecode-runtime.log" 2>&1 &
GO_PID=$!
echo "Go runtime started with PID: $GO_PID"

# Wait a moment for Go runtime to initialize
echo "Waiting for Go runtime to initialize..."
sleep 3

# Start Flutter web UI
echo "Starting Flutter web UI..."
cd "$SCRIPT_DIR/clients/flutter/tastecode_ui"

# Get Flutter dependencies if needed
if [ ! -d .dart_tool ]; then
    echo "Getting Flutter dependencies..."
    flutter pub get
fi

# Start Flutter web in background with logging
nohup flutter run -d chrome --release > "${SCRIPT_DIR}/logs/tastecode-web-ui.log" 2>&1 &
FLUTTER_PID=$!
echo "Flutter web UI started with PID: $FLUTTER_PID"

echo ""
echo "=== Restart Complete ==="
echo "Go runtime PID: $GO_PID"
echo "Flutter web UI PID: $FLUTTER_PID"
echo ""
echo "Logs:"
echo "  Runtime: logs/tastecode-runtime.log"
echo "  Web UI:  logs/tastecode-web-ui.log"
echo ""
echo "To stop these processes, run: pkill -f 'go run.*cmd/tastecode' && pkill -f 'flutter run'"
echo "Or use the provided stop script if available."
