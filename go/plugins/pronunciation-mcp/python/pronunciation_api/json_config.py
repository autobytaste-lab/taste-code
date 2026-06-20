"""Shared JSON configuration module for the pronunciation plugin.

Reads config.json from the plugin root and provides typed accessors.
Environment variables take precedence over JSON values, so Docker/k8s
deployments can still override settings via env vars.

config.json is the single source of truth.  Python-code defaults here
are ONLY used when config.json is entirely missing (e.g. fresh checkout).
"""

from __future__ import annotations

import json
import os
import sys
from pathlib import Path

PLUGIN_ROOT = Path(__file__).resolve().parents[2]

# ---------------------------------------------------------------------------
# Defaults (only when no config.json is found)
# ---------------------------------------------------------------------------

DEFAULT_FALLBACK_ASR_MODEL_ID = "facebook/wav2vec2-finetuned-pronunciation-correction"
DEFAULT_FALLBACK_ASR_MODEL_DIR = (
    PLUGIN_ROOT / "models" / "wav2vec2-finetuned-pronunciation-correction"
)
DEFAULT_PRIMARY_ASR_MODEL_ID = "openai/whisper-large-v3"
DEFAULT_PRIMARY_ASR_MODEL_DIR = PLUGIN_ROOT / "models" / "whisper-large-v3"
DEFAULT_ALIGNMENT_MODEL_ID = "facebook/wav2vec2-large-960h-lv60-self"
DEFAULT_ALIGNMENT_MODEL_DIR = PLUGIN_ROOT / "models" / "wav2vec2-large-960h-lv60-self"
DEFAULT_LLM_MODEL_ID = "google/gemma-4-e4b"
DEFAULT_LLM_MODEL_DIR = PLUGIN_ROOT / "models" / "gemma-4-e4b"
DEFAULT_VLM_MODEL_ID = "Qwen/Qwen2.5-VL-7B-Instruct"
DEFAULT_VLM_MODEL_DIR = PLUGIN_ROOT / "models" / "Qwen2.5-VL-7B-Instruct"
DEFAULT_TTS_MODEL_ID = "microsoft/speecht5_tts"
DEFAULT_TTS_MODEL_DIR = PLUGIN_ROOT / "models" / "speecht5_tts"
DEFAULT_TTS_VOCODER_MODEL_ID = "microsoft/speecht5_hifigan"
DEFAULT_TTS_VOCODER_MODEL_DIR = PLUGIN_ROOT / "models" / "speecht5_hifigan"
DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS = 120
DEFAULT_CORS_ORIGINS = "http://127.0.0.1:5173,http://localhost:5173"
DEFAULT_TTS_MODEL = "kokoro"

# ---------------------------------------------------------------------------
# JSON config cache
# ---------------------------------------------------------------------------

_CONFIG_CACHE: dict | None = None


def _load_json_config() -> dict:
    """Load config.json from the plugin root. Returns empty dict if missing/invalid."""
    candidates: list[Path] = []

    explicit = os.getenv("PRONUNCIATION_MCP_CONFIG_FILE", "").strip()
    if explicit:
        candidates.append(Path(explicit).expanduser())

    candidates.append(Path.cwd() / "config.json")
    candidates.append(PLUGIN_ROOT / "config.json")
    # Also check next to the running binary (for bundled/dist deployments)
    try:
        bindir = Path(sys.argv[0] if sys.argv and sys.argv[0] else __file__).resolve().parent
        candidates.append(bindir / "config.json")
        candidates.append(bindir.parent / "config.json")
    except Exception:
        pass

    seen: set[str] = set()
    for path in candidates:
        try:
            resolved = str(path.resolve())
        except OSError:
            resolved = str(path.absolute())
        if resolved in seen:
            continue
        seen.add(resolved)
        try:
            raw = path.read_text(encoding="utf-8")
            return json.loads(raw)
        except (OSError, json.JSONDecodeError):
            continue
    return {}


def _get_json() -> dict:
    global _CONFIG_CACHE
    if _CONFIG_CACHE is None:
        _CONFIG_CACHE = _load_json_config()
    return _CONFIG_CACHE


# ---------------------------------------------------------------------------
# Dotted-path JSON access
# ---------------------------------------------------------------------------


def _json_val(path: str, fallback: object = None) -> object:
    """Walk the JSON config using a dotted path, returning the value or fallback."""
    cfg = _get_json()
    parts = path.split(".")
    current: object = cfg
    for part in parts:
        if isinstance(current, dict):
            current = current.get(part)
        else:
            return fallback
    return current if current is not None else fallback


