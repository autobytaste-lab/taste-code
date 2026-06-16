#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "error: $*" >&2
  exit 1
}

warn() {
  echo "warning: $*" >&2
}

usage() {
  cat <<'USAGE'
Usage: scripts/package_standalone.sh <destination-dir>

Creates a macOS standalone pronunciation-mcp folder containing the Go MCP binary,
Python API source, Python API dependencies, UI source, UI dependencies, scripts, docs, manifest, and local model assets.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

DEST="${1:-}"
[[ -n "$DEST" ]] || { usage >&2; exit 2; }

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PLUGIN_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_GO_DIR="$(cd "$PLUGIN_DIR/../.." && pwd)"

[[ "$(uname -s)" == "Darwin" ]] || fail "v1 standalone packaging supports macOS only"
[[ -f "$PLUGIN_DIR/plugin.json" ]] || fail "missing plugin.json; run from pronunciation-mcp source tree"
[[ -f "$PLUGIN_DIR/main.go" ]] || fail "missing main.go; run from pronunciation-mcp source tree"
[[ -f "$PLUGIN_DIR/Dockerfile" ]] || fail "missing Dockerfile"
[[ -f "$PLUGIN_DIR/Dockerfile.dockerignore" ]] || fail "missing Dockerfile.dockerignore"
[[ -f "$PLUGIN_DIR/.dockerignore" ]] || fail "missing .dockerignore"
[[ -f "$PLUGIN_DIR/docker-compose.cloudflare-tunnel.yml" ]] || fail "missing docker-compose.cloudflare-tunnel.yml"
[[ -f "$PLUGIN_DIR/.env.example" ]] || fail "missing .env.example"
[[ -f "$PLUGIN_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"
[[ -f "$PLUGIN_DIR/README.md" ]] || fail "missing README.md"
[[ -d "$PLUGIN_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -f "$PLUGIN_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -d "$PLUGIN_DIR/python/.venv" ]] || fail "missing python/.venv; run scripts/setup_local_api.sh before packaging a fully standalone bundle"
[[ -x "$PLUGIN_DIR/python/.venv/bin/python" ]] || fail "missing executable python/.venv/bin/python; run scripts/setup_local_api.sh"
[[ -f "$PLUGIN_DIR/ui/package.json" ]] || fail "missing ui/package.json"
[[ -d "$PLUGIN_DIR/ui/node_modules" ]] || fail "missing ui/node_modules; run scripts/setup_ui.sh before packaging a fully standalone bundle"

DEST_PARENT="$(dirname "$DEST")"
mkdir -p "$DEST_PARENT"
DEST_PARENT="$(cd "$DEST_PARENT" && pwd)"
DEST_BASE="$(basename "$DEST")"
DEST="$DEST_PARENT/$DEST_BASE"

[[ "$DEST" != "$PLUGIN_DIR" ]] || fail "destination must not be the source plugin directory"
[[ "$DEST" != "$PLUGIN_DIR"/* ]] || fail "destination must not be inside the source plugin directory"

if [[ -e "$DEST" ]]; then
  fail "destination already exists: $DEST"
fi

REQUIRED_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_required_models.txt"
OPTIONAL_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_optional_models.txt"
[[ -f "$REQUIRED_MODELS_FILE" ]] || fail "missing scripts/standalone_required_models.txt"
[[ -f "$OPTIONAL_MODELS_FILE" ]] || fail "missing scripts/standalone_optional_models.txt"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$PLUGIN_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$REQUIRED_MODELS_FILE"

mkdir -p "$PLUGIN_DIR/bin"
if [[ ! -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]]; then
  echo "Building bin/pronunciation-mcp for macOS..."
  (cd "$REPO_GO_DIR" && go build -o "$PLUGIN_DIR/bin/pronunciation-mcp" ./plugins/pronunciation-mcp)
fi
[[ -x "$PLUGIN_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp after build"

mkdir -p "$DEST"
mkdir -p "$DEST/bin" "$DEST/scripts" "$DEST/python" "$DEST/models" "$DEST/ui"

cp "$PLUGIN_DIR/plugin.json" "$DEST/plugin.json"
cp "$PLUGIN_DIR/README.md" "$DEST/README.md"
cp "$PLUGIN_DIR/STANDALONE.md" "$DEST/STANDALONE.md"
cp "$PLUGIN_DIR/Dockerfile" "$DEST/Dockerfile"
cp "$PLUGIN_DIR/Dockerfile.dockerignore" "$DEST/Dockerfile.dockerignore"
cp "$PLUGIN_DIR/.dockerignore" "$DEST/.dockerignore"
cp "$PLUGIN_DIR/docker-compose.cloudflare-tunnel.yml" "$DEST/docker-compose.cloudflare-tunnel.yml"
cp "$PLUGIN_DIR/.env.example" "$DEST/.env.example"
cp "$PLUGIN_DIR/bin/pronunciation-mcp" "$DEST/bin/pronunciation-mcp"
chmod +x "$DEST/bin/pronunciation-mcp"

for script in setup_local_api.sh run_local_api.sh start_standalone.sh serve_http.sh setup_ui.sh run_ui.sh verify_standalone.sh package_standalone.sh docker_entrypoint.sh build_docker.sh; do
  [[ -f "$PLUGIN_DIR/scripts/$script" ]] || fail "missing scripts/$script"
  cp "$PLUGIN_DIR/scripts/$script" "$DEST/scripts/$script"
  chmod +x "$DEST/scripts/$script"
done
cp "$REQUIRED_MODELS_FILE" "$DEST/scripts/standalone_required_models.txt"
cp "$OPTIONAL_MODELS_FILE" "$DEST/scripts/standalone_optional_models.txt"

rsync -a --delete \
  --exclude '__pycache__' \
  --exclude '.pytest_cache' \
  "$PLUGIN_DIR/python/" "$DEST/python/"

rsync -a --delete \
  --exclude '.vite' \
  "$PLUGIN_DIR/ui/" "$DEST/ui/"

rsync -a --delete "$PLUGIN_DIR/models/" "$DEST/models/"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$DEST/models/$model" ]] || fail "required model was not copied: models/$model"
done < "$REQUIRED_MODELS_FILE"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  if [[ ! -d "$DEST/models/$model" ]]; then
    warn "optional model not found and not copied: models/$model"
  fi
done < "$OPTIONAL_MODELS_FILE"

cat > "$DEST/STANDALONE_MANIFEST.json" <<JSON
{
  "name": "pronunciation-mcp-standalone",
  "platform": "macos",
  "source_plugin": "pronunciation-mcp",
  "generated_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "mcp_command": "./bin/pronunciation-mcp",
  "local_api_url": "http://127.0.0.1:18765",
  "model_url": "http://127.0.0.1:18765/transcribe",
  "host_prerequisites": ["python3", "ffmpeg", "node"],
  "python_dependencies": "python/.venv",
  "ui_dependencies": "ui/node_modules",
  "models_dir": "models",
  "required_models_file": "scripts/standalone_required_models.txt",
  "optional_models_file": "scripts/standalone_optional_models.txt"
}
JSON

find "$DEST" -name '.DS_Store' -delete
"$DEST/scripts/verify_standalone.sh" "$DEST"

echo "Standalone pronunciation MCP bundle created at: $DEST"
