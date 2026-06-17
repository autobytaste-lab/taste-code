"""Response data structures, test data, and fixtures for the Pronunciation Local API."""

from __future__ import annotations

from typing import Any

PRAISE_BY_BAND: dict[str, list[str]] = {
    "try_again": ["Try again!", "One more time!", "Keep going!"],
    "almost_there": ["Almost there!", "So close!", "You can do better!", "Keep it up!"],
    "excellent": ["Excellent!", "Natural!", "Brilliant!"],
}

# Requirement source: public LMS phase sheet row LMS.P3.1.2 "Chấm phát âm".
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
# Source sheet: "Speaking. Language confidence".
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
]
