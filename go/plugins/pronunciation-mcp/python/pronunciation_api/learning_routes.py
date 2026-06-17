from __future__ import annotations

import re

from fastapi import APIRouter, File, Form, Request, UploadFile
from fastapi.responses import JSONResponse, Response
from pydantic import ValidationError

from pronunciation_api.errors import LearningAPIError, error_payload
from pronunciation_api.learning_models import (
    AssessmentContext,
    CheckMetadata,
    Feedback,
    PronunciationBreakdown,
    PronunciationCheckResponse,
    RecordingMetadata,
    SpeakingCheckResponse,
    SpeakingScores,
    SpeechRequest,
    TeacherNotes,
    WritingCheckRequest,
    WritingCheckResponse,
    WritingScores,
)
from pronunciation_api.llm_client import LearningChatClient
from pronunciation_api.pronunciation_provider import get_pronunciation_provider
from pronunciation_api.scoring_prompts import pronunciation_feedback_messages, speaking_scoring_messages, writing_scoring_messages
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




def _normalize_teacher_notes(value: object) -> dict[str, str | None] | None:
    if value is None or isinstance(value, TeacherNotes):
        return value.model_dump(exclude_none=True) if isinstance(value, TeacherNotes) else None
    if isinstance(value, dict):
        return value
    text = str(value).strip()
    if not text:
        return None
    return {
        "correctness": text,
        "detail": text,
        "guide": "Use the corrected sentence and pronunciation feedback below to practice again.",
        "voice_improvement": "Record again slowly, listen to your replay, then repeat at natural speed with clear stress and final sounds.",
    }


def _normalize_feedback_payload(payload: object) -> dict[str, object]:
    if isinstance(payload, Feedback):
        data = payload.model_dump(exclude_none=True)
    elif isinstance(payload, dict):
        data = dict(payload)
    else:
        data = {"summary": str(payload).strip()}
    data["teacher_notes"] = _normalize_teacher_notes(data.get("teacher_notes"))
    return data




def _compact_pronunciation_result(scores, words, breakdown: PronunciationBreakdown | None) -> dict[str, object]:
    weak_words = sorted(words, key=lambda word: word.score)[:5]
    sentence_phonemes = list(getattr(breakdown, "sentence_phonemes", []) or []) if breakdown is not None else []
    word_phonemes = [phoneme for word in words for phoneme in getattr(word, "phonemes", [])]
    weak_phonemes = sorted(sentence_phonemes or word_phonemes, key=lambda phoneme: phoneme.score)[:10]
    return {
        "scores": scores.model_dump(),
        "weak_words": [word.model_dump() for word in weak_words],
        "weak_phonemes": [phoneme.model_dump() for phoneme in weak_phonemes],
        "vowels": breakdown.vowels.model_dump() if breakdown is not None else None,
        "consonants": breakdown.consonants.model_dump() if breakdown is not None else None,
        "overall_guide": breakdown.overall_guide if breakdown is not None else None,
    }


_WORD_RE = re.compile(r"[a-zA-Z']+")


def _normalized_word_sequence(text: str) -> list[str]:
    return [word.strip("'").lower() for word in _WORD_RE.findall(text or "") if word.strip("'")]


def _looks_like_exact_pronunciation_task(target_text: str) -> bool:
    words = _normalized_word_sequence(target_text)
    return 0 < len(words) <= 3


