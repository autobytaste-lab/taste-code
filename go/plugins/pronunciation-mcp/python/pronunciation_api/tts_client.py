from __future__ import annotations

import base64
import hashlib
import json
import os
import subprocess
import tempfile
from pathlib import Path
from typing import Any

import httpx

from pronunciation_api.env_config import DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS, DEFAULT_TTS_BASE_URL, DEFAULT_TTS_MODEL, env_bool, env_float, env_str
from pronunciation_api.errors import LearningAPIError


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


def _should_retry_with_curl(exc: Exception) -> bool:
    """Check if the error is a socket-level issue that curl might bypass."""
    msg = str(exc)
    return any(kw in msg for kw in ("No route to host", "EHOSTUNREACH", "No route to network", "ENETUNREACH", "Network is unreachable"))


def _curl_post_json(url: str, body: bytes, timeout_seconds: float) -> dict[str, Any]:
    """POST JSON *body* to *url* via curl(1) and return parsed JSON.

    Fallback transport when Python's socket/httpx layer is blocked by a
    macOS per-user network filter.
    """
    try:
        proc = subprocess.run(
            ["curl", "-s", "-m", str(int(timeout_seconds)),
             "-X", "POST", url,
             "-H", "Content-Type: application/json",
             "-d", "@-"],
            input=body,
            capture_output=True,
            timeout=timeout_seconds + 5,
        )
    except subprocess.TimeoutExpired:
        raise LearningAPIError("chat_unavailable", "The local chat endpoint timed out.", status_code=504)
    if proc.returncode != 0:
        raise LearningAPIError(
            "chat_unavailable",
            "The local chat endpoint is not available.",
            status_code=503,
            details={"curl_exit": proc.returncode, "stderr": (proc.stderr or b"").decode(errors="replace")},
        )
    stdout = proc.stdout or b""
    try:
        return json.loads(stdout)
    except json.JSONDecodeError:
        raise LearningAPIError(
            "invalid_model_json",
            "The local chat model returned non-JSON output.",
            status_code=502,
            details={"raw_body": stdout.decode(errors="replace")[:2048]},
        )


def _curl_get_bytes(url: str, body: bytes, timeout_seconds: float) -> tuple[bytes, str]:
    """POST JSON *body* to *url* via curl(1) and return (response_bytes, content_type).

    Used as a fallback for TTS when Python sockets are blocked.
    """
    import json as _json
    try:
        proc = subprocess.run(
            ["curl", "-s", "-m", str(int(timeout_seconds)),
             "-X", "POST", url,
             "-H", "Content-Type: application/json",
             "-d", "@-",
             "-D", "-"],  # dump response headers
            input=body,
            capture_output=True,
            timeout=timeout_seconds + 5,
        )
    except subprocess.TimeoutExpired:
        raise LearningAPIError("tts_unavailable", "The local speech endpoint timed out.", status_code=504)
    if proc.returncode != 0:
        raise LearningAPIError(
            "tts_unavailable",
            "The local speech endpoint is not available.",
            status_code=503,
            details={"curl_exit": proc.returncode, "stderr": (proc.stderr or b"").decode(errors="replace")},
        )
    stdout = proc.stdout or b""
    # Parse headers from output (curl -D puts headers before body)
    header_end = stdout.find(b"\r\n\r\n")
    if header_end < 0:
        header_end = stdout.find(b"\n\n")
    if header_end >= 0:
        header_section = stdout[:header_end].decode(errors="replace")
        body_bytes = stdout[header_end + (4 if stdout[header_end:header_end+4] == b"\r\n\r\n" else 2):]
    else:
        header_section = ""
        body_bytes = stdout
    content_type = "audio/wav"
    for line in header_section.split("\n"):
        low = line.lower().strip()
        if low.startswith("content-type:"):
            content_type = line.split(":", 1)[1].strip().split(";", 1)[0].strip()
    return body_bytes, content_type


