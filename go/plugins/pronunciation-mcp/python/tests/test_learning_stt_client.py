
import os

from pronunciation_api.json_config import _CONFIG_CACHE
from pronunciation_api.stt_client import LearningSTTClient


def test_learning_stt_client_defaults_to_whisper_large_v3_turbo(monkeypatch) -> None:
    for key in [
        "LEARNING_STT_BASE_URL",
        "LEARNING_STT_MODEL",
        "LEARNING_STT_LANGUAGE",
        "LEARNING_STT_PROVIDER",
        "PRONUNCIATION_MODEL_ID",
    ]:
        monkeypatch.delenv(key, raising=False)
    # Clear the JSON config cache so the test only relies on env defaults
    _CONFIG_CACHE.clear()

    client = LearningSTTClient()

    assert client.base_url == "http://127.0.0.1:8000"
    assert client.model == "whisper-large-v3"
    assert client.language == "en"


def test_learning_stt_client_prefers_stt_env(monkeypatch) -> None:
    monkeypatch.setenv("LEARNING_STT_BASE_URL", "http://stt.example/")
    monkeypatch.setenv("LEARNING_STT_MODEL", "mlx-community/whisper-large-v3-turbo-asr-fp16")
    monkeypatch.setenv("LEARNING_STT_LANGUAGE", "en")

    client = LearningSTTClient()

    assert client.base_url == "http://stt.example"
    assert client.model == "mlx-community/whisper-large-v3-turbo-asr-fp16"
    assert client.language == "en"
