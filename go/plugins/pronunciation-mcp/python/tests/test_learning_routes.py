from __future__ import annotations

from fastapi.testclient import TestClient

from pronunciation_api.errors import LearningAPIError
from pronunciation_api import app as pronunciation_app
from pronunciation_api.learning_models import PronunciationBreakdown, PronunciationScores, WordScore
from pronunciation_api.pronunciation_provider import PronunciationAssessmentResult


class FakeChatClient:
    model = "fake-chat-model"

    def score(self, messages: list[dict[str, str]]) -> dict[str, object]:
        joined = "\n".join(message["content"] for message in messages)
        if "Score this writing" in joined:
            return {
                "scores": {"relevancy": 92, "grammar": 86},
                "feedback": {
                    "relevancy": "On topic.",
                    "grammar": "Good grammar.",
                    "suggested_correction": "I like pizza because it is delicious.",
                    "teacher_notes": {
                        "correctness": "LLM writing note: the answer is relevant and mostly correct.",
                        "detail": "LLM writing detail: add one more reason to make the answer stronger.",
                        "guide": "LLM writing guide: use because plus a clear reason.",
                        "voice_improvement": "LLM writing voice note: read it aloud slowly with stress on pizza and delicious.",
                    },
                },
            }
        if "Create learner feedback from this pronunciation assessment" in joined:
            return {
                "scores": {"pronunciation": 81, "accuracy": 79, "word_accuracy": 79, "fluency": 83, "completeness": 90},
                "feedback": {
                    "summary": "Your /iː/ in pizza needs more length, but the word is understandable.",
                    "pronunciation": "For /iː/, spread your lips slightly, lift the tongue high, and hold the vowel longer.",
                    "next_practice": "Practice: see pizza, eat pizza, three pizzas. Then say: I like pizza.",
                    "teacher_notes": {
                        "correctness": "Pronunciation is 81/100. Focus first on pizza and the /iː/ vowel.",
                        "detail": "pizza /ˈpiːtsə/: 76/100; hold /iː/ longer.",
                        "guide": "Smile a little, keep the tongue high, hold /iː/, then release /ts/ clearly.",
                        "voice_improvement": "Record slowly first, then repeat at natural speed with clear vowel length.",
                    },
                },
            }
        return {
            "scores": {"relevancy": 88, "grammar": 72},
            "feedback": {
                "relevancy": "Matches the question.",
                "grammar": "Use 'is'.",
                "suggested_correction": "I like pizza because it is delicious.",
                "teacher_notes": {
                    "correctness": "LLM speaking note: the answer matches the question, but grammar needs 'is'.",
                    "detail": "LLM speaking detail: pronunciation metrics are available, and grammar is 72/100.",
                    "guide": "LLM speaking guide: say the corrected sentence in one smooth breath.",
                    "voice_improvement": "LLM speaking voice note: slow down and stress favorite food words clearly.",
                },
            },
        }


class StringTeacherNotesChatClient(FakeChatClient):
    def score(self, messages: list[dict[str, str]]) -> dict[str, object]:
        payload = super().score(messages)
        joined = "\n".join(message["content"] for message in messages)
        if "Score only relevancy and grammar" in joined:
            payload = dict(payload)
            payload["feedback"] = dict(payload["feedback"])
            payload["feedback"]["teacher_notes"] = "The answer matches the prompt. Use 'is' in the corrected sentence and speak more slowly."
        return payload


class UnavailableChatClient:
    model = "offline-chat-model"

    def score(self, messages: list[dict[str, str]]) -> dict[str, object]:
        raise LearningAPIError("chat_unavailable", "The local chat endpoint is not available.", status_code=503)


class FakeProvider:
    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(pronunciation=81, accuracy=79, word_accuracy=79, fluency=83, completeness=90),
            words=[WordScore(word="pizza", score=76, ipa="ˈpiːtsə", heard_as="pizza", practice_tip="Hold /iː/ longer.", phonemes=[])],
            breakdown=PronunciationBreakdown(words=[WordScore(word="pizza", score=76, ipa="ˈpiːtsə", heard_as="pizza", practice_tip="Hold /iː/ longer.", phonemes=[])]),
            raw={"fixture": True},
        )


