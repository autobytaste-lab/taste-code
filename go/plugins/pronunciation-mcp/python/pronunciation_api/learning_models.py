from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, ConfigDict, Field, ValidationInfo, field_validator, model_validator


def clamp_score(value: float | int) -> int:
    return max(0, min(100, int(round(float(value)))))


def _clean_text(value: str | None) -> str:
    return (value or "").strip()


class StrictModel(BaseModel):
    model_config = ConfigDict(extra="forbid")


class ScoreModel(StrictModel):
    @field_validator("*", mode="before")
    @classmethod
    def _clamp_numeric_scores(cls, value: object, info: ValidationInfo) -> object:
        if isinstance(value, bool):
            return value
        score_fields = {
            "score",
            "pronunciation",
            "pronunciation_score",
            "accuracy",
            "transcript_score",
            "word_accuracy",
            "word_accuracy_score",
            "fluency",
            "fluency_score",
            "completeness",
            "completeness_score",
            "relevancy",
            "relevancy_score",
            "grammar",
            "grammar_score",
            "acoustic_score",
            "phoneme_accuracy",
        }
        if info.field_name in score_fields and isinstance(value, (int, float)):
            return clamp_score(value)
        return value


class PhonemeScore(ScoreModel):
    phoneme: str = Field(min_length=1)
    score: int = Field(ge=0, le=100)
    start_time: float | None = Field(default=None, ge=0)
    end_time: float | None = Field(default=None, ge=0)
    duration: float | None = Field(default=None, ge=0)
    frame_start: int | None = Field(default=None, ge=0)
    frame_end: int | None = Field(default=None, ge=0)
    frame_count: int | None = Field(default=None, ge=0)
    gop: float | None = None
    ctc_posterior: float | None = Field(default=None, ge=0, le=1)
    acoustic_score: int | None = Field(default=None, ge=0, le=100)
    alignment_source: str | None = None
    scoring_source: str | None = None
    ipa: str | None = None
    category: Literal["vowel", "consonant", "other"] = "other"
    correct: bool = False
    correctness: Literal["correct", "needs_practice", "missing"] = "needs_practice"
    word: str | None = None
    word_index: int | None = Field(default=None, ge=0)
    heard_as: str | None = None
    mouth_tip: str | None = None
    fix_guide: str | None = None

    @model_validator(mode="after")
    def _derive_duration(self) -> "PhonemeScore":
        if self.duration is None and self.start_time is not None and self.end_time is not None:
            self.duration = max(0.0, round(self.end_time - self.start_time, 3))
        return self

    @field_validator("phoneme", "ipa", "word", "heard_as", "mouth_tip", "fix_guide", "alignment_source", "scoring_source", mode="before")
    @classmethod
    def _strip_phoneme_text(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class WordScore(ScoreModel):
    word: str = Field(min_length=1)
    score: int = Field(ge=0, le=100)
    start_time: float | None = Field(default=None, ge=0)
    end_time: float | None = Field(default=None, ge=0)
    duration: float | None = Field(default=None, ge=0)
    acoustic_score: int | None = Field(default=None, ge=0, le=100)
    gop: float | None = None
    ctc_posterior: float | None = Field(default=None, ge=0, le=1)
    alignment_source: str | None = None
    scoring_source: str | None = None
    ipa: str | None = None
    expected_ipa: str | None = None
    heard_as: str | None = None
    issue: str | None = None
    practice_tip: str | None = None
    minimal_pair: str | None = None
    phonemes: list[PhonemeScore] = Field(default_factory=list)

    @model_validator(mode="after")
    def _derive_timing_and_aliases(self) -> "WordScore":
        if self.duration is None and self.start_time is not None and self.end_time is not None:
            self.duration = max(0.0, round(self.end_time - self.start_time, 3))
        if self.acoustic_score is None and self.phonemes:
            acoustic = [p.acoustic_score for p in self.phonemes if p.acoustic_score is not None]
            if acoustic:
                self.acoustic_score = clamp_score(sum(acoustic) / len(acoustic))
        if self.ctc_posterior is None and self.phonemes:
            posteriors = [p.ctc_posterior for p in self.phonemes if p.ctc_posterior is not None]
            if posteriors:
                self.ctc_posterior = round(sum(posteriors) / len(posteriors), 4)
        if self.gop is None and self.phonemes:
            gops = [p.gop for p in self.phonemes if p.gop is not None]
            if gops:
                self.gop = round(sum(gops) / len(gops), 3)
        return self

    @field_validator("word", "ipa", "expected_ipa", "heard_as", "issue", "practice_tip", "minimal_pair", "alignment_source", "scoring_source", mode="before")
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
    word_accuracy: int = Field(default=0, ge=0, le=100)
    fluency: int = Field(ge=0, le=100)
    completeness: int = Field(ge=0, le=100)
    pronunciation_score: int | None = Field(default=None, ge=0, le=100)
    word_accuracy_score: int | None = Field(default=None, ge=0, le=100)
    fluency_score: int | None = Field(default=None, ge=0, le=100)
    completeness_score: int | None = Field(default=None, ge=0, le=100)
    transcript_score: int | None = Field(default=None, ge=0, le=100)
    acoustic_score: int | None = Field(default=None, ge=0, le=100)
    phoneme_accuracy: int | None = Field(default=None, ge=0, le=100)

    def model_dump(self, **kwargs: Any) -> dict[str, Any]:
        kwargs.setdefault("exclude_none", True)
        return super().model_dump(**kwargs)

    @model_validator(mode="after")
    def _populate_required_score_aliases(self) -> "SpeakingScores":
        if self.pronunciation_score is None:
            self.pronunciation_score = self.pronunciation
        if self.word_accuracy_score is None:
            self.word_accuracy_score = self.word_accuracy
        if self.fluency_score is None:
            self.fluency_score = self.fluency
        if self.completeness_score is None:
            self.completeness_score = self.completeness
        if self.transcript_score is None:
            self.transcript_score = self.accuracy
        return self


class PronunciationScores(ScoreModel):
    pronunciation: int = Field(ge=0, le=100)
    accuracy: int = Field(ge=0, le=100)
    word_accuracy: int = Field(default=0, ge=0, le=100)
    fluency: int = Field(ge=0, le=100)
    completeness: int = Field(ge=0, le=100)
    pronunciation_score: int | None = Field(default=None, ge=0, le=100)
    word_accuracy_score: int | None = Field(default=None, ge=0, le=100)
    fluency_score: int | None = Field(default=None, ge=0, le=100)
    completeness_score: int | None = Field(default=None, ge=0, le=100)
    transcript_score: int | None = Field(default=None, ge=0, le=100)
    acoustic_score: int | None = Field(default=None, ge=0, le=100)
    phoneme_accuracy: int | None = Field(default=None, ge=0, le=100)

    def model_dump(self, **kwargs: Any) -> dict[str, Any]:
        kwargs.setdefault("exclude_none", True)
        return super().model_dump(**kwargs)

    @model_validator(mode="after")
    def _populate_required_score_aliases(self) -> "PronunciationScores":
        if self.pronunciation_score is None:
            self.pronunciation_score = self.pronunciation
        if self.word_accuracy_score is None:
            self.word_accuracy_score = self.word_accuracy
        if self.fluency_score is None:
            self.fluency_score = self.fluency
        if self.completeness_score is None:
            self.completeness_score = self.completeness
        if self.transcript_score is None:
            self.transcript_score = self.accuracy
        return self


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
    strengths: str | None = None
    things_to_improve: str | None = None
    model_answer: str | None = None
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


class AssessmentContext(StrictModel):
    question: str | None = None
    context_description: str | None = None
    expected_answer: str | None = None
    media_url: str | None = None
    rubric: Literal["xlms-short-answer-v1"] = "xlms-short-answer-v1"

    @field_validator("question", "context_description", "expected_answer", "media_url", mode="before")
    @classmethod
    def _strip_context_fields(cls, value: object) -> object:
        if value is None:
            return None
        cleaned = _clean_text(str(value))
        return cleaned or None


class WritingCheckRequest(StrictModel):
    prompt: str = Field(max_length=4000)
    answer: str = Field(max_length=8000)
    level: str | None = Field(default=None, max_length=32)
    context_description: str | None = Field(default=None, max_length=4000)
    expected_answer: str | None = Field(default=None, max_length=2000)
    media_url: str | None = Field(default=None, max_length=2000)

    @field_validator("prompt", "answer", "level", "context_description", "expected_answer", "media_url", mode="before")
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
    context: AssessmentContext | None = None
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
    frame_shift_ms: float | None = Field(default=None, ge=0)
    alignment_backend: str | None = None
    scoring_backend: str | None = None
    vowels: SoundGroupSummary = Field(default_factory=lambda: SoundGroupSummary(score=0))
    consonants: SoundGroupSummary = Field(default_factory=lambda: SoundGroupSummary(score=0))
    overall_guide: str | None = None

    @field_validator("overall_guide", "alignment_backend", "scoring_backend", mode="before")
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
    context: AssessmentContext | None = None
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
    context: AssessmentContext | None = None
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
