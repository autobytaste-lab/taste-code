"""Transcription and OpenAI-compatible route handlers for the Pronunciation Local API."""

from __future__ import annotations

import base64

from fastapi import APIRouter, File, HTTPException, Request, UploadFile
from fastapi.responses import JSONResponse

from pronunciation_api.requests import Base64AudioRequest
from pronunciation_api.transcription_service import transcribe_bytes

router = APIRouter()


@router.post("/transcribe")
async def transcribe_raw(request: Request) -> JSONResponse:
    content_type = request.headers.get("content-type", "")
    if content_type.startswith("application/json"):
        body = await request.json()
        try:
            req = Base64AudioRequest.model_validate(body)
            audio = base64.b64decode(req.audio_base64)
            if req.content_type:
                content_type = req.content_type
        except Exception as exc:
            raise HTTPException(status_code=400, detail=f"invalid JSON/base64 audio: {exc}") from exc
    else:
        audio = await request.body()
    return JSONResponse(transcribe_bytes(audio, content_type))


@router.post("/v1/audio/transcriptions")
async def openai_style_transcription(file: UploadFile = File(...)) -> JSONResponse:
    audio = await file.read()
    return JSONResponse(transcribe_bytes(audio, file.content_type))
