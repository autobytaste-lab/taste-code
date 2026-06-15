from __future__ import annotations

import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.pronunciation_provider import (
    ctc_scorer_status,
    DeterministicTestPronunciationProvider,
    LocalForcedAlignmentPronunciationProvider,
    _align_expected_to_heard,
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
    assert result.scores.word_accuracy == 85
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
    assert result.raw["provider"] == "frame_level_pronunciation"
    assert result.scores.pronunciation == 100
    assert result.scores.word_accuracy == 100
    assert [word.score for word in result.words] == [100, 100, 100]


def test_forced_alignment_scores_missing_words_and_completeness() -> None:
    provider = LocalForcedAlignmentPronunciationProvider()

    result = provider.assess(
        target_text="the sun is shining today",
        recognized_text="the sun shining",
        audio=b"fake-audio-bytes",
        content_type="audio/wav",
    )

    assert [word.word for word in result.words] == ["the", "sun", "is", "shining", "today"]
    assert result.words[2].heard_as is None
    assert result.words[4].heard_as is None
    assert result.words[2].score == 0
    assert result.scores.completeness == 60
    assert 0 < result.scores.word_accuracy < 100
    assert result.raw["mode"] == "frame_level_alignment_gop_ctc_acoustic"
    assert result.raw["alignment_backend"] in {"estimated_frame_alignment", "montreal_forced_aligner"}
    assert result.raw["scoring_backend"] in {"wav2vec2_ctc_gop", "estimated_gop", "speechace_acoustic"}
    assert result.breakdown.frame_shift_ms == 20.0
    assert result.breakdown.alignment_backend == result.raw["alignment_backend"]
    assert result.words[0].start_time is not None
    assert result.words[0].phonemes[0].frame_start is not None
    assert result.words[0].phonemes[0].gop is not None
    assert result.words[0].phonemes[0].ctc_posterior is not None
    assert result.words[0].phonemes[0].acoustic_score is not None
    assert result.raw["audio_fluency"]["analysis"]


def test_alignment_keeps_low_similarity_replacement_as_heard_word() -> None:
    alignment = _align_expected_to_heard(["cookies"], ["book"])

    assert alignment == [("cookies", "book", 55)]


def test_alignment_keeps_replacement_words_while_missing_deletions() -> None:
    alignment = _align_expected_to_heard(
        ["the", "sun", "is", "shining", "today"],
        ["the", "son", "shining"],
    )

    assert alignment[0] == ("the", "the", 100)
    assert alignment[1][0:2] == ("sun", "son")
    assert alignment[2] == ("is", None, 0)
    assert alignment[3] == ("shining", "shining", 100)
    assert alignment[4] == ("today", None, 0)


def test_provider_exposes_heard_as_for_wrong_detected_word() -> None:
    provider = LocalForcedAlignmentPronunciationProvider()

    result = provider.assess(
        target_text="cookies",
        recognized_text="book",
        audio=b"fake-audio-bytes",
        content_type="audio/wav",
    )

    assert result.words[0].word == "cookies"
    assert result.words[0].heard_as == "book"
    assert result.words[0].issue == "Heard closer to 'book'"
    assert all(phoneme.heard_as == "book" for phoneme in result.words[0].phonemes)


def test_forced_alignment_zeroes_all_scores_when_wrong_sentence_spoken() -> None:
    provider = LocalForcedAlignmentPronunciationProvider()

    result = provider.assess(
        target_text="Do you like cookies?",
        recognized_text="hello world",
        audio=b"fake-audio-bytes",
        content_type="audio/wav",
    )

    dumped_scores = result.scores.model_dump()
    assert dumped_scores["pronunciation"] == 0
    assert dumped_scores["accuracy"] == 0
    assert dumped_scores["word_accuracy"] == 0
    assert dumped_scores["fluency"] == 0
    assert dumped_scores["completeness"] == 0
    assert dumped_scores["pronunciation_score"] == 0
    assert dumped_scores["word_accuracy_score"] == 0
    assert dumped_scores["fluency_score"] == 0
    assert dumped_scores["completeness_score"] == 0
    assert dumped_scores["transcript_score"] == 0
    assert dumped_scores["acoustic_score"] == 0
    assert dumped_scores["phoneme_accuracy"] == 0
    assert result.raw["guardrail"] == "zero_score_no_target_words_matched"
    assert all(word.score == 0 for word in result.words)
    assert all(word.acoustic_score == 0 for word in result.words)
    assert all(phoneme.score == 0 for word in result.words for phoneme in word.phonemes)
    assert all(phoneme.acoustic_score == 0 for word in result.words for phoneme in word.phonemes)


def test_local_ctc_scorer_status_is_reportable(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("PRONUNCIATION_WAV2VEC2_CTC", "0")

    status = ctc_scorer_status()

    assert status["enabled"] in {False, True}
    assert "model_id" in status
    assert "model_dir" in status
    assert "loaded" in status


def test_competitor_aware_gop_rewards_expected_token_over_competitor() -> None:
    from pronunciation_api.pronunciation_provider import _gop_from_target_and_competitor, _score_from_gop

    strong = _gop_from_target_and_competitor(0.80, 0.20)
    weak = _gop_from_target_and_competitor(0.20, 0.80)

    assert strong == 0.0
    assert weak < -1.0
    assert _score_from_gop(strong) == 100
    assert _score_from_gop(weak) < 80


def test_ctc_token_candidate_mapping_covers_common_ipa_symbols() -> None:
    from pronunciation_api.pronunciation_provider import _ctc_token_candidates

    assert {"th"}.issubset(_ctc_token_candidates("θ"))
    assert {"sh"}.issubset(_ctc_token_candidates("ʃ"))
    assert {"ee", "i"}.issubset(_ctc_token_candidates("iː"))
    assert {"ch", "t"}.issubset(_ctc_token_candidates("tʃ"))


def test_ctc_scorer_status_includes_research_diagnostics(monkeypatch: pytest.MonkeyPatch) -> None:
    from pronunciation_api.pronunciation_provider import LocalWav2Vec2CTCScorer

    monkeypatch.setenv("PRONUNCIATION_WAV2VEC2_CTC", "0")
    scorer = LocalWav2Vec2CTCScorer()

    status = scorer.status

    assert status["enabled"] is False
    assert status["sample_rate"] == 16000
    assert status["frame_shift_ms"] == 20.0
    assert status["device"] == "cpu"
    assert status["scoring_method"] == "ctc_expected_token_vs_best_nonblank_competitor_gop"
    assert "model_source" in status
    assert "last_score_summary" in status
