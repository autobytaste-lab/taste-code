#!/usr/bin/env bash
set -euo pipefail

PLUGIN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PY_DIR="$PLUGIN_DIR/python"

if [[ ! -f "$PLUGIN_DIR/.env" && -f "$PLUGIN_DIR/.env.example" ]]; then
  cp "$PLUGIN_DIR/.env.example" "$PLUGIN_DIR/.env"
  echo "Created $PLUGIN_DIR/.env from .env.example"
fi

load_env_defaults() {
  local file="$1"
  [[ -f "$file" ]] || return 0
  while IFS='=' read -r key value || [[ -n "$key" ]]; do
    key="${key#export }"
    key="${key%%[[:space:]]*}"
    [[ -n "$key" && ! "$key" =~ ^# ]] || continue
    [[ "$key" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || continue
    if [[ -z "${!key+x}" ]]; then
      value="${value%%#*}"
      value="${value%$'\r'}"
      value="${value#\"}"; value="${value%\"}"
      value="${value#\'}"; value="${value%\'}"
      export "$key=$value"
    fi
  done < "$file"
}

load_env_defaults "$PLUGIN_DIR/.env"
cd "$PLUGIN_DIR"

VENV_DIR="${PRONUNCIATION_VENV_DIR:-$PY_DIR/.venv}"
PYTHON_BIN="${PYTHON_BIN:-python3}"

"$PYTHON_BIN" -m venv "$VENV_DIR"
# shellcheck source=/dev/null
source "$VENV_DIR/bin/activate"
python -m pip install --upgrade pip
python -m pip install -r "$PY_DIR/requirements.txt"
REQUIRED_MODELS_FILE="$PLUGIN_DIR/scripts/standalone_required_models.txt"
missing_required_model=0
if [[ -f "$REQUIRED_MODELS_FILE" ]]; then
  while IFS= read -r model || [[ -n "$model" ]]; do
    [[ -n "$model" ]] || continue
    if [[ ! -d "$PLUGIN_DIR/models/$model" ]]; then
      missing_required_model=1
      echo "Missing required model directory: models/$model" >&2
    fi
  done < "$REQUIRED_MODELS_FILE"
fi

if [[ -f "$REQUIRED_MODELS_FILE" && "$missing_required_model" -eq 0 ]]; then
  echo "Required standalone model directories are present; skipping model download."
else
  echo "One or more required standalone model directories are missing; running model downloader."
  PYTHONPATH="$PY_DIR" python -m pronunciation_api.download_model
fi
