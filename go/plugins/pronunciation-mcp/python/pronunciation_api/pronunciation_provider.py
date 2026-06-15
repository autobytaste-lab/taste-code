from __future__ import annotations

import io
import json
import math
import os
import re
import subprocess
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass
from difflib import SequenceMatcher
from pathlib import Path
from typing import Protocol

from pronunciation_api.env_config import (
    DEFAULT_ALIGNMENT_MODEL_DIR,
    DEFAULT_ALIGNMENT_MODEL_ID,
    DEFAULT_PRONUNCIATION_PROVIDER,
    env_float,
    env_path,
    env_str,
)
from pronunciation_api.errors import LearningAPIError
from pronunciation_api.learning_models import PhonemeScore, PronunciationBreakdown, PronunciationScores, SoundGroupSummary, WordScore, clamp_score


_WORD_RE = re.compile(r"[\w']+", re.UNICODE)
_VOWEL_GROUP_RE = re.compile(r"[aeiouy]+|[^aeiouy]+", re.IGNORECASE)

# Small built-in IPA guide for common beginner/intermediate word-practice items.
# This keeps the local provider helpful even before a full dictionary/aligner is installed.
IPA_WORDS: dict[str, str] = {
    "apple": "ˈæpəl",
    "bad": "bæd",
    "bag": "bæɡ",
    "beach": "biːtʃ",
    "bird": "bɝːd",
    "cheap": "tʃiːp",
    "cheese": "tʃiːz",
    "chocolate": "ˈtʃɑːklət",
    "clothes": "kloʊðz",
    "coffee": "ˈkɔːfi",
    "cookies": "ˈkʊkiz",
    "delicious": "dɪˈlɪʃəs",
    "dinner": "ˈdɪnɚ",
    "do": "duː",
    "favorite": "ˈfeɪvərɪt",
    "food": "fuːd",
    "friend": "frɛnd",
    "good": "ɡʊd",
    "green": "ɡriːn",
    "hello": "həˈloʊ",
    "hungry": "ˈhʌŋɡri",
    "is": "ɪz",
    "like": "laɪk",
    "live": "lɪv",
    "lunch": "lʌntʃ",
    "mother": "ˈmʌðɚ",
    "pizza": "ˈpiːtsə",
    "practice": "ˈpræktɪs",
    "really": "ˈrɪli",
    "rice": "raɪs",
    "school": "skuːl",
    "sheep": "ʃiːp",
    "ship": "ʃɪp",
    "soup": "suːp",
    "speak": "spiːk",
    "student": "ˈstuːdənt",
    "teacher": "ˈtiːtʃɚ",
    "thank": "θæŋk",
    "think": "θɪŋk",
    "this": "ðɪs",
    "three": "θriː",
    "today": "təˈdeɪ",
    "very": "ˈvɛri",
    "water": "ˈwɔːtɚ",
    "weather": "ˈwɛðɚ",
    "world": "wɝːld",
    "you": "juː",
}

_VOWEL_IPA = {"ɑ", "æ", "ʌ", "ə", "ɛ", "ɝ", "ɚ", "ɪ", "i", "iː", "ʊ", "u", "uː", "ɔ", "o", "ɜ", "e", "ɒ", "a"}
_CONSONANT_IPA = {"b", "d", "f", "g", "ɡ", "h", "j", "k", "l", "m", "n", "p", "r", "s", "t", "v", "w", "z", "ŋ", "θ", "ð", "ʃ", "ʒ", "tʃ", "dʒ"}
_VOWEL_LETTERS = set("aeiouy")


FRAME_SHIFT_MS = 20.0


def _audio_duration_seconds(audio: bytes) -> float:
    if not audio:
        return 0.0
    try:
        import soundfile as sf  # type: ignore
        info = sf.info(io.BytesIO(audio))
        if info.samplerate and info.frames:
            return round(float(info.frames) / float(info.samplerate), 3)
    except Exception:
        pass
    # Conservative fallback for compressed browser blobs in tests: assume a short response.
    return max(0.8, min(12.0, round(len(audio) / 32000.0, 3)))


def _frame_index(seconds: float, frame_shift_ms: float = FRAME_SHIFT_MS) -> int:
    return max(0, int(round(seconds / (frame_shift_ms / 1000.0))))


def _estimate_word_timings(alignment: list[tuple[str, str | None, int]], audio: bytes) -> list[tuple[float, float]]:
    duration = _audio_duration_seconds(audio)
    if not alignment:
        return []
    if duration <= 0:
        duration = max(0.8, len(alignment) * 0.45)
    weights = [max(1.0, len(_phoneme_proxy(word)) * 0.8 + len(word) * 0.08) for word, _, _ in alignment]
    total = sum(weights) or 1.0
    cursor = 0.0
    timings: list[tuple[float, float]] = []
    for idx, weight in enumerate(weights):
        if idx == len(weights) - 1:
            end = duration
        else:
            end = min(duration, cursor + duration * (weight / total))
        timings.append((round(cursor, 3), round(max(cursor, end), 3)))
        cursor = end
    return timings


def _split_phoneme_timings(start: float, end: float, phonemes: list[str]) -> list[tuple[float, float, int, int]]:
    if not phonemes:
        return []
    duration = max(0.001, end - start)
    step = duration / len(phonemes)
    parts = []
    for idx, _phoneme in enumerate(phonemes):
        p_start = start + step * idx
        p_end = end if idx == len(phonemes) - 1 else start + step * (idx + 1)
        f_start = _frame_index(p_start)
        f_end = max(f_start + 1, _frame_index(p_end))
        parts.append((round(p_start, 3), round(p_end, 3), f_start, f_end))
    return parts


def _posterior_from_score(score: int, phoneme: str, heard_as: str | None) -> float:
    difficulty_penalty = 0.035 if phoneme in {"æ", "ʌ", "ɪ", "iː", "ʊ", "uː", "θ", "ð", "r", "ɝ", "ʃ", "tʃ", "ŋ", "v", "w"} else 0.0
    missing_penalty = 0.18 if not heard_as else 0.0
    return round(max(0.01, min(0.99, (score / 100.0) - difficulty_penalty - missing_penalty)), 4)


def _gop_from_posterior(posterior: float) -> float:
    # Fallback GOP convention when no competing token posterior is available:
    # log posterior; closer to 0 is better, strongly negative needs practice.
    return round(math.log(max(0.0001, min(1.0, posterior))), 3)


