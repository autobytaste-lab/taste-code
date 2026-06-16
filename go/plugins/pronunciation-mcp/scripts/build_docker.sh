#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"
REPO_ROOT="$(cd "$REPO_GO_DIR/.." && pwd)"
IMAGE_TAG="${1:-pronunciation-mcp:local}"

if ! command -v docker >/dev/null 2>&1; then
  echo "error: docker is not installed or not on PATH" >&2
  exit 1
fi

if [[ ! -f "$REPO_ROOT/go/go.mod" || ! -d "$REPO_ROOT/go/plugins/pronunciation-mcp" ]]; then
  echo "error: could not locate repository root for Docker build" >&2
  exit 1
fi

exec docker build \
  -f "$REPO_ROOT/go/plugins/pronunciation-mcp/Dockerfile" \
  -t "$IMAGE_TAG" \
  "$REPO_ROOT"