class FakeTTSClient:
    def synthesize(self, *, text: str, voice: str) -> tuple[bytes, str]:
        assert text == "Do you like cookies?"
        assert voice == "default"
        return b"RIFFfake-wav", "audio/wav"


def test_writing_check_endpoint(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: FakeChatClient())
    client = TestClient(pronunciation_app.app)

    response = client.post("/v1/learning/writing/check", json={"prompt": "Describe food.", "answer": "I like pizza.", "level": "A2"})

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "writing"
    assert payload["scores"] == {"relevancy": 92, "grammar": 86}
    assert payload["feedback"]["grammar"] == "Good grammar."
    assert payload["feedback"]["teacher_notes"]["correctness"].startswith("LLM writing note")
    assert "because" in payload["feedback"]["teacher_notes"]["guide"]
    assert payload["metadata"]["feedback_language"] == "en"


def test_writing_check_requires_answer() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post("/v1/learning/writing/check", json={"prompt": "Describe food.", "answer": ""})

    assert response.status_code == 400
    assert response.json()["error"]["code"] == "missing_answer"


def test_speaking_check_endpoint(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "I like pizza because it delicious"})
    pronunciation_app.app.state.transcribe_bytes = pronunciation_app.transcribe_bytes
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: FakeChatClient())
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_pronunciation_provider", lambda: FakeProvider())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/speaking/check",
        data={"prompt": "What food do you like?", "level": "A2"},
        files={"audio": ("recording.wav", b"fake-audio", "audio/wav")},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "speaking"
    assert payload["recognized_text"] == "I like pizza because it delicious"
    assert payload["scores"]["relevancy"] == 88
    assert payload["scores"]["pronunciation"] == 81
    assert payload["pronunciation_breakdown"]["words"][0]["word"] == "pizza"
    assert payload["pronunciation_breakdown"]["words"][0]["ipa"] == "ˈpiːtsə"
    assert "vowels" in payload["pronunciation_breakdown"]
    assert payload["feedback"]["teacher_notes"]["correctness"].startswith("Pronunciation is 81/100")
    assert "pizza /ˈpiːtsə/: 76/100" in payload["feedback"]["teacher_notes"]["detail"]
    assert "Record slowly" in payload["feedback"]["teacher_notes"]["voice_improvement"]
    assert payload["recording"]["replay_available"] is True


def test_speaking_check_normalizes_string_teacher_notes(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "I like pizza because it delicious"})
    pronunciation_app.app.state.transcribe_bytes = pronunciation_app.transcribe_bytes
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: StringTeacherNotesChatClient())
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_pronunciation_provider", lambda: FakeProvider())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/speaking/check",
        data={"prompt": "What food do you like?", "level": "A2"},
        files={"audio": ("recording.wav", b"fake-audio", "audio/wav")},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "speaking"
    assert payload["scores"]["relevancy"] == 88
    assert isinstance(payload["feedback"]["teacher_notes"], dict)
    assert payload["feedback"]["teacher_notes"]["correctness"].startswith("Pronunciation is 81/100")


def test_pronunciation_check_endpoint(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "do you like cookies"})
    pronunciation_app.app.state.transcribe_bytes = pronunciation_app.transcribe_bytes
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: FakeChatClient())
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_pronunciation_provider", lambda: FakeProvider())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/pronunciation/check",
        data={"target_text": "Do you like cookies?"},
        files={"audio": ("recording.wav", b"fake-audio", "audio/wav")},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "pronunciation"
    assert payload["target_text"] == "Do you like cookies?"
    assert payload["recognized_text"] == "do you like cookies"
    assert payload["scores"]["accuracy"] == 79
    assert payload["words"][0]["score"] == 76
    assert payload["words"][0]["expected_ipa"] == "ˈpiːtsə"
    assert payload["pronunciation_breakdown"]["words"][0]["word"] == "pizza"
    assert "vowels" in payload["pronunciation_breakdown"]
    assert "spread your lips" in payload["feedback"]["pronunciation"]
    assert "Your /iː/" in payload["feedback"]["summary"]
    assert "Practice: see pizza" in payload["feedback"]["next_practice"]
    assert payload["feedback"]["teacher_notes"]["correctness"].startswith("Pronunciation is 81/100")
    assert "pizza /ˈpiːtsə/: 76/100" in payload["feedback"]["teacher_notes"]["detail"]
    assert "tongue high" in payload["feedback"]["teacher_notes"]["guide"]
    assert "Record slowly" in payload["feedback"]["teacher_notes"]["voice_improvement"]