def _apply_exact_pronunciation_guardrail(provider_result, *, target_text: str, recognized_text: str):
    """Prevent high pronunciation scores when a learner says the wrong target word.

    This is intentionally conservative and applies only to short exact-repeat
    pronunciation tasks. It preserves open speaking behavior while fixing the
    requirement case where target "egg" and transcript "car" must score near 0.
    """
    if not _looks_like_exact_pronunciation_task(target_text):
        return provider_result
    target_words = _normalized_word_sequence(target_text)
    heard_words = _normalized_word_sequence(recognized_text)
    if not target_words:
        return provider_result
    exact_match = target_words == heard_words
    if exact_match:
        return provider_result
    target_set = set(target_words)
    heard_set = set(heard_words)
    has_target_overlap = bool(target_set & heard_set)
    if has_target_overlap:
        return provider_result

    from pronunciation_api.learning_models import PronunciationScores
    from pronunciation_api.pronunciation_provider import PronunciationAssessmentResult

    guarded_words = []
    heard_text = " ".join(heard_words) if heard_words else None
    for word in provider_result.words:
        dumped = word.model_dump()
        dumped["score"] = 0
        dumped["heard_as"] = heard_text
        dumped["issue"] = "The spoken word does not match the target word."
        dumped["practice_tip"] = f"Try again and say: {target_text}."
        for phoneme in dumped.get("phonemes", []) or []:
            phoneme["score"] = 0
            phoneme["correct"] = False
            phoneme["correctness"] = "missing"
            phoneme["heard_as"] = heard_text
            phoneme["fix_guide"] = f"Listen to the target word and repeat: {target_text}."
        guarded_words.append(type(word)(**dumped))
    if not guarded_words:
        guarded_words = provider_result.words

    transcript_score = provider_result.scores.transcript_score or provider_result.scores.accuracy
    guarded_scores = PronunciationScores(
        pronunciation=0,
        accuracy=0,
        word_accuracy=0,
        fluency=provider_result.scores.fluency,
        completeness=0,
        pronunciation_score=0,
        word_accuracy_score=0,
        fluency_score=provider_result.scores.fluency_score or provider_result.scores.fluency,
        completeness_score=0,
        transcript_score=transcript_score,
    )
    raw = dict(provider_result.raw)
    raw["guardrail"] = {
        "type": "wrong_exact_target_word",
        "target_words": target_words,
        "heard_words": heard_words,
        "message": "Exact pronunciation target not present in transcript; pronunciation, word accuracy, and completeness were capped at 0.",
    }
    breakdown = provider_result.breakdown.model_copy(update={"words": guarded_words})
    return PronunciationAssessmentResult(
        recognized_text=provider_result.recognized_text,
        scores=guarded_scores,
        words=guarded_words,
        breakdown=breakdown,
        raw=raw,
    )


_BE_FORMS = {"am", "is", "are", "was", "were", "be", "been", "being"}
_COMMON_VERBS = {
    "go": "went",
    "eat": "ate",
    "drink": "drank",
    "do": "did",
    "make": "made",
    "take": "took",
    "see": "saw",
    "come": "came",
    "get": "got",
    "have": "had",
    "like": "liked",
    "play": "played",
    "watch": "watched",
    "visit": "visited",
    "study": "studied",
}
_PUNCT_RE = re.compile(r"([.!?])")


def _words_for_scoring(text: str) -> list[str]:
    return [word.lower().strip("'") for word in _WORD_RE.findall(text)]


def _overlap_score(prompt: str, answer: str) -> int:
    prompt_words = {word for word in _words_for_scoring(prompt) if len(word) > 2}
    answer_words = {word for word in _words_for_scoring(answer) if len(word) > 2}
    if not answer_words:
        return 20
    if not prompt_words:
        return min(95, 55 + len(answer_words) * 4)
    overlap = len(prompt_words & answer_words) / max(1, min(len(prompt_words), len(answer_words)))
    length_bonus = min(25, len(answer_words) * 2)
    return max(35, min(95, round(55 + overlap * 25 + length_bonus)))