# ---------------------------------------------------------------------------
# Derived / computed config helpers
# ---------------------------------------------------------------------------

# Env-var overrides that can also be derived from the ``learning.dflash``
# sub-section when explicit keys are absent.
#
# This makes ``dflash`` the single source of truth for the chat endpoint,
# while still allowing explicit ``chat_base_url``/``chat_model`` as overrides.
_DFLASH_FALLBACKS: dict[str, str] = {
    "LEARNING_CHAT_BASE_URL": "learning.chat_base_url",
    "LEARNING_CHAT_MODEL": "learning.chat_model",
}


def _resolve_dflash_chat_base_url() -> str | None:
    """Derive chat_base_url from learning.dflash.host + learning.dflash.port."""
    cfg = _get_json()
    dflash = cfg.get("learning", {}).get("dflash", {})
    if not isinstance(dflash, dict):
        return None
    host = dflash.get("host")
    port = dflash.get("port")
    if host and port:
        return f"http://{host}:{port}"
    return None


def _resolve_dflash_chat_model() -> str | None:
    """Derive chat_model from learning.dflash.served_name."""
    cfg = _get_json()
    dflash = cfg.get("learning", {}).get("dflash", {})
    if not isinstance(dflash, dict):
        return None
    served = dflash.get("served_name")
    if isinstance(served, str) and served:
        return served
    return None


def _resolve_json_fallback(key: str) -> object:
    """Resolve an env-var name to a JSON config value.

    Supports the standard dotted-path lookup PLUS dflash-derived fallbacks
    for chat_base_url and chat_model.
    """
    # Primary: direct dotted-path lookup
    jpath = _env_to_json_path(key)
    if jpath:
        val = _json_val(jpath)
        if val is not None:
            return val

    # Fallback: derive from dflash section
    if key == "LEARNING_CHAT_BASE_URL":
        derived = _resolve_dflash_chat_base_url()
        if derived:
            return derived
    elif key == "LEARNING_CHAT_MODEL":
        derived = _resolve_dflash_chat_model()
        if derived:
            return derived

    return None


# ---------------------------------------------------------------------------
# Public accessors
# ---------------------------------------------------------------------------


def env_str(key: str, default: str) -> str:
    """Return env var if set, else JSON config value, else default."""
    raw = os.getenv(key, "").strip()
    if raw:
        return raw
    val = _resolve_json_fallback(key)
    if isinstance(val, str) and val:
        return val
    return default


def env_int(key: str, default: int) -> int:
    raw = os.getenv(key, "").strip()
    if raw:
        try:
            return int(raw)
        except ValueError:
            pass
    val = _resolve_json_fallback(key)
    if isinstance(val, (int, float)):
        return int(val)
    return default


def env_float(key: str, default: float) -> float:
    raw = os.getenv(key, "").strip()
    if raw:
        try:
            return float(raw)
        except ValueError:
            pass
    val = _resolve_json_fallback(key)
    if isinstance(val, (int, float)):
        return float(val)
    return default


def env_bool(key: str, default: bool) -> bool:
    raw = os.getenv(key, "").strip().lower()
    if raw:
        return raw not in {"", "0", "false", "no", "off", "none"}
    val = _resolve_json_fallback(key)
    if isinstance(val, bool):
        return val
    return default


def env_path(key: str, default: Path) -> Path:
    raw = os.getenv(key, "").strip()
    if raw:
        return Path(raw).expanduser()
    val = _resolve_json_fallback(key)
    if isinstance(val, str) and val:
        return Path(val).expanduser()
    return default


# ---------------------------------------------------------------------------
# Env-var → JSON-path mapping
# ---------------------------------------------------------------------------

