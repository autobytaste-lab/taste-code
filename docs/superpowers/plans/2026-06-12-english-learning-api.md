# English Learning API Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add stateless Writing, Speaking, Pronunciation, and reference-speech learning endpoints to the pronunciation MCP FastAPI service, plus a separate minimal Vite/React API test UI.

**Architecture:** Keep existing compatibility endpoints in `pronunciation_api.app` working while moving new learning behavior into focused modules. The learning routes depend on small clients for OpenAI-compatible chat/TTS, a pronunciation provider interface that requires audio-derived word and phoneme scores, and shared Pydantic models/error helpers. The UI is a standalone Vite app under the plugin so it can validate the API without touching the main Flutter UI.

**Tech Stack:** Python 3, FastAPI, Pydantic v2, pytest, httpx, existing wav2vec2 ASR helpers, Vite, React, TypeScript.

---

## Scope and sequencing

This plan intentionally builds the backend contract first with mocked dependencies, then wires real local clients, then adds the test UI. The pronunciation provider contract requires audio input and returns true word/phoneme score fields. Tests use a deterministic fake provider so endpoint work can proceed without loading heavy models; production configuration must fail clearly with `pronunciation_provider_unavailable` or `phoneme_scoring_failed` if the local phoneme-capable provider is unavailable.

## Files

Backend files:

- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_models.py` — Pydantic request/response models and score clamping helpers.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/errors.py` — `LearningAPIError` and JSON error conversion helpers.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/llm_client.py` — OpenAI-compatible `/v1/chat/completions` client and strict JSON extraction.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/tts_client.py` — OpenAI-compatible `/v1/audio/speech` proxy client.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/scoring_prompts.py` — deterministic prompts for writing/speaking scoring.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/pronunciation_provider.py` — provider interface, deterministic test provider, and phoneme-capable local provider selection.
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_routes.py` — `/v1/learning/*` routes.
- Modify: `go/plugins/pronunciation-mcp/python/pronunciation_api/app.py` — register new router, CORS, and keep compatibility endpoints.
- Modify: `go/plugins/pronunciation-mcp/python/requirements.txt` — add `httpx`.
- Modify: `go/plugins/pronunciation-mcp/.env.example` — document learning env vars.
- Modify: `go/plugins/pronunciation-mcp/README.md` — document new learning endpoints and UI commands.

Backend tests:

- Create: `go/plugins/pronunciation-mcp/python/tests/test_learning_models.py`
- Create: `go/plugins/pronunciation-mcp/python/tests/test_learning_llm_client.py`
- Create: `go/plugins/pronunciation-mcp/python/tests/test_learning_pronunciation_provider.py`
- Create: `go/plugins/pronunciation-mcp/python/tests/test_learning_routes.py`
- Existing tests remain: `go/plugins/pronunciation-mcp/python/tests/test_app_pronunciation_assessment.py`, `go/plugins/pronunciation-mcp/python/tests/test_app_audio_normalization.py`

Frontend files:

- Create: `go/plugins/pronunciation-mcp/ui/package.json`
- Create: `go/plugins/pronunciation-mcp/ui/index.html`
- Create: `go/plugins/pronunciation-mcp/ui/tsconfig.json`
- Create: `go/plugins/pronunciation-mcp/ui/vite.config.ts`
- Create: `go/plugins/pronunciation-mcp/ui/src/main.tsx`
- Create: `go/plugins/pronunciation-mcp/ui/src/App.tsx`
- Create: `go/plugins/pronunciation-mcp/ui/src/api.ts`
- Create: `go/plugins/pronunciation-mcp/ui/src/styles.css`

---

### Task 1: Learning models and structured errors

**Files:**
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_models.py`
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/errors.py`
- Test: `go/plugins/pronunciation-mcp/python/tests/test_learning_models.py`

- [ ] **Step 1: Write failing model/error tests**

Create `go/plugins/pronunciation-mcp/python/tests/test_learning_models.py`:

```python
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
    word = WordScore(word="do", score=101, phonemes=[PhonemeScore(phoneme="d", score=-2)])

    assert word.score == 100
    assert word.phonemes[0].score == 0


def test_speaking_scores_have_required_metrics() -> None:
    scores = SpeakingScores(
        relevancy=88,
        grammar=72,
        pronunciation=81,
        accuracy=79,
        fluency=83,
        completeness=90,
    )

    assert scores.model_dump() == {
        "relevancy": 88,
        "grammar": 72,
        "pronunciation": 81,
        "accuracy": 79,
        "fluency": 83,
        "completeness": 90,
    }


def test_pronunciation_scores_have_required_metrics() -> None:
    scores = PronunciationScores(pronunciation=87, accuracy=85, fluency=88, completeness=91)

    assert scores.model_dump() == {
        "pronunciation": 87,
        "accuracy": 85,
        "fluency": 88,
        "completeness": 91,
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
```

- [ ] **Step 2: Run test to verify it fails**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_models.py -v
```

Expected: FAIL with `ModuleNotFoundError: No module named 'pronunciation_api.learning_models'` or missing symbol errors.

- [ ] **Step 3: Implement models and errors**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/errors.py`:

```python
from __future__ import annotations

from typing import Any


class LearningAPIError(Exception):
    def __init__(self, code: str, message: str, *, status_code: int = 400, details: dict[str, Any] | None = None) -> None:
        super().__init__(message)
        self.code = code
        self.message = message
        self.status_code = status_code
        self.details = details or {}


def error_payload(error: LearningAPIError) -> dict[str, Any]:
    return {"error": {"code": error.code, "message": error.message, "details": error.details}}
```

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_models.py`:

```python
from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator


def clamp_score(value: float | int) -> int:
    return max(0, min(100, int(round(float(value)))))


class ScoreModel(BaseModel):
    model_config = ConfigDict(extra="forbid")

    @field_validator("*", mode="before")
    @classmethod
    def _clamp_numeric_scores(cls, value: object) -> object:
        if isinstance(value, bool):
            return value
        if isinstance(value, int | float):
            return clamp_score(value)
        return value


class PhonemeScore(ScoreModel):
    phoneme: str
    score: int = Field(ge=0, le=100)


class WordScore(ScoreModel):
    word: str
    score: int = Field(ge=0, le=100)
    phonemes: list[PhonemeScore] = Field(default_factory=list)


class WritingScores(ScoreModel):
    relevancy: int = Field(ge=0, le=100)
    grammar: int = Field(ge=0, le=100)


class SpeakingScores(ScoreModel):
    relevancy: int = Field(ge=0, le=100)
    grammar: int = Field(ge=0, le=100)
    pronunciation: int = Field(ge=0, le=100)
    accuracy: int = Field(ge=0, le=100)
    fluency: int = Field(ge=0, le=100)
    completeness: int = Field(ge=0, le=100)


class PronunciationScores(ScoreModel):
    pronunciation: int = Field(ge=0, le=100)
    accuracy: int = Field(ge=0, le=100)
    fluency: int = Field(ge=0, le=100)
    completeness: int = Field(ge=0, le=100)


class Feedback(BaseModel):
    model_config = ConfigDict(extra="forbid")

    relevancy: str | None = None
    grammar: str | None = None
    suggested_correction: str | None = None
    summary: str | None = None


class WritingCheckRequest(BaseModel):
    prompt: str
    answer: str
    level: str | None = None


class WritingCheckResponse(BaseModel):
    kind: Literal["writing"] = "writing"
    scores: WritingScores
    feedback: Feedback
    metadata: dict[str, str] = Field(default_factory=dict)


class PronunciationBreakdown(BaseModel):
    words: list[WordScore]


class RecordingMetadata(BaseModel):
    replay_available: bool = True


class SpeakingCheckResponse(BaseModel):
    kind: Literal["speaking"] = "speaking"
    recognized_text: str
    scores: SpeakingScores
    feedback: Feedback
    pronunciation_breakdown: PronunciationBreakdown
    recording: RecordingMetadata = Field(default_factory=RecordingMetadata)


class PronunciationCheckResponse(BaseModel):
    kind: Literal["pronunciation"] = "pronunciation"
    target_text: str
    recognized_text: str
    scores: PronunciationScores
    words: list[WordScore]
    feedback: Feedback


class SpeechRequest(BaseModel):
    text: str
    voice: str = "default"
```

- [ ] **Step 4: Run test to verify it passes**

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_models.py -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/python/pronunciation_api/learning_models.py go/plugins/pronunciation-mcp/python/pronunciation_api/errors.py go/plugins/pronunciation-mcp/python/tests/test_learning_models.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add learning api models"
```

---

### Task 2: OpenAI-compatible chat client and scoring prompts

**Files:**
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/llm_client.py`
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/scoring_prompts.py`
- Modify: `go/plugins/pronunciation-mcp/python/requirements.txt`
- Test: `go/plugins/pronunciation-mcp/python/tests/test_learning_llm_client.py`

- [ ] **Step 1: Add dependency test and client tests**

Create `go/plugins/pronunciation-mcp/python/tests/test_learning_llm_client.py`:

```python
from __future__ import annotations

import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.llm_client import extract_json_object, parse_scoring_json
from pronunciation_api.scoring_prompts import speaking_scoring_messages, writing_scoring_messages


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
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_llm_client.py -v
```

Expected: FAIL with missing modules.

- [ ] **Step 3: Add `httpx` requirement**

Modify `go/plugins/pronunciation-mcp/python/requirements.txt` by adding:

```text
httpx>=0.27,<1
```

- [ ] **Step 4: Implement prompts**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/scoring_prompts.py`:

```python
from __future__ import annotations

from typing import Any


def writing_scoring_messages(*, prompt: str, answer: str, level: str | None) -> list[dict[str, str]]:
    level_text = level or "unspecified"
    return [
        {
            "role": "system",
            "content": "You are an English learning evaluator. English only. Return only JSON with no markdown.",
        },
        {
            "role": "user",
            "content": (
                "Score this writing answer for an English learner. Return only JSON with keys "
                "scores.relevancy, scores.grammar, feedback.relevancy, feedback.grammar. "
                "Scores must be integers from 0 to 100.\n"
                f"Level: {level_text}\nPrompt: {prompt}\nAnswer: {answer}"
            ),
        },
    ]


def speaking_scoring_messages(*, prompt: str, recognized_text: str, pronunciation_metrics: dict[str, Any], level: str | None) -> list[dict[str, str]]:
    level_text = level or "unspecified"
    return [
        {
            "role": "system",
            "content": "You are an English speaking evaluator. English only. Return only JSON with no markdown.",
        },
        {
            "role": "user",
            "content": (
                "Score only relevancy and grammar, and give a suggested correction. "
                "Do not create pronunciation, accuracy, fluency, completeness, word, or phoneme scores; those are provided by the pronunciation system. "
                "Return only JSON with keys scores.relevancy, scores.grammar, feedback.relevancy, feedback.grammar, feedback.suggested_correction. "
                "Scores must be integers from 0 to 100.\n"
                f"Level: {level_text}\nPrompt: {prompt}\nrecognized_text: {recognized_text}\n"
                f"Pronunciation metrics for context: {pronunciation_metrics}"
            ),
        },
    ]
```

- [ ] **Step 5: Implement JSON parsing and chat client**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/llm_client.py`:

```python
from __future__ import annotations

import json
import os
import re
from typing import Any

import httpx

from pronunciation_api.errors import LearningAPIError

_JSON_FENCE_RE = re.compile(r"^```(?:json)?\s*(.*?)\s*```$", re.DOTALL | re.IGNORECASE)


def extract_json_object(content: str) -> dict[str, Any]:
    text = content.strip()
    match = _JSON_FENCE_RE.match(text)
    if match:
        text = match.group(1).strip()
    try:
        payload = json.loads(text)
    except json.JSONDecodeError as exc:
        raise LearningAPIError("invalid_model_json", "The local chat model did not return valid JSON.", status_code=502, details={"error": str(exc)}) from exc
    if not isinstance(payload, dict):
        raise LearningAPIError("invalid_model_json", "The local chat model returned JSON that is not an object.", status_code=502)
    return payload


def parse_scoring_json(content: str) -> dict[str, Any]:
    payload = extract_json_object(content)
    if not isinstance(payload.get("scores"), dict) or not isinstance(payload.get("feedback"), dict):
        raise LearningAPIError("invalid_model_json", "The local chat model JSON must include scores and feedback objects.", status_code=502)
    return payload


class LearningChatClient:
    def __init__(self, *, base_url: str | None = None, model: str | None = None, timeout_seconds: float | None = None) -> None:
        self.base_url = (base_url or os.getenv("LEARNING_CHAT_BASE_URL", "http://127.0.0.1:8000")).rstrip("/")
        self.model = model or os.getenv("LEARNING_CHAT_MODEL", "local-chat-model")
        self.timeout_seconds = timeout_seconds or float(os.getenv("LEARNING_HTTP_TIMEOUT_SECONDS", "60"))

    def score(self, messages: list[dict[str, str]]) -> dict[str, Any]:
        payload = {"model": self.model, "messages": messages, "temperature": 0, "response_format": {"type": "json_object"}}
        try:
            response = httpx.post(f"{self.base_url}/v1/chat/completions", json=payload, timeout=self.timeout_seconds)
            response.raise_for_status()
        except httpx.HTTPError as exc:
            raise LearningAPIError("chat_unavailable", "The local chat endpoint is not available.", status_code=503, details={"error": str(exc)}) from exc
        data = response.json()
        content = data.get("choices", [{}])[0].get("message", {}).get("content", "")
        try:
            return parse_scoring_json(str(content))
        except LearningAPIError:
            repair_messages = messages + [{"role": "user", "content": f"Repair this into valid JSON only: {content}"}]
            repair_payload = {"model": self.model, "messages": repair_messages, "temperature": 0, "response_format": {"type": "json_object"}}
            try:
                repair_response = httpx.post(f"{self.base_url}/v1/chat/completions", json=repair_payload, timeout=self.timeout_seconds)
                repair_response.raise_for_status()
            except httpx.HTTPError as exc:
                raise LearningAPIError("chat_unavailable", "The local chat endpoint is not available.", status_code=503, details={"error": str(exc)}) from exc
            repair_data = repair_response.json()
            repair_content = repair_data.get("choices", [{}])[0].get("message", {}).get("content", "")
            return parse_scoring_json(str(repair_content))
```

- [ ] **Step 6: Run tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_llm_client.py -v
```

Expected: PASS.

- [ ] **Step 7: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/python/requirements.txt go/plugins/pronunciation-mcp/python/pronunciation_api/llm_client.py go/plugins/pronunciation-mcp/python/pronunciation_api/scoring_prompts.py go/plugins/pronunciation-mcp/python/tests/test_learning_llm_client.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add learning chat scoring client"
```

---

### Task 3: Pronunciation provider interface

**Files:**
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/pronunciation_provider.py`
- Test: `go/plugins/pronunciation-mcp/python/tests/test_learning_pronunciation_provider.py`

- [ ] **Step 1: Write provider tests**

Create `go/plugins/pronunciation-mcp/python/tests/test_learning_pronunciation_provider.py`:

```python
from __future__ import annotations

import pytest

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.pronunciation_provider import (
    DeterministicTestPronunciationProvider,
    PhonemeCapableProviderUnavailable,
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


def test_production_provider_fails_clearly_when_not_configured(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("PRONUNCIATION_PROVIDER", raising=False)

    with pytest.raises(PhonemeCapableProviderUnavailable) as exc:
        get_pronunciation_provider()

    assert exc.value.code == "pronunciation_provider_unavailable"
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_pronunciation_provider.py -v
```

Expected: FAIL with missing module.

- [ ] **Step 3: Implement provider contract and deterministic test provider**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/pronunciation_provider.py`:

```python
from __future__ import annotations

import os
import re
from dataclasses import dataclass
from typing import Protocol

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.learning_models import PhonemeScore, PronunciationScores, WordScore


_WORD_RE = re.compile(r"[\w']+", re.UNICODE)


@dataclass(frozen=True)
class PronunciationAssessmentResult:
    recognized_text: str
    scores: PronunciationScores
    words: list[WordScore]
    raw: dict[str, object]


class PronunciationProvider(Protocol):
    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        raise NotImplementedError


class PhonemeCapableProviderUnavailable(LearningAPIError):
    def __init__(self) -> None:
        super().__init__(
            "pronunciation_provider_unavailable",
            "A phoneme-capable local pronunciation provider is not configured.",
            status_code=503,
            details={"required_provider": "forced_alignment"},
        )


def _words(text: str) -> list[str]:
    return [match.group(0).lower() for match in _WORD_RE.finditer(text)]


def _simple_phonemes(word: str) -> list[str]:
    cleaned = re.sub(r"[^a-z]+", "", word.lower())
    return list(cleaned) or [word]


class DeterministicTestPronunciationProvider:
    """Deterministic provider for tests only.

    Production learning endpoints must use a provider that derives word and phoneme
    scores from audio. This class exists so route tests can verify schema and
    composition without loading a heavyweight forced aligner.
    """

    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        if not audio:
            raise LearningAPIError("missing_audio", "Audio is required for pronunciation scoring.", status_code=400)
        target_words = _words(target_text)
        heard_words = set(_words(recognized_text))
        words: list[WordScore] = []
        for word in target_words:
            score = 90 if word in heard_words else 0
            phonemes = [PhonemeScore(phoneme=phoneme, score=score) for phoneme in _simple_phonemes(word)]
            words.append(WordScore(word=word, score=score, phonemes=phonemes))
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(pronunciation=87, accuracy=85, fluency=88, completeness=91),
            words=words,
            raw={"provider": "deterministic-test", "audio_bytes": len(audio), "content_type": content_type},
        )


def get_pronunciation_provider() -> PronunciationProvider:
    provider = os.getenv("PRONUNCIATION_PROVIDER", "").strip().lower()
    if provider == "deterministic-test":
        return DeterministicTestPronunciationProvider()
    # The approved MVP requires true audio-derived phoneme scoring. Do not silently
    # fall back to transcript-only scoring here. Wire a forced-alignment provider
    # behind this interface when the local engine is installed.
    raise PhonemeCapableProviderUnavailable()
```

- [ ] **Step 4: Run provider tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_pronunciation_provider.py -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/python/pronunciation_api/pronunciation_provider.py go/plugins/pronunciation-mcp/python/tests/test_learning_pronunciation_provider.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add learning pronunciation provider contract"
```

---

### Task 4: Learning routes for writing, speaking, pronunciation, and TTS

**Files:**
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/tts_client.py`
- Create: `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_routes.py`
- Modify: `go/plugins/pronunciation-mcp/python/pronunciation_api/app.py`
- Test: `go/plugins/pronunciation-mcp/python/tests/test_learning_routes.py`

- [ ] **Step 1: Write route tests with mocked dependencies**

Create `go/plugins/pronunciation-mcp/python/tests/test_learning_routes.py`:

```python
from __future__ import annotations

from fastapi.testclient import TestClient

from pronunciation_api import app as pronunciation_app
from pronunciation_api.learning_models import PronunciationScores, WordScore
from pronunciation_api.pronunciation_provider import PronunciationAssessmentResult


class FakeChatClient:
    def score(self, messages: list[dict[str, str]]) -> dict[str, object]:
        joined = "\n".join(message["content"] for message in messages)
        if "Score this writing" in joined:
            return {
                "scores": {"relevancy": 92, "grammar": 86},
                "feedback": {"relevancy": "On topic.", "grammar": "Good grammar."},
            }
        return {
            "scores": {"relevancy": 88, "grammar": 72},
            "feedback": {"relevancy": "Matches the question.", "grammar": "Use 'is'.", "suggested_correction": "I like pizza because it is delicious."},
        }


class FakeProvider:
    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(pronunciation=81, accuracy=79, fluency=83, completeness=90),
            words=[WordScore(word="pizza", score=76, phonemes=[])],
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
    assert payload["metadata"]["feedback_language"] == "en"


def test_writing_check_requires_answer() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post("/v1/learning/writing/check", json={"prompt": "Describe food.", "answer": ""})

    assert response.status_code == 400
    assert response.json()["error"]["code"] == "missing_answer"


def test_speaking_check_endpoint(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "I like pizza because it delicious"})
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
    assert payload["recording"]["replay_available"] is True


def test_pronunciation_check_endpoint(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app, "transcribe_bytes", lambda audio, content_type=None: {"text": "do you like cookies"})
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
    assert payload["feedback"]["summary"]


def test_speech_endpoint_returns_audio(monkeypatch) -> None:
    monkeypatch.setattr(pronunciation_app.learning_routes, "get_tts_client", lambda: FakeTTSClient())
    client = TestClient(pronunciation_app.app)

    response = client.post("/v1/learning/pronunciation/speech", json={"text": "Do you like cookies?", "voice": "default"})

    assert response.status_code == 200
    assert response.content == b"RIFFfake-wav"
    assert response.headers["content-type"].startswith("audio/wav")


def test_existing_assess_transcript_still_works() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post("/assess-transcript", json={"expected_text": "hello", "recognized_text": "hello"})

    assert response.status_code == 200
    assert response.json()["score"] == 100
```

- [ ] **Step 2: Run route tests to verify they fail**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_routes.py -v
```

Expected: FAIL with 404 routes or missing modules.

- [ ] **Step 3: Implement TTS client**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/tts_client.py`:

```python
from __future__ import annotations

import os

import httpx

from pronunciation_api.errors import LearningAPIError


class LearningTTSClient:
    def __init__(self, *, base_url: str | None = None, model: str | None = None, timeout_seconds: float | None = None) -> None:
        self.base_url = (base_url or os.getenv("LEARNING_TTS_BASE_URL", "http://127.0.0.1:8000")).rstrip("/")
        self.model = model or os.getenv("LEARNING_TTS_MODEL", "local-tts-model")
        self.timeout_seconds = timeout_seconds or float(os.getenv("LEARNING_HTTP_TIMEOUT_SECONDS", "60"))

    def synthesize(self, *, text: str, voice: str) -> tuple[bytes, str]:
        payload = {"model": self.model, "input": text, "voice": voice}
        try:
            response = httpx.post(f"{self.base_url}/v1/audio/speech", json=payload, timeout=self.timeout_seconds)
            response.raise_for_status()
        except httpx.HTTPError as exc:
            raise LearningAPIError("tts_unavailable", "The local speech endpoint is not available.", status_code=503, details={"error": str(exc)}) from exc
        content_type = response.headers.get("content-type", "audio/mpeg").split(";", 1)[0]
        return response.content, content_type
```

- [ ] **Step 4: Implement learning routes**

Create `go/plugins/pronunciation-mcp/python/pronunciation_api/learning_routes.py`:

```python
from __future__ import annotations

from fastapi import APIRouter, File, Form, Request, UploadFile
from fastapi.responses import JSONResponse, Response
from pydantic import ValidationError

from pronunciation_api.errors import LearningAPIError, error_payload
from pronunciation_api.learning_models import (
    Feedback,
    PronunciationBreakdown,
    PronunciationCheckResponse,
    PronunciationScores,
    SpeakingCheckResponse,
    SpeakingScores,
    SpeechRequest,
    WordScore,
    WritingCheckRequest,
    WritingCheckResponse,
    WritingScores,
)
from pronunciation_api.llm_client import LearningChatClient
from pronunciation_api.pronunciation_provider import get_pronunciation_provider
from pronunciation_api.scoring_prompts import speaking_scoring_messages, writing_scoring_messages
from pronunciation_api.tts_client import LearningTTSClient

router = APIRouter(prefix="/v1/learning")


def get_chat_client() -> LearningChatClient:
    return LearningChatClient()


def get_tts_client() -> LearningTTSClient:
    return LearningTTSClient()


def _require_text(value: str | None, code: str, message: str) -> str:
    cleaned = (value or "").strip()
    if not cleaned:
        raise LearningAPIError(code, message, status_code=400)
    return cleaned


def _json_error(error: LearningAPIError) -> JSONResponse:
    return JSONResponse(status_code=error.status_code, content=error_payload(error))


@router.post("/writing/check")
def writing_check(req: WritingCheckRequest) -> JSONResponse:
    try:
        prompt = _require_text(req.prompt, "missing_prompt", "prompt is required")
        answer = _require_text(req.answer, "missing_answer", "answer is required")
        scored = get_chat_client().score(writing_scoring_messages(prompt=prompt, answer=answer, level=req.level))
        response = WritingCheckResponse(
            scores=WritingScores(**scored["scores"]),
            feedback=Feedback(**scored["feedback"]),
            metadata={"model": get_chat_client().model, "feedback_language": "en"},
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)
    except ValidationError as exc:
        return _json_error(LearningAPIError("invalid_model_json", "The local chat model returned an invalid scoring shape.", status_code=502, details={"error": str(exc)}))


@router.post("/speaking/check")
async def speaking_check(request: Request, prompt: str = Form(...), audio: UploadFile = File(...), level: str | None = Form(default=None)) -> JSONResponse:
    try:
        prompt_text = _require_text(prompt, "missing_prompt", "prompt is required")
        audio_bytes = await audio.read()
        if not audio_bytes:
            raise LearningAPIError("missing_audio", "audio is required", status_code=400)
        transcription = request.app.state.transcribe_bytes(audio_bytes, audio.content_type)
        recognized_text = str(transcription.get("text", "")).strip()
        provider_result = get_pronunciation_provider().assess(target_text=recognized_text or prompt_text, recognized_text=recognized_text, audio=audio_bytes, content_type=audio.content_type)
        metrics = provider_result.scores.model_dump()
        scored = get_chat_client().score(speaking_scoring_messages(prompt=prompt_text, recognized_text=recognized_text, pronunciation_metrics=metrics, level=level))
        response = SpeakingCheckResponse(
            recognized_text=recognized_text,
            scores=SpeakingScores(**scored["scores"], **metrics),
            feedback=Feedback(**scored["feedback"]),
            pronunciation_breakdown=PronunciationBreakdown(words=provider_result.words),
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)
    except ValidationError as exc:
        return _json_error(LearningAPIError("invalid_model_json", "The local chat model returned an invalid scoring shape.", status_code=502, details={"error": str(exc)}))


@router.post("/pronunciation/check")
async def pronunciation_check(request: Request, target_text: str = Form(...), audio: UploadFile = File(...), level: str | None = Form(default=None)) -> JSONResponse:
    try:
        del level
        target = _require_text(target_text, "missing_target_text", "target_text is required")
        audio_bytes = await audio.read()
        if not audio_bytes:
            raise LearningAPIError("missing_audio", "audio is required", status_code=400)
        transcription = request.app.state.transcribe_bytes(audio_bytes, audio.content_type)
        recognized_text = str(transcription.get("text", "")).strip()
        provider_result = get_pronunciation_provider().assess(target_text=target, recognized_text=recognized_text, audio=audio_bytes, content_type=audio.content_type)
        response = PronunciationCheckResponse(
            target_text=target,
            recognized_text=recognized_text,
            scores=provider_result.scores,
            words=provider_result.words,
            feedback=Feedback(summary="Good pronunciation. Practice any low-scoring sounds shown below."),
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)


@router.post("/pronunciation/speech")
def pronunciation_speech(req: SpeechRequest) -> Response | JSONResponse:
    try:
        text = _require_text(req.text, "missing_target_text", "text is required")
        audio_bytes, content_type = get_tts_client().synthesize(text=text, voice=req.voice)
        return Response(content=audio_bytes, media_type=content_type)
    except LearningAPIError as exc:
        return _json_error(exc)
```

- [ ] **Step 5: Register router in app**

Modify `go/plugins/pronunciation-mcp/python/pronunciation_api/app.py` near app creation:

```python
from fastapi.middleware.cors import CORSMiddleware
from pronunciation_api import learning_routes
```

After `app = FastAPI(...)`, add:

```python
cors_origins = [origin.strip() for origin in os.getenv("LEARNING_CORS_ORIGINS", "http://127.0.0.1:5173").split(",") if origin.strip()]
app.add_middleware(CORSMiddleware, allow_origins=cors_origins, allow_credentials=False, allow_methods=["*"], allow_headers=["*"])
app.state.transcribe_bytes = transcribe_bytes
app.include_router(learning_routes.router)
```

Because `transcribe_bytes` is defined later in the current file, place `app.state.transcribe_bytes = transcribe_bytes` after the `transcribe_bytes` function definition instead of immediately after app creation. Keep `app.include_router(learning_routes.router)` after `transcribe_bytes` is assigned.

- [ ] **Step 6: Run route tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_learning_routes.py -v
```

Expected: PASS.

- [ ] **Step 7: Run existing compatibility tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests/test_app_pronunciation_assessment.py tests/test_app_audio_normalization.py -v
```

Expected: PASS.

- [ ] **Step 8: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/python/pronunciation_api/tts_client.py go/plugins/pronunciation-mcp/python/pronunciation_api/learning_routes.py go/plugins/pronunciation-mcp/python/pronunciation_api/app.py go/plugins/pronunciation-mcp/python/tests/test_learning_routes.py
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add english learning api routes"
```

---

### Task 5: Documentation and environment configuration

**Files:**
- Modify: `go/plugins/pronunciation-mcp/.env.example`
- Modify: `go/plugins/pronunciation-mcp/README.md`

- [ ] **Step 1: Update `.env.example`**

Append to `go/plugins/pronunciation-mcp/.env.example`:

```text

# English learning API clients. These point at an OpenAI-compatible local vLLM-MLX server.
LEARNING_CHAT_BASE_URL=http://127.0.0.1:8000
LEARNING_CHAT_MODEL=local-chat-model
LEARNING_TTS_BASE_URL=http://127.0.0.1:8000
LEARNING_TTS_MODEL=local-tts-model
LEARNING_HTTP_TIMEOUT_SECONDS=60
LEARNING_CORS_ORIGINS=http://127.0.0.1:5173
PRONUNCIATION_PROVIDER=forced_alignment
```

- [ ] **Step 2: Update README endpoint table**

In `go/plugins/pronunciation-mcp/README.md`, add these rows to the local API endpoint table:

```markdown
| `POST` | `/v1/learning/writing/check` | Stateless writing relevancy and grammar scoring. |
| `POST` | `/v1/learning/speaking/check` | Speaking prompt scoring using STT, pronunciation metrics, and chat feedback. |
| `POST` | `/v1/learning/pronunciation/check` | Target-text pronunciation scoring with word and phoneme breakdown. |
| `POST` | `/v1/learning/pronunciation/speech` | Reference English speaker audio from local OpenAI-compatible TTS. |
```

- [ ] **Step 3: Add curl examples**

Append this section to `go/plugins/pronunciation-mcp/README.md`:

```markdown
## English learning API examples

Writing check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/writing/check \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Describe your favorite food.","answer":"My favorite food is pizza because it is delicious.","level":"A2"}'
```

Speaking check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/speaking/check \
  -F 'prompt=What food do you like?' \
  -F 'level=A2' \
  -F 'audio=@recordings/practice.wav;type=audio/wav'
```

Pronunciation check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/pronunciation/check \
  -F 'target_text=Do you like cookies?' \
  -F 'audio=@recordings/practice.wav;type=audio/wav'
```

Reference speech:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/pronunciation/speech \
  -H 'Content-Type: application/json' \
  -d '{"text":"Do you like cookies?","voice":"default"}' \
  --output reference.wav
```
```

- [ ] **Step 4: Run backend tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/.env.example go/plugins/pronunciation-mcp/README.md
git -C /Users/dev/autobytaste/taste-code commit -m "docs: document english learning api"
```

---

### Task 6: Minimal Vite/React learning API test UI

**Files:**
- Create: `go/plugins/pronunciation-mcp/ui/package.json`
- Create: `go/plugins/pronunciation-mcp/ui/index.html`
- Create: `go/plugins/pronunciation-mcp/ui/tsconfig.json`
- Create: `go/plugins/pronunciation-mcp/ui/vite.config.ts`
- Create: `go/plugins/pronunciation-mcp/ui/src/main.tsx`
- Create: `go/plugins/pronunciation-mcp/ui/src/App.tsx`
- Create: `go/plugins/pronunciation-mcp/ui/src/api.ts`
- Create: `go/plugins/pronunciation-mcp/ui/src/styles.css`

- [ ] **Step 1: Create package and Vite config**

Create `go/plugins/pronunciation-mcp/ui/package.json`:

```json
{
  "scripts": {
    "dev": "vite --host 127.0.0.1",
    "build": "tsc && vite build",
    "preview": "vite preview --host 127.0.0.1"
  },
  "dependencies": {
    "@vitejs/plugin-react": "latest",
    "vite": "latest",
    "typescript": "latest",
    "react": "latest",
    "react-dom": "latest"
  },
  "devDependencies": {}
}
```

Create `go/plugins/pronunciation-mcp/ui/index.html`:

```html
<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>English Learning API Test UI</title>
  </head>
  <body>
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```

Create `go/plugins/pronunciation-mcp/ui/tsconfig.json`:

```json
{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["DOM", "DOM.Iterable", "ES2020"],
    "allowJs": false,
    "skipLibCheck": true,
    "esModuleInterop": true,
    "allowSyntheticDefaultImports": true,
    "strict": true,
    "forceConsistentCasingInFileNames": true,
    "module": "ESNext",
    "moduleResolution": "Node",
    "resolveJsonModule": true,
    "isolatedModules": true,
    "noEmit": true,
    "jsx": "react-jsx"
  },
  "include": ["src"]
}
```

Create `go/plugins/pronunciation-mcp/ui/vite.config.ts`:

```ts
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
});
```

- [ ] **Step 2: Create API helper**

Create `go/plugins/pronunciation-mcp/ui/src/api.ts`:

```ts
export const API_BASE = import.meta.env.VITE_LEARNING_API_BASE ?? 'http://127.0.0.1:18765';

async function parseJsonResponse(response: Response) {
  const payload = await response.json();
  if (!response.ok) {
    throw new Error(payload?.error?.message ?? `Request failed with ${response.status}`);
  }
  return payload;
}

export async function checkWriting(prompt: string, answer: string, level: string) {
  const response = await fetch(`${API_BASE}/v1/learning/writing/check`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ prompt, answer, level: level || undefined }),
  });
  return parseJsonResponse(response);
}

export async function checkSpeaking(prompt: string, audio: Blob, level: string) {
  const form = new FormData();
  form.append('prompt', prompt);
  if (level) form.append('level', level);
  form.append('audio', audio, 'speaking.webm');
  const response = await fetch(`${API_BASE}/v1/learning/speaking/check`, { method: 'POST', body: form });
  return parseJsonResponse(response);
}

export async function checkPronunciation(targetText: string, audio: Blob, level: string) {
  const form = new FormData();
  form.append('target_text', targetText);
  if (level) form.append('level', level);
  form.append('audio', audio, 'pronunciation.webm');
  const response = await fetch(`${API_BASE}/v1/learning/pronunciation/check`, { method: 'POST', body: form });
  return parseJsonResponse(response);
}

export async function getReferenceSpeech(text: string) {
  const response = await fetch(`${API_BASE}/v1/learning/pronunciation/speech`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ text, voice: 'default' }),
  });
  if (!response.ok) {
    const payload = await response.json();
    throw new Error(payload?.error?.message ?? `Request failed with ${response.status}`);
  }
  return response.blob();
}
```

- [ ] **Step 3: Create React app**

Create `go/plugins/pronunciation-mcp/ui/src/main.tsx`:

```tsx
import React from 'react';
import ReactDOM from 'react-dom/client';
import { App } from './App';
import './styles.css';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
```

Create `go/plugins/pronunciation-mcp/ui/src/App.tsx` with three panels, recorder controls, local replay URLs, API calls, and JSON result rendering. Use this compact implementation:

```tsx
import { useRef, useState } from 'react';
import { API_BASE, checkPronunciation, checkSpeaking, checkWriting, getReferenceSpeech } from './api';

type Tab = 'writing' | 'speaking' | 'pronunciation';

function Result({ value }: { value: unknown }) {
  if (!value) return null;
  return <pre className="result">{JSON.stringify(value, null, 2)}</pre>;
}

export function App() {
  const [tab, setTab] = useState<Tab>('writing');
  const [prompt, setPrompt] = useState('Describe your favorite food.');
  const [answer, setAnswer] = useState('My favorite food is pizza because it is delicious.');
  const [targetText, setTargetText] = useState('Do you like cookies?');
  const [level, setLevel] = useState('A2');
  const [audioBlob, setAudioBlob] = useState<Blob | null>(null);
  const [audioUrl, setAudioUrl] = useState('');
  const [result, setResult] = useState<unknown>(null);
  const [error, setError] = useState('');
  const recorder = useRef<MediaRecorder | null>(null);
  const chunks = useRef<Blob[]>([]);

  async function run(action: () => Promise<unknown>) {
    setError('');
    try {
      setResult(await action());
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  }

  async function startRecording() {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    chunks.current = [];
    const mediaRecorder = new MediaRecorder(stream);
    mediaRecorder.ondataavailable = (event) => chunks.current.push(event.data);
    mediaRecorder.onstop = () => {
      const blob = new Blob(chunks.current, { type: 'audio/webm' });
      setAudioBlob(blob);
      setAudioUrl(URL.createObjectURL(blob));
      stream.getTracks().forEach((track) => track.stop());
    };
    recorder.current = mediaRecorder;
    mediaRecorder.start();
  }

  function stopRecording() {
    recorder.current?.stop();
    recorder.current = null;
  }

  return (
    <main>
      <h1>English Learning API Test UI</h1>
      <p>API base: <code>{API_BASE}</code></p>
      <nav>
        <button onClick={() => setTab('writing')}>Writing</button>
        <button onClick={() => setTab('speaking')}>Speaking</button>
        <button onClick={() => setTab('pronunciation')}>Pronunciation</button>
      </nav>
      <label>Level <input value={level} onChange={(event) => setLevel(event.target.value)} /></label>
      {tab === 'writing' && (
        <section>
          <h2>Writing</h2>
          <label>Prompt <textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} /></label>
          <label>Answer <textarea value={answer} onChange={(event) => setAnswer(event.target.value)} /></label>
          <button onClick={() => run(() => checkWriting(prompt, answer, level))}>Check Writing</button>
        </section>
      )}
      {tab === 'speaking' && (
        <section>
          <h2>Speaking</h2>
          <label>Prompt <textarea value={prompt} onChange={(event) => setPrompt(event.target.value)} /></label>
          <button onClick={startRecording}>Record</button>
          <button onClick={stopRecording}>Stop</button>
          {audioUrl && <audio controls src={audioUrl} />}
          <button disabled={!audioBlob} onClick={() => audioBlob && run(() => checkSpeaking(prompt, audioBlob, level))}>Check Speaking</button>
        </section>
      )}
      {tab === 'pronunciation' && (
        <section>
          <h2>Pronunciation</h2>
          <label>Target text <textarea value={targetText} onChange={(event) => setTargetText(event.target.value)} /></label>
          <button onClick={() => run(async () => {
            const blob = await getReferenceSpeech(targetText);
            const url = URL.createObjectURL(blob);
            new Audio(url).play();
            return { reference_audio_playing: true };
          })}>Listen English Speaker</button>
          <button onClick={startRecording}>Record</button>
          <button onClick={stopRecording}>Stop</button>
          {audioUrl && <audio controls src={audioUrl} />}
          <button disabled={!audioBlob} onClick={() => audioBlob && run(() => checkPronunciation(targetText, audioBlob, level))}>Repeat / Check Pronunciation</button>
        </section>
      )}
      {error && <p className="error">{error}</p>}
      <Result value={result} />
    </main>
  );
}
```

- [ ] **Step 4: Create styles**

Create `go/plugins/pronunciation-mcp/ui/src/styles.css`:

```css
body { margin: 0; font-family: system-ui, sans-serif; background: #f7f7f2; color: #17201a; }
main { max-width: 920px; margin: 0 auto; padding: 32px; }
nav { display: flex; gap: 8px; margin: 16px 0; }
section { display: grid; gap: 12px; padding: 16px; background: white; border-radius: 12px; border: 1px solid #ddd; }
label { display: grid; gap: 6px; font-weight: 600; }
input, textarea { font: inherit; padding: 10px; border: 1px solid #bbb; border-radius: 8px; }
textarea { min-height: 90px; }
button { width: fit-content; border: 0; border-radius: 8px; padding: 10px 14px; background: #254d32; color: white; cursor: pointer; }
button:disabled { background: #999; cursor: not-allowed; }
audio { display: block; width: 100%; }
.result { overflow: auto; padding: 16px; background: #111; color: #d7ffd7; border-radius: 12px; }
.error { padding: 12px; background: #ffe3e3; color: #8a1111; border-radius: 8px; }
```

- [ ] **Step 5: Build UI**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/ui
npm install
npm run build
```

Expected: TypeScript and Vite build complete successfully.

- [ ] **Step 6: Document UI commands in README**

Append to `go/plugins/pronunciation-mcp/README.md`:

```markdown
## English learning test UI

The optional test UI lives in `go/plugins/pronunciation-mcp/ui`.

```bash
cd go/plugins/pronunciation-mcp/ui
npm install
VITE_LEARNING_API_BASE=http://127.0.0.1:18765 npm run dev
```

Open the Vite URL in a browser. The UI is for local API validation only and does not store login, attempts, or recordings.
```

- [ ] **Step 7: Commit**

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp/ui go/plugins/pronunciation-mcp/README.md
git -C /Users/dev/autobytaste/taste-code commit -m "feat: add english learning api test ui"
```

---

### Task 7: Final verification and compatibility pass

**Files:**
- Modify only files required by failing verification results.

- [ ] **Step 1: Run all pronunciation plugin Python tests**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python
PYTHONPATH=/Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/python pytest tests -v
```

Expected: PASS.

- [ ] **Step 2: Run Go plugin tests**

```bash
git -C /Users/dev/autobytaste/taste-code status --short
go test /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp
```

Expected: PASS.

- [ ] **Step 3: Build UI**

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp/ui
npm run build
```

Expected: PASS.

- [ ] **Step 4: Manual smoke test the API with mocked/local services**

Start the API:

```bash
cd /Users/dev/autobytaste/taste-code/go/plugins/pronunciation-mcp
./scripts/run_local_api.sh
```

In another terminal, verify health:

```bash
curl http://127.0.0.1:18765/health
```

Expected: JSON with `"ok": true`.

Call writing check when a local chat endpoint is running:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/writing/check \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Describe your favorite food.","answer":"My favorite food is pizza because it is delicious.","level":"A2"}'
```

Expected: JSON with `kind: writing`, `scores.relevancy`, `scores.grammar`, and English feedback. If local chat is not running, expected JSON error code is `chat_unavailable`.

- [ ] **Step 5: Inspect git diff**

```bash
git -C /Users/dev/autobytaste/taste-code diff --stat
git -C /Users/dev/autobytaste/taste-code diff -- go/plugins/pronunciation-mcp
```

Expected: only intended pronunciation plugin backend, UI, docs, and test files changed.

- [ ] **Step 6: Commit verification fixes if any**

If Step 1–5 required fixes, commit them:

```bash
git -C /Users/dev/autobytaste/taste-code add go/plugins/pronunciation-mcp
git -C /Users/dev/autobytaste/taste-code commit -m "fix: stabilize english learning api"
```

If no fixes were required, do not create an empty commit.

---

## Self-review checklist

- Spec coverage: Tasks 1–4 implement backend models, errors, clients, pronunciation provider, and all four learning endpoints. Task 5 documents config and curl usage. Task 6 implements the separate Vite/React UI. Task 7 verifies backend compatibility and UI build.
- Compatibility: Existing `/transcribe`, `/v1/audio/transcriptions`, `/assess`, `/assess-transcript`, and `/test-data` remain in `app.py`; Task 4 and Task 7 explicitly run existing tests.
- Statelessness: No task adds persistence; recordings are browser-held in Task 6 and request-scoped in backend routes.
- Score contract: All score models clamp to 0–100; response models use the field names from the design spec.
- English-only feedback: Prompt text in Task 2 requires English-only feedback; UI and errors are plain English.
- Pronunciation provider note: The provider interface is stable and returns required word/phoneme structure from audio input. Route tests use a deterministic fake provider; production code must surface `pronunciation_provider_unavailable` or `phoneme_scoring_failed` instead of silently falling back to transcript-only scoring.