def _grammar_issues(text: str) -> list[str]:
    words = _words_for_scoring(text)
    issues: list[str] = []
    lowered = text.lower()
    if len(words) < 3:
        issues.append("Write or say a complete sentence with a subject, verb, and detail.")
    if words and words[0] == "i" and not text.lstrip().startswith("I"):
        issues.append("Capitalize 'I'.")
    if text.strip() and not _PUNCT_RE.search(text.strip()[-1:]):
        issues.append("Add ending punctuation.")
    for idx, word in enumerate(words[:-1]):
        nxt = words[idx + 1]
        if word in {"he", "she", "it"} and nxt not in _BE_FORMS and not nxt.endswith("s") and nxt not in {"did", "had", "was"}:
            issues.append(f"After '{word}', check the verb form.")
            break
    if " yesterday" in f" {lowered}" or " last " in f" {lowered} ":
        for verb, past in _COMMON_VERBS.items():
            if re.search(rf"\b{re.escape(verb)}\b", lowered) and not re.search(rf"\b{re.escape(past)}\b", lowered):
                issues.append(f"For past time, consider '{past}' instead of '{verb}'.")
                break
    if re.search(r"\bit\s+(delicious|good|bad|nice|fun|interesting)\b", lowered):
        issues.append("Use 'it is' before an adjective.")
    return issues[:3]


def _grammar_score(text: str) -> int:
    words = _words_for_scoring(text)
    issues = _grammar_issues(text)
    base = 88 if len(words) >= 5 else 72
    score = base - len(issues) * 12
    if len(words) >= 10:
        score += 5
    return max(35, min(95, score))


def _simple_correction(text: str) -> str:
    corrected = text.strip()
    if not corrected:
        return corrected
    corrected = re.sub(r"\bi\b", "I", corrected)
    corrected = re.sub(r"\b[Ii]t\s+(delicious|good|bad|nice|fun|interesting)\b", r"It is \1", corrected, flags=re.IGNORECASE)
    for verb, past in _COMMON_VERBS.items():
        corrected = re.sub(rf"\b{re.escape(verb)}\b(?=.*\b(yesterday|last)\b)", past, corrected, count=1, flags=re.IGNORECASE)
    if corrected and corrected[-1] not in ".!?":
        corrected += "."
    corrected = corrected[0].upper() + corrected[1:] if corrected else corrected
    return corrected


def _fallback_writing_result(prompt: str, answer: str, level: str | None, expected_answer: str | None = None) -> tuple[WritingScores, Feedback]:
    relevancy_source = expected_answer or prompt
    relevancy = _overlap_score(relevancy_source, answer)
    grammar = _grammar_score(answer)
    issues = _grammar_issues(answer)
    correction = _simple_correction(answer)
    issue_text = " ".join(issues) if issues else "Your sentence is understandable; add more detail to make it stronger."
    return WritingScores(relevancy=relevancy, grammar=grammar), Feedback(
        relevancy=f"Your answer is {'mostly on topic' if relevancy >= 70 else 'partly related to the prompt'}. Add one specific detail from the question if you can.",
        grammar=issue_text,
        suggested_correction=correction,
        summary="Checked with built-in feedback because the local chat model is offline.",
        strengths="Good try! Your answer has some clear English words.",
        things_to_improve=issue_text,
        model_answer=expected_answer or correction,
        next_practice="Write one more sentence using the corrected version, then read it aloud slowly.",
        teacher_notes=TeacherNotes(
            correctness=f"Relevancy is {relevancy}/100 and grammar is {grammar}/100. This is a local fallback score for level {level or 'unspecified'}.",
            detail=issue_text,
            guide="Compare your answer with the suggested correction. Keep the same idea, but improve verb tense, missing 'be' verbs, capitalization, and punctuation.",
            voice_improvement="Read the corrected sentence aloud in chunks. Pause at punctuation and stress the main content words.",
        ),
    )


def _fallback_speaking_text_result(prompt: str, recognized_text: str, metrics: dict[str, int], expected_answer: str | None = None) -> tuple[WritingScores, Feedback]:
    scores, feedback = _fallback_writing_result(prompt, recognized_text or "", None, expected_answer)
    if not recognized_text:
        scores = WritingScores(relevancy=20, grammar=20)
        feedback = Feedback(
            relevancy="No clear speech was recognized, so relevance could not be checked.",
            grammar="Record again with a quieter background and speak one complete sentence.",
            suggested_correction="",
            summary="No clear transcript was detected.",
            next_practice="Move closer to the microphone, listen to the example, and record again.",
            teacher_notes=TeacherNotes(
                correctness="No clear transcript was detected. Pronunciation metrics may be unreliable.",
                detail="The speech-to-text result was empty.",
                guide="Ask the learner to record one short complete sentence, slowly and clearly.",
                voice_improvement="Speak closer to the microphone and reduce background noise.",
            ),
        )
    else:
        feedback.summary = "Speaking text checked with built-in feedback because the local chat model is offline. Pronunciation scoring is still included."
        feedback.pronunciation = f"Pronunciation score is {metrics.get('pronunciation', 0)}/100. Use the detailed word and sound feedback below."
    return scores, feedback


