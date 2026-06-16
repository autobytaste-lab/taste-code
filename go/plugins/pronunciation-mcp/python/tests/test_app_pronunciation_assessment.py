"""Tests for pronunciation assessment contract (LMS.P3.1.2)."""

from __future__ import annotations

import base64

import pytest
from fastapi.testclient import TestClient

from pronunciation_api import app as pronunciation_app
from pronunciation_api.assessment_service import assess_transcript, _normalize_words
from pronunciation_api.responses import PRONUNCIATION_API_TEST_DATA, SPEAKING_AUDIO_CLONED_TEST_DATA
from pronunciation_api.transcription_service import transcribe_bytes
from pronunciation_api.health import diagnostic_health_payload


def test_sheet_test_data_endpoint_exposes_pronunciation_contract() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.get("/test-data")

    assert response.status_code == 200
    payload = response.json()
    assert payload["source"] == "Google Sheet LMS.P3.1.2 Chấm phát âm"
    assert payload["requirements"]["phoneme_level_accuracy"] is True
    assert payload["requirements"]["color_highlighting"] == {
        "0-50": "red",
        "51-80": "yellow",
        "81-100": "green",
    }
    assert {case["expected_band"] for case in payload["cases"]} == {
        "try_again",
        "almost_there",
        "excellent",
    }
    speaking_cases = payload["speaking_audio_cases"]
    assert len(speaking_cases) == len(SPEAKING_AUDIO_CLONED_TEST_DATA)
    assert {case["source_sheet"] for case in speaking_cases} == {
        "Speaking. Speechace",
        "Speaking. Language confidence",
    }
    assert all(case["input_audio_url"].startswith("https://cdn-stg1.xlms.vn/") for case in speaking_cases)
    assert {case["content_type"] for case in speaking_cases} == {"audio/wav", "audio/webm"}


@pytest.mark.parametrize("case", PRONUNCIATION_API_TEST_DATA, ids=lambda case: case["id"])
def test_assess_transcript_matches_sheet_test_data(case: dict[str, object]) -> None:
    assessment = assess_transcript(
        str(case["expected_text"]),
        str(case["recognized_text"]),
    )
    low, high = case["expected_score_range"]

    assert low <= assessment["score"] <= high
    assert assessment["score_percent"] == assessment["score"]
    assert assessment["band"] == case["expected_band"]
    assert assessment["highlight_color"] == case["expected_color"]
    assert assessment["praise_options"] == case["expected_messages"]
    assert assessment["praise"] in case["expected_messages"]
    assert assessment["requirements_source"] == "Google Sheet LMS.P3.1.2 Chấm phát âm"
    assert len(assessment["word_highlights"]) == len(_normalize_words(str(case["expected_text"])))
    assert assessment["phoneme_details"] == assessment["word_highlights"]
    assert all("expected_phonemes" in item for item in assessment["phoneme_details"])
    assert assessment["ida_analysis"]["name"] == "IDA"
    assert assessment["ida_analysis"]["total_errors"] == len(assessment["ida_details"])


@pytest.mark.parametrize("case", SPEAKING_AUDIO_CLONED_TEST_DATA, ids=lambda case: case["id"])
def test_cloned_speaking_audio_rows_assess_like_uploaded_data(case: dict[str, object]) -> None:
    assessment = assess_transcript(
        str(case["expected_text"]),
        str(case["transcript"]),
    )
    low, high = case["expected_local_score_range"]

    assert str(case["source_sheet"]).startswith("Speaking.")
    assert str(case["input_audio_url"]).startswith("https://cdn-stg1.xlms.vn/homework-audio/")
    assert case["content_type"] in {"audio/wav", "audio/webm"}
    assert low <= assessment["score"] <= high
    assert assessment["band"] == case["expected_local_band"]
    assert assessment["highlight_color"] == case["expected_local_color"]
    assert assessment["expected_text"] == case["expected_text"]
    assert assessment["recognized_text"] == case["transcript"]
    assert assessment["phoneme_details"] == assessment["word_highlights"]


