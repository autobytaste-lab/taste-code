#!/usr/bin/env sh
set -eu

PLUGIN_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
REPO_GO_DIR="$(CDPATH= cd -- "$PLUGIN_DIR/../.." && pwd)"

mkdir -p "$PLUGIN_DIR/bin"
cd "$REPO_GO_DIR"

tmp="$(mktemp "${TMPDIR:-/tmp}/ssh-openssh-tool.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

go build -o "$tmp" ./plugins/ssh-openssh/cmd/ssh-openssh-tool
mv "$tmp" "$PLUGIN_DIR/bin/ssh-openssh-tool"
chmod 700 "$PLUGIN_DIR/bin/ssh-openssh-tool"
