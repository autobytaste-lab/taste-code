"""Assessment route handlers for the Pronunciation Local API."""

from __future__ import annotations

import base64

from fastapi import APIRouter, HTTPException
from fastapi.responses import JSONResponse

from pronunciation_api.assessment_service import assess_transcript
from pronunciation_api.requests import AssessmentRequest, TranscriptAssessmentRequest
from pronunciation_api.responses import PRONUNCIATION_API_TEST_DATA, SPEAKING_AUDIO_CLONED_TEST_DATA, PRAISE_BY_BAND
from pronunciation_api.transcription_service import transcribe_bytes

router = APIRouter()


@router.post("/assess")
async def assess_audio(req: AssessmentRequest) -> JSONResponse:
    try:
        audio = base64.b64decode(req.audio_base64)
    except Exception as exc:
        raise HTTPException(status_code=400, detail=f"invalid base64 audio: {exc}") from exc
    transcription = transcribe_bytes(audio, req.content_type)
    assessment = assess_transcript(req.expected_text, str(transcription.get("text", "")), req.language)
    assessment["model"] = transcription.get("model")
    assessment["model_source"] = transcription.get("model_source")
    assessment["audio_normalization"] = transcription.get("audio_normalization")
    assessment["raw_model_response"] = transcription.get("raw")
    return JSONResponse(assessment)


@router.post("/assess-transcript")
def assess_transcript_endpoint(req: TranscriptAssessmentRequest) -> dict:
    return assess_transcript(req.expected_text, req.recognized_text, req.language)


@router.get("/test-data")
def pronunciation_test_data() -> dict:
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