def _score_writing_with_fallback(chat_client: LearningChatClient, *, prompt: str, answer: str, level: str | None, context_description: str | None = None, expected_answer: str | None = None, media_url: str | None = None) -> tuple[WritingScores, Feedback, str]:
    try:
        scored = chat_client.score(writing_scoring_messages(prompt=prompt, answer=answer, level=level, context_description=context_description, expected_answer=expected_answer, media_url=media_url))
        return WritingScores(**scored["scores"]), Feedback(**_normalize_feedback_payload(scored["feedback"])), getattr(chat_client, "model", "unknown")
    except LearningAPIError as exc:
        if exc.code != "chat_unavailable":
            raise
        scores, feedback = _fallback_writing_result(prompt, answer, level, expected_answer)
        return scores, feedback, "built-in-fallback"


def _score_speaking_text_with_fallback(chat_client: LearningChatClient, *, prompt: str, recognized_text: str, metrics: dict[str, int], level: str | None, context_description: str | None = None, expected_answer: str | None = None, media_url: str | None = None) -> tuple[WritingScores, Feedback, str]:
    try:
        scored = chat_client.score(speaking_scoring_messages(prompt=prompt, recognized_text=recognized_text, pronunciation_metrics=metrics, level=level, context_description=context_description, expected_answer=expected_answer, media_url=media_url))
        return WritingScores(**scored["scores"]), Feedback(**_normalize_feedback_payload(scored["feedback"])), getattr(chat_client, "model", "unknown")
    except LearningAPIError as exc:
        if exc.code != "chat_unavailable":
            raise
        scores, feedback = _fallback_speaking_text_result(prompt, recognized_text, metrics, expected_answer)
        return scores, feedback, "built-in-fallback"


def _fallback_pronunciation_feedback(scores, words, breakdown: PronunciationBreakdown | None) -> Feedback:
    return Feedback(
        summary="Pronunciation checked with IPA-aware word practice. Focus first on the lowest-scoring words and sounds below.",
        pronunciation="Use the IPA line, sound tips, and minimal pairs to practice mouth position, tongue/lip placement, and vowel length.",
        next_practice=(breakdown.overall_guide if breakdown is not None and breakdown.overall_guide else "Listen once, repeat slowly, then record again at natural speed."),
        teacher_notes=_teacher_notes_for_pronunciation(scores, words, breakdown),
    )


def _pronunciation_feedback_from_llm(
    *,
    chat_client: LearningChatClient,
    target_text: str,
    recognized_text: str,
    scores,
    words,
    breakdown: PronunciationBreakdown | None,
    level: str | None,
) -> Feedback:
    fallback = _fallback_pronunciation_feedback(scores, words, breakdown)
    result_payload = _compact_pronunciation_result(scores, words, breakdown)
    try:
        scored = chat_client.score(
            pronunciation_feedback_messages(
                target_text=target_text,
                recognized_text=recognized_text,
                pronunciation_result=result_payload,
                level=level,
            )
        )
        llm_feedback = Feedback(**_normalize_feedback_payload(scored.get("feedback", {})))
        merged = fallback.model_dump()
        merged.update(llm_feedback.model_dump(exclude_none=True))
        if llm_feedback.teacher_notes is None:
            merged["teacher_notes"] = fallback.teacher_notes.model_dump() if fallback.teacher_notes else None
        return Feedback(**merged)
    except (LearningAPIError, ValidationError, TypeError, ValueError):
        return fallback