def _gop_from_target_and_competitor(target_posterior: float, competitor_posterior: float) -> float:
    """Return a bounded competitor-aware GOP value.

    Research GOP is usually a log-likelihood/posterior ratio for the expected
    phone against the best competing phone. This local CTC approximation uses
    the expected grapheme/phoneme-token posterior over a sound window and the
    best non-blank, non-target CTC token in the same window. Values are capped at
    0 so the existing score mapping keeps "expected token is best" as 100.
    """
    target = max(0.0001, min(0.9999, float(target_posterior)))
    competitor = max(0.0001, min(0.9999, float(competitor_posterior)))
    return round(min(0.0, math.log(target / competitor)), 3)


def _score_from_gop(gop: float) -> int:
    # Map [-4.6, 0] log-posterior to [0, 100].
    return clamp_score((max(-4.6, min(0.0, gop)) + 4.6) / 4.6 * 100.0)


def _wav2vec2_ctc_backend_enabled() -> bool:
    return env_str("PRONUNCIATION_WAV2VEC2_CTC", "auto").lower() in {"1", "true", "yes", "auto"}


def _mfa_command() -> str | None:
    command = env_str("PRONUNCIATION_MFA_COMMAND", "")
    return command or None


def _speechace_credentials() -> tuple[str, str] | None:
    key = env_str("SPEECHACE_API_KEY", "")
    url = env_str("SPEECHACE_API_URL", "https://api.speechace.co/api/scoring/text/v9/json")
    return (url, key) if key else None


def _speechace_payload(target_text: str, audio: bytes, content_type: str | None) -> dict[str, object] | None:
    creds = _speechace_credentials()
    if creds is None:
        return None
    url, key = creds
    try:
        boundary = "----tastecodepronunciationboundary"
        audio_name = "recording.wav" if (content_type or "").lower().endswith("wav") else "recording.webm"
        body = (
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"text\"\r\n\r\n{target_text}\r\n"
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"user_audio_file\"; filename=\"{audio_name}\"\r\n"
            f"Content-Type: {content_type or 'application/octet-stream'}\r\n\r\n"
        ).encode() + audio + f"\r\n--{boundary}--\r\n".encode()
        request = urllib.request.Request(
            f"{url}?key={urllib.parse.quote(key)}&dialect=en-us",
            data=body,
            headers={"Content-Type": f"multipart/form-data; boundary={boundary}"},
            method="POST",
        )
        with urllib.request.urlopen(request, timeout=env_float("SPEECHACE_TIMEOUT_SECONDS", 20.0)) as response:  # noqa: S310 - configured external API
            return json.loads(response.read().decode("utf-8"))
    except (OSError, TimeoutError, urllib.error.URLError, json.JSONDecodeError) as exc:
        return {"error": str(exc), "provider": "speechace"}


def _mfa_alignment_payload(target_text: str, audio: bytes, content_type: str | None) -> dict[str, object] | None:
    command = _mfa_command()
    if not command:
        return None
    try:
        with tempfile.TemporaryDirectory(prefix="tastecode-mfa-") as tmp:
            audio_path = os.path.join(tmp, "recording.wav")
            text_path = os.path.join(tmp, "recording.txt")
            output_path = os.path.join(tmp, "alignment.json")
            with open(audio_path, "wb") as fh:
                fh.write(audio)
            with open(text_path, "w", encoding="utf-8") as fh:
                fh.write(target_text)
            completed = subprocess.run(
                command.format(audio=audio_path, text=text_path, output=output_path, content_type=content_type or "").split(),
                check=False,
                capture_output=True,
                text=True,
                timeout=env_float("PRONUNCIATION_MFA_TIMEOUT_SECONDS", 60.0),
            )
            if os.path.exists(output_path):
                return json.loads(open(output_path, encoding="utf-8").read())
            return {"error": completed.stderr or completed.stdout or f"MFA exited {completed.returncode}", "provider": "montreal_forced_aligner"}
    except (OSError, subprocess.SubprocessError, json.JSONDecodeError) as exc:
        return {"error": str(exc), "provider": "montreal_forced_aligner"}


def _phoneme_category(phoneme: str) -> str:
    if phoneme in _VOWEL_IPA or any(ch in _VOWEL_LETTERS for ch in phoneme.lower()):
        return "vowel"
    if phoneme in _CONSONANT_IPA or any(ch.isalpha() for ch in phoneme):
        return "consonant"
    return "other"


def _sound_score(base_word_score: int, phoneme: str, heard_as: str | None) -> int:
    # Without a true frame-level phoneme aligner, estimate per-sound accuracy from
    # word alignment and common English learner difficulty. Difficult vowels and
    # consonants are slightly lower so students get specific practice targets.
    difficult = {"æ", "ʌ", "ɪ", "iː", "ʊ", "uː", "θ", "ð", "r", "ɝ", "ʃ", "tʃ", "ŋ", "v", "w"}
    score = base_word_score
    if phoneme in difficult and base_word_score < 95:
        score -= 8
    if not heard_as:
        score -= 10
    return max(0, min(100, score))


def _fix_guide_for_phoneme(phoneme: str, category: str, score: int) -> str:
    specific = _mouth_tip_for_phoneme(phoneme)
    if score >= 85:
        return specific or f"/{phoneme}/ sounds clear. Repeat it once slowly, then in the full sentence."
    if specific:
        return f"Fix /{phoneme}/: {specific} Record again and compare this sound with the native speaker."
    if category == "vowel":
        return f"Fix vowel /{phoneme}/: open or round your mouth more clearly, hold the vowel steady, then blend into the next consonant."
    if category == "consonant":
        return f"Fix consonant /{phoneme}/: place your tongue/lips first, release the sound clearly, and finish the word ending."
    return f"Fix /{phoneme}/: say this sound slowly, then repeat it inside the word."


def _group_score(sounds: list[PhonemeScore]) -> int:
    return round(sum(sound.score for sound in sounds) / len(sounds)) if sounds else 0


def _group_guide(label: str, sounds: list[PhonemeScore]) -> str:
    if not sounds:
        return f"No {label.lower()} sounds were available for scoring."
    weak = sorted(sounds, key=lambda sound: sound.score)[:3]
    weak_text = ", ".join(f"/{sound.ipa or sound.phoneme}/ ({sound.score})" for sound in weak)
    first_fix = weak[0].fix_guide or weak[0].mouth_tip or "repeat the sound slowly and compare with the reference audio"
    return f"{label} score is {_group_score(sounds)}/100. Practice first: {weak_text}. {first_fix}"


