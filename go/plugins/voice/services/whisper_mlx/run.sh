#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

if ! command -v ffmpeg >/dev/null 2>&1; then
  echo "ffmpeg is required. On macOS: brew install ffmpeg" >&2
  exit 1
fi

if [ ! -d .venv ]; then
  python3 -m venv .venv
fi

. .venv/bin/activate
python -m pip install --upgrade pip
python -m pip install -r requirements.txt

: "${WHISPER_MLX_MODEL:=mlx-community/whisper-large-v3-turbo}"
: "${WHISPER_MLX_HOST:=127.0.0.1}"
: "${WHISPER_MLX_PORT:=8766}"

export WHISPER_MLX_MODEL
exec uvicorn server:app --host "$WHISPER_MLX_HOST" --port "$WHISPER_MLX_PORT"
