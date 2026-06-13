#!/usr/bin/env sh
set -eu

PLUGIN_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_GO_DIR="$(CDPATH= cd -- "$PLUGIN_DIR/../.." && pwd)"

mkdir -p "$PLUGIN_DIR/bin"
cd "$REPO_GO_DIR"

go build -o "$PLUGIN_DIR/bin/tastecode-office-skills-mcp" ./plugins/officeskills/cmd/tastecode-office-skills-mcp
go build -o "$PLUGIN_DIR/bin/office-skill-tool" ./plugins/officeskills/cmd/office-skill-tool
