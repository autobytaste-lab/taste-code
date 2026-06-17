"""Pronunciation Local API — FastAPI assembly.

Imports service modules and route handlers to compose the application.
"""

from __future__ import annotations

import traceback
from pathlib import Path
from typing import Any

from fastapi import FastAPI, Request
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse

from pronunciation_api.assessment import router as assessment_router
from pronunciation_api.health import router as health_router
from pronunciation_api.transcription import router as transcription_router
from pronunciation_api.transcription_service import (
    DIAGNOSTICS_ENABLED,
    PRELOAD_MODEL,
    API_SOURCE_FILE,
    transcribe_bytes,
    warm_model,
)
from pronunciation_api.json_config import env_str, DEFAULT_CORS_ORIGINS

app = FastAPI(title="Pronunciation Local API", version="0.1.0")

cors_origins = [
    origin.strip()
    for origin in env_str("LEARNING_CORS_ORIGINS", DEFAULT_CORS_ORIGINS).split(",")
    if origin.strip()
]
app.add_middleware(
    CORSMiddleware,
    allow_origins=cors_origins,
    allow_credentials=False,
    allow_methods=["*"],
    allow_headers=["*"],
)

app.state.transcribe_bytes = transcribe_bytes

app.include_router(health_router)
app.include_router(transcription_router)
app.include_router(assessment_router)

# Keep learning_routes on its /v1/learning prefix
from pronunciation_api.learning_routes import router as learning_router  # noqa: E402

app.include_router(learning_router)


@app.on_event("startup")
async def preload_model_on_startup() -> None:
    if PRELOAD_MODEL:
        warm_model()


@app.exception_handler(Exception)
async def unexpected_exception_handler(_request: Request, exc: Exception) -> JSONResponse:
    content: dict[str, Any] = {"error": "TRANSCRIPTION_FAILED", "detail": "internal transcription error"}
    if DIAGNOSTICS_ENABLED:
        content.update({
            "detail": str(exc),
            "exception_type": type(exc).__name__,
            "source_file": API_SOURCE_FILE,
            "traceback": traceback.format_exception_only(type(exc), exc),
        })
    return JSONResponse(status_code=500, content=content)


def main() -> None:
    import uvicorn

    from pronunciation_api.json_config import env_int, env_str

    host = env_str("PRONUNCIATION_API_HOST", "127.0.0.1")
    port = env_int("PRONUNCIATION_API_PORT", 18765)
    uvicorn.run("pronunciation_api.app:app", host=host, port=port, reload=False)


if __name__ == "__main__":
    main()
