
import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.llm_client import LearningChatClient, extract_json_object, parse_scoring_json
from pronunciation_api.scoring_prompts import pronunciation_feedback_messages, speaking_scoring_messages, writing_scoring_messages


def test_learning_chat_client_defaults_to_android_host_chat_endpoint(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("LEARNING_CHAT_BASE_URL", raising=False)

    assert LearningChatClient().base_url == "http://10.0.2.5:1234"


def test_extract_json_object_accepts_plain_json() -> None:
    assert extract_json_object('{"scores":{"grammar":90}}') == {"scores": {"grammar": 90}}


def test_extract_json_object_accepts_fenced_json() -> None:
    content = '```json\n{"feedback":{"grammar":"Good."}}\n```'

    assert extract_json_object(content) == {"feedback": {"grammar": "Good."}}


def test_extract_json_object_rejects_invalid_json() -> None:
    with pytest.raises(LearningAPIError) as exc:
        extract_json_object("not json")

    assert exc.value.code == "invalid_model_json"
    assert exc.value.status_code == 502


def test_parse_scoring_json_requires_scores_and_feedback() -> None:
    payload = parse_scoring_json('{"scores":{"relevancy":92,"grammar":86},"feedback":{"relevancy":"On topic.","grammar":"Good."}}')

    assert payload["scores"]["relevancy"] == 92
    assert payload["feedback"]["grammar"] == "Good."


def test_parse_scoring_json_rejects_missing_feedback() -> None:
    with pytest.raises(LearningAPIError) as exc:
        parse_scoring_json('{"scores":{"relevancy":92,"grammar":86}}')

    assert exc.value.code == "invalid_model_json"


def test_writing_prompt_demands_english_json() -> None:
    messages = writing_scoring_messages(prompt="Describe food.", answer="I like pizza.", level="A2")
    joined = "\n".join(message["content"] for message in messages)

    assert "English only" in joined
    assert "relevancy" in joined
    assert "grammar" in joined
    assert "Return only JSON" in joined


def test_speaking_prompt_forbids_acoustic_score_generation() -> None:
    messages = speaking_scoring_messages(
        prompt="Do you like cookies?",
        recognized_text="yes i like cookies",
        pronunciation_metrics={"pronunciation": 80, "accuracy": 78},
        level=None,
    )
    joined = "\n".join(message["content"] for message in messages)

    assert "Do not create pronunciation" in joined
    assert "suggested_correction" in joined
    assert "recognized_text" in joined


def test_pronunciation_feedback_prompt_requires_result_grounded_mouth_guidance() -> None:
    messages = pronunciation_feedback_messages(
        target_text="Do you like cookies?",
        recognized_text="do you like cookies",
        pronunciation_result={
            "scores": {"pronunciation": 81, "accuracy": 79, "fluency": 83, "completeness": 90},
            "weak_words": [{"word": "cookies", "score": 62, "practice_tip": "Round your lips for /ʊ/."}],
            "weak_phonemes": [{"phoneme": "ʊ", "score": 58, "mouth_tip": "Round lips, keep tongue high and back."}],
        },
        level="A2",
    )
    joined = "\n".join(message["content"] for message in messages)

    assert "Base every recommendation on the provided pronunciation result" in joined
    assert "Copy scores exactly" in joined
    assert "mouth-shape and tongue/lip placement" in joined
    assert "next-practice examples" in joined
    assert "weak_phonemes" in joined
