from __future__ import annotations

from pathlib import Path
from types import SimpleNamespace

import pytest
from fastapi import HTTPException
from fastapi.testclient import TestClient

from pronunciation_api import app as pronunciation_app


def test_m4a_requires_ffmpeg_when_unavailable(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(pronunciation_app.shutil, "which", lambda _name: None)

    with pytest.raises(HTTPException) as exc:
        pronunciation_app._normalize_audio_file(b"\x00\x00\x00\x18ftypM4A fake", "audio/m4a")

    assert exc.value.status_code == 415
    assert "ffmpeg" in str(exc.value.detail).lower()


def test_m4a_conversion_uses_ffmpeg_and_returns_wav(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(pronunciation_app.shutil, "which", lambda _name: "/usr/bin/ffmpeg")

    def fake_run(command: list[str], **_kwargs: object) -> SimpleNamespace:
        output_path = Path(command[-1])
        output_path.write_bytes(b"RIFFfake-wave")
        return SimpleNamespace(returncode=0, stderr="", stdout="")

    monkeypatch.setattr(pronunciation_app.subprocess, "run", fake_run)

    audio_path, normalization, temp_dir = pronunciation_app._normalize_audio_file(
        b"\x00\x00\x00\x18ftypM4A fake",
        "audio/m4a",
    )
    try:
        assert normalization == "ffmpeg_wav_16khz_mono"
        assert audio_path.endswith("converted-16khz-mono.wav")
        assert Path(audio_path).read_bytes().startswith(b"RIFF")
    finally:
        temp_dir.cleanup()


def test_non_m4a_audio_skips_conversion(monkeypatch: pytest.MonkeyPatch) -> None:
    called = False

    def fake_run(*_args: object, **_kwargs: object) -> None:
        nonlocal called
        called = True

    monkeypatch.setattr(pronunciation_app.subprocess, "run", fake_run)
    audio_path, normalization, temp_dir = pronunciation_app._normalize_audio_file(b"RIFFfake-wave", "audio/wav")
    try:
        assert normalization == "original"
        assert audio_path.endswith("input.wav")
        assert not called
    finally:
        temp_dir.cleanup()


def test_unexpected_transcription_errors_return_json(monkeypatch: pytest.MonkeyPatch) -> None:
    client = TestClient(pronunciation_app.app, raise_server_exceptions=False)

    def fail_transcribe(_audio: bytes, _content_type: str | None = None) -> dict[str, object]:
        raise RuntimeError("boom from model")

    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", fail_transcribe)

    response = client.post("/transcribe", content=b"RIFFfake-wave", headers={"content-type": "audio/wav"})

    assert response.status_code == 500
    payload = response.json()
    assert payload["error"] == "TRANSCRIPTION_FAILED"
    assert payload["exception_type"] == "RuntimeError"
    assert "boom from model" in payload["detail"]
    assert payload["source_file"].endswith("pronunciation_api/app.py")


def test_health_reports_running_source_file() -> None:
    health = pronunciation_app.health()

    assert health["api_source_file"].endswith("pronunciation_api/app.py")
    assert isinstance(health["api_source_mtime"], float)