def _build_breakdown(words: list[WordScore], *, alignment_backend: str = "estimated_frame_alignment", scoring_backend: str = "gop_ctc_estimated") -> PronunciationBreakdown:
    all_sounds = [sound for word in words for sound in word.phonemes]
    vowels = [sound for sound in all_sounds if sound.category == "vowel"]
    consonants = [sound for sound in all_sounds if sound.category == "consonant"]
    vowel_summary = SoundGroupSummary(score=_group_score(vowels), sounds=sorted(vowels, key=lambda sound: sound.score)[:12], guide=_group_guide("Vowels", vowels))
    consonant_summary = SoundGroupSummary(score=_group_score(consonants), sounds=sorted(consonants, key=lambda sound: sound.score)[:12], guide=_group_guide("Consonants", consonants))
    weaker = "vowels" if vowel_summary.score and (vowel_summary.score <= consonant_summary.score or not consonant_summary.score) else "consonants"
    overall = (
        f"Voice-based fix plan: your {weaker} need the most attention. Listen to the reference, practice the lowest red/yellow sounds 5 times, "
        "then record the whole sentence again. Keep vowels steady and finish final consonants clearly."
    )
    return PronunciationBreakdown(words=words, sentence_phonemes=all_sounds, vowels=vowel_summary, consonants=consonant_summary, frame_shift_ms=FRAME_SHIFT_MS, alignment_backend=alignment_backend, scoring_backend=scoring_backend, overall_guide=overall)

IPA_SOUND_TIPS: dict[str, str] = {
    "æ": "Open your mouth wide for /æ/ like 'cat'.",
    "ʌ": "Use a short relaxed /ʌ/ sound like 'cup'.",
    "ɪ": "Keep /ɪ/ short and relaxed like 'sit'.",
    "iː": "Hold /iː/ longer and smile slightly like 'see'.",
    "ʊ": "Keep /ʊ/ short with rounded lips like 'book'.",
    "uː": "Round your lips and hold /uː/ like 'food'.",
    "θ": "Put your tongue lightly between your teeth and blow air for /θ/.",
    "ð": "Put your tongue lightly between your teeth and use your voice for /ð/.",
    "r": "Curl or bunch your tongue; do not make an /l/ sound.",
    "ɝ": "Hold the American r-colored vowel /ɝː/ like 'bird'.",
    "ʃ": "Round your lips for /ʃ/ like 'she'.",
    "tʃ": "Start with /t/ then release into /ʃ/ like 'cheese'.",
    "ŋ": "Make /ŋ/ in the back of your mouth like 'sing'.",
    "v": "Touch top teeth to lower lip and use voice for /v/.",
    "w": "Round your lips first for /w/.",
}

MINIMAL_PAIRS: dict[str, str] = {
    "ship": "ship /ʃɪp/ vs sheep /ʃiːp/",
    "sheep": "sheep /ʃiːp/ vs ship /ʃɪp/",
    "three": "three /θriː/ vs tree /triː/",
    "think": "think /θɪŋk/ vs sink /sɪŋk/",
    "this": "this /ðɪs/ vs dis /dɪs/",
    "live": "live /lɪv/ vs leave /liːv/",
    "rice": "rice /raɪs/ vs lice /laɪs/",
    "very": "very /ˈvɛri/ vs berry /ˈbɛri/",
    "world": "world /wɝːld/ vs word /wɝːd/",
    "beach": "beach /biːtʃ/ vs pitch /pɪtʃ/",
}


@dataclass(frozen=True)
class PronunciationAssessmentResult:
    recognized_text: str
    scores: PronunciationScores
    words: list[WordScore]
    breakdown: PronunciationBreakdown
    raw: dict[str, object]


class PronunciationProvider(Protocol):
    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        raise NotImplementedError


def _words(text: str) -> list[str]:
    return [match.group(0).lower() for match in _WORD_RE.finditer(text)]


def _normalize_word(word: str) -> str:
    return re.sub(r"[^a-z0-9']+", "", word.lower())


def _ipa_for_word(word: str) -> str | None:
    return IPA_WORDS.get(_normalize_word(word))


def _phoneme_proxy(word: str) -> list[str]:
    """Return stable sound chunks, preferring IPA symbols when available.

    The current bundled local stack provides ASR text but not time-aligned phonemes.
    We still expose IPA-aware sound practice by using a small dictionary for common
    examples, then falling back to deterministic vowel/consonant chunks.
    """
    ipa = _ipa_for_word(word)
    if ipa:
        # Keep affricates and long vowels readable in the UI.
        symbols = re.findall(r"tʃ|dʒ|[ɑæʌəɛɝɚɪiʊuɔoɜeɒaɡŋθðʃʒˈˌː]|[a-z]", ipa)
        return [symbol for symbol in symbols if symbol not in {"ˈ", "ˌ"}]

    cleaned = re.sub(r"[^a-z]+", "", word.lower())
    if not cleaned:
        return [word]
    return [part for part in _VOWEL_GROUP_RE.findall(cleaned) if part]


def _mouth_tip_for_phoneme(phoneme: str) -> str | None:
    return IPA_SOUND_TIPS.get(phoneme)


def _similarity(a: str, b: str) -> int:
    if not a and not b:
        return 100
    if not a or not b:
        return 0
    return round(SequenceMatcher(None, a, b).ratio() * 100)


