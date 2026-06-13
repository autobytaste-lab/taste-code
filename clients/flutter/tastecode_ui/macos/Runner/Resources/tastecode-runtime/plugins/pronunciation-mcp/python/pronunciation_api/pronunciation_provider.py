from __future__ import annotations

import os
import re
from dataclasses import dataclass
from difflib import SequenceMatcher
from typing import Protocol

from pronunciation_api.errors import LearningAPIError
from pronunciation_api.learning_models import PhonemeScore, PronunciationBreakdown, PronunciationScores, SoundGroupSummary, WordScore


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


def _build_breakdown(words: list[WordScore]) -> PronunciationBreakdown:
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
    return PronunciationBreakdown(words=words, sentence_phonemes=all_sounds, vowels=vowel_summary, consonants=consonant_summary, overall_guide=overall)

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


def _best_heard_word(target_word: str, heard_words: list[str]) -> tuple[str | None, int]:
    normalized = _normalize_word(target_word)
    if not normalized or not heard_words:
        return None, 0
    scored = [(_normalize_word(heard_word), _similarity(normalized, _normalize_word(heard_word))) for heard_word in heard_words]
    heard, score = max(scored, key=lambda item: item[1])
    return heard or None, score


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


class LocalForcedAlignmentPronunciationProvider:
    """Local pronunciation provider backed by ASR transcript alignment.

    This provider is intentionally local and deterministic: the route obtains
    recognized_text from the bundled transcription model, then this provider aligns
    target words against that transcript and emits word plus IPA-aware sound scores.
    It satisfies the learning UI/API contract without external SpeechAce keys while
    keeping the provider seam ready for a true forced aligner.
    """

    provider_name = "forced_alignment"

    def assess(self, *, target_text: str, recognized_text: str, audio: bytes, content_type: str | None) -> PronunciationAssessmentResult:
        if not audio:
            raise LearningAPIError("missing_audio", "Audio is required for pronunciation scoring.", status_code=400)

        target_words = _words(target_text)
        heard_words = _words(recognized_text)
        word_scores: list[int] = []
        words: list[WordScore] = []

        for word_index, word in enumerate(target_words):
            heard_as, score = _best_heard_word(word, heard_words)
            word_scores.append(score)
            phonemes = []
            for phoneme in _phoneme_proxy(word):
                category = _phoneme_category(phoneme)
                sound_score = _sound_score(score, phoneme, heard_as)
                is_correct = sound_score >= 85
                correctness = "correct" if is_correct else ("missing" if not heard_as else "needs_practice")
                phonemes.append(
                    PhonemeScore(
                        phoneme=phoneme,
                        ipa=phoneme,
                        category=category,
                        score=sound_score,
                        correct=is_correct,
                        correctness=correctness,
                        word=word,
                        word_index=word_index,
                        heard_as=heard_as,
                        mouth_tip=_mouth_tip_for_phoneme(phoneme),
                        fix_guide=_fix_guide_for_phoneme(phoneme, category, sound_score),
                    )
                )
            words.append(
                WordScore(
                    word=word,
                    score=score,
                    ipa=_ipa_for_word(word),
                    expected_ipa=_ipa_for_word(word),
                    heard_as=heard_as,
                    issue=_word_issue(score, word, heard_as),
                    practice_tip=_practice_tip(word, score),
                    minimal_pair=MINIMAL_PAIRS.get(_normalize_word(word)),
                    phonemes=phonemes,
                )
            )

        completeness = round((sum(1 for score in word_scores if score >= 70) / len(target_words)) * 100) if target_words else 0
        accuracy = round(sum(word_scores) / len(word_scores)) if word_scores else 0
        fluency = min(100, max(0, round((accuracy * 0.7) + (completeness * 0.3))))
        pronunciation = min(100, max(0, round((accuracy * 0.6) + (fluency * 0.2) + (completeness * 0.2))))

        breakdown = _build_breakdown(words)
        return PronunciationAssessmentResult(
            recognized_text=recognized_text,
            scores=PronunciationScores(
                pronunciation=pronunciation,
                accuracy=accuracy,
                fluency=fluency,
                completeness=completeness,
            ),
            words=words,
            breakdown=breakdown,
            raw={
                "provider": self.provider_name,
                "mode": "asr_transcript_alignment_ipa_aware",
                "phonetic_alphabet": "IPA",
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
            scores=PronunciationScores(pronunciation=87, accuracy=85, fluency=88, completeness=91),
            words=result.words,
            breakdown=result.breakdown,
            raw={"provider": self.provider_name, "audio_bytes": len(audio), "content_type": content_type, "phonetic_alphabet": "IPA"},
        )


def get_pronunciation_provider() -> PronunciationProvider:
    provider = os.getenv("PRONUNCIATION_PROVIDER", "forced_alignment").strip().lower()
    if provider in {"forced_alignment", "local-forced-alignment", "local_forced_alignment"}:
        return LocalForcedAlignmentPronunciationProvider()
    if provider == "deterministic-test":
        return DeterministicTestPronunciationProvider()
    raise LearningAPIError(
        "pronunciation_provider_unavailable",
        f"Pronunciation provider '{provider}' is not configured.",
        status_code=503,
        details={"supported_providers": ["forced_alignment", "deterministic-test"]},
    )
