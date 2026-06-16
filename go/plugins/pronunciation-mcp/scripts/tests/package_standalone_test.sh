#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR"' EXIT

assert_not_exists() {
  local path="$1"
  [[ ! -e "$path" ]] || fail "expected path to be absent: $path"
}

assert_exists() {
  local path="$1"
  [[ -e "$path" ]] || fail "expected path to exist: $path"
}

bash -n "$PLUGIN_DIR/scripts/package_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/verify_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/start_standalone.sh"
bash -n "$PLUGIN_DIR/scripts/setup_ui.sh"
bash -n "$PLUGIN_DIR/scripts/run_ui.sh"

OUT="$WORK_DIR/pronunciation-standalone"
"$PLUGIN_DIR/scripts/package_standalone.sh" "$OUT"

assert_exists "$OUT/plugin.json"
assert_exists "$OUT/STANDALONE.md"
assert_exists "$OUT/STANDALONE_MANIFEST.json"
assert_exists "$OUT/bin/pronunciation-mcp"
assert_exists "$OUT/python/pronunciation_api"
assert_exists "$OUT/ui/package.json"
assert_exists "$OUT/scripts/start_standalone.sh"
assert_exists "$OUT/scripts/verify_standalone.sh"
assert_exists "$OUT/models/whisper-large-v3-turbo"
assert_exists "$OUT/models/wav2vec2-large-960h-lv60-self"
assert_exists "$OUT/models/wav2vec2-finetuned-pronunciation-correction"

assert_not_exists "$OUT/python/.venv"
assert_not_exists "$OUT/ui/node_modules"
assert_not_exists "$OUT/.tmp"
assert_not_exists "$OUT/.pytest_cache"

if find "$OUT" -name '*.pid' -o -name '*.log' | grep -q .; then
  fail "export contains pid/log files"
fi

"$OUT/scripts/verify_standalone.sh" "$OUT"
echo "package_standalone_test passed"
