from __future__ import annotations

import json
import os
import subprocess
import tempfile
from pathlib import Path
from typing import Optional

import mlx_whisper
from fastapi import FastAPI, File, Form, UploadFile, WebSocket, WebSocketDisconnect
from fastapi.middleware.cors import CORSMiddleware

MODEL_ID = os.environ.get(
    "WHISPER_MLX_MODEL",
    "mlx-community/whisper-large-v3-turbo",
)

app = FastAPI(title="TasteCode MLX Whisper Service")
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_credentials=False,
    allow_methods=["*"],
    allow_headers=["*"],
)


def convert_to_wav_16k(input_path: Path, output_path: Path) -> None:
    cmd = [
        "ffmpeg",
        "-y",
        "-i",
        str(input_path),
        "-vn",
        "-ac",
        "1",
        "-ar",
        "16000",
        "-f",
        "wav",
        str(output_path),
    ]
    proc = subprocess.run(cmd, text=True, capture_output=True)
    if proc.returncode != 0:
        raise RuntimeError(proc.stderr or proc.stdout or "ffmpeg failed")


def transcribe_file(path: Path, language: Optional[str] = None) -> dict:
    kwargs = {"path_or_hf_repo": MODEL_ID}
    if language and language != "auto":
        kwargs["language"] = language
    result = mlx_whisper.transcribe(str(path), **kwargs)
    return {
        "ok": True,
        "model": MODEL_ID,
        "text": (result.get("text") or "").strip(),
        "segments": result.get("segments") or [],
        "language": result.get("language") or language or "auto",
    }


@app.get("/health")
def health() -> dict:
    return {"ok": True, "model": MODEL_ID}


@app.post("/v1/audio/transcriptions")
async def transcriptions(
    file: UploadFile = File(...),
    language: str = Form("auto"),
) -> dict:
    suffix = Path(file.filename or "audio.webm").suffix or ".webm"
    with tempfile.TemporaryDirectory(prefix="tastecode-whisper-") as td:
        td_path = Path(td)
        raw_path = td_path / f"input{suffix}"
        wav_path = td_path / "input.wav"
        raw_path.write_bytes(await file.read())
        convert_to_wav_16k(raw_path, wav_path)
        return transcribe_file(wav_path, language=language)


@app.websocket("/v1/audio/live")
async def live(ws: WebSocket):
    """Utterance-level live transcription.

    Binary messages append audio chunks. Text message {"type":"flush"}
    transcribes buffered audio and clears the buffer. This intentionally favors
    a small, reliable protocol over pretending mlx-whisper is token-streaming.
    """
    await ws.accept()
    chunks: list[bytes] = []
    language = "auto"
    try:
        while True:
            msg = await ws.receive()
            if msg.get("bytes"):
                chunks.append(msg["bytes"])
                await ws.send_json({"type": "ack", "chunks": len(chunks)})
                continue
            if msg.get("text"):
                data = json.loads(msg["text"])
                typ = data.get("type")
                if typ == "reset":
                    chunks.clear()
                    await ws.send_json({"type": "reset"})
                    continue
                if typ == "flush":
                    language = data.get("language") or language or "auto"
                    if not chunks:
                        await ws.send_json({"type": "transcript", "text": "", "segments": []})
                        continue
                    with tempfile.TemporaryDirectory(prefix="tastecode-whisper-live-") as td:
                        td_path = Path(td)
                        raw_path = td_path / "input.webm"
                        wav_path = td_path / "input.wav"
                        raw_path.write_bytes(b"".join(chunks))
                        chunks.clear()
                        convert_to_wav_16k(raw_path, wav_path)
                        result = transcribe_file(wav_path, language=language)
                    await ws.send_json({"type": "transcript", **result})
                    continue
                await ws.send_json({"type": "error", "error": f"unknown message type: {typ}"})
    except WebSocketDisconnect:
        return
