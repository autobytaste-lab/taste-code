from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator


def clamp_score(value: float | int) -> int:
    return max(0, min(100, int(round(float(value)))))


def _clean_text(value: str | None) -> str:
    return (value or "").strip()


class StrictModel(BaseModel):
    model_config = ConfigDict(extra="forbid")


class ScoreModel(StrictModel):
    @field_validator("*", mode="before")
    @classmethod
    def _clamp_numeric_scores(cls, value: object) -> object:
        if isinstance(value, bool):
            return value
        if isinstance(value, (int, float)):
            return clamp_score(value)
        return value


class PhonemeScore(ScoreModel):
    phoneme: str = Field(min_length=1)
    score: int = Field(ge=0, le=100)
    ipa: str | None = None
    category: Literal["vowel", "consonant", "other"] = "other"
    correct: bool = False
    correctness: Literal["correct", "needs_practice", "missing"] = "needs_practice"
    word: str | None = None
    word_index: int | None = Field(default=None, ge=0)
    heard_as: str | None = None
    mouth_tip: str | None = None
    fix_guide: str | None = None

    @field_validator("phoneme", "ipa", "word", "heard_as", "mouth_tip", "fix_guide", mode="before")
    @classmethod
    def _strip_phoneme_text(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class WordScore(ScoreModel):
    word: str = Field(min_length=1)
    score: int = Field(ge=0, le=100)
    ipa: str | None = None
    expected_ipa: str | None = None
    heard_as: str | None = None
    issue: str | None = None
    practice_tip: str | None = None
    minimal_pair: str | None = None
    phonemes: list[PhonemeScore] = Field(default_factory=list)

    @field_validator("word", "ipa", "expected_ipa", "heard_as", "issue", "practice_tip", "minimal_pair", mode="before")
    @classmethod
    def _strip_word_text(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None

    @model_validator(mode="after")
    def _copy_ipa_alias(self) -> "WordScore":
        if self.expected_ipa is None and self.ipa is not None:
            self.expected_ipa = self.ipa
        if self.ipa is None and self.expected_ipa is not None:
            self.ipa = self.expected_ipa
        return self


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


class TeacherNotes(StrictModel):
    correctness: str | None = None
    detail: str | None = None
    guide: str | None = None
    voice_improvement: str | None = None

    @field_validator("*", mode="before")
    @classmethod
    def _normalize_optional_text(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class Feedback(StrictModel):
    relevancy: str | None = None
    grammar: str | None = None
    suggested_correction: str | None = None
    summary: str | None = None
    pronunciation: str | None = None
    next_practice: str | None = None
    teacher_notes: TeacherNotes | None = None

    @field_validator("*", mode="before")
    @classmethod
    def _normalize_optional_text(cls, value: object) -> object:
        if value is None or isinstance(value, (TeacherNotes, dict)):
            return value
        cleaned = _clean_text(str(value))
        return cleaned or None


class CheckMetadata(StrictModel):
    model: str | None = None
    provider: str | None = None
    feedback_language: Literal["en"] = "en"
    level: str | None = None
    audio_bytes: int | None = Field(default=None, ge=0)
    content_type: str | None = None
    phonetic_alphabet: Literal["IPA"] = "IPA"


class WritingCheckRequest(StrictModel):
    prompt: str = Field(max_length=4000)
    answer: str = Field(max_length=8000)
    level: str | None = Field(default=None, max_length=32)

    @field_validator("prompt", "answer", "level", mode="before")
    @classmethod
    def _strip_text_fields(cls, value: object) -> object:
        if value is None:
            return None
        return _clean_text(str(value))


class WritingCheckResponse(StrictModel):
    kind: Literal["writing"] = "writing"
    prompt: str
    answer: str
    scores: WritingScores
    feedback: Feedback
    metadata: CheckMetadata = Field(default_factory=CheckMetadata)


class SoundGroupSummary(ScoreModel):
    score: int = Field(ge=0, le=100)
    sounds: list[PhonemeScore] = Field(default_factory=list)
    guide: str | None = None

    @field_validator("guide", mode="before")
    @classmethod
    def _strip_guide(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class PronunciationBreakdown(StrictModel):
    words: list[WordScore] = Field(default_factory=list)
    sentence_phonemes: list[PhonemeScore] = Field(default_factory=list)
    vowels: SoundGroupSummary = Field(default_factory=lambda: SoundGroupSummary(score=0))
    consonants: SoundGroupSummary = Field(default_factory=lambda: SoundGroupSummary(score=0))
    overall_guide: str | None = None

    @field_validator("overall_guide", mode="before")
    @classmethod
    def _strip_overall_guide(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class RecordingMetadata(StrictModel):
    replay_available: bool = True
    content_type: str | None = None
    audio_bytes: int | None = Field(default=None, ge=0)


class SpeakingCheckResponse(StrictModel):
    kind: Literal["speaking"] = "speaking"
    prompt: str
    recognized_text: str
    scores: SpeakingScores
    feedback: Feedback
    pronunciation_breakdown: PronunciationBreakdown
    recording: RecordingMetadata = Field(default_factory=RecordingMetadata)
    metadata: CheckMetadata = Field(default_factory=CheckMetadata)


class PronunciationCheckResponse(StrictModel):
    kind: Literal["pronunciation"] = "pronunciation"
    target_text: str
    recognized_text: str
    scores: PronunciationScores
    words: list[WordScore] = Field(default_factory=list)
    pronunciation_breakdown: PronunciationBreakdown = Field(default_factory=PronunciationBreakdown)
    feedback: Feedback
    metadata: CheckMetadata = Field(default_factory=CheckMetadata)


class SpeechRequest(StrictModel):
    text: str = Field(min_length=1, max_length=1000)
    voice: str = Field(default="bm_george", max_length=64)

    @field_validator("text", "voice", mode="before")
    @classmethod
    def _strip_text_fields(cls, value: object) -> object:
        if value is None:
            return None
        return _clean_text(str(value))

    @model_validator(mode="after")
    def _default_voice(self) -> "SpeechRequest":
        if not self.voice:
            self.voice = "bm_george"
        return self
