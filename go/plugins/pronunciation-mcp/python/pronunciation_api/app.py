from __future__ import annotations

import base64
import os
import shutil
import subprocess
import tempfile
import re
import traceback
from difflib import SequenceMatcher
from pathlib import Path
from typing import Any

import torch
from fastapi import FastAPI, File, HTTPException, Request, UploadFile
from fastapi.responses import JSONResponse
from fastapi.middleware.cors import CORSMiddleware
from pydantic import BaseModel
from transformers import AutoModelForCTC, AutoModelForSpeechSeq2Seq, AutoProcessor, pipeline

from pronunciation_api import learning_routes
from pronunciation_api.env_config import (
    DEFAULT_ALIGNMENT_MODEL_ID,
    DEFAULT_CORS_ORIGINS,
    DEFAULT_FALLBACK_ASR_MODEL_DIR,
    DEFAULT_FALLBACK_ASR_MODEL_ID,
    DEFAULT_LLM_MODEL_ID,
    DEFAULT_MAX_AUDIO_BYTES,
    DEFAULT_TTS_MODEL_ID,
    DEFAULT_TTS_VOCODER_MODEL_ID,
    DEFAULT_PRIMARY_ASR_MODEL_ID,
    DEFAULT_STT_FALLBACK,
    DEFAULT_STT_PROVIDER,
    DEFAULT_VLM_MODEL_ID,
    env_int,
    env_path,
    env_str,
)
from pronunciation_api.errors import LearningAPIError
from pronunciation_api.stt_client import LearningSTTClient
from pronunciation_api.pronunciation_provider import ctc_scorer_status

DEFAULT_MODEL_ID = DEFAULT_FALLBACK_ASR_MODEL_ID
DEFAULT_MODEL_DIR = DEFAULT_FALLBACK_ASR_MODEL_DIR
DEFAULT_ASR_MODEL_ID = DEFAULT_PRIMARY_ASR_MODEL_ID
MAX_AUDIO_BYTES = env_int("PRONUNCIATION_MAX_AUDIO_BYTES", DEFAULT_MAX_AUDIO_BYTES)

app = FastAPI(title="Pronunciation Local API", version="0.1.0")
cors_origins = [origin.strip() for origin in env_str("LEARNING_CORS_ORIGINS", DEFAULT_CORS_ORIGINS).split(",") if origin.strip()]
app.add_middleware(CORSMiddleware, allow_origins=cors_origins, allow_credentials=False, allow_methods=["*"], allow_headers=["*"])
_asr: Any | None = None
_model_source = ""
API_SOURCE_FILE = str(Path(__file__).resolve())
API_SOURCE_MTIME = Path(__file__).stat().st_mtime


class Base64AudioRequest(BaseModel):
    audio_base64: str
    content_type: str | None = None


class AssessmentRequest(Base64AudioRequest):
    expected_text: str
    language: str | None = None


class TranscriptAssessmentRequest(BaseModel):
    expected_text: str
    recognized_text: str
    language: str | None = None


PRAISE_BY_BAND = {
    "try_again": ["Try again!", "One more time!", "Keep going!"],
    "almost_there": ["Almost there!", "So close!", "You can do better!", "Keep it up!"],
    "excellent": ["Excellent!", "Natural!", "Brilliant!"],
}

# Requirement source: public LMS phase sheet row LMS.P3.1.2 “Chấm phát âm”.
# It asks for phoneme-level correctness, color highlighting, percentage score, and
# praise text split into 0-50 red, 51-80 yellow, and 81-100 green. These fixtures
# make that contract executable without requiring the heavy ASR model in tests.
PRONUNCIATION_API_TEST_DATA: list[dict[str, Any]] = [
    {
        "id": "LMS.P3.1.2-red-empty",
        "expected_text": "The sun is shining today",
        "recognized_text": "",
        "expected_score_range": [0, 50],
        "expected_band": "try_again",
        "expected_color": "red",
        "expected_messages": PRAISE_BY_BAND["try_again"],
    },
    {
        "id": "LMS.P3.1.2-red-wrong-sentence",
        "expected_text": "The sun is shining today",
        "recognized_text": "hello what are you talking about",
        "expected_score_range": [0, 50],
        "expected_band": "try_again",
        "expected_color": "red",
        "expected_messages": PRAISE_BY_BAND["try_again"],
    },
    {
        "id": "LMS.P3.1.2-yellow-partial",
        "expected_text": "The sun is shining today",
        "recognized_text": "the sun shining",
        "expected_score_range": [51, 80],
        "expected_band": "almost_there",
        "expected_color": "yellow",
        "expected_messages": PRAISE_BY_BAND["almost_there"],
    },
    {
        "id": "LMS.P3.1.2-green-exact",
        "expected_text": "The sun is shining today",
        "recognized_text": "the sun is shining today",
        "expected_score_range": [81, 100],
        "expected_band": "excellent",
        "expected_color": "green",
        "expected_messages": PRAISE_BY_BAND["excellent"],
    },
    {
        "id": "LMS.P3.1.2-green-minor-pronunciation",
        "expected_text": "Excellent natural brilliant",
        "recognized_text": "excellent naturally brilliant",
        "expected_score_range": [81, 100],
        "expected_band": "excellent",
        "expected_color": "green",
        "expected_messages": PRAISE_BY_BAND["excellent"],
    },
]

