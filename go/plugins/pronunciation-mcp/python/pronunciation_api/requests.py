"""Pydantic request models for the Pronunciation Local API."""

from __future__ import annotations

from pydantic import BaseModel


class Base64AudioRequest(BaseModel):
    """Request containing base64-encoded audio data."""

    audio_base64: str
    content_type: str | None = None


class AssessmentRequest(Base64AudioRequest):
    """Request to assess pronunciation from audio."""

    expected_text: str
    language: str | None = None


class TranscriptAssessmentRequest(BaseModel):
    """Request to assess pronunciation from a transcript pair."""

    expected_text: str
    recognized_text: str
    language: str | None = None
