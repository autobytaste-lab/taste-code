"""Shared environment configuration for the pronunciation plugin.

This module is intentionally tiny and dependency-free so all Python entry points
(app server, model downloader, tests, and helper scripts) can read the same
plugin .env file before evaluating model and pipeline settings.
"""

from __future__ import annotations

import os
from pathlib import Path

PLUGIN_ROOT = Path(__file__).resolve().parents[2]

DEFAULT_MODEL_URL = "http://127.0.0.1:18765/transcribe"
DEFAULT_FALLBACK_ASR_MODEL_ID = "facebook/wav2vec2-finetuned-pronunciation-correction"
DEFAULT_FALLBACK_ASR_MODEL_DIR = PLUGIN_ROOT / "models" / "wav2vec2-finetuned-pronunciation-correction"
DEFAULT_PRIMARY_ASR_MODEL_ID = "openai/whisper-large-v3-turbo"
DEFAULT_PRIMARY_ASR_MODEL_DIR = PLUGIN_ROOT / "models" / "whisper-large-v3-turbo"
DEFAULT_ALIGNMENT_MODEL_ID = "facebook/wav2vec2-large-960h-lv60-self"
DEFAULT_ALIGNMENT_MODEL_DIR = PLUGIN_ROOT / "models" / "wav2vec2-large-960h-lv60-self"
DEFAULT_LLM_MODEL_ID = "google/gemma-3n-E2B-it"
DEFAULT_LLM_MODEL_DIR = PLUGIN_ROOT / "models" / "gemma-3n-E2B-it"
DEFAULT_VLM_MODEL_ID = "Qwen/Qwen2.5-VL-7B-Instruct"
DEFAULT_VLM_MODEL_DIR = PLUGIN_ROOT / "models" / "Qwen2.5-VL-7B-Instruct"
DEFAULT_STT_PROVIDER = "local_transformers_whisper"
# Keep user-visible transcripts on Whisper/STT by default. CTC wav2vec2 models
# are still available as an explicit fallback, but they often omit word
# delimiters, which makes the UI "We heard" text look like one long word.
DEFAULT_STT_FALLBACK = "none"
DEFAULT_PRONUNCIATION_PROVIDER = "forced_alignment"
DEFAULT_MAX_AUDIO_BYTES = 10 * 1024 * 1024
DEFAULT_HTTP_TIMEOUT_SECONDS = 60
DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS = 120
DEFAULT_CORS_ORIGINS = "http://127.0.0.1:5173,http://localhost:5173"
DEFAULT_TTS_MODEL_ID = "microsoft/speecht5_tts"
DEFAULT_TTS_MODEL_DIR = PLUGIN_ROOT / "models" / "speecht5_tts"
DEFAULT_TTS_VOCODER_MODEL_ID = "microsoft/speecht5_hifigan"
DEFAULT_TTS_VOCODER_MODEL_DIR = PLUGIN_ROOT / "models" / "speecht5_hifigan"
DEFAULT_TTS_MODEL = "kokoro"
DEFAULT_TTS_BASE_URL = "http://127.0.0.1:8000"
DEFAULT_CHAT_BASE_URL = "http://127.0.0.1:1234"

_DOTENV_LOADED = False


def load_plugin_env() -> None:
    """Load the first available plugin .env file without overriding real env vars."""
    global _DOTENV_LOADED
    if _DOTENV_LOADED:
        return
    _DOTENV_LOADED = True
    for path in _candidate_dotenv_paths():
        if path.is_file():
            _load_dotenv_file(path)
            return


def _candidate_dotenv_paths() -> list[Path]:
    paths: list[Path] = []
    explicit = os.getenv("PRONUNCIATION_MCP_ENV_FILE", "").strip()
    if explicit:
        paths.append(Path(explicit).expanduser())
    paths.append(Path.cwd() / ".env")
    paths.append(PLUGIN_ROOT / ".env")
    return _dedupe_paths(paths)


def _dedupe_paths(paths: list[Path]) -> list[Path]:
    seen: set[str] = set()
    result: list[Path] = []
    for path in paths:
        try:
            key = str(path.resolve())
        except OSError:
            key = str(path.absolute())
        if key not in seen:
            seen.add(key)
            result.append(path)
    return result


def _load_dotenv_file(path: Path) -> None:
    try:
        lines = path.read_text(encoding="utf-8").splitlines()
    except OSError:
        return
    for line in lines:
        parsed = _parse_dotenv_line(line)
        if parsed is None:
            continue
        key, value = parsed
        if os.getenv(key, "").strip() == "":
            os.environ[key] = value


def _parse_dotenv_line(line: str) -> tuple[str, str] | None:
    stripped = line.strip()
    if not stripped or stripped.startswith("#"):
        return None
    if stripped.startswith("export "):
        stripped = stripped[len("export ") :].strip()
    if "=" not in stripped:
        return None
    key, value = stripped.split("=", 1)
    key = key.strip()
    if not key or any(ch.isspace() for ch in key):
        return None
    value = value.strip()
    if len(value) >= 2 and value[0] == value[-1] and value[0] in {"'", '"'}:
        value = value[1:-1]
    return key, value


def env_str(key: str, default: str) -> str:
    load_plugin_env()
    return os.getenv(key, default).strip() or default


def env_int(key: str, default: int) -> int:
    raw = env_str(key, str(default))
    try:
        return int(raw)
    except ValueError:
        return default


def env_float(key: str, default: float) -> float:
    raw = env_str(key, str(default))
    try:
        return float(raw)
    except ValueError:
        return default


def env_bool(key: str, default: bool) -> bool:
    raw_default = "1" if default else "0"
    raw = env_str(key, raw_default).lower()
    return raw not in {"", "0", "false", "no", "off", "none"}


def env_path(key: str, default: Path) -> Path:
    load_plugin_env()
    configured = os.getenv(key, "").strip()
    return Path(configured).expanduser() if configured else default


load_plugin_env()
