from __future__ import annotations

import base64
import io
import os
import tempfile
from pathlib import Path
from typing import Any

import torch
from fastapi import FastAPI, File, HTTPException, Request, UploadFile
from fastapi.responses import JSONResponse
from pydantic import BaseModel
from transformers import AutoModelForCTC, AutoProcessor, pipeline

DEFAULT_MODEL_ID = "moxeeeem/wav2vec2-finetuned-pronunciation-correction"
DEFAULT_MODEL_DIR = Path(__file__).resolve().parents[2] / "models" / "wav2vec2-finetuned-pronunciation-correction"
MAX_AUDIO_BYTES = int(os.getenv("PRONUNCIATION_MAX_AUDIO_BYTES", str(10 * 1024 * 1024)))

app = FastAPI(title="Pronunciation Local API", version="0.1.0")
_asr: Any | None = None
_model_source = ""


class Base64AudioRequest(BaseModel):
    audio_base64: str
    content_type: str | None = None


def model_id() -> str:
    return os.getenv("PRONUNCIATION_MODEL_ID", DEFAULT_MODEL_ID).strip() or DEFAULT_MODEL_ID


def model_dir() -> Path:
    configured = os.getenv("PRONUNCIATION_MODEL_DIR", "").strip()
    return Path(configured).expanduser() if configured else DEFAULT_MODEL_DIR


def resolve_model_source() -> str:
    local_dir = model_dir()
    if local_dir.exists() and any(local_dir.iterdir()):
        return str(local_dir)
    return model_id()


def get_asr() -> Any:
    global _asr, _model_source
    if _asr is not None:
        return _asr
    source = resolve_model_source()
    device = 0 if torch.cuda.is_available() else -1
    processor = AutoProcessor.from_pretrained(source)
    model = AutoModelForCTC.from_pretrained(source)
    _asr = pipeline("automatic-speech-recognition", model=model, tokenizer=processor.tokenizer, feature_extractor=processor.feature_extractor, device=device)
    _model_source = source
    return _asr


def transcribe_bytes(audio: bytes) -> dict[str, Any]:
    if not audio:
        raise HTTPException(status_code=400, detail="audio payload is empty")
    if len(audio) > MAX_AUDIO_BYTES:
        raise HTTPException(status_code=413, detail=f"audio payload is {len(audio)} bytes; maximum is {MAX_AUDIO_BYTES}")
    asr = get_asr()
    # transformers/librosa/soundfile handle file paths most reliably across WAV/FLAC/MP3.
    with tempfile.NamedTemporaryFile(suffix=".audio", delete=True) as tmp:
        tmp.write(audio)
        tmp.flush()
        result = asr(tmp.name)
    text = ""
    if isinstance(result, dict):
        text = str(result.get("text") or result.get("transcription") or "").strip()
    elif isinstance(result, list) and result:
        first = result[0]
        if isinstance(first, dict):
            text = str(first.get("text") or first.get("transcription") or "").strip()
    return {"text": text, "model": model_id(), "model_source": _model_source or resolve_model_source(), "raw": result}


@app.get("/health")
def health() -> dict[str, Any]:
    local_dir = model_dir()
    return {
        "ok": True,
        "model": model_id(),
        "model_dir": str(local_dir),
        "model_dir_exists": local_dir.exists(),
        "model_loaded": _asr is not None,
        "model_source": _model_source or resolve_model_source(),
        "max_audio_bytes": MAX_AUDIO_BYTES,
    }


@app.post("/transcribe")
async def transcribe_raw(request: Request) -> JSONResponse:
    content_type = request.headers.get("content-type", "")
    if content_type.startswith("application/json"):
        body = await request.json()
        try:
            req = Base64AudioRequest.model_validate(body)
            audio = base64.b64decode(req.audio_base64)
        except Exception as exc:  # noqa: BLE001 - return API-safe detail
            raise HTTPException(status_code=400, detail=f"invalid JSON/base64 audio: {exc}") from exc
    else:
        audio = await request.body()
    return JSONResponse(transcribe_bytes(audio))


@app.post("/v1/audio/transcriptions")
async def openai_style_transcription(file: UploadFile = File(...)) -> JSONResponse:
    audio = await file.read()
    return JSONResponse(transcribe_bytes(audio))


def main() -> None:
    import uvicorn

    host = os.getenv("PRONUNCIATION_API_HOST", "127.0.0.1")
    port = int(os.getenv("PRONUNCIATION_API_PORT", "18765"))
    uvicorn.run("pronunciation_api.app:app", host=host, port=port, reload=False)


if __name__ == "__main__":
    main()
