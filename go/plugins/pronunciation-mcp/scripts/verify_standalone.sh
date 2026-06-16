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
Usage: scripts/verify_standalone.sh [bundle-dir]

Checks a pronunciation-mcp standalone folder for required files, executable scripts,
model directories, bundled Python/UI dependencies, and host prerequisites. Defaults to the parent directory of this
script when bundle-dir is omitted.
USAGE
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEFAULT_BUNDLE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
BUNDLE_DIR="${1:-$DEFAULT_BUNDLE_DIR}"
BUNDLE_DIR="$(cd "$BUNDLE_DIR" && pwd)"

[[ -d "$BUNDLE_DIR" ]] || fail "bundle directory does not exist: $BUNDLE_DIR"
[[ -f "$BUNDLE_DIR/plugin.json" ]] || fail "missing plugin.json"
[[ -f "$BUNDLE_DIR/README.md" ]] || fail "missing README.md"
[[ -f "$BUNDLE_DIR/STANDALONE.md" ]] || fail "missing STANDALONE.md"
[[ -f "$BUNDLE_DIR/Dockerfile" ]] || fail "missing Dockerfile"
[[ -f "$BUNDLE_DIR/Dockerfile.dockerignore" ]] || fail "missing Dockerfile.dockerignore"
[[ -f "$BUNDLE_DIR/.dockerignore" ]] || fail "missing .dockerignore"
[[ -f "$BUNDLE_DIR/docker-compose.cloudflare-tunnel.yml" ]] || fail "missing docker-compose.cloudflare-tunnel.yml"
[[ -f "$BUNDLE_DIR/.env.example" ]] || fail "missing .env.example"
[[ -x "$BUNDLE_DIR/bin/pronunciation-mcp" ]] || fail "missing executable bin/pronunciation-mcp"
[[ -f "$BUNDLE_DIR/python/requirements.txt" ]] || fail "missing python/requirements.txt"
[[ -d "$BUNDLE_DIR/python/pronunciation_api" ]] || fail "missing python/pronunciation_api"
[[ -d "$BUNDLE_DIR/python/.venv" ]] || fail "missing bundled Python dependencies: python/.venv"
[[ -x "$BUNDLE_DIR/python/.venv/bin/python" ]] || fail "missing bundled Python executable: python/.venv/bin/python"
[[ -f "$BUNDLE_DIR/ui/package.json" ]] || fail "missing ui/package.json"
[[ -f "$BUNDLE_DIR/ui/index.html" ]] || fail "missing ui/index.html"
[[ -d "$BUNDLE_DIR/ui/node_modules" ]] || fail "missing bundled UI dependencies: ui/node_modules"

for script in setup_local_api.sh run_local_api.sh start_standalone.sh serve_http.sh setup_ui.sh run_ui.sh verify_standalone.sh package_standalone.sh docker_entrypoint.sh build_docker.sh; do
  [[ -x "$BUNDLE_DIR/scripts/$script" ]] || fail "missing executable scripts/$script"
done

REQUIRED_MODELS_FILE="$BUNDLE_DIR/scripts/standalone_required_models.txt"
OPTIONAL_MODELS_FILE="$BUNDLE_DIR/scripts/standalone_optional_models.txt"
[[ -f "$REQUIRED_MODELS_FILE" ]] || fail "missing scripts/standalone_required_models.txt"
[[ -f "$OPTIONAL_MODELS_FILE" ]] || fail "missing scripts/standalone_optional_models.txt"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$BUNDLE_DIR/models/$model" ]] || fail "missing required model directory: models/$model"
done < "$REQUIRED_MODELS_FILE"

while IFS= read -r model || [[ -n "$model" ]]; do
  [[ -n "$model" ]] || continue
  [[ -d "$BUNDLE_DIR/models/$model" ]] || warn "optional model directory not present: models/$model"
done < "$OPTIONAL_MODELS_FILE"

for excluded in .pytest_cache .tmp; do
  [[ ! -e "$BUNDLE_DIR/$excluded" ]] || fail "excluded artifact is present: $excluded"
done

if find "$BUNDLE_DIR" \( -name '*.pid' -o -name '*.log' \) -print -quit | grep -q .; then
  fail "bundle contains runtime PID/log files"
fi

for cmd in python3 ffmpeg node; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    warn "host prerequisite not found on PATH: $cmd"
  fi
done

if command -v python3 >/dev/null 2>&1; then
  python3 -m pip --version >/dev/null 2>&1 || warn "python3 is present but python3 -m pip is unavailable; bundled dependencies can run, but repair/setup cannot install missing packages"
fi

if [[ ! -f "$BUNDLE_DIR/.env" ]]; then
  warn ".env is not present; copy .env.example to .env before runtime setup"
fi

if [[ -f "$BUNDLE_DIR/.env" ]] && ! grep -q 'PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe' "$BUNDLE_DIR/.env"; then
  warn ".env does not use the default local PRONUNCIATION_MODEL_URL"
fi

echo "standalone verification passed: $BUNDLE_DIR"
