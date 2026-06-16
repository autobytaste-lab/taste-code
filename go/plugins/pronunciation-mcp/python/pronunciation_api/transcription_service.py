"""Transcription service for the Pronunciation Local API.

Handles ASR model loading, audio normalization (ffmpeg), and transcription logic.
"""

from __future__ import annotations

import os
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any

import torch
from fastapi import HTTPException
from transformers import AutoModelForCTC, AutoModelForSpeechSeq2Seq, AutoProcessor, pipeline

from pronunciation_api.env_config import (
    DEFAULT_ALIGNMENT_MODEL_ID,
    DEFAULT_FALLBACK_ASR_MODEL_DIR,
    DEFAULT_FALLBACK_ASR_MODEL_ID,
    DEFAULT_LLM_MODEL_ID,
    DEFAULT_MAX_AUDIO_BYTES,
    DEFAULT_TTS_MODEL_ID,
    DEFAULT_TTS_VOCODER_MODEL_ID,
    DEFAULT_PRIMARY_ASR_MODEL_ID,
    DEFAULT_STT_FALLBACK,
    DEFAULT_STT_PROVIDER,
    DEFAULT_VLM_MODEL_ID,
    env_bool,
    env_int,
    env_path,
    env_str,
)
from pronunciation_api.errors import LearningAPIError
from pronunciation_api.stt_client import LearningSTTClient
from pronunciation_api.pronunciation_provider import ctc_scorer_status

DEFAULT_MODEL_ID = DEFAULT_FALLBACK_ASR_MODEL_ID
DEFAULT_MODEL_DIR = DEFAULT_FALLBACK_ASR_MODEL_DIR
DEFAULT_ASR_MODEL_ID_CFG = DEFAULT_PRIMARY_ASR_MODEL_ID
MAX_AUDIO_BYTES = env_int("PRONUNCIATION_MAX_AUDIO_BYTES", DEFAULT_MAX_AUDIO_BYTES)

API_SOURCE_FILE = str(Path(__file__).resolve())
API_SOURCE_MTIME = Path(__file__).stat().st_mtime

_asr: Any | None = None
_model_source: str = ""
DIAGNOSTICS_ENABLED = env_bool("PRONUNCIATION_DIAGNOSTICS", False)
READY_REQUIRES_MODEL = env_bool("PRONUNCIATION_READY_REQUIRES_MODEL", False)
PRELOAD_MODEL = env_bool("PRONUNCIATION_PRELOAD_MODEL", False)
ENABLE_WARMUP_ENDPOINT = env_bool("PRONUNCIATION_ENABLE_WARMUP_ENDPOINT", True)


def model_id() -> str:
    return env_str("PRONUNCIATION_MODEL_ID", DEFAULT_MODEL_ID)


def configured_model_id(env_name: str, default: str) -> str:
    return env_str(env_name, default)


