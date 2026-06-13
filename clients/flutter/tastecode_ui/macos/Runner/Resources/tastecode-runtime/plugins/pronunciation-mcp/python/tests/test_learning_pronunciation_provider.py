from __future__ import annotations

import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.pronunciation_provider import (
    DeterministicTestPronunciationProvider,
    LocalForcedAlignmentPronunciationProvider,
    get_pronunciation_provider,
)


def test_test_provider_returns_required_audio_pronunciation_shape() -> None:
    provider = DeterministicTestPronunciationProvider()

    result = provider.assess(
        target_text="Do you like cookies?",
        recognized_text="do you like cookies",
        audio=b"fake-audio-bytes",
        content_type="audio/wav",
    )

    assert result.recognized_text == "do you like cookies"
    assert result.scores.pronunciation == 87
    assert result.scores.accuracy == 85
    assert result.scores.completeness == 91
    assert result.scores.fluency == 88
    assert [word.word for word in result.words] == ["do", "you", "like", "cookies"]
    assert result.words[0].phonemes[0].phoneme == "d"
    assert all(0 <= phoneme.score <= 100 for word in result.words for phoneme in word.phonemes)
    assert result.raw["provider"] == "deterministic-test"
    assert result.raw["audio_bytes"] == len(b"fake-audio-bytes")


def test_test_provider_requires_audio_bytes() -> None:
    provider = DeterministicTestPronunciationProvider()

    with pytest.raises(LearningAPIError) as exc:
        provider.assess(target_text="hello", recognized_text="hello", audio=b"", content_type="audio/wav")

    assert exc.value.code == "missing_audio"


def test_forced_alignment_provider_is_default_when_configured(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("PRONUNCIATION_PROVIDER", raising=False)

    provider = get_pronunciation_provider()

    assert isinstance(provider, LocalForcedAlignmentPronunciationProvider)
    result = provider.assess(
        target_text="hello taste code",
        recognized_text="hello taste code",
        audio=b"fake-audio-bytes",
        content_type="audio/wav",
    )
    assert result.raw["provider"] == "forced_alignment"
    assert result.scores.pronunciation == 100
    assert [word.score for word in result.words] == [100, 100, 100]
