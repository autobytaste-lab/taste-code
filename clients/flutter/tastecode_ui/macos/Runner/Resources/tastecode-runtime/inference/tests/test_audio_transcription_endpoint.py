"""Regression tests for OpenAI-compatible audio transcription endpoint."""

from pathlib import Path

from fastapi.testclient import TestClient


def test_audio_transcription_reads_multipart_form_fields(monkeypatch):
    """The OpenAI audio endpoint must read model/language/format from multipart form data."""
    from vllm_mlx import server as server_module
    from vllm_mlx.audio.stt import TranscriptionResult

    seen = {}

    class FakeSTTEngine:
        def __init__(self, model_name):
            seen["model_name"] = model_name
            self.model_name = model_name

        def load(self):
            seen["loaded"] = True

        def transcribe(self, audio_path, language=None):
            seen["language"] = language
            seen["audio_suffix"] = Path(audio_path).suffix
            return TranscriptionResult(text="hello from form", language=language, duration=1.25)

    monkeypatch.setattr(server_module, "_stt_engine", None)
    server_module.app.dependency_overrides[server_module.verify_api_key] = lambda: None
    monkeypatch.setattr(server_module, "STTEngine", FakeSTTEngine, raising=False)
    try:
        # Patch the lazy import target used inside create_transcription.
        import vllm_mlx.audio.stt as stt_module

        monkeypatch.setattr(stt_module, "STTEngine", FakeSTTEngine)

        client = TestClient(server_module.app)
        response = client.post(
            "/v1/audio/transcriptions",
            data={
                "model": "whisper-small",
                "language": "en",
                "response_format": "json",
            },
            files={"file": ("speech.wav", b"fake wav bytes", "audio/wav")},
        )
    finally:
        server_module.app.dependency_overrides.pop(server_module.verify_api_key, None)

    assert response.status_code == 200, response.text
    assert response.json()["text"] == "hello from form"
    assert response.json()["language"] == "en"
    assert seen == {
        "model_name": "mlx-community/whisper-small-mlx",
        "loaded": True,
        "language": "en",
        "audio_suffix": ".wav",
    }