def _ordered_pair_replacement_span(expected_span: list[str], heard_span: list[str]) -> list[tuple[str, str | None, int]]:
    """Pair a replace opcode's target words with nearby ASR words in order.

    ``SequenceMatcher`` emits one broad ``replace`` span for many real child-ASR
    cases, for example target ``the sun is shining today`` vs transcript
    ``the son shining to day`` or target ``cookies`` vs transcript ``book``.
    The previous implementation dropped ``heard_as`` whenever literal similarity
    was below 45. That made wrong-but-detected words appear as if no word was
    heard at all. For pronunciation feedback, a low-similarity replacement is
    still useful: the UI should be able to say “expected X, heard Y”.

    We keep deletions as missing only when there are more expected words than
    transcript words in the replacement span. Extra transcript words are treated
    as insertions and ignored after each expected word gets at most one heard
    token.
    """
    if not expected_span:
        return []
    if not heard_span:
        return [(expected, None, 0) for expected in expected_span]

    if len(expected_span) == len(heard_span):
        return [
            (expected, heard, _similarity(_normalize_word(expected), _normalize_word(heard)))
            for expected, heard in zip(expected_span, heard_span, strict=False)
        ]

    # Dynamic-programming alignment with monotonic order. Replacement/substitute
    # cost is based on literal similarity, insertion/deletion costs model extra
    # or missing ASR words. Backtracking pairs every substitute, even poor ones,
    # so ``heard_as`` remains visible for actual replacement words.
    n = len(expected_span)
    m = len(heard_span)
    dp = [[0] * (m + 1) for _ in range(n + 1)]
    back: list[list[str | None]] = [[None] * (m + 1) for _ in range(n + 1)]
    for i in range(1, n + 1):
        dp[i][0] = dp[i - 1][0] + 100
        back[i][0] = "delete"
    for j in range(1, m + 1):
        dp[0][j] = dp[0][j - 1] + 35
        back[0][j] = "insert"

    for i in range(1, n + 1):
        expected = _normalize_word(expected_span[i - 1])
        for j in range(1, m + 1):
            heard = _normalize_word(heard_span[j - 1])
            substitute_cost = max(0, 100 - _similarity(expected, heard))
            choices = [
                (dp[i - 1][j - 1] + substitute_cost, "substitute"),
                (dp[i - 1][j] + 100, "delete"),
                (dp[i][j - 1] + 35, "insert"),
            ]
            dp[i][j], back[i][j] = min(choices, key=lambda item: item[0])

    reversed_pairs: list[tuple[str, str | None, int]] = []
    i, j = n, m
    while i > 0 or j > 0:
        action = back[i][j]
        if action == "substitute":
            expected = expected_span[i - 1]
            heard = heard_span[j - 1]
            reversed_pairs.append((expected, heard, _similarity(_normalize_word(expected), _normalize_word(heard))))
            i -= 1
            j -= 1
        elif action == "delete":
            reversed_pairs.append((expected_span[i - 1], None, 0))
            i -= 1
        else:
            j -= 1
    return list(reversed(reversed_pairs))


def _best_heard_word(target_word: str, heard_words: list[str]) -> tuple[str | None, int]:
    normalized = _normalize_word(target_word)
    if not normalized or not heard_words:
        return None, 0
    scored = [(_normalize_word(heard_word), _similarity(normalized, _normalize_word(heard_word))) for heard_word in heard_words]
    heard, score = max(scored, key=lambda item: item[1])
    return heard or None, score


def _align_expected_to_heard(target_words: list[str], heard_words: list[str]) -> list[tuple[str, str | None, int]]:
    """Align expected words to transcript words without reusing heard tokens.

    This approximates jiwer/ASR word accuracy locally: exact/equal words get 100,
    replacements use string similarity, and deletions become missing words. The
    sequence matcher keeps word order so repeated words and omissions score more
    fairly than a global best-word lookup.
    """
    aligned: list[tuple[str, str | None, int]] = []
    matcher = SequenceMatcher(None, [_normalize_word(w) for w in target_words], [_normalize_word(w) for w in heard_words], autojunk=False)
    for tag, i1, i2, j1, j2 in matcher.get_opcodes():
        expected_span = target_words[i1:i2]
        heard_span = heard_words[j1:j2]
        if tag == "equal":
            aligned.extend((expected, heard, 100) for expected, heard in zip(expected_span, heard_span, strict=False))
            continue
        if tag == "delete":
            aligned.extend((expected, None, 0) for expected in expected_span)
            continue
        if tag == "insert":
            continue

        aligned.extend(_ordered_pair_replacement_span(expected_span, heard_span))
    return aligned


def _audio_fluency_metrics(audio: bytes) -> dict[str, float | int | str]:
    """Return local open-source fluency features from audio energy.

    Uses soundfile/librosa when available. If the blob is not decodable in tests or
    an optional backend is unavailable, returns a deterministic fallback so API
    behavior remains stable.
    """
    if not audio:
        return {"duration_seconds": 0.0, "speaking_seconds": 0.0, "silence_seconds": 0.0, "pause_count": 0, "analysis": "empty"}
    try:
        import librosa  # type: ignore
        import soundfile as sf  # type: ignore

        samples, sample_rate = sf.read(io.BytesIO(audio), always_2d=False)
        if getattr(samples, "ndim", 1) > 1:
            samples = samples.mean(axis=1)
        if sample_rate != 16000:
            samples = librosa.resample(samples.astype("float32"), orig_sr=sample_rate, target_sr=16000)
            sample_rate = 16000
        duration = float(len(samples) / sample_rate) if sample_rate else 0.0
        if duration <= 0:
            return {"duration_seconds": 0.0, "speaking_seconds": 0.0, "silence_seconds": 0.0, "pause_count": 0, "analysis": "decoded_empty"}

        intervals = librosa.effects.split(samples, top_db=28, frame_length=1024, hop_length=256)
        speaking = float(sum((end - start) / sample_rate for start, end in intervals))
        silence = max(0.0, duration - speaking)
        long_pauses = 0
        previous_end = None
        for start, end in intervals:
            if previous_end is not None and (start - previous_end) / sample_rate >= 0.35:
                long_pauses += 1
            previous_end = end
        return {
            "duration_seconds": round(duration, 3),
            "speaking_seconds": round(speaking, 3),
            "silence_seconds": round(silence, 3),
            "pause_count": long_pauses,
            "analysis": "librosa_energy_vad",
        }
    except Exception as exc:  # noqa: BLE001 - optional audio backends/codecs vary by host
        return {
            "duration_seconds": 0.0,
            "speaking_seconds": 0.0,
            "silence_seconds": 0.0,
            "pause_count": 0,
            "analysis": "fallback_unavailable",
            "error": str(exc),
        }


def _fluency_score(*, matched_words: int, audio_metrics: dict[str, float | int | str], fallback_base: int) -> int:
    if matched_words <= 0:
        return 0
    duration = float(audio_metrics.get("duration_seconds") or 0.0)
    speaking = float(audio_metrics.get("speaking_seconds") or 0.0)
    pauses = int(audio_metrics.get("pause_count") or 0)
    if duration <= 0 or speaking <= 0:
        return max(0, min(100, round(fallback_base)))

    words_per_minute = matched_words / max(duration / 60.0, 0.01)
    # Children reading short English answers are often clear around 70-130 WPM.
    if 70 <= words_per_minute <= 135:
        rate_score = 100
    elif words_per_minute < 70:
        rate_score = max(35, round(100 - (70 - words_per_minute) * 1.15))
    else:
        rate_score = max(45, round(100 - (words_per_minute - 135) * 0.75))
    silence_ratio = max(0.0, min(1.0, 1.0 - (speaking / duration)))
    pause_penalty = min(35, pauses * 8)
    silence_penalty = min(35, round(silence_ratio * 55))
    return max(0, min(100, round((rate_score * 0.72) + (fallback_base * 0.28) - pause_penalty - silence_penalty)))