def test_assess_audio_endpoint_can_clone_uploaded_speaking_audio_metadata(monkeypatch: pytest.MonkeyPatch) -> None:
    client = TestClient(pronunciation_app.app)
    case = next(item for item in SPEAKING_AUDIO_CLONED_TEST_DATA if item["id"] == "speaking-lc-7180-dd-pass")

    def fake_transcribe(audio: bytes, content_type: str | None = None) -> dict[str, object]:
        assert audio == b"cloned-uploaded-audio-bytes"
        assert content_type == case["content_type"]
        return {
            "text": case["transcript"],
            "model": "test-model",
            "model_source": "test-source",
            "audio_normalization": "original",
            "raw": {
                "text": case["transcript"],
                "fixture_id": case["id"],
                "input_audio_url": case["input_audio_url"],
            },
        }

    monkeypatch.setattr("pronunciation_api.assessment.transcribe_bytes", fake_transcribe)

    response = client.post(
        "/assess",
        json={
            "audio_base64": base64.b64encode(b"cloned-uploaded-audio-bytes").decode("ascii"),
            "content_type": case["content_type"],
            "expected_text": case["expected_text"],
            "language": "en-US",
        },
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["band"] == case["expected_local_band"]
    assert payload["highlight_color"] == case["expected_local_color"]
    assert payload["raw_model_response"]["fixture_id"] == case["id"]
    assert payload["raw_model_response"]["input_audio_url"] == case["input_audio_url"]


def test_assess_transcript_endpoint_returns_highlights_and_praise() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post(
        "/assess-transcript",
        json={"expected_text": "The sun is shining today", "recognized_text": "the sun shining", "language": "en-US"},
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["band"] == "almost_there"
    assert payload["highlight_color"] == "yellow"
    assert payload["language"] == "en-US"
    assert payload["missing_words"] == ["is", "today"]
    assert payload["word_highlights"][0]["expected_phonemes"]
    assert payload["ida_analysis"]["counts"]["deletions"] == 2
    assert payload["ida_analysis"]["legend"]["alteration"]


def test_assess_audio_endpoint_combines_transcription_and_assessment(monkeypatch: pytest.MonkeyPatch) -> None:
    client = TestClient(pronunciation_app.app)

    def fake_transcribe(audio: bytes, content_type: str | None = None) -> dict[str, object]:
        assert audio == b"fake-wave"
        assert content_type == "audio/wav"
        return {
            "text": "the sun is shining today",
            "model": "test-model",
            "model_source": "test-source",
            "audio_normalization": "original",
            "raw": {"text": "the sun is shining today"},
        }

    monkeypatch.setattr("pronunciation_api.assessment.transcribe_bytes", fake_transcribe)

    response = client.post(
        "/assess",
        json={
            "audio_base64": base64.b64encode(b"fake-wave").decode("ascii"),
            "content_type": "audio/wav",
            "expected_text": "The sun is shining today",
        },
    )

    assert response.status_code == 200
    payload = response.json()
    assert payload["score"] == 100
    assert payload["band"] == "excellent"
    assert payload["highlight_color"] == "green"
    assert payload["model"] == "test-model"
    assert payload["model_source"] == "test-source"
    assert payload["audio_normalization"] == "original"
    assert payload["raw_model_response"] == {"text": "the sun is shining today"}


def test_assess_transcript_requires_expected_text() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.post("/assess-transcript", json={"expected_text": "", "recognized_text": "hello"})

    assert response.status_code == 400
    assert "expected_text" in response.json()["detail"]


def test_letter_prompt_matches_phonetic_model_output() -> None:
    assessment = assess_transcript("Dd", "dʒi")

    assert 51 <= assessment["score"] <= 80
    assert assessment["band"] == "almost_there"
    assert assessment["word_highlights"][0]["status"] == "partial"
    assert assessment["unexpected_words"] == []


def test_health_reports_local_open_source_scorer_status() -> None:
    client = TestClient(pronunciation_app.app)

    response = client.get("/health")

    assert response.status_code == 200
    payload = diagnostic_health_payload()
    assert payload["recommended_open_source_stack"]["alignment_model_id"]
    assert payload["local_ctc_scorer"]["model_id"]
    assert payload["local_ctc_scorer"]["model_dir"]
    assert "pronunciation_score" in payload["required_score_fields"]