# Cloned from the uploaded workbook (2026).xlsx) for this request only.
# Source sheets: “Speaking. Speechace” and “Speaking. Language confidence”.
# These rows intentionally keep the real speaking audio metadata, expected prompt
# text, student transcript, provider score, and teacher comment so the local API
# has deterministic fixtures that mirror production speaking submissions without
# downloading the remote audio files during unit tests.
SPEAKING_AUDIO_CLONED_TEST_DATA: list[dict[str, Any]] = [
    {
        "id": "speaking-lc-7180-dd-pass",
        "source_sheet": "Speaking. Language confidence",
        "question_id": "7180",
        "input_id": "17302",
        "question_type": "speaking",
        "title": "Look and say aloud",
        "types_of_content": "Scripted",
        "api_type": "scripted",
        "image_content": "Dd",
        "input_text": "Dd",
        "expected_text": "Dd",
        "transcript": "D",
        "input_audio_url": "https://cdn-stg1.xlms.vn/homework-audio/1764590149-recording.wav",
        "content_type": "audio/wav",
        "teacher_score": 10,
        "teacher_comment": "Very good!",
        "provider_overall_score": 78,
        "provider_word_breakdown": "Dd\n d 95\n i 31\n d 9\n i 65",
        "expected_local_band": "almost_there",
        "expected_local_color": "yellow",
        "expected_local_score_range": [51, 80],
    },
    {
        "id": "speaking-lc-7180-dd-no-speech",
        "source_sheet": "Speaking. Language confidence",
        "question_id": "7180",
        "input_id": "17350",
        "question_type": "speaking",
        "title": "Look and say aloud",
        "types_of_content": "Scripted",
        "api_type": "scripted",
        "image_content": "Dd",
        "input_text": "Dd",
        "expected_text": "Dd",
        "transcript": "",
        "input_audio_url": "https://cdn-stg1.xlms.vn/homework-audio/1764592747-recording.wav",
        "content_type": "audio/wav",
        "teacher_score": 4,
        "teacher_comment": "Con luyện phát âm thêm âm E và từ EGG nhé",
        "provider_overall_score": 0,
        "provider_word_breakdown": "Dd\n d 0\n i 0\n d 0\n i 0",
        "expected_local_band": "try_again",
        "expected_local_color": "red",
        "expected_local_score_range": [0, 50],
    },
    {
        "id": "speaking-lc-7180-dd-off-target",
        "source_sheet": "Speaking. Language confidence",
        "question_id": "7180",
        "input_id": "17429",
        "question_type": "speaking",
        "title": "Look and say aloud",
        "types_of_content": "Scripted",
        "api_type": "scripted",
        "image_content": "Dd",
        "input_text": "Dd",
        "expected_text": "Dd",
        "transcript": "Good day. Good day.",
        "input_audio_url": "https://cdn-stg1.xlms.vn/homework-audio/1764594494-recording.wav",
        "content_type": "audio/wav",
        "teacher_score": 9,
        "teacher_comment": "Good job!",
        "provider_overall_score": 0,
        "provider_word_breakdown": "Dd\n d 0\n i 0\n d 0\n i 0",
        "expected_local_band": "try_again",
        "expected_local_color": "red",
        "expected_local_score_range": [0, 50],
    },
    {
        "id": "speaking-speechace-unscripted-cookies-webm",
        "source_sheet": "Speaking. Speechace",
        "question_id": "",
        "input_id": "",
        "question_type": "Speaking",
        "title": "Listen and say the answer",
        "types_of_content": "Unscripted",
        "api_type": "Task question",
        "audio_content": "Do you like cookies?",
        "input_text": "",
        "expected_text": "raise your hand",
        "transcript": "car car",
        "context": "Question: List a rule in the classroom. The answer contains \"raise your hand\"",
        "prompt_audio_url": "https://cdn-stg1.xlms.vn/public/LMS audio/audio/EOW 2/W12_L2_Ex2_Do you like cookies_.wav",
        "input_audio_url": "https://cdn-stg1.xlms.vn/homework-audio/1762781502-recording.webm",
        "content_type": "audio/webm",
        "teacher_score": 10,
        "teacher_comment": "Con nói rất tốt",
        "provider_pronunciation_score": 97,
        "provider_task_score": 1,
        "provider_fluency": 86,
        "provider_grammar": 44,
        "provider_coherence": 44,
        "provider_vocabulary": 44,
        "expected_local_band": "try_again",
        "expected_local_color": "red",
        "expected_local_score_range": [0, 50],
    },
]