def _teacher_notes_for_pronunciation(scores, words, breakdown: PronunciationBreakdown | None = None) -> TeacherNotes:
    lowest_words = sorted(words, key=lambda word: word.score)[:3]
    weak_word_names = ", ".join(word.word for word in lowest_words) or "the target sentence"
    strongest = [word.word for word in words if word.score >= 85]
    strong_text = ", ".join(strongest[:3]) if strongest else "some sounds were understandable"
    detail_items = []
    for word in lowest_words:
        ipa = f" /{word.expected_ipa or word.ipa}/" if word.expected_ipa or word.ipa else ""
        heard = f"; heard as '{word.heard_as}'" if word.heard_as and word.heard_as != word.word else ""
        issue = f"; focus: {word.issue}" if word.issue else ""
        detail_items.append(f"{word.word}{ipa}: {word.score}/100{heard}{issue}")
    detail = " | ".join(detail_items) if detail_items else "All target words were recognized clearly. Keep pronunciation natural and steady."
    first_tip = next((word.practice_tip for word in lowest_words if word.practice_tip), None)
    guide = (
        f"Practice {weak_word_names} first. Say each word slowly, read the IPA, then speak the full sentence in one smooth breath. "
        f"Use this mouth guide: {first_tip or 'open your mouth clearly, keep the vowel steady, and finish the final consonant.'}"
    )
    sound_detail = ""
    sound_guide = ""
    if breakdown is not None:
        sound_detail = f" | Vowels: {breakdown.vowels.score}/100. Consonants: {breakdown.consonants.score}/100."
        sound_guide = f" {breakdown.overall_guide or ''}"
    return TeacherNotes(
        correctness=(
            f"Overall pronunciation correctness is {scores.pronunciation}/100. Accuracy is {scores.accuracy}/100, "
            f"fluency is {scores.fluency}/100, and completeness is {scores.completeness}/100. "
            f"Clear words: {strong_text}. Improve first: {weak_word_names}.{sound_detail}"
        ),
        detail=detail,
        guide=guide + sound_guide,
        voice_improvement=(
            "Improve your voice by recording again with slower speed, stronger stressed syllables, and clearer mouth movement. "
            "Listen to the native audio, shadow it word by word, then repeat at normal speed. If a word is below 70, repeat it 5 times before recording the whole sentence."
        ),
    )


@router.post("/writing/check")
def writing_check(req: WritingCheckRequest) -> JSONResponse:
    try:
        prompt = _require_text(req.prompt, "missing_prompt", "prompt is required")
        answer = _require_text(req.answer, "missing_answer", "answer is required")
        chat_client = get_chat_client()
        context = AssessmentContext(question=prompt, context_description=req.context_description, expected_answer=req.expected_answer, media_url=req.media_url)
        scores, feedback, model_name = _score_writing_with_fallback(chat_client, prompt=prompt, answer=answer, level=req.level, context_description=req.context_description, expected_answer=req.expected_answer, media_url=req.media_url)
        response = WritingCheckResponse(
            prompt=prompt,
            answer=answer,
            scores=scores,
            feedback=feedback,
            context=context,
            metadata=CheckMetadata(model=model_name, feedback_language="en", level=req.level),
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)
    except ValidationError as exc:
        return _json_error(LearningAPIError("invalid_model_json", "The local chat model returned an invalid scoring shape.", status_code=502, details={"error": str(exc)}))


