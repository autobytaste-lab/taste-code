"""Assessment service for the Pronunciation Local API.

Handles transcript assessment, word similarity, phoneme proxy scoring,
and IDA (Insertion/Deletion/Alteration) analysis.
"""

from __future__ import annotations

import re
from difflib import SequenceMatcher
from typing import Any

from fastapi import HTTPException

from pronunciation_api.responses import PRAISE_BY_BAND

_WORD_RE = re.compile(r"[\w']+", re.UNICODE)

_LETTER_PRONUNCIATION_ALIASES: dict[str, set[str]] = {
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


def _normalize_words(text: str) -> list[str]:
    return [match.group(0).lower() for match in _WORD_RE.finditer(text)]


def _phoneme_proxy(word: str) -> list[str]:
    """Return a deterministic phoneme-like breakdown for UI highlighting/tests."""
    lowered = re.sub(r"[^a-z']+", "", word.lower())
    if not lowered:
        return []
    units: list[str] = []
    i = 0
    digraphs = {"th", "sh", "ch", "ph", "wh", "ng", "ck", "ee", "oo", "ai", "ay", "ea", "oa", "ou", "oi", "oy"}
    while i < len(lowered):
        pair = lowered[i: i + 2]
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
            phonetic = 0.78 if is_letter_comparison else 1.0
        elif is_letter_comparison:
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
    """Assess pronunciation by comparing expected and recognized text."""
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
        "incorrect": [item["expected_word"] for item in word_details if item["status"] != "correct"],
        "missing_words": [item["expected_word"] for item in word_details if item["status"] == "missing"],
        "unexpected_words": unexpected_words,
        "word_highlights": word_details,
        "phoneme_details": word_details,
        "ida_analysis": ida_analysis,
        "ida_details": ida_analysis["details"],
        "requirements_source": "Google Sheet LMS.P3.1.2 Chấm phát âm",
    }
