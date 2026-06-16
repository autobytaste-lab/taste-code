"""Tests for audio normalization and transcription error handling."""

from __future__ import annotations

from pathlib import Path
from types import SimpleNamespace

import pytest
from fastapi import HTTPException
from fastapi.testclient import TestClient

from pronunciation_api import app as pronunciation_app
from pronunciation_api.errors import LearningAPIError
from pronunciation_api.transcription_service import (
    _normalize_audio_file,
    transcribe_bytes,
    shutil,
    subprocess,
)
from pronunciation_api.health import diagnostic_health_payload


def test_m4a_requires_ffmpeg_when_unavailable(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(shutil, "which", lambda _name: None)

    with pytest.raises(HTTPException) as exc:
        _normalize_audio_file(b"\x00\x00\x00\x18ftypM4A fake", "audio/m4a")

    assert exc.value.status_code == 415
    assert "ffmpeg" in str(exc.value.detail).lower()


def test_m4a_conversion_uses_ffmpeg_and_returns_wav(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(shutil, "which", lambda _name: "/usr/bin/ffmpeg")

    def fake_run(command: list[str], **_kwargs: object) -> SimpleNamespace:
        output_path = Path(command[-1])
        output_path.write_bytes(b"RIFFfake-wave")
        return SimpleNamespace(returncode=0, stderr="", stdout="")

    monkeypatch.setattr(subprocess, "run", fake_run)

    audio_path, normalization, temp_dir = _normalize_audio_file(
        b"\x00\x00\x00\x18ftypM4A fake",
        "audio/m4a",
    )
    try:
        assert normalization == "ffmpeg_wav_16khz_mono"
        assert audio_path.endswith("converted-16khz-mono.wav")
        assert Path(audio_path).read_bytes().startswith(b"RIFF")
    finally:
        temp_dir.cleanup()


def test_browser_container_audio_uses_ffmpeg_and_returns_wav(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(shutil, "which", lambda _name: "/usr/bin/ffmpeg")
    commands: list[list[str]] = []

    def fake_run(command: list[str], **_kwargs: object) -> SimpleNamespace:
        commands.append(command)
        output_path = Path(command[-1])
        output_path.write_bytes(b"RIFFfake-wave")
        return SimpleNamespace(returncode=0, stderr="", stdout="")

    monkeypatch.setattr(subprocess, "run", fake_run)

    audio_path, normalization, temp_dir = _normalize_audio_file(
        b"\x1a\x45\xdf\xa3fake-webm-opus",
        "audio/webm;codecs=opus",
    )
    try:
        assert normalization == "ffmpeg_wav_16khz_mono"
        assert audio_path.endswith("converted-16khz-mono.wav")
        assert Path(audio_path).read_bytes().startswith(b"RIFF")
        assert commands
        assert commands[0][-1].endswith("converted-16khz-mono.wav")
    finally:
        temp_dir.cleanup()


@pytest.mark.parametrize(
    ("audio", "content_type"),
    [
        (b"OggSfake-opus", "audio/ogg;codecs=opus"),
        (b"\x1a\x45\xdf\xa3fake-webm", None),
    ],
)
def test_browser_container_audio_detection_requires_ffmpeg_when_unavailable(
    monkeypatch: pytest.MonkeyPatch,
    audio: bytes,
    content_type: str | None,
) -> None:
    monkeypatch.setattr(shutil, "which", lambda _name: None)

    with pytest.raises(HTTPException) as exc:
        _normalize_audio_file(audio, content_type)

    assert exc.value.status_code == 415
    assert "ffmpeg" in str(exc.value.detail).lower()


def test_non_m4a_audio_skips_conversion(monkeypatch: pytest.MonkeyPatch) -> None:
    called = False

    def fake_run(*_args: object, **_kwargs: object) -> None:
        nonlocal called
        called = True

    monkeypatch.setattr(subprocess, "run", fake_run)
    audio_path, normalization, temp_dir = _normalize_audio_file(b"RIFFfake-wave", "audio/wav")
    try:
        assert normalization == "original"
        assert audio_path.endswith("input.wav")
        assert not called
    finally:
        temp_dir.cleanup()


def test_unexpected_transcription_errors_return_json(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("pronunciation_api.transcription_service.DIAGNOSTICS_ENABLED", True)
    client = TestClient(pronunciation_app.app, raise_server_exceptions=False)

    def fail_transcribe(_audio: bytes, _content_type: str | None = None) -> dict[str, object]:
        raise RuntimeError("boom from model")

    monkeypatch.setattr("pronunciation_api.transcription.transcribe_bytes", fail_transcribe)

    response = client.post("/transcribe", content=b"RIFFfake-wave", headers={"content-type": "audio/wav"})

    assert response.status_code == 500
    payload = response.json()
    assert payload["error"] == "TRANSCRIPTION_FAILED"
    assert payload["exception_type"] == "RuntimeError"
    assert "boom from model" in payload["detail"]
    assert payload["source_file"].endswith("pronunciation_api/transcription_service.py")


def test_health_reports_running_source_file() -> None:
    health = diagnostic_health_payload()

    assert health["api_source_file"].endswith("pronunciation_api/transcription_service.py")
    assert isinstance(health["api_source_mtime"], float)


def test_transcribe_prefers_whisper_without_silent_ctc_fallback(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("LEARNING_STT_PROVIDER", "vllm_mlx_whisper")
    monkeypatch.setenv("LEARNING_STT_FALLBACK", "none")

    class FailingSTTClient:
        def transcribe_file(self, *_args: object, **_kwargs: object) -> dict[str, object]:
            raise LearningAPIError("stt_unavailable", "whisper is offline", status_code=503)

    def fail_get_asr() -> object:
        raise AssertionError("wav2vec2 fallback should not run for user-visible transcript")

    monkeypatch.setattr("pronunciation_api.transcription_service.LearningSTTClient", lambda: FailingSTTClient())
    monkeypatch.setattr("pronunciation_api.transcription_service.get_asr", fail_get_asr)

    with pytest.raises(LearningAPIError) as exc:
        transcribe_bytes(b"RIFFfake-wave", "audio/wav")

    assert exc.value.code == "stt_unavailable"


def test_transcribe_allows_explicit_wav2vec2_fallback(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("LEARNING_STT_PROVIDER", "vllm_mlx_whisper")
    monkeypatch.setenv("LEARNING_STT_FALLBACK", "wav2vec2")

    class FailingSTTClient:
        def transcribe_file(self, *_args: object, **_kwargs: object) -> dict[str, object]:
            raise LearningAPIError("stt_unavailable", "whisper is offline", status_code=503)

    class FakeASR:
        def __call__(self, _audio_path: str) -> dict[str, str]:
            return {"text": "thecatissleeping"}

    monkeypatch.setattr("pronunciation_api.transcription_service.LearningSTTClient", lambda: FailingSTTClient())
    monkeypatch.setattr("pronunciation_api.transcription_service.get_asr", lambda: FakeASR())
    monkeypatch.setattr("pronunciation_api.transcription_service", "_model_source", "fake-ctc-model")

    result = transcribe_bytes(b"RIFFfake-wave", "audio/wav")

    assert result["text"] == "thecatissleeping"
    assert result["transcription_provider"] == "wav2vec2"
