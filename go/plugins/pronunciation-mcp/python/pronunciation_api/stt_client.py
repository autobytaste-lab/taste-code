
import os
import tempfile
from pathlib import Path
from typing import Any

import httpx

from pronunciation_api.json_config import DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS, DEFAULT_PRIMARY_ASR_MODEL_ID, env_str
from pronunciation_api.errors import LearningAPIError


class LearningSTTClient:
    """OpenAI-compatible speech-to-text client for the local vLLM-MLX audio server."""

    def __init__(self) -> None:
        self.base_url = env_str("LEARNING_STT_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
        # Use dedicated learning.stt_model first, fall back to models.asr.model_id
        self.model = env_str("LEARNING_STT_MODEL", "")
        if not self.model:
            self.model = env_str("PRONUNCIATION_MODEL_ID", DEFAULT_PRIMARY_ASR_MODEL_ID.split("/")[-1])
        self.language = env_str("LEARNING_STT_LANGUAGE", "en")
        self.timeout_seconds = float(env_str("LEARNING_STT_TIMEOUT_SECONDS", env_str("LEARNING_HTTP_TIMEOUT_SECONDS", str(DEFAULT_LEARNING_HTTP_TIMEOUT_SECONDS))))
        self.api_key = os.getenv("LEARNING_STT_API_KEY", os.getenv("LEARNING_INFERENCE_API_KEY", "")).strip()

    def transcribe_file(self, audio_path: str | Path, *, content_type: str | None = None) -> dict[str, Any]:
        headers = {}
        if self.api_key:
            headers["Authorization"] = f"Bearer {self.api_key}"
        with open(audio_path, "rb") as handle:
            files = {"file": (Path(audio_path).name, handle, content_type or "audio/wav")}
            data = {"model": self.model, "language": self.language, "response_format": "json"}
            try:
                response = httpx.post(
                    f"{self.base_url}/v1/audio/transcriptions",
                    data=data,
                    files=files,
                    headers=headers,
                    timeout=self.timeout_seconds,
                )
                response.raise_for_status()
            except httpx.HTTPError as exc:
                raise LearningAPIError(
                    "stt_unavailable",
                    "The local English speech transcription endpoint is not available.",
                    status_code=503,
                    details={"base_url": self.base_url, "model": self.model, "error": str(exc)},
                ) from exc
        try:
            payload = response.json()
        except ValueError as exc:
            raise LearningAPIError("invalid_stt_json", "The local STT endpoint returned invalid JSON.", status_code=502) from exc
        text = str(payload.get("text") or payload.get("transcription") or "").strip()
        return {"text": text, "model": self.model, "model_source": self.base_url, "language": payload.get("language") or self.language, "raw": payload}

    def transcribe_bytes(self, audio: bytes, *, suffix: str = ".wav", content_type: str | None = None) -> dict[str, Any]:
        with tempfile.NamedTemporaryFile(suffix=suffix, delete=True) as handle:
            handle.write(audio)
            handle.flush()
            return self.transcribe_file(handle.name, content_type=content_type)