@router.post("/speaking/check")
async def speaking_check(
    request: Request,
    prompt: str = Form(...),
    audio: UploadFile = File(...),
    level: str | None = Form(default=None),
    context_description: str | None = Form(default=None),
    expected_answer: str | None = Form(default=None),
    media_url: str | None = Form(default=None),
) -> JSONResponse:
    try:
        prompt_text = _require_text(prompt, "missing_prompt", "prompt is required")
        context = AssessmentContext(question=prompt_text, context_description=context_description, expected_answer=expected_answer, media_url=media_url)
        audio_bytes = await audio.read()
        if not audio_bytes:
            raise LearningAPIError("missing_audio", "audio is required", status_code=400)
        transcription = request.app.state.transcribe_bytes(audio_bytes, audio.content_type)
        recognized_text = str(transcription.get("text", "")).strip()

        # Silence guardrail: if ASR detected silence/no-speech, return early with
        # zero scores and no pronunciation.  Avoids hallucinated words from
        # background noise being fed to the pronunciation assessment provider.
        if transcription.get("silence_guardrail") or transcription.get("raw", {}).get("silence_guardrail"):
            zero_scores = SpeakingScores(relevancy=0, grammar=0)
            empty_response = SpeakingCheckResponse(
                prompt=prompt_text,
                recognized_text="",
                scores=zero_scores,
                feedback=Feedback(
                    summary="No speech detected. Please move closer to the microphone, reduce background noise, and try again.",
                    pronunciation="",
                    next_practice="Record again with clearer audio, then press Test.",
                    teacher_notes=TeacherNotes(
                        correctness="No transcript was produced; the audio energy was below the silence threshold.",
                        detail="The speech-to-text system detected silence or very faint background noise only.",
                        guide="Ask the learner to speak clearly and complete the full sentence without pausing.",
                        voice_improvement="Speak closer to the microphone. Reduce background noise and echo.",
                    ),
                ),
                pronunciation_breakdown=PronunciationBreakdown(
                    words=[], vowels=None, consonants=None,
                    alignment_backend=None, scoring_backend=None,
                ),
                context=context,
                recording=RecordingMetadata(replay_available=True, content_type=audio.content_type, audio_bytes=len(audio_bytes)),
                metadata=CheckMetadata(
                    model="silence-guardrail",
                    provider="silence-guardrail",
                    feedback_language="en", level=level,
                    audio_bytes=len(audio_bytes), content_type=audio.content_type,
                ),
            )
            return JSONResponse(empty_response.model_dump())

        provider = get_pronunciation_provider()
        provider_result = provider.assess(target_text=recognized_text or prompt_text, recognized_text=recognized_text, audio=audio_bytes, content_type=audio.content_type)
        metrics = provider_result.scores.model_dump()
        chat_client = get_chat_client()
        text_scores, text_feedback, model_name = _score_speaking_text_with_fallback(chat_client, prompt=prompt_text, recognized_text=recognized_text, metrics=metrics, level=level, context_description=context_description, expected_answer=expected_answer, media_url=media_url)
        pronunciation_feedback = _pronunciation_feedback_from_llm(
            chat_client=chat_client,
            target_text=recognized_text or prompt_text,
            recognized_text=recognized_text,
            scores=provider_result.scores,
            words=provider_result.words,
            breakdown=provider_result.breakdown,
            level=level,
        )
        feedback_payload = text_feedback.model_dump(exclude_none=True)
        feedback_payload.update(pronunciation_feedback.model_dump(exclude_none=True))
        response = SpeakingCheckResponse(
            prompt=prompt_text,
            recognized_text=recognized_text,
            scores=SpeakingScores(**text_scores.model_dump()),
            feedback=Feedback(**feedback_payload),
            pronunciation_breakdown=provider_result.breakdown,
            context=context,
            recording=RecordingMetadata(replay_available=True, content_type=audio.content_type, audio_bytes=len(audio_bytes)),
            metadata=CheckMetadata(
                model=model_name,
                provider=str(provider_result.raw.get("provider") or getattr(provider, "provider_name", "unknown")),
                feedback_language="en",
                level=level,
                audio_bytes=len(audio_bytes),
                content_type=audio.content_type,
            ),
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)
    except ValidationError as exc:
        return _json_error(LearningAPIError("invalid_model_json", "The local chat model returned an invalid scoring shape.", status_code=502, details={"error": str(exc)}))