_WORD_RE = re.compile(r"[\w']+", re.UNICODE)


def model_id() -> str:
    return env_str("PRONUNCIATION_MODEL_ID", DEFAULT_MODEL_ID)


def configured_model_id(env_name: str, default: str) -> str:
    return env_str(env_name, default)


def recommended_model_stack() -> dict[str, str]:
    return {
        "asr_model_id": configured_model_id("PRONUNCIATION_ASR_MODEL_ID", DEFAULT_ASR_MODEL_ID),
        "alignment_model_id": configured_model_id("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID),
        "pronunciation_model_id": configured_model_id("PRONUNCIATION_PRONUNCIATION_MODEL_ID", configured_model_id("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID)),
        "llm_model_id": configured_model_id("PRONUNCIATION_LLM_MODEL_ID", configured_model_id("LEARNING_CHAT_MODEL", DEFAULT_LLM_MODEL_ID)),
        "tts_model_id": configured_model_id("PRONUNCIATION_TTS_MODEL_ID", DEFAULT_TTS_MODEL_ID),
        "tts_vocoder_model_id": configured_model_id("PRONUNCIATION_TTS_VOCODER_MODEL_ID", DEFAULT_TTS_VOCODER_MODEL_ID),
        "vision_language_model_id": configured_model_id("PRONUNCIATION_VLM_MODEL_ID", DEFAULT_VLM_MODEL_ID),
    }


def model_dir() -> Path:
    return env_path("PRONUNCIATION_MODEL_DIR", DEFAULT_MODEL_DIR)


def hf_api_token() -> str | None:
    token = os.getenv("HF_API_TOKEN", "").strip() or os.getenv("HUGGING_FACE_HUB_TOKEN", "").strip()
    return token or None


def asr_model_id() -> str:
    return env_str("PRONUNCIATION_ASR_MODEL_ID", env_str("PRONUNCIATION_MODEL_ID", DEFAULT_ASR_MODEL_ID))


def asr_model_dir() -> Path:
    default_dir = Path(__file__).resolve().parents[2] / "models" / "whisper-large-v3-turbo"
    return env_path("PRONUNCIATION_ASR_MODEL_DIR", default_dir)


def resolve_asr_model_source() -> str:
    local_dir = asr_model_dir()
    if local_dir.exists() and any(local_dir.iterdir()):
        return str(local_dir)
    return asr_model_id()


def resolve_model_source() -> str:
    local_dir = model_dir()
    if local_dir.exists() and any(local_dir.iterdir()):
        return str(local_dir)
    return model_id()


def get_asr() -> Any:
    global _asr, _model_source
    if _asr is not None:
        return _asr
    provider = transcription_provider()
    source = resolve_asr_model_source() if provider in {"local_transformers_whisper", "transformers_whisper", "local_whisper", "whisper_local"} else resolve_model_source()
    device = 0 if torch.cuda.is_available() else -1
    token = hf_api_token()
    load_kwargs = {"token": token} if token else {}
    if provider in {"local_transformers_whisper", "transformers_whisper", "local_whisper", "whisper_local"}:
        processor = AutoProcessor.from_pretrained(source, **load_kwargs)
        model = AutoModelForSpeechSeq2Seq.from_pretrained(source, **load_kwargs)
        _asr = pipeline(
            "automatic-speech-recognition",
            model=model,
            tokenizer=processor.tokenizer,
            feature_extractor=processor.feature_extractor,
            device=device,
            generate_kwargs={"language": "en", "task": "transcribe"},
        )
    else:
        processor = AutoProcessor.from_pretrained(source, **load_kwargs)
        model = AutoModelForCTC.from_pretrained(source, **load_kwargs)
        _asr = pipeline("automatic-speech-recognition", model=model, tokenizer=processor.tokenizer, feature_extractor=processor.feature_extractor, device=device)
    _model_source = source
    return _asr


def _suffix_for_content_type(content_type: str | None) -> str:
    value = (content_type or "").split(";", 1)[0].strip().lower()
    mapping = {
        "audio/wav": ".wav",
        "audio/wave": ".wav",
        "audio/x-wav": ".wav",
        "audio/flac": ".flac",
        "audio/mpeg": ".mp3",
        "audio/mp3": ".mp3",
        "audio/mp4": ".m4a",
        "audio/m4a": ".m4a",
        "audio/x-m4a": ".m4a",
        "audio/aac": ".aac",
        "audio/ogg": ".ogg",
        "audio/opus": ".opus",
        "audio/webm": ".webm",
        "video/mp4": ".m4a",
        "video/webm": ".webm",
    }
    return mapping.get(value, ".audio")


def _looks_like_mp4_container(audio: bytes) -> bool:
    # MP4/M4A usually has an ftyp box near the start, after a 4-byte box size.
    return len(audio) >= 12 and audio[4:8] == b"ftyp"


def _looks_like_webm_container(audio: bytes) -> bool:
    # WebM is an EBML/Matroska container and starts with the EBML header.
    return audio.startswith(b"\x1a\x45\xdf\xa3")


def _looks_like_ogg_container(audio: bytes) -> bool:
    return audio.startswith(b"OggS")


def _needs_ffmpeg_conversion(audio: bytes, content_type: str | None, suffix: str) -> bool:
    normalized = (content_type or "").split(";", 1)[0].strip().lower()
    if suffix in {".m4a", ".aac", ".ogg", ".opus", ".webm"}:
        return True
    if normalized in {
        "audio/mp4",
        "audio/m4a",
        "audio/x-m4a",
        "audio/aac",
        "audio/ogg",
        "audio/opus",
        "audio/webm",
        "video/mp4",
        "video/webm",
    }:
        return True
    return _looks_like_mp4_container(audio) or _looks_like_webm_container(audio) or _looks_like_ogg_container(audio)


def _normalize_words(text: str) -> list[str]:
    return [match.group(0).lower() for match in _WORD_RE.finditer(text)]


_LETTER_PRONUNCIATION_ALIASES: dict[str, set[str]] = {
    # The bundled wav2vec2 pronunciation model emits phonetic/IPA-like text for
    # short letter prompts. LMS speaking rows often store the expected prompt as
    # orthographic text (for example "Dd"), so compare against likely spoken
    # forms as well as literal text. Keep this conservative: it is used only as
    # an additional similarity signal, not as transcription replacement.
    "a": {"a", "eɪ", "ei", "ay"},
    "b": {"b", "bi", "bee"},
    "c": {"c", "si", "see"},
    "d": {"d", "di", "dee", "dʒi", "dji", "ʤi"},
    "e": {"e", "i", "ee"},
    "f": {"f", "ef"},
    "g": {"g", "dʒi", "dji", "gee", "ʤi"},
    "h": {"h", "eɪtʃ", "eitʃ", "aitch", "heɪtʃ", "haitch"},
    "i": {"i", "aɪ", "ai", "eye"},
    "j": {"j", "dʒeɪ", "djei", "jay"},
    "k": {"k", "keɪ", "kei", "kay"},
    "l": {"l", "el"},
    "m": {"m", "em"},
    "n": {"n", "en"},
    "o": {"o", "oʊ", "ou", "oh"},
    "p": {"p", "pi", "pee"},
    "q": {"q", "kju", "kyu", "cue", "queue"},
    "r": {"r", "ɑr", "ar"},
    "s": {"s", "es"},
    "t": {"t", "ti", "tee"},
    "u": {"u", "ju", "yu", "you"},
    "v": {"v", "vi", "vee"},
    "w": {"w", "dʌbəlju", "doubleu", "doubleyou"},
    "x": {"x", "eks", "ex"},
    "y": {"y", "waɪ", "wai", "why"},
    "z": {"z", "zi", "zed", "zee"},
}

_IPA_ASCII_FOLD = str.maketrans({
    "ʒ": "j",
    "ʤ": "j",
    "ʃ": "s",
    "ʧ": "c",
    "ɡ": "g",
    "ɪ": "i",
    "ʊ": "u",
    "ʌ": "u",
    "ə": "e",
    "ɜ": "e",
    "ɑ": "a",
    "ɔ": "o",
    "ɒ": "o",
    "æ": "a",
    "ɛ": "e",
    "ɚ": "r",
    "ɝ": "r",
})


def _phoneme_proxy(word: str) -> list[str]:
    """Return a deterministic phoneme-like breakdown for UI highlighting/tests.

    The bundled ASR model returns text, not aligned phonemes. Until a true phoneme
    aligner is configured, this proxy groups vowels/digraphs/consonants into stable
    sound-like units so clients can highlight correct/incorrect segments.
    """
    lowered = re.sub(r"[^a-z']+", "", word.lower())
    if not lowered:
        return []
    units: list[str] = []
    i = 0
    digraphs = {"th", "sh", "ch", "ph", "wh", "ng", "ck", "ee", "oo", "ai", "ay", "ea", "oa", "ou", "oi", "oy"}
    while i < len(lowered):
        pair = lowered[i : i + 2]
        if pair in digraphs:
            units.append(pair)
            i += 2
        else:
            units.append(lowered[i])
            i += 1
    return units


def _fold_pronunciation_token(token: str) -> str:
    folded = token.lower()
    folded = folded.replace("dʒ", "dj").replace("tʃ", "ch").replace("iː", "i").replace("uː", "u")
    folded = folded.translate(_IPA_ASCII_FOLD)
    folded = folded.replace("ː", "").replace("ˈ", "").replace("ˌ", "")
    return re.sub(r"[^a-z]+", "", folded)


def _pronunciation_variants(word: str) -> set[str]:
    normalized = re.sub(r"[^a-z]+", "", word.lower())
    variants = {normalized} if normalized else set()
    if len(normalized) == 1:
        variants.update(_LETTER_PRONUNCIATION_ALIASES.get(normalized, set()))
    elif len(normalized) == 2 and normalized[0] == normalized[1]:
        # Workbook letter prompts may be written as "Dd" for display, but the
        # learner is asked to pronounce the letter name once. Treat doubled
        # same-letter text as the underlying letter prompt.
        variants.add(normalized[0])
        variants.update(_LETTER_PRONUNCIATION_ALIASES.get(normalized[0], set()))
    return {_fold_pronunciation_token(value) for value in variants if _fold_pronunciation_token(value)}


def _is_letter_prompt(word: str) -> bool:
    normalized = re.sub(r"[^a-z]+", "", word.lower())
    return len(normalized) == 1 or (len(normalized) == 2 and normalized[0] == normalized[1])


def _word_similarity(a: str, b: str) -> float:
    if not a and not b:
        return 1.0
    if not a or not b:
        return 0.0
    a_lower = a.lower()
    b_lower = b.lower()
    literal = SequenceMatcher(None, a_lower, b_lower).ratio()
    if a_lower == b_lower:
        return 1.0
    a_variants = _pronunciation_variants(a)
    b_variants = _pronunciation_variants(b)
    if a_variants and b_variants:
        is_letter_comparison = _is_letter_prompt(a) or _is_letter_prompt(b)
        if a_variants & b_variants:
            # A model output such as "dʒi" is valid phonetic evidence for the
            # workbook prompt "Dd", but it is not a literal word-level match.
            # Score it as a high partial so the LMS contract stays in the
            # 51-80/yellow "almost there" band instead of becoming perfect.
            phonetic = 0.78 if is_letter_comparison else 1.0
        elif is_letter_comparison:
            # Do not let long off-target phonetic strings (for example a model's
            # rendering of "good day") become partial matches merely because
            # they contain a /d/ sound. Letter prompts require an explicit alias
            # intersection such as d/dʒi/dee to count as pronunciation evidence.
            phonetic = 0.0
        else:
            phonetic = max(SequenceMatcher(None, av, bv).ratio() for av in a_variants for bv in b_variants)
        return max(literal, phonetic)
    return literal


def _score_band(score: int) -> tuple[str, str, list[str]]:
    if score <= 50:
        return "try_again", "red", PRAISE_BY_BAND["try_again"]
    if score <= 80:
        return "almost_there", "yellow", PRAISE_BY_BAND["almost_there"]
    return "excellent", "green", PRAISE_BY_BAND["excellent"]


def _ida_summary(word_details: list[dict[str, Any]], unexpected_words: list[str]) -> dict[str, Any]:
    details: list[dict[str, Any]] = []
    for word in unexpected_words:
        details.append({
            "type": "insertion",
            "label": "Insertion",
            "expected_word": "",
            "heard_word": word,
            "severity": "minor",
            "teaching_note": f"Extra word or sound '{word}' was heard but is not in the target sentence.",
        })
    for item in word_details:
        if item["status"] == "missing":
            details.append({
                "type": "deletion",
                "label": "Deletion",
                "expected_word": item["expected_word"],
                "heard_word": "",
                "expected_phonemes": item["expected_phonemes"],
                "severity": "major",
                "teaching_note": f"The target word '{item['expected_word']}' was not recognized; say it clearly and avoid dropping it.",
            })
        elif item["status"] == "partial":
            details.append({
                "type": "alteration",
                "label": "Alteration",
                "expected_word": item["expected_word"],
                "heard_word": item["heard_word"],
                "expected_phonemes": item["expected_phonemes"],
                "heard_phonemes": item["heard_phonemes"],
                "severity": "moderate",
                "similarity": item["similarity"],
                "teaching_note": f"'{item['expected_word']}' was heard as '{item['heard_word']}'; compare the expected and heard sounds.",
            })
    counts = {
        "insertions": sum(1 for item in details if item["type"] == "insertion"),
        "deletions": sum(1 for item in details if item["type"] == "deletion"),
        "alterations": sum(1 for item in details if item["type"] == "alteration"),
    }
    return {
        "enabled": True,
        "name": "IDA",
        "description": "Insertion, Deletion, and Alteration pronunciation error analysis.",
        "counts": counts,
        "total_errors": counts["insertions"] + counts["deletions"] + counts["alterations"],
        "details": details,
        "legend": {
            "insertion": "Extra word/sound not present in the target.",
            "deletion": "Target word/sound was omitted or not recognized.",
            "alteration": "Target word/sound was present but changed or distorted.",
        },
    }


def assess_transcript(expected_text: str, recognized_text: str, language: str | None = None) -> dict[str, Any]:
    expected_words = _normalize_words(expected_text)
    recognized_words = _normalize_words(recognized_text)
    if not expected_words:
        raise HTTPException(status_code=400, detail="expected_text is required for pronunciation assessment")

    matched_recognized: set[int] = set()
    word_details: list[dict[str, Any]] = []
    correct = partial = 0
    for expected_index, expected_word in enumerate(expected_words):
        best_index = -1
        best_similarity = 0.0
        for recognized_index, recognized_word in enumerate(recognized_words):
            if recognized_index in matched_recognized:
                continue
            similarity = _word_similarity(expected_word, recognized_word)
            if similarity > best_similarity:
                best_similarity = similarity
                best_index = recognized_index
        heard_word = recognized_words[best_index] if best_index >= 0 else ""
        if best_similarity >= 0.88:
            status = "correct"
            correct += 1
            matched_recognized.add(best_index)
        elif best_similarity >= 0.55:
            status = "partial"
            partial += 1
            matched_recognized.add(best_index)
        else:
            status = "missing"
        word_details.append({
            "index": expected_index,
            "expected_word": expected_word,
            "heard_word": heard_word,
            "status": status,
            "similarity": round(best_similarity, 3),
            "highlight_color": {"correct": "green", "partial": "yellow", "missing": "red"}[status],
            "expected_phonemes": _phoneme_proxy(expected_word),
            "heard_phonemes": _phoneme_proxy(heard_word),
        })

    unexpected_words = [word for idx, word in enumerate(recognized_words) if idx not in matched_recognized]
    score = round(((correct + (partial * 0.65)) / len(expected_words)) * 100)
    band, color, messages = _score_band(score)
    incorrect = [item["expected_word"] for item in word_details if item["status"] != "correct"]
    ida_analysis = _ida_summary(word_details, unexpected_words)
    return {
        "score": score,
        "score_percent": score,
        "band": band,
        "highlight_color": color,
        "praise": messages[0],
        "praise_options": messages,
        "expected_text": expected_text,
        "recognized_text": recognized_text,
        "language": language or "en",
        "incorrect": incorrect,
        "missing_words": [item["expected_word"] for item in word_details if item["status"] == "missing"],
        "unexpected_words": unexpected_words,
        "word_highlights": word_details,
        "phoneme_details": word_details,
        "ida_analysis": ida_analysis,
        "ida_details": ida_analysis["details"],
        "requirements_source": "Google Sheet LMS.P3.1.2 Chấm phát âm",
    }


def _normalize_audio_file(audio: bytes, content_type: str | None) -> tuple[str, str, tempfile.TemporaryDirectory[str]]:
    suffix = _suffix_for_content_type(content_type)
    temp_dir = tempfile.TemporaryDirectory(prefix="pronunciation-audio-")
    input_path = Path(temp_dir.name) / f"input{suffix}"
    input_path.write_bytes(audio)
    if not _needs_ffmpeg_conversion(audio, content_type, suffix):
        return str(input_path), "original", temp_dir

    ffmpeg = shutil.which(os.getenv("PRONUNCIATION_FFMPEG_BIN", "ffmpeg"))
    if not ffmpeg:
        temp_dir.cleanup()
        raise HTTPException(
            status_code=415,
            detail="M4A/AAC audio requires ffmpeg for local conversion. Install ffmpeg or set PRONUNCIATION_FFMPEG_BIN.",
        )
    output_path = Path(temp_dir.name) / "converted-16khz-mono.wav"
    command = [
        ffmpeg,
        "-hide_banner",
        "-loglevel",
        "error",
        "-y",
        "-i",
        str(input_path),
        "-vn",
        "-ac",
        "1",
        "-ar",
        "16000",
        "-f",
        "wav",
        str(output_path),
    ]
    proc = subprocess.run(command, capture_output=True, text=True, timeout=60, check=False)
    if proc.returncode != 0 or not output_path.exists() or output_path.stat().st_size == 0:
        temp_dir.cleanup()
        detail = (proc.stderr or proc.stdout or "ffmpeg conversion failed").strip()
        raise HTTPException(status_code=415, detail=f"could not convert audio to model-compatible WAV: {detail}")
    return str(output_path), "ffmpeg_wav_16khz_mono", temp_dir


def transcription_provider() -> str:
    return env_str("LEARNING_STT_PROVIDER", DEFAULT_STT_PROVIDER).lower()


def transcribe_bytes(audio: bytes, content_type: str | None = None) -> dict[str, Any]:
    if not audio:
        raise HTTPException(status_code=400, detail="audio payload is empty")
    if len(audio) > MAX_AUDIO_BYTES:
        raise HTTPException(status_code=413, detail=f"audio payload is {len(audio)} bytes; maximum is {MAX_AUDIO_BYTES}")
    # Wav2Vec2/local librosa works best with decoded PCM. M4A/AAC phone recordings are
    # normalized through ffmpeg into mono 16 kHz WAV before passing a file path to ASR.
    audio_path, normalization, temp_dir = _normalize_audio_file(audio, content_type)
    provider = transcription_provider()
    try:
        if provider in {"vllm_mlx_whisper", "vllm-mlx-whisper", "whisper", "learning_stt"}:
            try:
                result = LearningSTTClient().transcribe_file(audio_path, content_type="audio/wav")
                result["audio_normalization"] = normalization
                result["transcription_provider"] = provider
                return result
            except LearningAPIError:
                if env_str("LEARNING_STT_FALLBACK", DEFAULT_STT_FALLBACK).lower() in {"", "none", "false", "0"}:
                    raise
        asr = get_asr()
        result = asr(audio_path)
    finally:
        temp_dir.cleanup()
    text = ""
    if isinstance(result, dict):
        text = str(result.get("text") or result.get("transcription") or "").strip()
    elif isinstance(result, list) and result:
        first = result[0]
        if isinstance(first, dict):
            text = str(first.get("text") or first.get("transcription") or "").strip()
    result_provider = provider
    if provider in {"vllm_mlx_whisper", "vllm-mlx-whisper", "whisper", "learning_stt"} and env_str("LEARNING_STT_FALLBACK", DEFAULT_STT_FALLBACK).lower() not in {"", "none", "false", "0"}:
        result_provider = "wav2vec2"
    return {"text": text, "model": asr_model_id(), "model_source": _model_source or resolve_asr_model_source(), "audio_normalization": normalization, "transcription_provider": result_provider, "raw": result}


app.state.transcribe_bytes = transcribe_bytes
app.include_router(learning_routes.router)


@app.exception_handler(Exception)
async def unexpected_exception_handler(_request: Request, exc: Exception) -> JSONResponse:
    return JSONResponse(
        status_code=500,
        content={
            "error": "TRANSCRIPTION_FAILED",
            "detail": str(exc),
            "exception_type": type(exc).__name__,
            "source_file": API_SOURCE_FILE,
            "traceback": traceback.format_exception_only(type(exc), exc),
        },
    )


@app.get("/")
def root() -> dict[str, Any]:
    return {
        "ok": True,
        "service": "Pronunciation Local API",
        "version": app.version,
        "docs": "/docs",
        "openapi": "/openapi.json",
        "health": "/health",
        "endpoints": {
            "writing_check": "/v1/learning/writing/check",
            "speaking_check": "/v1/learning/speaking/check",
            "pronunciation_check": "/v1/learning/pronunciation/check",
            "pronunciation_speech": "/v1/learning/pronunciation/speech",
            "transcribe": "/transcribe",
            "openai_transcriptions": "/v1/audio/transcriptions",
            "assess": "/assess",
            "assess_transcript": "/assess-transcript",
            "test_data": "/test-data",
        },
    }


@app.get("/health")
def health() -> dict[str, Any]:
    local_dir = model_dir()
    local_asr_dir = asr_model_dir()
    return {
        "ok": True,
        "model": model_id(),
        "model_dir": str(local_dir),
        "model_dir_exists": local_dir.exists(),
        "asr_model": asr_model_id(),
        "asr_model_dir": str(local_asr_dir),
        "asr_model_dir_exists": local_asr_dir.exists(),
        "transcription_provider": transcription_provider(),
        "model_loaded": _asr is not None,
        "model_source": _model_source or resolve_asr_model_source(),
        "max_audio_bytes": MAX_AUDIO_BYTES,
        "api_source_file": API_SOURCE_FILE,
        "api_source_mtime": API_SOURCE_MTIME,
        "ffmpeg_available": shutil.which(os.getenv("PRONUNCIATION_FFMPEG_BIN", "ffmpeg")) is not None,
        "supports_audio_normalization": ["audio/mp4", "audio/m4a", "audio/x-m4a", "audio/aac"],
        "learning_chat_base_url": learning_routes.get_chat_client().base_url,
        "learning_chat_model": learning_routes.get_chat_client().model,
        "recommended_open_source_stack": recommended_model_stack(),
        "local_ctc_scorer": ctc_scorer_status(),
        "required_score_fields": [
            "completeness_score",
            "fluency_score",
            "word_accuracy_score",
            "transcript_score",
            "pronunciation_score",
        ],
        "pronunciation_guardrails": {
            "wrong_exact_target_word_cap": True,
            "final_sound_focus": ["s", "z", "t", "d", "k", "g", "p", "b", "m", "n", "ŋ"],
        },
    }


@app.post("/transcribe")
async def transcribe_raw(request: Request) -> JSONResponse:
    content_type = request.headers.get("content-type", "")
    if content_type.startswith("application/json"):
        body = await request.json()
        try:
            req = Base64AudioRequest.model_validate(body)
            audio = base64.b64decode(req.audio_base64)
            if req.content_type:
                content_type = req.content_type
        except Exception as exc:  # noqa: BLE001 - return API-safe detail
            raise HTTPException(status_code=400, detail=f"invalid JSON/base64 audio: {exc}") from exc
    else:
        audio = await request.body()
    return JSONResponse(transcribe_bytes(audio, content_type))


@app.post("/v1/audio/transcriptions")
async def openai_style_transcription(file: UploadFile = File(...)) -> JSONResponse:
    audio = await file.read()
    return JSONResponse(transcribe_bytes(audio, file.content_type))


@app.post("/assess")
async def assess_audio(req: AssessmentRequest) -> JSONResponse:
    try:
        audio = base64.b64decode(req.audio_base64)
    except Exception as exc:  # noqa: BLE001 - return API-safe detail
        raise HTTPException(status_code=400, detail=f"invalid base64 audio: {exc}") from exc
    transcription = transcribe_bytes(audio, req.content_type)
    assessment = assess_transcript(req.expected_text, str(transcription.get("text", "")), req.language)
    assessment["model"] = transcription.get("model")
    assessment["model_source"] = transcription.get("model_source")
    assessment["audio_normalization"] = transcription.get("audio_normalization")
    assessment["raw_model_response"] = transcription.get("raw")
    return JSONResponse(assessment)


@app.post("/assess-transcript")
def assess_transcript_endpoint(req: TranscriptAssessmentRequest) -> dict[str, Any]:
    return assess_transcript(req.expected_text, req.recognized_text, req.language)


@app.get("/test-data")
def pronunciation_test_data() -> dict[str, Any]:
    return {
        "source": "Google Sheet LMS.P3.1.2 Chấm phát âm",
        "requirements": {
            "phoneme_level_accuracy": True,
            "color_highlighting": {"0-50": "red", "51-80": "yellow", "81-100": "green"},
            "praise_text": PRAISE_BY_BAND,
        },
        "cases": PRONUNCIATION_API_TEST_DATA,
        "speaking_audio_cases": SPEAKING_AUDIO_CLONED_TEST_DATA,
    }


def main() -> None:
    import uvicorn

    host = env_str("PRONUNCIATION_API_HOST", "127.0.0.1")
    port = env_int("PRONUNCIATION_API_PORT", 18765)
    uvicorn.run("pronunciation_api.app:app", host=host, port=port, reload=False)


if __name__ == "__main__":
    main()