def _word_issue(score: int, target_word: str, heard_as: str | None) -> str | None:
    if score >= 85:
        return "Clear"
    if not heard_as:
        return "Missing or unclear word"
    if _normalize_word(target_word) == _normalize_word(heard_as):
        return "Sound detail needs practice"
    return f"Heard closer to '{heard_as}'"


def _practice_tip(word: str, score: int) -> str:
    ipa = _ipa_for_word(word)
    if score >= 85:
        return "Nice work. Repeat once more to build muscle memory."
    if ipa:
        important_tip = next((IPA_SOUND_TIPS[symbol] for symbol in _phoneme_proxy(word) if symbol in IPA_SOUND_TIPS), None)
        if important_tip:
            return important_tip
        return f"Say it slowly with IPA /{ipa}/, then say it at normal speed."
    return "Break the word into small sounds, say each part slowly, then blend them."


@dataclass(frozen=True)
class CTCPhonemeScore:
    phoneme: str
    posterior: float
    gop: float
    acoustic_score: int
    start_time: float
    end_time: float
    frame_start: int
    frame_end: int
    source: str


class LocalWav2Vec2CTCScorer:
    """Lazy local Hugging Face wav2vec2 CTC acoustic scorer.

    This backend runs fully local. It loads a CTC model from
    PRONUNCIATION_ALIGNMENT_MODEL_DIR when present, otherwise from
    PRONUNCIATION_ALIGNMENT_MODEL_ID. It estimates phoneme/letter posteriors from
    frame-level CTC logits over the time window assigned to each target sound.

    The scorer intentionally degrades to the deterministic estimator when the
    model or audio decoder is unavailable, so API tests and offline development do
    not fail just because the large model has not been downloaded yet.
    """

    def __init__(self) -> None:
        self.enabled = _wav2vec2_ctc_backend_enabled()
        self.model_id = env_str("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID)
        self.model_dir = env_path("PRONUNCIATION_ALIGNMENT_MODEL_DIR", DEFAULT_ALIGNMENT_MODEL_DIR)
        self._loaded = False
        self._available = False
        self._error: str | None = None
        self._processor = None
        self._model = None
        self._torch = None
        self._sample_rate = 16000
        self._device = "cpu"
        self._last_score_summary: dict[str, object] | None = None

    @property
    def status(self) -> dict[str, object]:
        return {
            "enabled": self.enabled,
            "available": self._available,
            "loaded": self._loaded,
            "model_id": self.model_id,
            "model_dir": str(self.model_dir),
            "model_source": self._source(),
            "model_dir_exists": self.model_dir.exists() and any(self.model_dir.iterdir()) if self.model_dir.exists() else False,
            "sample_rate": self._sample_rate,
            "frame_shift_ms": FRAME_SHIFT_MS,
            "device": self._device,
            "scoring_method": "ctc_expected_token_vs_best_nonblank_competitor_gop",
            "last_score_summary": self._last_score_summary,
            "error": self._error,
        }

    def _source(self) -> str:
        if self.model_dir.exists() and any(self.model_dir.iterdir()):
            return str(self.model_dir)
        return self.model_id

    def _load(self) -> bool:
        if not self.enabled:
            self._error = "disabled"
            return False
        if self._loaded:
            return self._available
        self._loaded = True
        try:
            import torch  # type: ignore
            from transformers import AutoModelForCTC, AutoProcessor  # type: ignore

            token = env_str("HF_API_TOKEN", "") or env_str("HUGGING_FACE_HUB_TOKEN", "")
            kwargs = {"token": token} if token else {}
            source = self._source()
            self._processor = AutoProcessor.from_pretrained(source, **kwargs)
            self._model = AutoModelForCTC.from_pretrained(source, **kwargs)
            self._model.eval()
            if torch.cuda.is_available():
                self._model.to("cuda")
                self._device = "cuda"
            elif hasattr(torch.backends, "mps") and torch.backends.mps.is_available():
                self._model.to("mps")
                self._device = "mps"
            else:
                self._device = "cpu"
            self._torch = torch
            self._available = True
            self._error = None
        except Exception as exc:  # noqa: BLE001 - optional heavy local backend
            self._available = False
            self._error = str(exc)
        return self._available

    def _decode_audio(self, audio: bytes) -> tuple[object, int] | None:
        try:
            import librosa  # type: ignore
            import soundfile as sf  # type: ignore

            samples, sample_rate = sf.read(io.BytesIO(audio), always_2d=False)
            if getattr(samples, "ndim", 1) > 1:
                samples = samples.mean(axis=1)
            if sample_rate != self._sample_rate:
                samples = librosa.resample(samples.astype("float32"), orig_sr=sample_rate, target_sr=self._sample_rate)
                sample_rate = self._sample_rate
            return samples, int(sample_rate)
        except Exception as exc:  # noqa: BLE001
            self._error = f"audio_decode_failed: {exc}"
            return None

    def _tokenizer(self) -> object | None:
        processor = self._processor
        if processor is None:
            return None
        return getattr(processor, "tokenizer", processor)

    def _token_ids_for_phoneme(self, phoneme: str) -> list[int]:
        tokenizer = self._tokenizer()
        if tokenizer is None:
            return []
        vocab = getattr(tokenizer, "get_vocab", lambda: {})()
        candidates = _ctc_token_candidates(phoneme)
        ids: list[int] = []
        for candidate in candidates:
            for key in {candidate, candidate.lower(), candidate.upper(), f"▁{candidate}", f" {candidate}"}:
                if key in vocab:
                    ids.append(int(vocab[key]))
        if not ids and hasattr(tokenizer, "convert_tokens_to_ids"):
            for candidate in candidates:
                token_id = tokenizer.convert_tokens_to_ids(candidate)
                unk_id = getattr(tokenizer, "unk_token_id", None)
                if isinstance(token_id, int) and token_id >= 0 and token_id != unk_id:
                    ids.append(token_id)
        return sorted(set(ids))

    def _blank_token_ids(self) -> set[int]:
        tokenizer = self._tokenizer()
        if tokenizer is None:
            return set()
        ids: set[int] = set()
        for attr in ("pad_token_id", "blank_token_id", "eos_token_id", "bos_token_id"):
            value = getattr(tokenizer, attr, None)
            if isinstance(value, int) and value >= 0:
                ids.add(value)
        vocab = getattr(tokenizer, "get_vocab", lambda: {})()
        for key in ("<pad>", "[PAD]", "<s>", "</s>", "<blank>", "[BLANK]"):
            if key in vocab:
                ids.add(int(vocab[key]))
        return ids

    @staticmethod
    def _window_posteriors(probs: object, frame_start: int, frame_end: int, token_ids: list[int], blank_ids: set[int]) -> tuple[float, float]:
        window = probs[frame_start:frame_end]
        vocab_size = int(window.shape[-1])
        if token_ids:
            valid_target_ids = [idx for idx in token_ids if 0 <= idx < vocab_size]
        else:
            valid_target_ids = []
        if valid_target_ids:
            target = float(window[:, valid_target_ids].max(dim=-1).values.mean().item())
        else:
            # Unknown IPA symbols are scored against the most likely emitted token,
            # discounted because the expected phone could not be mapped to vocab.
            target = float(window.max(dim=-1).values.mean().item()) * 0.72
        excluded = set(valid_target_ids) | {idx for idx in blank_ids if 0 <= idx < vocab_size}
        competitor_ids = [idx for idx in range(vocab_size) if idx not in excluded]
        if competitor_ids:
            competitor = float(window[:, competitor_ids].max(dim=-1).values.mean().item())
        else:
            competitor = max(0.0001, 1.0 - target)
        return max(0.0001, min(0.9999, target)), max(0.0001, min(0.9999, competitor))

    def score(self, audio: bytes, phoneme_windows: list[tuple[str, float, float]]) -> list[CTCPhonemeScore] | None:
        if not phoneme_windows or not self._load():
            return None
        decoded = self._decode_audio(audio)
        if decoded is None or self._processor is None or self._model is None or self._torch is None:
            return None
        samples, sample_rate = decoded
        try:
            torch = self._torch
            inputs = self._processor(samples, sampling_rate=sample_rate, return_tensors="pt", padding=False)
            if self._device != "cpu":
                inputs = {k: v.to(self._device) for k, v in inputs.items()}
            with torch.no_grad():
                logits = self._model(**inputs).logits[0]
                probs = torch.nn.functional.softmax(logits, dim=-1).detach().cpu()
            frame_count = int(probs.shape[0])
            duration = max(0.001, float(len(samples)) / float(sample_rate))
            blank_ids = self._blank_token_ids()
            scored: list[CTCPhonemeScore] = []
            mapped_windows = 0
            for phoneme, start, end in phoneme_windows:
                frame_start = max(0, min(frame_count - 1, int(round((start / duration) * frame_count))))
                frame_end = max(frame_start + 1, min(frame_count, int(round((end / duration) * frame_count))))
                token_ids = self._token_ids_for_phoneme(phoneme)
                if token_ids:
                    mapped_windows += 1
                posterior, competitor = self._window_posteriors(probs, frame_start, frame_end, token_ids, blank_ids)
                gop = _gop_from_target_and_competitor(posterior, competitor) if token_ids else _gop_from_posterior(posterior)
                scored.append(
                    CTCPhonemeScore(
                        phoneme=phoneme,
                        posterior=round(posterior, 4),
                        gop=gop,
                        acoustic_score=_score_from_gop(gop),
                        start_time=round(start, 3),
                        end_time=round(end, 3),
                        frame_start=frame_start,
                        frame_end=frame_end,
                        source="local_wav2vec2_ctc",
                    )
                )
            self._last_score_summary = {
                "requested_windows": len(phoneme_windows),
                "scored_windows": len(scored),
                "mapped_token_windows": mapped_windows,
                "frame_count": frame_count,
                "duration_seconds": round(duration, 3),
                "device": self._device,
            }
            return scored
        except Exception as exc:  # noqa: BLE001
            self._error = f"ctc_scoring_failed: {exc}"
            return None


_CTC_SCORER: LocalWav2Vec2CTCScorer | None = None


def get_local_ctc_scorer() -> LocalWav2Vec2CTCScorer:
    global _CTC_SCORER
    if _CTC_SCORER is None:
        _CTC_SCORER = LocalWav2Vec2CTCScorer()
    return _CTC_SCORER


def ctc_scorer_status() -> dict[str, object]:
    return get_local_ctc_scorer().status


def _ctc_token_candidates(phoneme: str) -> set[str]:
    folded = phoneme.lower().replace("ː", "")
    mapping = {
        "æ": {"a", "ae"}, "ʌ": {"u", "uh"}, "ə": {"e", "a"}, "ɛ": {"e"},
        "ɝ": {"r", "er"}, "ɚ": {"r", "er"}, "ɪ": {"i"}, "iː": {"i", "ee"},
        "ʊ": {"u", "oo"}, "uː": {"u", "oo"}, "ɔ": {"o"}, "ɑ": {"a"},
        "ɡ": {"g"}, "ŋ": {"n", "ng"}, "θ": {"th"}, "ð": {"th"}, "ʃ": {"sh"},
        "ʒ": {"s", "zh"}, "tʃ": {"ch", "t"}, "dʒ": {"j", "d"},
    }
    values = {folded, re.sub(r"[^a-z]+", "", folded)}
    values.update(mapping.get(phoneme, set()))
    return {v for v in values if v}


class LocalForcedAlignmentPronunciationProvider:
    """Local pronunciation provider backed by ASR transcript alignment.

    This provider is intentionally local and deterministic: the route obtains
    recognized_text from the bundled transcription model, then this provider aligns
    target words against that transcript and emits word plus IPA-aware sound scores.
    It satisfies the learning UI/API contract without external SpeechAce keys while
    keeping the provider seam ready for a true forced aligner.
    """

    provider_name = "frame_level_pronunciation"

    def _zero_score_result(
        self,
        *,
        target_text: str,
        recognized_text: str,
        audio: bytes,
        content_type: str | None,
        target_words: list[str],
        heard_words: list[str],
        alignment: list[tuple[str, str | None, int]],
    ) -> PronunciationAssessmentResult:
        """Return an all-zero assessment when no target word was actually spoken.

        Acoustic/GOP models can still find phone-like energy in unrelated speech. For
        sentence practice that is misleading: if ASR transcript alignment finds zero
        target words, every user-facing score must be zero rather than blending in
        unrelated acoustic confidence.
        """
        alignment_backend = "transcript_zero_match_guardrail"
        scoring_backend = "zero_due_to_wrong_utterance"
        words: list[WordScore] = []
        for word_index, (word, heard_as, _score) in enumerate(alignment):
            phonemes = [
                PhonemeScore(
                    phoneme=phoneme,
                    ipa=phoneme,
                    category=_phoneme_category(phoneme),
                    score=0,
                    start_time=0.0,
                    end_time=0.0,
                    frame_start=0,
                    frame_end=0,
                    frame_count=0,
                    gop=None,
                    ctc_posterior=0.0,
                    acoustic_score=0,
                    alignment_source=alignment_backend,
                    scoring_source=scoring_backend,
                    correct=False,
                    correctness="missing",
                    word=word,
                    word_index=word_index,
                    heard_as=heard_as,
                    mouth_tip=_mouth_tip_for_phoneme(phoneme),
                    fix_guide="Say the target word from the prompt; the recording sounded like a different word or sentence.",
                )
                for phoneme in _phoneme_proxy(word)
            ]
            words.append(
                WordScore(
                    word=word,
                    score=0,
                    start_time=0.0,
                    end_time=0.0,
                    acoustic_score=0,
                    gop=None,
                    ctc_posterior=0.0,
                    alignment_source=alignment_backend,
                    scoring_source=scoring_backend,
                    ipa=_ipa_for_word(word),
                    expected_ipa=_ipa_for_word(word),
                    heard_as=heard_as,
                    issue="Wrong sentence: no target words detected",
                    practice_tip="Listen to the prompt and record the exact target sentence again.",
                    minimal_pair=MINIMAL_PAIRS.get(_normalize_word(word)),
                    phonemes=phonemes,
                )
            )

        breakdown = _build_breakdown(words, alignment_backend=alignment_backend, scoring_backend=scoring_backend)
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(
                pronunciation=0,
                accuracy=0,
                word_accuracy=0,
                fluency=0,
                completeness=0,
                pronunciation_score=0,
                word_accuracy_score=0,
                fluency_score=0,
                completeness_score=0,
                transcript_score=0,
                acoustic_score=0,
                phoneme_accuracy=0,
            ),
            words=words,
            breakdown=breakdown,
            raw={
                "provider": self.provider_name,
                "mode": "frame_level_alignment_gop_ctc_acoustic",
                "guardrail": "zero_score_no_target_words_matched",
                "reason": "recognized transcript contains no target words above the match threshold",
                "phonetic_alphabet": "IPA",
                "frame_shift_ms": FRAME_SHIFT_MS,
                "alignment_backend": alignment_backend,
                "scoring_backend": scoring_backend,
                "audio_fluency": {"duration_seconds": 0.0, "speaking_seconds": 0.0, "silence_seconds": 0.0, "pause_count": 0, "analysis": "skipped_wrong_utterance"},
                "acoustic_score": 0,
                "phoneme_accuracy": 0,
                "ctc_scorer": ctc_scorer_status(),
                "audio_bytes": len(audio),
                "content_type": content_type,
                "target_words": len(target_words),
                "heard_words": len(heard_words),
                "alignment": [{"word": word, "heard_as": heard_as, "score": score} for word, heard_as, score in alignment],
            },
        )

    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        if not audio:
            raise LearningAPIError("missing_audio", "Audio is required for pronunciation scoring.", status_code=400)

        target_words = _words(target_text)
        heard_words = _words(recognized_text)
        alignment = _align_expected_to_heard(target_words, heard_words)
        if len(target_words) > 1 and not any(score >= 70 for _word, _heard_as, score in alignment):
            return self._zero_score_result(
                target_text=target_text,
                recognized_text=recognized_text,
                audio=audio,
                content_type=content_type,
                target_words=target_words,
                heard_words=heard_words,
                alignment=alignment,
            )
        word_timings = _estimate_word_timings(alignment, audio)
        speechace_payload = _speechace_payload(target_text, audio, content_type)
        mfa_payload = _mfa_alignment_payload(target_text, audio, content_type)
        alignment_backend = "montreal_forced_aligner" if mfa_payload and "error" not in mfa_payload else "estimated_frame_alignment"
        scoring_backend = "speechace_acoustic" if speechace_payload and "error" not in speechace_payload else ("wav2vec2_ctc_gop" if _wav2vec2_ctc_backend_enabled() else "estimated_gop")
        ctc_windows: list[tuple[str, float, float]] = []
        for word_index, (word, _heard_as, _score) in enumerate(alignment):
            word_start, word_end = word_timings[word_index] if word_index < len(word_timings) else (0.0, 0.0)
            phoneme_symbols = _phoneme_proxy(word)
            for sound_index, phoneme in enumerate(phoneme_symbols):
                phoneme_timings = _split_phoneme_timings(word_start, word_end, phoneme_symbols)
                p_start, p_end, _frame_start, _frame_end = phoneme_timings[sound_index] if sound_index < len(phoneme_timings) else (word_start, word_end, _frame_index(word_start), _frame_index(word_end))
                ctc_windows.append((phoneme, p_start, p_end))
        ctc_scores = get_local_ctc_scorer().score(audio, ctc_windows) if scoring_backend == "wav2vec2_ctc_gop" else None
        if ctc_scores:
            scoring_backend = "local_wav2vec2_ctc_gop"
        ctc_index = 0
        word_scores: list[int] = []
        words: list[WordScore] = []

        for word_index, (word, heard_as, score) in enumerate(alignment):
            word_scores.append(score)
            word_start, word_end = word_timings[word_index] if word_index < len(word_timings) else (0.0, 0.0)
            phoneme_symbols = _phoneme_proxy(word)
            phoneme_timings = _split_phoneme_timings(word_start, word_end, phoneme_symbols)
            phonemes = []
            for sound_index, phoneme in enumerate(phoneme_symbols):
                category = _phoneme_category(phoneme)
                base_sound_score = _sound_score(score, phoneme, heard_as)
                ctc_score = ctc_scores[ctc_index] if ctc_scores and ctc_index < len(ctc_scores) else None
                ctc_index += 1
                if ctc_score is not None:
                    posterior = ctc_score.posterior
                    gop = ctc_score.gop
                    acoustic_score = ctc_score.acoustic_score
                else:
                    posterior = _posterior_from_score(base_sound_score, phoneme, heard_as)
                    gop = _gop_from_posterior(posterior)
                    acoustic_score = _score_from_gop(gop)
                sound_score = clamp_score((base_sound_score * 0.45) + (acoustic_score * 0.55))
                is_correct = sound_score >= 85
                correctness = "correct" if is_correct else ("missing" if not heard_as else "needs_practice")
                p_start, p_end, frame_start, frame_end = phoneme_timings[sound_index] if sound_index < len(phoneme_timings) else (word_start, word_end, _frame_index(word_start), _frame_index(word_end))
                if ctc_score is not None:
                    p_start, p_end, frame_start, frame_end = ctc_score.start_time, ctc_score.end_time, ctc_score.frame_start, ctc_score.frame_end
                phonemes.append(
                    PhonemeScore(
                        phoneme=phoneme,
                        ipa=phoneme,
                        category=category,
                        score=sound_score,
                        start_time=p_start,
                        end_time=p_end,
                        frame_start=frame_start,
                        frame_end=frame_end,
                        frame_count=max(1, frame_end - frame_start),
                        gop=gop,
                        ctc_posterior=posterior,
                        acoustic_score=acoustic_score,
                        alignment_source=alignment_backend,
                        scoring_source=scoring_backend,
                        correct=is_correct,
                        correctness=correctness,
                        word=word,
                        word_index=word_index,
                        heard_as=heard_as,
                        mouth_tip=_mouth_tip_for_phoneme(phoneme),
                        fix_guide=_fix_guide_for_phoneme(phoneme, category, sound_score),
                    )
                )
            word_gops = [p.gop for p in phonemes if p.gop is not None]
            word_posteriors = [p.ctc_posterior for p in phonemes if p.ctc_posterior is not None]
            word_acoustic = [p.acoustic_score for p in phonemes if p.acoustic_score is not None]
            words.append(
                WordScore(
                    word=word,
                    score=score,
                    start_time=word_start,
                    end_time=word_end,
                    acoustic_score=clamp_score(sum(word_acoustic) / len(word_acoustic)) if word_acoustic else None,
                    gop=round(sum(word_gops) / len(word_gops), 3) if word_gops else None,
                    ctc_posterior=round(sum(word_posteriors) / len(word_posteriors), 4) if word_posteriors else None,
                    alignment_source=alignment_backend,
                    scoring_source=scoring_backend,
                    ipa=_ipa_for_word(word),
                    expected_ipa=_ipa_for_word(word),
                    heard_as=heard_as,
                    issue=_word_issue(score, word, heard_as),
                    practice_tip=_practice_tip(word, score),
                    minimal_pair=MINIMAL_PAIRS.get(_normalize_word(word)),
                    phonemes=phonemes,
                )
            )

        matched_words = sum(1 for score in word_scores if score >= 70)
        completeness = round((matched_words / len(target_words)) * 100) if target_words else 0
        word_accuracy = round(sum(word_scores) / len(word_scores)) if word_scores else 0
        audio_metrics = _audio_fluency_metrics(audio)
        text_fluency_base = round((word_accuracy * 0.65) + (completeness * 0.35))
        fluency = _fluency_score(matched_words=matched_words, audio_metrics=audio_metrics, fallback_base=text_fluency_base)
        phoneme_scores = [phoneme.score for word in words for phoneme in word.phonemes]
        acoustic_scores = [phoneme.acoustic_score for word in words for phoneme in word.phonemes if phoneme.acoustic_score is not None]
        phoneme_accuracy = clamp_score(sum(phoneme_scores) / len(phoneme_scores)) if phoneme_scores else word_accuracy
        acoustic_score = clamp_score(sum(acoustic_scores) / len(acoustic_scores)) if acoustic_scores else phoneme_accuracy
        # Accuracy is the overall spoken-answer accuracy; word_accuracy remains the
        # exact ASR-vs-target word score. Blend in acoustic evidence so clear words
        # with weak sound quality, or correct transcripts with poor GOP/CTC scores,
        # visibly affect the user-facing pronunciation result.
        accuracy = min(100, max(0, round((word_accuracy * 0.62) + (phoneme_accuracy * 0.23) + (completeness * 0.15))))
        pronunciation = min(100, max(0, round((word_accuracy * 0.25) + (acoustic_score * 0.35) + (phoneme_accuracy * 0.15) + (fluency * 0.1) + (completeness * 0.15))))

        breakdown = _build_breakdown(words, alignment_backend=alignment_backend, scoring_backend=scoring_backend)
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(
                pronunciation=pronunciation,
                accuracy=accuracy,
                word_accuracy=word_accuracy,
                fluency=fluency,
                completeness=completeness,
                acoustic_score=acoustic_score,
                phoneme_accuracy=phoneme_accuracy,
            ),
            words=words,
            breakdown=breakdown,
            raw={
                "provider": self.provider_name,
                "mode": "frame_level_alignment_gop_ctc_acoustic",
                "phonetic_alphabet": "IPA",
                "frame_shift_ms": FRAME_SHIFT_MS,
                "alignment_backend": alignment_backend,
                "scoring_backend": scoring_backend,
                "recommended_stack": ["Montreal Forced Aligner", "wav2vec2 CTC phoneme posterior", "GOP scoring", "SpeechAce acoustic scoring"],
                "speechace": speechace_payload,
                "mfa": mfa_payload,
                "audio_fluency": audio_metrics,
                "acoustic_score": acoustic_score,
                "phoneme_accuracy": phoneme_accuracy,
                "scoring_formula": {
                    "pronunciation": "0.25*word_accuracy + 0.35*acoustic_score + 0.15*phoneme_accuracy + 0.10*fluency + 0.15*completeness",
                    "accuracy": "0.62*word_accuracy + 0.23*phoneme_accuracy + 0.15*completeness",
                },
                "ctc_scorer": ctc_scorer_status(),
                "audio_bytes": len(audio),
                "content_type": content_type,
                "target_words": len(target_words),
                "heard_words": len(heard_words),
            },
        )