class LearningTTSClient:
    def __init__(self, *, base_url: str | None = None, model: str | None = None, timeout_seconds: float | None = None, cache_dir: str | Path | None = None) -> None:
        self.base_url = (base_url or env_str("LEARNING_TTS_BASE_URL", DEFAULT_TTS_BASE_URL)).rstrip("/")
        self.model = _resolve_tts_model(model or env_str("LEARNING_TTS_MODEL", DEFAULT_TTS_MODEL))
        self.timeout_seconds = timeout_seconds or env_float("LEARNING_HTTP_TIMEOUT_SECONDS", float(DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS))
        self.service_dir = os.getenv("LEARNING_TTS_SERVICE_DIR", "").strip()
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

    def _synthesize_uncached(self, *, text: str, voice: str) -> tuple[bytes, str]:
        voices = _candidate_voices(voice)
        http_errors: list[str] = []
        fallback_errors: list[str] = []

        # Prefer the OpenAI-compatible speech endpoint when it is present, but do
        # not let a missing /v1/audio/speech route break the web UI.
        for candidate_voice in voices:
            payload = {"model": self.model, "input": text, "voice": candidate_voice, "response_format": "wav"}
            body_bytes = json.dumps(payload).encode("utf-8")
            try:
                response = httpx.post(f"{self.base_url}/v1/audio/speech", content=body_bytes, headers={"Content-Type": "application/json"}, timeout=self.timeout_seconds)
                response.raise_for_status()
                content_type = response.headers.get("content-type", "audio/wav").split(";", 1)[0]
                return response.content, content_type
            except httpx.HTTPError as exc:
                if _should_retry_with_curl(exc):
                    try:
                        return _curl_get_bytes(f"{self.base_url}/v1/audio/speech", body_bytes, self.timeout_seconds)
                    except LearningAPIError:
                        # Don't collect curl errors in http_errors; they mask the real issue
                        pass
                    except Exception as curl_exc:
                        http_errors.append(f"{candidate_voice} (curl): {curl_exc}")
                        continue
                http_errors.append(f"{candidate_voice}: {exc}")

        # The current local inference server may be healthy but lack /v1/audio/speech.
        # Generate in-process and retry with a more stable voice if Kokoro/MLX hits
        # intermittent shape errors for a specific voice/text combination.
        for candidate_voice in voices:
            try:
                return self._synthesize_in_process(text=text, voice=candidate_voice)
            except Exception as exc:
                fallback_errors.append(f"{candidate_voice}: {exc}")

        raise LearningAPIError(
            "tts_unavailable",
            "The local speech endpoint is not available.",
            status_code=503,
            details={"http_errors": http_errors, "fallback_errors": fallback_errors},
        )

    def _synthesize_in_process(self, *, text: str, voice: str) -> tuple[bytes, str]:
        if not self.service_dir:
            raise RuntimeError("LEARNING_TTS_SERVICE_DIR is not configured")
        service_path = Path(self.service_dir).expanduser().resolve()
        if not service_path.exists():
            raise RuntimeError(f"LEARNING_TTS_SERVICE_DIR does not exist: {service_path}")
        python_bin = service_path / ".venv" / "bin" / "python"
        if not python_bin.exists():
            raise RuntimeError(f"Inference Python venv does not exist: {python_bin}")
        script = r'''
import base64
import json
import sys
service_dir, model, voice, text = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
sys.path.insert(0, service_dir)
from vllm_mlx.audio.tts import TTSEngine
engine = TTSEngine(model)
engine.load()
audio = engine.generate(text, voice=voice)
audio_bytes = engine.to_bytes(audio, format="wav")
print(json.dumps({"content_type": "audio/wav", "audio_base64": base64.b64encode(audio_bytes).decode("ascii")}))
'''
        completed = subprocess.run(
            [str(python_bin), "-c", script, str(service_path), self.model, voice, text],
            text=True,
            capture_output=True,
            timeout=self.timeout_seconds,
            check=False,
        )
        if completed.returncode != 0:
            raise RuntimeError((completed.stderr or completed.stdout).strip() or f"TTS subprocess exited {completed.returncode}")
        text_out = completed.stdout.strip()
        start = text_out.rfind("{")
        if start < 0:
            raise RuntimeError(text_out or "TTS subprocess returned no JSON")
        payload = json.loads(text_out[start:])
        return base64.b64decode(payload["audio_base64"]), str(payload.get("content_type") or "audio/wav")

    def synthesize(self, *, text: str, voice: str) -> tuple[bytes, str]:
        cached = self._read_cached(text=text, voice=voice)
        if cached is not None:
            return cached
        audio, content_type = self._synthesize_uncached(text=text, voice=voice)
        self._write_cached(text=text, voice=voice, audio=audio, content_type=content_type)
        return audio, content_type