def test_speech_endpoint_returns_audio(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_tts_client", lambda: FakeTTSClient())
    client = TestClient(pronunciation_app.app)

    response = client.post("/v1/learning/pronunciation/speech", json={"text": "Do you like cookies?", "voice": "default"})

    assert response.status_code == 200
    assert response.content == b"RIFFfake-wav"
    assert response.headers["content-type"].startswith("audio/wav")


def test_writing_check_uses_builtin_feedback_when_chat_unavailable(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: UnavailableChatClient())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/writing/check",
        json={"prompt": "Tell me about your day.", "answer": "i go school yesterday", "level": "A2"},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "writing"
    assert payload["metadata"]["model"] == "built-in-fallback"
    assert payload["scores"]["relevancy"] > 0
    assert payload["scores"]["grammar"] > 0
    assert payload["feedback"]["summary"].startswith("Checked with built-in feedback")
    assert "I" in payload["feedback"]["suggested_correction"]
    assert "went" in payload["feedback"]["suggested_correction"]


def test_speaking_check_uses_builtin_feedback_when_chat_unavailable(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "I like pizza because it delicious"})
    pronunciation_app.app.state.transcribe_bytes = pronunciation_app.transcribe_bytes
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: UnavailableChatClient())
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_pronunciation_provider", lambda: FakeProvider())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/speaking/check",
        data={"prompt": "What food do you like?", "level": "A2"},
        files={"audio": ("recording.wav", b"fake-audio", "audio/wav")},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["kind"] == "speaking"
    assert payload["metadata"]["model"] == "built-in-fallback"
    assert payload["scores"]["relevancy"] > 0
    assert payload["scores"]["grammar"] > 0
    assert payload["scores"]["pronunciation"] == 81
    assert payload["feedback"]["summary"].startswith("Pronunciation checked")
    assert payload["feedback"]["teacher_notes"]["correctness"].startswith("Overall pronunciation correctness")


def test_existing_assess_transcript_still_works() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post("/assess-transcript", json={"expected_text": "hello", "recognized_text": "hello"})

    assert response.status_code == 200
    assert response.json()["score"] == 100


def test_health_exposes_open_source_model_stack() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.get("/health")

    assert response.status_code == 200
    payload = response.json()
    stack = payload["recommended_open_source_stack"]
    assert stack["asr_model_id"] == "openai/whisper-large-v3-turbo"
    assert stack["alignment_model_id"] == "facebook/wav2vec2-large-960h-lv60-self"
    assert "pronunciation_score" in payload["required_score_fields"]
    assert payload["pronunciation_guardrails"]["wrong_exact_target_word_cap"] is True


def test_pronunciation_check_caps_wrong_exact_target_word(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "car"})
    pronunciation_app.app.state.transcribe_bytes = pronunciation_app.transcribe_bytes
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_chat_client", lambda: FakeChatClient())
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_pronunciation_provider", lambda: FakeProvider())
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/v1/learning/pronunciation/check",
        data={"target_text": "egg"},
        files={"audio": ("recording.wav", b"fake-audio", "audio/wav")},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["recognized_text"] == "car"
    assert payload["scores"]["pronunciation_score"] == 0
    assert payload["scores"]["word_accuracy_score"] == 0
    assert payload["scores"]["completeness_score"] == 0
    assert payload["scores"]["transcript_score"] > 0
    assert payload["words"][0]["score"] == 0
    assert payload["words"][0]["issue"] == "The spoken word does not match the target word."