_ENV_TO_JSON: dict[str, str] = {
    # api section
    "PRONUNCIATION_API_HOST": "api.host",
    "PRONUNCIATION_API_PORT": "api.port",
    "PRONUNCIATION_DIAGNOSTICS": "api.diagnostics",
    "PRONUNCIATION_READY_REQUIRES_MODEL": "api.ready_requires_model",
    "PRONUNCIATION_PRELOAD_MODEL": "api.preload_model",
    "PRONUNCIATION_ENABLE_WARMUP_ENDPOINT": "api.enable_warmup_endpoint",
    # http section
    "PRONUNCIATION_HTTP_HOST": "http.host",
    "PRONUNCIATION_HTTP_PORT": "http.port",
    "PRONUNCIATION_HTTP_SERVE_UI": "http.serve_ui",
    "PRONUNCIATION_HTTP_UI_DIR": "http.ui_dir",
    "PRONUNCIATION_HTTP_ALLOWED_ORIGINS": "http.allowed_origins",
    "PRONUNCIATION_HTTP_ALLOW_AUDIO_PATH": "http.allow_audio_path",
    "PRONUNCIATION_HTTP_REQUIRE_HTTPS": "http.require_https",
    # auth section
    "PRONUNCIATION_AUTH_USERNAME": "auth.username",
    "PRONUNCIATION_AUTH_PASSWORD_SHA256": "auth.password_sha256",
    # models section
    "PRONUNCIATION_MODEL_ID": "models.asr.model_id",
    "PRONUNCIATION_MODEL_DIR": "models.asr.model_dir",
    "PRONUNCIATION_ASR_MODEL_ID": "models.asr.model_id",
    "PRONUNCIATION_ASR_MODEL_DIR": "models.asr.model_dir",
    "PRONUNCIATION_ALIGNMENT_MODEL_ID": "models.alignment.model_id",
    "PRONUNCIATION_ALIGNMENT_MODEL_DIR": "models.alignment.model_dir",
    "PRONUNCIATION_PRONUNCIATION_MODEL_ID": "models.alignment.model_id",
    "PRONUNCIATION_PRONUNCIATION_MODEL_DIR": "models.alignment.model_dir",
    "PRONUNCIATION_FALLBACK_ASR_MODEL_ID": "models.fallback_asr.model_id",
    "PRONUNCIATION_FALLBACK_ASR_MODEL_DIR": "models.fallback_asr.model_dir",
    "LEARNING_CHAT_MODEL": "learning.chat_model",
    "LEARNING_CHAT_MODEL_DIR": "models.llm.model_dir",
    "PRONUNCIATION_LLM_MODEL_ID": "models.llm.model_id",
    "PRONUNCIATION_LLM_MODEL_DIR": "models.llm.model_dir",
    "PRONUNCIATION_VLM_MODEL_ID": "models.vlm.model_id",
    "PRONUNCIATION_VLM_MODEL_DIR": "models.vlm.model_dir",
    "PRONUNCIATION_TTS_MODEL_ID": "models.tts.model_id",
    "PRONUNCIATION_TTS_MODEL_DIR": "models.tts.model_dir",
    "PRONUNCIATION_TTS_VOCODER_MODEL_ID": "models.tts.vocoder_model_id",
    "PRONUNCIATION_TTS_VOCODER_MODEL_DIR": "models.tts.vocoder_model_dir",
    "PRONUNCIATION_DOWNLOAD_MODE": "models.download_mode",
    # learning section
    "LEARNING_STT_PROVIDER": "learning.stt_provider",
    "LEARNING_STT_FALLBACK": "learning.stt_fallback",
    "LEARNING_STT_LANGUAGE": "learning.stt_language",
    "LEARNING_CHAT_BASE_URL": "learning.chat_base_url",
    "LEARNING_HTTP_TIMEOUT_SECONDS": "learning.http_timeout_seconds",
    "LEARNING_TTS_MODEL": "learning.tts_model",
    "LEARNING_TTS_CACHE_ENABLED": "learning.tts_cache_enabled",
    "LEARNING_CORS_ORIGINS": "learning.cors_origins",
    # provider section
    "PRONUNCIATION_PROVIDER": "provider.pronunciation",
    "PRONUNCIATION_MFA_COMMAND": "provider.mfa_command",
    # server section
    "PRONUNCIATION_MODEL_URL": "server.model_url",
    "PRONUNCIATION_LOCAL_API_URL": "server.local_api_url",
    "PRONUNCIATION_ASSESSMENT_URL": "server.assessment_url",
    "PRONUNCIATION_MAX_AUDIO_BYTES": "server.max_audio_bytes",
    "PRONUNCIATION_HTTP_TIMEOUT_SECONDS": "server.http_timeout_seconds",
    "PRONUNCIATION_FFMPEG_BIN": "server.ffmpeg_bin",
    "HF_API_TOKEN": "server.hf_api_token",
    "HUGGING_FACE_HUB_TOKEN": "server.hf_api_token",
}

# Also alias some common LEARNING_* vars to learning. section keys
_ENV_TO_JSON["LEARNING_STT_MODEL"] = "learning.stt_model"
_ENV_TO_JSON["LEARNING_STT_LANGUAGE"] = "learning.stt_language"
_ENV_TO_JSON["LEARNING_STT_TIMEOUT_SECONDS"] = "learning.http_timeout_seconds"
_ENV_TO_JSON["LEARNING_TTS_CACHE_DIR"] = "learning.tts_cache_dir"


def _env_to_json_path(key: str) -> str:
    return _ENV_TO_JSON.get(key, "")


# Call once at import time to warm the cache
_get_json()
