"""Health and readiness route handlers for the Pronunciation Local API."""

from __future__ import annotations

from typing import Any

from fastapi import APIRouter, Request
from fastapi.responses import JSONResponse

from pronunciation_api.transcription_service import (
    _asr,
    API_SOURCE_FILE,
    API_SOURCE_MTIME,
    DIAGNOSTICS_ENABLED,
    ENABLE_WARMUP_ENDPOINT,
    MAX_AUDIO_BYTES,
    READY_REQUIRES_MODEL,
    asr_model_dir,
    asr_model_id,
    model_dir,
    model_id,
    recommended_model_stack,
    resolve_asr_model_source,
    transcription_provider,
    warm_model,
)
from pronunciation_api.pronunciation_provider import ctc_scorer_status
from pronunciation_api.learning_routes import get_chat_client

import os
import shutil

router = APIRouter()


def diagnostic_health_payload() -> dict[str, Any]:
    """Build extended diagnostic health payload."""
    local_dir = model_dir()
    local_asr_dir = asr_model_dir()
    from pronunciation_api.transcription_service import _asr as ts_asr
    _model_source_val = resolve_asr_model_source()
    return {
        "ok": True,
        "model": model_id(),
        "model_dir": str(local_dir),
        "model_dir_exists": local_dir.exists(),
        "asr_model": asr_model_id(),
        "asr_model_dir": str(local_asr_dir),
        "asr_model_dir_exists": local_asr_dir.exists(),
        "transcription_provider": transcription_provider(),
        "model_loaded": ts_asr is not None,
        "model_source": _model_source_val,
        "max_audio_bytes": MAX_AUDIO_BYTES,
        "api_source_file": API_SOURCE_FILE,
        "api_source_mtime": API_SOURCE_MTIME,
        "ffmpeg_available": shutil.which(os.getenv("PRONUNCIATION_FFMPEG_BIN", "ffmpeg")) is not None,
        "supports_audio_normalization": ["audio/mp4", "audio/m4a", "audio/x-m4a", "audio/aac", "audio/webm", "audio/ogg"],
        "learning_chat_base_url": get_chat_client().base_url if hasattr(get_chat_client(), "base_url") else "",
        "learning_chat_model": get_chat_client().model if hasattr(get_chat_client(), "model") else "",
        "recommended_open_source_stack": recommended_model_stack(),
        "local_ctc_scorer": ctc_scorer_status(),
        "required_score_fields": [
            "completeness_score",
            "fluency_score",
            "word_accuracy_score",
            "transcript_score",
            "pronunciation_score",
        ],
        "pronunciation_guardrails": {
            "wrong_exact_target_word_cap": True,
            "final_sound_focus": ["s", "z", "t", "d", "k", "g", "p", "b", "m", "n", "ŋ"],
        },
    }


def public_health_payload() -> dict[str, Any]:
    """Build minimal public health payload."""
    return {
        "ok": True,
        "service": "Pronunciation Local API",
        "model_loaded": _asr is not None,
        "max_audio_bytes": MAX_AUDIO_BYTES,
        "ffmpeg_available": shutil.which(os.getenv("PRONUNCIATION_FFMPEG_BIN", "ffmpeg")) is not None,
        "diagnostics": DIAGNOSTICS_ENABLED,
    }


@router.get("/")
def root() -> dict[str, Any]:
    return {
        "ok": True,
        "service": "Pronunciation Local API",
        "version": "0.1.0",
        "docs": "/docs",
        "openapi": "/openapi.json",
        "health": "/health",
        "endpoints": {
            "writing_check": "/v1/learning/writing/check",
            "speaking_check": "/v1/learning/speaking/check",
            "pronunciation_check": "/v1/learning/pronunciation/check",
            "pronunciation_speech": "/v1/learning/pronunciation/speech",
            "transcribe": "/transcribe",
            "openai_transcriptions": "/v1/audio/transcriptions",
            "assess": "/assess",
            "assess_transcript": "/assess-transcript",
            "test_data": "/test-data",
        },
    }


@router.get("/health")
def health() -> dict[str, Any]:
    if DIAGNOSTICS_ENABLED:
        return diagnostic_health_payload()
    return public_health_payload()


@router.get("/ready")
def ready() -> JSONResponse:
    ready_ok = True if not READY_REQUIRES_MODEL else _asr is not None
    status_code = 200 if ready_ok else 503
    return JSONResponse({"ok": ready_ok, "model_loaded": _asr is not None, "ready_requires_model": READY_REQUIRES_MODEL}, status_code=status_code)


@router.post("/warmup")
def warmup() -> JSONResponse:
    if not ENABLE_WARMUP_ENDPOINT:
        return JSONResponse({"ok": False, "error": "WARMUP_DISABLED"}, status_code=404)
    return JSONResponse(warm_model())
