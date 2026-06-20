from __future__ import annotations

import hashlib
import json
import os
import tempfile
from pathlib import Path
from typing import Any

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.json_config import DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS, DEFAULT_TTS_MODEL, env_bool, env_float, env_str
from pronunciation_api.kokoro_tts import get_kokoro_engine


_TTS_MODEL_ALIASES = {
    "kokoro": "mlx-community/Kokoro-82M-bf16",
    "kokoro-4bit": "mlx-community/Kokoro-82M-4bit",
    "chatterbox": "mlx-community/chatterbox-turbo-fp16",
    "chatterbox-4bit": "mlx-community/chatterbox-turbo-4bit",
    "vibevoice": "mlx-community/VibeVoice-Realtime-0.5B-4bit",
    "voxcpm": "mlx-community/VoxCPM1.5",
}

# Kokoro does not ship a `default.safetensors` voice. Keep UI/API callers
# free to say "default" while resolving to installed, known-good voices.
_TTS_VOICE_ALIASES = {
    "": "bm_george",
    "default": "bm_george",
    "english": "bm_george",
}
_TTS_FALLBACK_VOICES = ("bm_george", "af_heart")


def _resolve_tts_model(model: str) -> str:
    return _TTS_MODEL_ALIASES.get(model, model)


def _resolve_tts_voice(voice: str | None) -> str:
    cleaned = (voice or "").strip()
    return _TTS_VOICE_ALIASES.get(cleaned.lower(), cleaned or "bm_george")


def _candidate_voices(voice: str | None) -> list[str]:
    resolved = _resolve_tts_voice(voice)
    candidates = [resolved]
    candidates.extend(fallback for fallback in _TTS_FALLBACK_VOICES if fallback not in candidates)
    return candidates


def _default_cache_dir() -> Path:
    return Path(__file__).resolve().parents[2] / ".cache" / "tts"


def _extension_for_content_type(content_type: str) -> str:
    normalized = content_type.split(";", 1)[0].strip().lower()
    if normalized in {"audio/mpeg", "audio/mp3"}:
        return "mp3"
    if normalized in {"audio/mp4", "audio/aac"}:
        return "m4a"
    if normalized == "audio/ogg":
        return "ogg"
    if normalized == "audio/webm":
        return "webm"
    return "wav"


class LearningTTSClient:
    def __init__(self, *, model: str | None = None, timeout_seconds: float | None = None, cache_dir: str | Path | None = None) -> None:
        self.model = _resolve_tts_model(model or env_str("LEARNING_TTS_MODEL", DEFAULT_TTS_MODEL))
        self.timeout_seconds = timeout_seconds or env_float("LEARNING_HTTP_TIMEOUT_SECONDS", float(DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS))
        self.cache_enabled = env_bool("LEARNING_TTS_CACHE_ENABLED", True)
        configured_cache_dir = cache_dir or os.getenv("LEARNING_TTS_CACHE_DIR", "").strip()
        self.cache_dir = Path(configured_cache_dir).expanduser() if configured_cache_dir else _default_cache_dir()

    def _cache_key(self, *, text: str, voice: str) -> str:
        payload = json.dumps(
            {"model": self.model, "voice": _resolve_tts_voice(voice), "text": text.strip()},
            ensure_ascii=False,
            sort_keys=True,
        )
        return hashlib.sha256(payload.encode("utf-8")).hexdigest()

    def _read_cached(self, *, text: str, voice: str) -> tuple[bytes, str] | None:
        if not self.cache_enabled:
            return None
        key = self._cache_key(text=text, voice=voice)
        metadata_path = self.cache_dir / f"{key}.json"
        if not metadata_path.exists():
            return None
        try:
            metadata = json.loads(metadata_path.read_text(encoding="utf-8"))
            audio_path = self.cache_dir / str(metadata["filename"])
            if not audio_path.exists():
                return None
            return audio_path.read_bytes(), str(metadata.get("content_type") or "audio/wav")
        except (OSError, KeyError, TypeError, ValueError, json.JSONDecodeError):
            return None

    def _write_cached(self, *, text: str, voice: str, audio: bytes, content_type: str) -> None:
        if not self.cache_enabled or not audio:
            return
        key = self._cache_key(text=text, voice=voice)
        ext = _extension_for_content_type(content_type)
        filename = f"{key}.{ext}"
        metadata = {
            "filename": filename,
            "content_type": content_type,
            "model": self.model,
            "voice": _resolve_tts_voice(voice),
            "text": text.strip(),
            "bytes": len(audio),
        }
        try:
            self.cache_dir.mkdir(parents=True, exist_ok=True)
            with tempfile.NamedTemporaryFile(dir=self.cache_dir, delete=False) as audio_tmp:
                audio_tmp.write(audio)
                audio_tmp_path = Path(audio_tmp.name)
            audio_tmp_path.replace(self.cache_dir / filename)
            with tempfile.NamedTemporaryFile("w", dir=self.cache_dir, encoding="utf-8", delete=False) as metadata_tmp:
                json.dump(metadata, metadata_tmp, ensure_ascii=False, sort_keys=True)
                metadata_tmp.write("\n")
                metadata_tmp_path = Path(metadata_tmp.name)
            metadata_tmp_path.replace(self.cache_dir / f"{key}.json")
        except OSError:
            # Cache writes should never make speech playback fail.
            return

    def _synthesize_kokoro(self, *, text: str, voice: str) -> tuple[bytes, str]:
        """Synthesize speech via the in-process Kokoro TTS engine."""
        engine = get_kokoro_engine()
        wav_bytes = engine.synthesize(text=text, voice=voice)
        return wav_bytes, "audio/wav"

    def _synthesize_uncached(self, *, text: str, voice: str) -> tuple[bytes, str]:
        voices = _candidate_voices(voice)
        kokoro_errors: list[str] = []

        # Primary path: in-process Kokoro TTS engine.
        for candidate_voice in voices:
            try:
                return self._synthesize_kokoro(text=text, voice=candidate_voice)
            except Exception as exc:
                kokoro_errors.append(f"{candidate_voice}: {exc}")

        raise LearningAPIError(
            "tts_unavailable",
            "The local Kokoro speech engine is not available.",
            status_code=503,
            details={"kokoro_errors": kokoro_errors},
        )

    def synthesize(self, *, text: str, voice: str) -> tuple[bytes, str]:
        cached = self._read_cached(text=text, voice=voice)
        if cached is not None:
            return cached
        audio, content_type = self._synthesize_uncached(text=text, voice=voice)
        self._write_cached(text=text, voice=voice, audio=audio, content_type=content_type)
        return audio, content_type