@router.post("/pronunciation/check")
async def pronunciation_check(
    request: Request,
    target_text: str = Form(...),
    audio: UploadFile = File(...),
    level: str | None = Form(default=None),
    context_description: str | None = Form(default=None),
    media_url: str | None = Form(default=None),
) -> JSONResponse:
    try:
        target = _require_text(target_text, "missing_target_text", "target_text is required")
        context = AssessmentContext(question=target, context_description=context_description, expected_answer=target, media_url=media_url)
        audio_bytes = await audio.read()
        if not audio_bytes:
            raise LearningAPIError("missing_audio", "audio is required", status_code=400)
        transcription = request.app.state.transcribe_bytes(audio_bytes, audio.content_type)
        recognized_text = str(transcription.get("text", "")).strip()

        # Silence guardrail: if ASR detected silence/no-speech, return early with
        # zero scores and no pronunciation.  Avoids hallucinated words from
        # background noise being fed to the pronunciation assessment provider.
        if transcription.get("silence_guardrail") or transcription.get("raw", {}).get("silence_guardrail"):
            zero_scores = PronunciationScores(
                pronunciation=0, accuracy=0, word_accuracy=0,
                fluency=0, completeness=0,
                pronunciation_score=0, word_accuracy_score=0,
                fluency_score=0, completeness_score=0,
                transcript_score=0,
            )
            empty_response = PronunciationCheckResponse(
                target_text=target,
                recognized_text="",
                scores=zero_scores,
                words=[],
                pronunciation_breakdown=PronunciationBreakdown(
                    words=[], vowels=None, consonants=None,
                    alignment_backend=None, scoring_backend=None,
                ),
                context=context,
                feedback=Feedback(
                    summary="No speech detected. Please move closer to the microphone, reduce background noise, and try again.",
                    pronunciation="",
                    next_practice="Record again with clearer audio, then press Test.",
                    teacher_notes=TeacherNotes(
                        correctness="No transcript was produced; the audio energy was below the silence threshold.",
                        detail="The speech-to-text system detected silence or very faint background noise only.",
                        guide="Ask the learner to speak clearly and complete the full sentence without pausing.",
                        voice_improvement="Speak closer to the microphone. Reduce background noise and echo.",
                    ),
                ),
                metadata=CheckMetadata(
                    model="silence-guardrail",
                    provider="silence-guardrail",
                    feedback_language="en", level=level,
                    audio_bytes=len(audio_bytes), content_type=audio.content_type,
                ),
            )
            return JSONResponse(empty_response.model_dump())

        provider = get_pronunciation_provider()
        provider_result = provider.assess(target_text=target, recognized_text=recognized_text, audio=audio_bytes, content_type=audio.content_type)
        provider_result = _apply_exact_pronunciation_guardrail(provider_result, target_text=target, recognized_text=recognized_text)
        chat_client = get_chat_client()
        response = PronunciationCheckResponse(
            target_text=target,
            recognized_text=recognized_text,
            scores=provider_result.scores,
            words=provider_result.words,
            pronunciation_breakdown=provider_result.breakdown,
            context=context,
            feedback=_pronunciation_feedback_from_llm(
                chat_client=chat_client,
                target_text=target,
                recognized_text=recognized_text,
                scores=provider_result.scores,
                words=provider_result.words,
                breakdown=provider_result.breakdown,
                level=level,
            ),
            metadata=CheckMetadata(
                model=getattr(chat_client, "model", "unknown"),
                provider=str(provider_result.raw.get("provider") or getattr(provider, "provider_name", "unknown")),
                feedback_language="en",
                level=level,
                audio_bytes=len(audio_bytes),
                content_type=audio.content_type,
            ),
        )
        return JSONResponse(response.model_dump())
    except LearningAPIError as exc:
        return _json_error(exc)


@router.post("/pronunciation/speech", response_model=None)
def pronunciation_speech(req: SpeechRequest):
    try:
        text = _require_text(req.text, "missing_target_text", "text is required")
        audio_bytes, content_type = get_tts_client().synthesize(text=text, voice=req.voice)
        return Response(content=audio_bytes, media_type=content_type)
    except LearningAPIError as exc:
        return _json_error(exc)