def recommended_model_stack() -> dict[str, str]:
    return {
        "asr_model_id": configured_model_id("PRONUNCIATION_ASR_MODEL_ID", DEFAULT_ASR_MODEL_ID_CFG),
        "alignment_model_id": configured_model_id("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID),
        "pronunciation_model_id": configured_model_id(
            "PRONUNCIATION_PRONUNCIATION_MODEL_ID",
            configured_model_id("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID),
        ),
        "llm_model_id": configured_model_id(
            "PRONUNCIATION_LLM_MODEL_ID",
            configured_model_id("LEARNING_CHAT_MODEL", DEFAULT_LLM_MODEL_ID),
        ),
        "tts_model_id": configured_model_id("PRONUNCIATION_TTS_MODEL_ID", DEFAULT_TTS_MODEL_ID),
        "tts_vocoder_model_id": configured_model_id("PRONUNCIATION_TTS_VOCODER_MODEL_ID", DEFAULT_TTS_VOCODER_MODEL_ID),
        "vision_language_model_id": configured_model_id("PRONUNCIATION_VLM_MODEL_ID", DEFAULT_VLM_MODEL_ID),
    }


def model_dir() -> Path:
    return env_path("PRONUNCIATION_MODEL_DIR", DEFAULT_MODEL_DIR)


def hf_api_token() -> str | None:
    token = os.getenv("HF_API_TOKEN", "").strip() or os.getenv("HUGGING_FACE_HUB_TOKEN", "").strip()
    return token or None


def asr_model_id() -> str:
    return env_str("PRONUNCIATION_ASR_MODEL_ID", env_str("PRONUNCIATION_MODEL_ID", DEFAULT_ASR_MODEL_ID_CFG))


def asr_model_dir() -> Path:
    default_dir = Path(__file__).resolve().parents[2] / "models" / "whisper-large-v3-turbo"
    return env_path("PRONUNCIATION_ASR_MODEL_DIR", default_dir)


def resolve_asr_model_source() -> str:
    local_dir = asr_model_dir()
    if local_dir.exists() and any(local_dir.iterdir()):
        return str(local_dir)
    return asr_model_id()


def resolve_model_source() -> str:
    local_dir = model_dir()
    if local_dir.exists() and any(local_dir.iterdir()):
        return str(local_dir)
    return model_id()


def get_asr() -> Any:
    global _asr, _model_source  # noqa: PLW0603
    if _asr is not None:
        return _asr
    provider = transcription_provider()
    source = resolve_asr_model_source() if provider in {"local_transformers_whisper", "transformers_whisper", "local_whisper", "whisper_local"} else resolve_model_source()
    device = 0 if torch.cuda.is_available() else -1
    token = hf_api_token()
    load_kwargs = {"token": token} if token else {}
    if provider in {"local_transformers_whisper", "transformers_whisper", "local_whisper", "whisper_local"}:
        processor = AutoProcessor.from_pretrained(source, **load_kwargs)
        model = AutoModelForSpeechSeq2Seq.from_pretrained(source, **load_kwargs)
        _asr = pipeline(
            "automatic-speech-recognition",
            model=model,
            tokenizer=processor.tokenizer,
            feature_extractor=processor.feature_extractor,
            device=device,
            generate_kwargs={"language": "en", "task": "transcribe"},
        )
    else:
        processor = AutoProcessor.from_pretrained(source, **load_kwargs)
        model = AutoModelForCTC.from_pretrained(source, **load_kwargs)
        _asr = pipeline("automatic-speech-recognition", model=model, tokenizer=processor.tokenizer, feature_extractor=processor.feature_extractor, device=device)
    _model_source = source
    return _asr


def transcription_provider() -> str:
    return env_str("LEARNING_STT_PROVIDER", DEFAULT_STT_PROVIDER).lower()


# ---------------------------------------------------------------------------
# Audio normalization
# ---------------------------------------------------------------------------

_CONTENT_TYPE_SUFFIX_MAP: dict[str, str] = {
    "audio/wav": ".wav",
    "audio/wave": ".wav",
    "audio/x-wav": ".wav",
    "audio/flac": ".flac",
    "audio/mpeg": ".mp3",
    "audio/mp3": ".mp3",
    "audio/mp4": ".m4a",
    "audio/m4a": ".m4a",
    "audio/x-m4a": ".m4a",
    "audio/aac": ".aac",
    "audio/ogg": ".ogg",
    "audio/opus": ".opus",
    "audio/webm": ".webm",
    "video/mp4": ".m4a",
    "video/webm": ".webm",
}

_NEEDS_FILTER_CONTENT_TYPES: set[str] = {
    "audio/mp4",
    "audio/m4a",
    "audio/x-m4a",
    "audio/aac",
    "audio/ogg",
    "audio/opus",
    "audio/webm",
    "video/mp4",
    "video/webm",
}


def _suffix_for_content_type(content_type: str | None) -> str:
    value = (content_type or "").split(";", 1)[0].strip().lower()
    return _CONTENT_TYPE_SUFFIX_MAP.get(value, ".audio")


def _looks_like_mp4_container(audio: bytes) -> bool:
    return len(audio) >= 12 and audio[4:8] == b"ftyp"


def _looks_like_webm_container(audio: bytes) -> bool:
    return audio.startswith(b"\x1a\x45\xdf\xa3")


def _looks_like_ogg_container(audio: bytes) -> bool:
    return audio.startswith(b"OggS")


def _needs_ffmpeg_conversion(audio: bytes, content_type: str | None, suffix: str) -> bool:
    normalized = (content_type or "").split(";", 1)[0].strip().lower()
    if suffix in {".m4a", ".aac", ".ogg", ".opus", ".webm"}:
        return True
    if normalized in _NEEDS_FILTER_CONTENT_TYPES:
        return True
    return _looks_like_mp4_container(audio) or _looks_like_webm_container(audio) or _looks_like_ogg_container(audio)


def _normalize_audio_file(audio: bytes, content_type: str | None) -> tuple[str, str, tempfile.TemporaryDirectory[str]]:
    suffix = _suffix_for_content_type(content_type)
    temp_dir = tempfile.TemporaryDirectory(prefix="pronunciation-audio-")
    input_path = Path(temp_dir.name) / f"input{suffix}"
    input_path.write_bytes(audio)
    if not _needs_ffmpeg_conversion(audio, content_type, suffix):
        return str(input_path), "original", temp_dir

    ffmpeg = shutil.which(os.getenv("PRONUNCIATION_FFMPEG_BIN", "ffmpeg"))
    if not ffmpeg:
        temp_dir.cleanup()
        raise HTTPException(
            status_code=415,
            detail="M4A/AAC audio requires ffmpeg for local conversion. Install ffmpeg or set PRONUNCIATION_FFMPEG_BIN.",
        )
    output_path = Path(temp_dir.name) / "converted-16khz-mono.wav"
    command = [
        ffmpeg,
        "-hide_banner",
        "-loglevel",
        "error",
        "-y",
        "-i",
        str(input_path),
        "-vn",
        "-ac",
        "1",
        "-ar",
        "16000",
        "-f",
        "wav",
        str(output_path),
    ]
    proc = subprocess.run(command, capture_output=True, text=True, timeout=60, check=False)
    if proc.returncode != 0 or not output_path.exists() or output_path.stat().st_size == 0:
        temp_dir.cleanup()
        detail = (proc.stderr or proc.stdout or "ffmpeg conversion failed").strip()
        raise HTTPException(status_code=415, detail=f"could not convert audio to model-compatible WAV: {detail}")
    return str(output_path), "ffmpeg_wav_16khz_mono", temp_dir


def transcribe_bytes(audio: bytes, content_type: str | None = None) -> dict[str, Any]:
    """Transcribe audio bytes via the configured provider (Whisper, Wav2Vec2, etc.)."""
    if not audio:
        raise HTTPException(status_code=400, detail="audio payload is empty")
    if len(audio) > MAX_AUDIO_BYTES:
        raise HTTPException(status_code=413, detail=f"audio payload is {len(audio)} bytes; maximum is {MAX_AUDIO_BYTES}")

    audio_path, normalization, temp_dir = _normalize_audio_file(audio, content_type)
    provider = transcription_provider()
    try:
        if provider in {"vllm_mlx_whisper", "vllm-mlx-whisper", "whisper", "learning_stt"}:
            try:
                result = LearningSTTClient().transcribe_file(audio_path, content_type="audio/wav")
                result["audio_normalization"] = normalization
                result["transcription_provider"] = provider
                return result
            except LearningAPIError:
                if env_str("LEARNING_STT_FALLBACK", DEFAULT_STT_FALLBACK).lower() in {"", "none", "false", "0"}:
                    raise
        asr = get_asr()
        result = asr(audio_path)
    finally:
        temp_dir.cleanup()

    text = ""
    if isinstance(result, dict):
        text = str(result.get("text") or result.get("transcription") or "").strip()
    elif isinstance(result, list) and result:
        first = result[0]
        if isinstance(first, dict):
            text = str(first.get("text") or first.get("transcription") or "").strip()

    result_provider = provider
    if provider in {"vllm_mlx_whisper", "vllm-mlx-whisper", "whisper", "learning_stt"} and env_str("LEARNING_STT_FALLBACK", DEFAULT_STT_FALLBACK).lower() not in {"", "none", "false", "0"}:
        result_provider = "wav2vec2"

    return {
        "text": text,
        "model": asr_model_id(),
        "model_source": _model_source or resolve_asr_model_source(),
        "audio_normalization": normalization,
        "transcription_provider": result_provider,
        "raw": result,
    }


def warm_model() -> dict[str, Any]:
    """Pre-warm the ASR model and return status."""
    asr = get_asr()
    return {
        "ok": True,
        "model_loaded": asr is not None,
        "transcription_provider": transcription_provider(),
        "model_source": _model_source or resolve_asr_model_source(),
    }
