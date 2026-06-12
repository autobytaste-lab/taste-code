
import httpx
import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.tts_client import LearningTTSClient, _candidate_voices, _resolve_tts_voice, _extension_for_content_type


def test_default_voice_resolves_to_installed_kokoro_voice() -> None:
    assert _resolve_tts_voice("default") == "bm_george"
    assert _resolve_tts_voice("") == "bm_george"
    assert _candidate_voices("default")[0] == "bm_george"
    assert "af_heart" in _candidate_voices("default")


def test_synthesize_retries_in_process_fallback_voice(monkeypatch, tmp_path) -> None:
    client = LearningTTSClient(base_url="http://127.0.0.1:9", timeout_seconds=1, cache_dir=tmp_path)
    calls: list[str] = []

    def fake_post(*args, **kwargs):
        raise httpx.ConnectError("offline")

    def fake_in_process(*, text: str, voice: str):
        calls.append(voice)
        if voice == "af_heart":
            raise RuntimeError("shape bug")
        if voice == "bm_george":
            return b"RIFFok", "audio/wav"
        raise AssertionError(f"unexpected voice {voice}")

    monkeypatch.setattr("pronunciation_api.tts_client.httpx.post", fake_post)
    monkeypatch.setattr(client, "_synthesize_in_process", fake_in_process)

    audio, content_type = client.synthesize(text="hello world", voice="af_heart")

    assert audio == b"RIFFok"
    assert content_type == "audio/wav"
    assert calls == ["af_heart", "bm_george"]


def test_synthesize_reports_all_failures(monkeypatch) -> None:
    client = LearningTTSClient(base_url="http://127.0.0.1:9", timeout_seconds=1)

    def fake_post(*args, **kwargs):
        raise httpx.ConnectError("offline")

    def fake_in_process(*, text: str, voice: str):
        raise RuntimeError(f"failed {voice}")

    monkeypatch.setattr("pronunciation_api.tts_client.httpx.post", fake_post)
    monkeypatch.setattr(client, "_synthesize_in_process", fake_in_process)

    with pytest.raises(LearningAPIError) as exc:
        client.synthesize(text="hello", voice="default")

    assert exc.value.code == "tts_unavailable"
    assert "bm_george" in str(exc.value.details)


def test_synthesize_uses_persistent_file_cache(tmp_path, monkeypatch) -> None:
    client = LearningTTSClient(base_url="http://127.0.0.1:9", timeout_seconds=1, cache_dir=tmp_path)
    calls = 0

    def fake_uncached(*, text: str, voice: str):
        nonlocal calls
        calls += 1
        return f"audio:{text}:{voice}".encode(), "audio/wav"

    monkeypatch.setattr(client, "_synthesize_uncached", fake_uncached)

    first_audio, first_type = client.synthesize(text="Do you like cookies?", voice="default")
    second_audio, second_type = client.synthesize(text="Do you like cookies?", voice="default")

    assert first_audio == second_audio == b"audio:Do you like cookies?:default"
    assert first_type == second_type == "audio/wav"
    assert calls == 1
    assert len(list(tmp_path.glob("*.wav"))) == 1
    assert len(list(tmp_path.glob("*.json"))) == 1


def test_synthesize_cache_key_respects_voice(tmp_path, monkeypatch) -> None:
    client = LearningTTSClient(base_url="http://127.0.0.1:9", timeout_seconds=1, cache_dir=tmp_path)
    calls = 0

    def fake_uncached(*, text: str, voice: str):
        nonlocal calls
        calls += 1
        return f"audio:{voice}".encode(), "audio/wav"

    monkeypatch.setattr(client, "_synthesize_uncached", fake_uncached)

    assert client.synthesize(text="Hello", voice="boy")[0] == b"audio:boy"
    assert client.synthesize(text="Hello", voice="girl")[0] == b"audio:girl"
    assert client.synthesize(text="Hello", voice="boy")[0] == b"audio:boy"
    assert calls == 2


def test_extension_for_content_type() -> None:
    assert _extension_for_content_type("audio/wav; charset=binary") == "wav"
    assert _extension_for_content_type("audio/mpeg") == "mp3"
    assert _extension_for_content_type("audio/ogg") == "ogg"