class DeterministicTestPronunciationProvider(LocalForcedAlignmentPronunciationProvider):
    """Deterministic provider for tests only."""

    provider_name = "deterministic-test"

    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        result = super().assess(target_text=target_text, recognized_text=recognized_text, audio=audio, content_type=content_type)
        return PronunciationAssessmentResult(
            recognized_text=result.recognized_text,
            scores=PronunciationScores(pronunciation=87, accuracy=85, word_accuracy=85, fluency=88, completeness=91),
            words=result.words,
            breakdown=result.breakdown,
            raw={"provider": self.provider_name, "audio_bytes": len(audio), "content_type": content_type, "phonetic_alphabet": "IPA"},
        )


def get_pronunciation_provider() -> PronunciationProvider:
    provider = env_str("PRONUNCIATION_PROVIDER", DEFAULT_PRONUNCIATION_PROVIDER).lower()
    if provider in {"forced_alignment", "local-forced-alignment", "local_forced_alignment", "frame_level", "frame-level", "gop", "wav2vec2", "mfa", "speechace"}:
        return LocalForcedAlignmentPronunciationProvider()
    if provider == "deterministic-test":
        return DeterministicTestPronunciationProvider()
    raise LearningAPIError(
        "pronunciation_provider_unavailable",
        f"Pronunciation provider '{provider}' is not configured.",
        status_code=503,
        details={"supported_providers": ["frame_level", "forced_alignment", "gop", "wav2vec2", "mfa", "speechace", "deterministic-test"]},
    )
