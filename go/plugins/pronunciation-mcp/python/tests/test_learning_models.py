from __future__ import annotations

from pronunciation_api.errors import LearningAPIError, error_payload
from pronunciation_api.learning_models import (
    Feedback,
    PhonemeScore,
    PronunciationScores,
    SpeakingScores,
    WordScore,
    clamp_score,
)


def test_clamp_score_bounds_and_rounds() -> None:
    assert clamp_score(-4.2) == 0
    assert clamp_score(86.6) == 87
    assert clamp_score(155) == 100


def test_word_score_clamps_nested_phoneme_scores() -> None:
    word = WordScore(
        word="do",
        score=101,
        ipa="duː",
        heard_as="too",
        issue="Word may have been substituted.",
        practice_tip="Round your lips for /uː/.",
        minimal_pair="do /duː/ vs too /tuː/",
        phonemes=[PhonemeScore(phoneme="uː", ipa="uː", score=-2, mouth_tip="Round your lips.")],
    )

    assert word.score == 100
    assert word.ipa == "duː"
    assert word.expected_ipa == "duː"
    assert word.heard_as == "too"
    assert word.phonemes[0].score == 0
    assert word.phonemes[0].ipa == "uː"
    assert word.phonemes[0].mouth_tip == "Round your lips."


def test_speaking_scores_have_required_metrics() -> None:
    scores = SpeakingScores(
        relevancy=88,
        grammar=72,
        pronunciation=81,
        accuracy=79,
        word_accuracy=79,
        fluency=83,
        completeness=90,
    )

    assert scores.model_dump() == {
        "relevancy": 88,
        "grammar": 72,
        "pronunciation": 81,
        "accuracy": 79,
        "word_accuracy": 79,
        "fluency": 83,
        "completeness": 90,
        "pronunciation_score": 81,
        "word_accuracy_score": 79,
        "fluency_score": 83,
        "completeness_score": 90,
        "transcript_score": 79,
    }


def test_pronunciation_scores_have_required_metrics() -> None:
    scores = PronunciationScores(pronunciation=87, accuracy=85, word_accuracy=85, fluency=88, completeness=91)

    assert scores.model_dump() == {
        "pronunciation": 87,
        "accuracy": 85,
        "word_accuracy": 85,
        "fluency": 88,
        "completeness": 91,
        "pronunciation_score": 87,
        "word_accuracy_score": 85,
        "fluency_score": 88,
        "completeness_score": 91,
        "transcript_score": 85,
    }


def test_feedback_allows_english_text_fields() -> None:
    feedback = Feedback(relevancy="On topic.", grammar="Use 'is'.", suggested_correction="It is good.")

    assert feedback.relevancy == "On topic."
    assert feedback.grammar == "Use 'is'."
    assert feedback.suggested_correction == "It is good."


def test_learning_api_error_payload_shape() -> None:
    err = LearningAPIError("tts_unavailable", "The local speech endpoint is not available.", status_code=503, details={"host": "127.0.0.1"})

    assert err.status_code == 503
    assert error_payload(err) == {
        "error": {
            "code": "tts_unavailable",
            "message": "The local speech endpoint is not available.",
            "details": {"host": "127.0.0.1"},
        }
    }
