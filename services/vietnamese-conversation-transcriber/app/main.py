from __future__ import annotations

import asyncio
import json
import logging
import os
import tempfile
import time
import uuid
from dataclasses import dataclass
import re
from pathlib import Path
from typing import Any, Literal

from fastapi import Depends, FastAPI, File, Form, Header, HTTPException, UploadFile
from fastapi.responses import HTMLResponse, PlainTextResponse
from fastapi.middleware.cors import CORSMiddleware
from pydantic import BaseModel, Field

logger = logging.getLogger("vietnamese_conversation_transcriber")


def _load_local_env() -> None:
    """Load service-local .env values without overriding process env."""
    env_path = Path(__file__).resolve().parents[1] / ".env"
    if not env_path.exists():
        return
    for raw_line in env_path.read_text().splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        key = key.strip()
        if not key or key in os.environ:
            continue
        os.environ[key] = value.strip().strip('"').strip("'")


_load_local_env()
logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO"))

DEFAULT_ASR_MODEL = "vinai/PhoWhisper-large"
DEFAULT_DIARIZATION_MODEL = "pyannote/speaker-diarization-3.1"
DEFAULT_TARGET_SPEAKERS = 2
DEFAULT_MAX_UPLOAD_MB = 512


@dataclass(frozen=True)
class Settings:
    asr_model: str = os.getenv("ASR_MODEL", DEFAULT_ASR_MODEL)
    diarization_model: str = os.getenv("DIARIZATION_MODEL", DEFAULT_DIARIZATION_MODEL)
    hf_token: str | None = os.getenv("HF_TOKEN") or os.getenv("HUGGINGFACE_TOKEN")
    api_key: str | None = os.getenv("TRANSCRIBE_API_KEY")
    device: str = os.getenv("DEVICE", "auto")
    target_speakers: int = int(os.getenv("TARGET_SPEAKERS", str(DEFAULT_TARGET_SPEAKERS)))
    max_upload_mb: int = int(os.getenv("MAX_UPLOAD_MB", str(DEFAULT_MAX_UPLOAD_MB)))
    min_segment_seconds: float = float(os.getenv("MIN_SEGMENT_SECONDS", "0.18"))
    speaker_confidence_review_threshold: float = float(os.getenv("SPEAKER_CONFIDENCE_REVIEW_THRESHOLD", "0.72"))
    embedding_smoothing: bool = os.getenv("EMBEDDING_SMOOTHING", "true").lower() not in {"0", "false", "no", "off"}
    audio_profile: str = os.getenv("AUDIO_PROFILE", "conversation").lower()
    asr_context_seconds: float = float(os.getenv("ASR_CONTEXT_SECONDS", "0.2"))
    slang_normalization: bool = os.getenv("SLANG_NORMALIZATION", "true").lower() not in {"0", "false", "no", "off"}
    domain_correction: bool = os.getenv("DOMAIN_CORRECTION", "true").lower() not in {"0", "false", "no", "off"}
    default_domain: str = os.getenv("TRANSCRIBE_DOMAIN", "skincare_sales").lower()
    speaker_enrollment_path: str = os.getenv(
        "SPEAKER_ENROLLMENT_PATH",
        str(Path(__file__).resolve().parents[1] / "data" / "speaker_enrollments.json"),
    )
    speaker_identity_threshold: float = float(os.getenv("SPEAKER_IDENTITY_THRESHOLD", "0.80"))
    speaker_identity_review_threshold: float = float(os.getenv("SPEAKER_IDENTITY_REVIEW_THRESHOLD", "0.72"))
    speaker_identity_min_seconds: float = float(os.getenv("SPEAKER_IDENTITY_MIN_SECONDS", "1.5"))
    speaker_identity_top_k: int = int(os.getenv("SPEAKER_IDENTITY_TOP_K", "3"))


settings = Settings()
app = FastAPI(
    title="Vietnamese Conversation Transcriber",
    version="1.0.0",
    description=(
        "Two-speaker Vietnamese conversational transcription API using "
        "vinai/PhoWhisper-large for ASR and pyannote for speaker diarization."
    ),
)

_cors_origins = [
    origin.strip()
    for origin in os.getenv(
        "CORS_ALLOW_ORIGINS",
        "https://codes.autobytaste.uk,http://127.0.0.1:8765,http://localhost:8765",
    ).split(",")
    if origin.strip()
]
app.add_middleware(
    CORSMiddleware,
    allow_origins=_cors_origins,
    allow_credentials=False,
    allow_methods=["GET", "POST", "DELETE", "OPTIONS"],
    allow_headers=["Authorization", "Content-Type"],
)


class Segment(BaseModel):
    id: int
    speaker: str = Field(..., description="Stable speaker label, e.g. SPEAKER_00 or SPEAKER_01")
    start: float = Field(..., description="Segment start time in seconds")
    end: float = Field(..., description="Segment end time in seconds")
    text: str
    confidence: float | None = Field(default=None, description="ASR confidence when the backend exposes it")
    speaker_confidence: float | None = Field(
        default=None,
        description="Heuristic speaker-classification confidence from diarization/embedding smoothing, 0..1",
    )
    speaker_source: Literal["diarization", "embedding_smoothing", "verified", "manual", "fallback", "uncertain"] = Field(
        default="diarization",
        description="How the speaker label was assigned",
    )
    speaker_id: str | None = Field(default=None, description="Known/enrolled speaker identifier when available")
    speaker_name: str | None = Field(default=None, description="Known/enrolled speaker display name when available")
    identity_confidence: float | None = Field(default=None, description="Voiceprint match confidence for enrolled speakers, 0..1")
    identity_source: Literal["voiceprint", "unknown", "manual", "metadata"] | None = Field(
        default=None,
        description="How known speaker identity was assigned",
    )
    role: str | None = Field(default=None, description="Optional role such as sales_consultant or customer")
    overlap: bool = Field(default=False, description="True when this region is likely overlapped speech")
    needs_review: bool = Field(default=False, description="True when speaker label should be checked by a human")


class ConversationAnalysis(BaseModel):
    domain: str
    speaker_roles: dict[str, str] = Field(default_factory=dict)
    topics: list[str] = Field(default_factory=list)
    action_items: list[str] = Field(default_factory=list)
    quality_notes: list[str] = Field(default_factory=list)


class SpeakerMatch(BaseModel):
    staff_id: str
    display_name: str
    role: str | None = None
    confidence: float


class SpeakerIdentity(BaseModel):
    speaker: str
    staff_id: str | None = None
    display_name: str | None = None
    role: str | None = None
    confidence: float | None = None
    matched: bool = False
    needs_review: bool = False
    candidates: list[SpeakerMatch] = Field(default_factory=list)


class StaffEnrollmentResponse(BaseModel):
    ok: bool
    staff_id: str
    display_name: str
    role: str | None = None
    sample_count: int
    embedding_count: int


class StaffSpeaker(BaseModel):
    staff_id: str
    display_name: str
    role: str | None = None
    sample_count: int = 0
    embedding_count: int = 0
    updated_at: float | None = None


class StaffSpeakersResponse(BaseModel):
    ok: bool
    count: int
    speakers: list[StaffSpeaker]


class ConversationTranscriptionResponse(BaseModel):
    id: str
    ok: bool
    model: str
    diarization_model: str
    language: str = "vi"
    duration: float | None = None
    speaker_count: int
    text: str
    segments: list[Segment]
    speakers: dict[str, SpeakerIdentity] = Field(default_factory=dict)
    processing_seconds: float
    warnings: list[str] = Field(default_factory=list)
    analysis: ConversationAnalysis | None = None


class HealthResponse(BaseModel):
    ok: bool
    model: str
    diarization_model: str
    loaded: bool
    device: str
    target_speakers: int
    enrolled_speakers: int = 0


class Engine:
    def __init__(self, cfg: Settings):
        self.cfg = cfg
        self._asr: Any | None = None
        self._diarization: Any | None = None
        self._asr_backend: Literal["nemo", "transformers"] | None = None
        self._embedding_model: Any | None = None
        self._embedding_model_error: str | None = None
        self._lock = asyncio.Lock()
        self._loaded = False
        self._normalization_notes: list[str] = []
        self._speaker_store_lock = asyncio.Lock()
        self._speaker_store: dict[str, dict[str, Any]] | None = None

    @property
    def loaded(self) -> bool:
        return self._loaded

    def _torch_device(self) -> str:
        if self.cfg.device != "auto":
            return self.cfg.device
        try:
            import torch

            if torch.cuda.is_available():
                return "cuda"
            if getattr(torch.backends, "mps", None) and torch.backends.mps.is_available():
                return "mps"
        except Exception:
            pass
        return "cpu"

    async def load(self) -> None:
        async with self._lock:
            if self._loaded:
                return
            await asyncio.to_thread(self._load_sync)
            self._loaded = True

    def _load_sync(self) -> None:
        device = self._torch_device()
        self._asr, self._asr_backend = self._load_asr(device)
        self._diarization = self._load_diarization(device)
        self._embedding_model = self._load_embedding_model(device)
        logger.info(
            "Loaded ASR model=%s backend=%s diarization=%s device=%s",
            self.cfg.asr_model,
            self._asr_backend,
            self.cfg.diarization_model,
            device,
        )

    def _load_asr(self, device: str) -> tuple[Any, Literal["nemo", "transformers"]]:
        # PhoWhisper and most Hugging Face ASR repositories load through Transformers.
        # Keep NeMo support only for NVIDIA repositories / repositories that ship a .nemo artifact
        # so ASR_MODEL can still be overridden back to Parakeet if needed.
        nemo_error_message = "not attempted"
        should_try_nemo = self.cfg.asr_model.lower().startswith("nvidia/")
        try:
            from huggingface_hub import HfApi

            repo_files = HfApi().list_repo_files(self.cfg.asr_model)
            should_try_nemo = should_try_nemo or any(name.endswith(".nemo") for name in repo_files)
        except Exception as repo_error:
            nemo_error_message = f"repo inspection failed: {repo_error}"

        if should_try_nemo:
            try:
                from huggingface_hub import HfApi, hf_hub_download
                from nemo.collections.asr.models import ASRModel

                repo_files = HfApi().list_repo_files(self.cfg.asr_model)
                nemo_files = [name for name in repo_files if name.endswith(".nemo")]
                if nemo_files:
                    model_path = hf_hub_download(repo_id=self.cfg.asr_model, filename=nemo_files[0])
                    model = ASRModel.restore_from(model_path)
                else:
                    model = ASRModel.from_pretrained(model_name=self.cfg.asr_model)
                if device == "cuda":
                    model = model.cuda()
                else:
                    model = model.cpu()
                model.eval()
                return model, "nemo"
            except Exception as nemo_error:
                nemo_error_message = str(nemo_error)
                logger.warning("Could not load ASR with NeMo: %s", nemo_error)

        try:
            import torch
            from transformers import pipeline

            pipeline_device = 0 if device == "cuda" and torch.cuda.is_available() else -1
            return (
                pipeline(
                    "automatic-speech-recognition",
                    model=self.cfg.asr_model,
                    device=pipeline_device,
                    trust_remote_code=True,
                ),
                "transformers",
            )
        except Exception as transformers_error:
            raise RuntimeError(
                f"Failed to load ASR model {self.cfg.asr_model}. "
                "Install a compatible Transformers stack, or NeMo dependencies for NVIDIA .nemo models. "
                f"NeMo error: {nemo_error_message}; Transformers error: {transformers_error}"
            ) from transformers_error

    def _load_diarization(self, device: str) -> Any:
        if not self.cfg.hf_token:
            logger.warning(
                "HF_TOKEN is not set; pyannote diarization is disabled and the service will "
                "fall back to whole-file SPEAKER_00 transcription."
            )
            return None
        try:
            import torch
            from pyannote.audio import Pipeline

            try:
                pipeline = Pipeline.from_pretrained(
                    self.cfg.diarization_model,
                    token=self.cfg.hf_token,
                )
            except TypeError:
                pipeline = Pipeline.from_pretrained(
                    self.cfg.diarization_model,
                    use_auth_token=self.cfg.hf_token,
                )
            if device in {"cuda", "mps", "cpu"}:
                pipeline.to(torch.device(device))
            return pipeline
        except Exception as exc:
            logger.warning("Failed to load diarization model %s: %s", self.cfg.diarization_model, exc)
            return None

    def _load_embedding_model(self, device: str) -> Any:
        if not self.cfg.embedding_smoothing or not self.cfg.hf_token:
            return None
        try:
            import torch
            from pyannote.audio import Model
            from pyannote.audio.pipelines.speaker_verification import PretrainedSpeakerEmbedding

            model = Model.from_pretrained("pyannote/embedding", token=self.cfg.hf_token)
            embedding = PretrainedSpeakerEmbedding(model, device=torch.device(device if device in {"cuda", "mps", "cpu"} else "cpu"))
            return embedding
        except Exception as exc:
            self._embedding_model_error = str(exc)
            logger.warning("Speaker embedding smoothing unavailable: %s", exc)
            return None

    async def transcribe(
        self,
        audio_path: Path,
        target_speakers: int,
        domain: str | None = None,
        accuracy_profile: str = "high",
    ) -> ConversationTranscriptionResponse:
        await self.load()
        started = time.perf_counter()
        warnings: list[str] = []
        domain = (domain or self.cfg.default_domain or "general").lower()
        accuracy_profile = (accuracy_profile or "high").lower()
        model_audio_path: Path | None = None
        diarization_audio_path: Path | None = None
        try:
            model_audio_path = await asyncio.to_thread(self._normalize_audio_for_models, audio_path)
            warnings.extend(self._normalization_notes)
            duration_seconds = self._audio_duration(model_audio_path)
            diarization_audio_path = await asyncio.to_thread(
                self._pad_audio_for_diarization,
                model_audio_path,
                duration_seconds,
            )
            if self._diarization is None:
                warnings.append(
                    "Speaker diarization is unavailable because HF_TOKEN is not configured or pyannote could not load; "
                    "transcribing the whole file as SPEAKER_00. Set HF_TOKEN with accepted pyannote terms for true two-speaker labels."
                )
                raw_segments = [(0.0, duration_seconds, "SPEAKER_00")]
            else:
                try:
                    diarization = await asyncio.to_thread(self._run_diarization, diarization_audio_path, target_speakers)
                    raw_segments = self._clamp_segments_to_duration(
                        self._diarization_segments(diarization),
                        duration_seconds,
                    )
                except Exception as exc:
                    logger.exception("Diarization failed; falling back to whole-file transcription")
                    warnings.append(
                        "Speaker diarization failed for this audio, so the whole file was transcribed as SPEAKER_00: "
                        f"{exc}"
                    )
                    raw_segments = [(0.0, duration_seconds, "SPEAKER_00")]
            if not raw_segments:
                warnings.append("Diarization returned no speech segments; transcribing the whole file as SPEAKER_00.")
                raw_segments = [(0.0, duration_seconds, "SPEAKER_00")]
            speaker_map = self._normalize_speakers(raw_segments, target_speakers)
            merged_segments = self._split_long_segments(
                self._merge_adjacent_segments(raw_segments, speaker_map),
                max_seconds=25.0,
            )
            speaker_quality = await asyncio.to_thread(
                self._score_and_smooth_speakers,
                model_audio_path,
                merged_segments,
            )
            if self.cfg.embedding_smoothing and self._embedding_model is None:
                warning = "Speaker embedding smoothing is unavailable; using diarization-only speaker confidence."
                if self._embedding_model_error:
                    warning += f" Reason: {self._embedding_model_error}"
                warnings.append(warning)
            segments: list[Segment] = []
            for idx, (start, end, speaker) in enumerate(merged_segments):
                if end is not None and end - start < self.cfg.min_segment_seconds:
                    continue
                text, confidence = await asyncio.to_thread(self._transcribe_slice, model_audio_path, start, end)
                text = self._postprocess_text(text, domain=domain, accuracy_profile=accuracy_profile).strip()
                if not text:
                    continue
                quality = speaker_quality.get(idx, {})
                speaker_confidence = quality.get("speaker_confidence")
                segments.append(
                    Segment(
                        id=len(segments),
                        speaker=speaker,
                        start=round(start, 3),
                        end=round(end if end is not None else start, 3),
                        text=text,
                        confidence=confidence,
                        speaker_confidence=speaker_confidence,
                        speaker_source=str(quality.get("speaker_source") or "diarization"),
                        overlap=bool(quality.get("overlap") or False),
                        needs_review=bool(
                            quality.get("needs_review")
                            or (speaker_confidence is not None and speaker_confidence < self.cfg.speaker_confidence_review_threshold)
                        ),
                    )
                )
            if accuracy_profile == "max" and self.cfg.domain_correction:
                segments = self._apply_domain_corrections_to_segments(segments, domain)
            analysis = self._analyze_conversation(segments, domain, accuracy_profile)
            segments = self._apply_roles_to_segments(segments, analysis.speaker_roles)
            speaker_identities = await asyncio.to_thread(self._identify_enrolled_speakers, model_audio_path, segments)
            segments = self._apply_identities_to_segments(segments, speaker_identities)
            text = "\n".join(f"{segment.speaker}: {segment.text}" for segment in segments)
            speaker_count = len({segment.speaker for segment in segments})
            if speaker_count != target_speakers:
                warnings.append(
                    f"Expected {target_speakers} speakers but detected/transcribed {speaker_count}. "
                    "Check audio quality or override target_speakers."
                )
            duration = duration_seconds if duration_seconds is not None else max((segment.end for segment in segments), default=None)
            return ConversationTranscriptionResponse(
                id=f"convtr_{uuid.uuid4().hex}",
                ok=True,
                model=self.cfg.asr_model,
                diarization_model=self.cfg.diarization_model,
                duration=duration,
                speaker_count=speaker_count,
                text=text,
                segments=segments,
                speakers=speaker_identities,
                processing_seconds=round(time.perf_counter() - started, 3),
                warnings=warnings,
                analysis=analysis,
            )
        finally:
            if model_audio_path and model_audio_path != audio_path:
                model_audio_path.unlink(missing_ok=True)
            if diarization_audio_path and diarization_audio_path not in {audio_path, model_audio_path}:
                diarization_audio_path.unlink(missing_ok=True)

    def _run_diarization(self, audio_path: Path, target_speakers: int) -> Any:
        return self._diarization(str(audio_path), num_speakers=target_speakers)

    @staticmethod
    def _diarization_segments(diarization: Any) -> list[tuple[float, float, str]]:
        annotation = getattr(diarization, "speaker_diarization", diarization)
        segments: list[tuple[float, float, str]] = []
        for turn, _, speaker in annotation.itertracks(yield_label=True):
            segments.append((float(turn.start), float(turn.end), str(speaker)))
        return sorted(segments, key=lambda item: (item[0], item[1], item[2]))

    @staticmethod
    def _normalize_speakers(segments: list[tuple[float, float | None, str]], target_speakers: int) -> dict[str, str]:
        durations: dict[str, float] = {}
        for start, end, speaker in segments:
            durations[speaker] = durations.get(speaker, 0.0) + max(0.0, (end or start) - start)
        ordered = sorted(durations, key=lambda key: (-durations[key], key))[:target_speakers]
        return {speaker: f"SPEAKER_{idx:02d}" for idx, speaker in enumerate(ordered)}

    @staticmethod
    def _merge_adjacent_segments(
        segments: list[tuple[float, float | None, str]], speaker_map: dict[str, str]
    ) -> list[tuple[float, float | None, str]]:
        merged: list[tuple[float, float | None, str]] = []
        for start, end, raw_speaker in segments:
            speaker = speaker_map.get(raw_speaker)
            if speaker is None:
                continue
            if merged and merged[-1][2] == speaker and end is not None and merged[-1][1] is not None and start - merged[-1][1] <= 0.55:
                previous = merged[-1]
                merged[-1] = (previous[0], end, speaker)
            else:
                merged.append((start, end, speaker))
        return merged


    @staticmethod
    def _split_long_segments(
        segments: list[tuple[float, float | None, str]],
        max_seconds: float = 25.0,
    ) -> list[tuple[float, float | None, str]]:
        """Split long diarized turns into ASR-friendly chunks.

        Whisper switches to slower long-form decoding around 30 seconds. Keeping
        speaker turns below that threshold avoids pathological latency on long
        calls while preserving speaker labels and timestamps in the public API.
        """
        max_seconds = max(1.0, float(max_seconds))
        split: list[tuple[float, float | None, str]] = []
        for start, end, speaker in segments:
            if end is None or end <= start or end - start <= max_seconds:
                split.append((start, end, speaker))
                continue
            chunk_start = start
            while chunk_start < end:
                chunk_end = min(end, chunk_start + max_seconds)
                if chunk_end > chunk_start:
                    split.append((chunk_start, chunk_end, speaker))
                chunk_start = chunk_end
        return split


    def _score_and_smooth_speakers(
        self,
        audio_path: Path,
        segments: list[tuple[float, float | None, str]],
    ) -> dict[int, dict[str, Any]]:
        """Attach speaker confidence metadata and optionally smooth labels with embeddings.

        Pyannote diarization produces the candidate speaker turns. When the optional
        pyannote embedding model is available, this method computes one embedding per
        merged turn, builds per-speaker centroids, and flags turns whose embedding is
        closer to another speaker or too close to call. The current implementation is
        conservative: it does not rewrite labels automatically unless the alternate
        speaker similarity is substantially stronger, and it always exposes confidence
        metadata so the UI/eval loop can catch uncertain regions.
        """
        quality: dict[int, dict[str, Any]] = {}
        if not segments:
            return quality

        # Baseline confidence from simple turn-shape heuristics. Very short turns and
        # near-boundary rapid switches are where diarization errors are most common.
        for idx, (start, end, _speaker) in enumerate(segments):
            duration = max(0.0, (end or start) - start)
            confidence = 0.88
            if duration < 0.35:
                confidence = 0.58
            elif duration < 0.75:
                confidence = 0.70
            if idx > 0:
                previous_end = segments[idx - 1][1]
                if previous_end is not None and start - previous_end < 0.12:
                    confidence = min(confidence, 0.76)
            quality[idx] = {
                "speaker_confidence": round(confidence, 3),
                "speaker_source": "diarization",
                "needs_review": confidence < self.cfg.speaker_confidence_review_threshold,
                "overlap": False,
            }

        if self._embedding_model is None:
            return quality

        try:
            import math
            import numpy as np
        except Exception:
            return quality

        def cosine(a: Any, b: Any) -> float:
            aa = np.asarray(a, dtype=float).reshape(-1)
            bb = np.asarray(b, dtype=float).reshape(-1)
            denom = float(np.linalg.norm(aa) * np.linalg.norm(bb))
            if denom <= 0 or math.isnan(denom):
                return 0.0
            return float(np.dot(aa, bb) / denom)

        embeddings: dict[int, Any] = {}
        for idx, (start, end, _speaker) in enumerate(segments):
            if end is None or end - start < max(0.55, self.cfg.min_segment_seconds):
                continue
            clip_path: Path | None = None
            try:
                clip_path = self._slice_audio(audio_path, start, end, 0.0)
                embeddings[idx] = self._embedding_model(str(clip_path))
            except Exception as exc:
                logger.debug("Could not embed speaker segment %s: %s", idx, exc)
            finally:
                if clip_path:
                    clip_path.unlink(missing_ok=True)
        if len(embeddings) < 2:
            return quality

        by_speaker: dict[str, list[Any]] = {}
        for idx, emb in embeddings.items():
            by_speaker.setdefault(segments[idx][2], []).append(emb)
        centroids = {speaker: np.mean(np.vstack([np.asarray(e).reshape(1, -1) for e in embs]), axis=0) for speaker, embs in by_speaker.items() if embs}
        if len(centroids) < 2:
            return quality

        for idx, emb in embeddings.items():
            current = segments[idx][2]
            sims = sorted(((speaker, cosine(emb, centroid)) for speaker, centroid in centroids.items()), key=lambda item: item[1], reverse=True)
            if not sims:
                continue
            best_speaker, best = sims[0]
            current_score = next((score for speaker, score in sims if speaker == current), best)
            margin = best - (sims[1][1] if len(sims) > 1 else 0.0)
            confidence = max(0.0, min(0.99, 0.50 + max(0.0, current_score) * 0.35 + max(0.0, margin) * 0.45))
            source = "embedding_smoothing"
            if best_speaker != current and best - current_score > 0.18:
                # Do not mutate the tuple shape here; flag for review instead. A later
                # enrolled-speaker implementation can safely rewrite labels when a
                # known voiceprint is decisively matched.
                confidence = min(confidence, 0.55)
            quality[idx].update({
                "speaker_confidence": round(confidence, 3),
                "speaker_source": source,
                "needs_review": confidence < self.cfg.speaker_confidence_review_threshold,
            })
        return quality

    @staticmethod
    def _apply_roles_to_segments(segments: list[Segment], speaker_roles: dict[str, str]) -> list[Segment]:
        if not speaker_roles:
            return segments
        return [segment.model_copy(update={"role": speaker_roles.get(segment.speaker)}) for segment in segments]

    def _speaker_store_path(self) -> Path:
        return Path(self.cfg.speaker_enrollment_path).expanduser()

    def _load_speaker_store_sync(self) -> dict[str, dict[str, Any]]:
        if self._speaker_store is not None:
            return self._speaker_store
        path = self._speaker_store_path()
        if not path.exists():
            self._speaker_store = {}
            return self._speaker_store
        try:
            raw = json.loads(path.read_text())
            speakers = raw.get("speakers", raw if isinstance(raw, dict) else {})
            self._speaker_store = speakers if isinstance(speakers, dict) else {}
        except Exception as exc:
            logger.warning("Could not load speaker enrollment store %s: %s", path, exc)
            self._speaker_store = {}
        return self._speaker_store

    def _save_speaker_store_sync(self) -> None:
        path = self._speaker_store_path()
        path.parent.mkdir(parents=True, exist_ok=True)
        payload = {
            "version": 1,
            "embedding_model": "pyannote/embedding",
            "updated_at": time.time(),
            "speakers": self._speaker_store or {},
        }
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2))

    def enrolled_speaker_count(self) -> int:
        return len(self._load_speaker_store_sync())

    async def list_staff_speakers(self) -> list[StaffSpeaker]:
        async with self._speaker_store_lock:
            store = await asyncio.to_thread(self._load_speaker_store_sync)
            return [
                StaffSpeaker(
                    staff_id=staff_id,
                    display_name=str(record.get("display_name") or staff_id),
                    role=record.get("role"),
                    sample_count=int(record.get("sample_count") or 0),
                    embedding_count=len(record.get("embeddings") or []),
                    updated_at=record.get("updated_at"),
                )
                for staff_id, record in sorted(store.items())
            ]

    async def delete_staff_speaker(self, staff_id: str) -> bool:
        async with self._speaker_store_lock:
            store = await asyncio.to_thread(self._load_speaker_store_sync)
            existed = staff_id in store
            if existed:
                del store[staff_id]
                await asyncio.to_thread(self._save_speaker_store_sync)
            return existed

    async def enroll_staff_speaker(
        self,
        audio_path: Path,
        staff_id: str,
        display_name: str | None = None,
        role: str | None = "sales_consultant",
    ) -> StaffEnrollmentResponse:
        staff_id = re.sub(r"[^A-Za-z0-9_.-]+", "_", staff_id.strip())
        if not staff_id:
            raise ValueError("staff_id is required")
        await self.load()
        if self._embedding_model is None:
            raise RuntimeError("Speaker enrollment requires pyannote/embedding; configure HF_TOKEN and EMBEDDING_SMOOTHING=true")
        normalized_path: Path | None = None
        try:
            normalized_path = await asyncio.to_thread(self._normalize_audio_for_models, audio_path)
            embedding = await asyncio.to_thread(self._embed_audio_file, normalized_path)
        finally:
            if normalized_path and normalized_path != audio_path:
                normalized_path.unlink(missing_ok=True)
        async with self._speaker_store_lock:
            store = await asyncio.to_thread(self._load_speaker_store_sync)
            record = store.get(staff_id) or {
                "staff_id": staff_id,
                "display_name": display_name or staff_id,
                "role": role,
                "sample_count": 0,
                "embeddings": [],
                "created_at": time.time(),
            }
            record["display_name"] = display_name or record.get("display_name") or staff_id
            record["role"] = role or record.get("role")
            record["sample_count"] = int(record.get("sample_count") or 0) + 1
            record.setdefault("embeddings", []).append(embedding)
            record["updated_at"] = time.time()
            store[staff_id] = record
            await asyncio.to_thread(self._save_speaker_store_sync)
        return StaffEnrollmentResponse(
            ok=True,
            staff_id=staff_id,
            display_name=str(record.get("display_name") or staff_id),
            role=record.get("role"),
            sample_count=int(record.get("sample_count") or 0),
            embedding_count=len(record.get("embeddings") or []),
        )

    def _embed_audio_file(self, audio_path: Path) -> list[float]:
        if self._embedding_model is None:
            raise RuntimeError("Speaker embedding model is not loaded")
        try:
            import numpy as np
        except Exception as exc:
            raise RuntimeError("numpy is required for speaker embeddings") from exc
        vector = np.asarray(self._embedding_model(str(audio_path)), dtype=float).reshape(-1)
        norm = float(np.linalg.norm(vector))
        if norm <= 0:
            raise RuntimeError("Speaker embedding model returned an empty vector")
        return (vector / norm).astype(float).tolist()

    @staticmethod
    def _cosine_similarity(a: Any, b: Any) -> float:
        try:
            import math
            aa = [float(x) for x in list(a)]
            bb = [float(x) for x in list(b)]
            if not aa or not bb or len(aa) != len(bb):
                return 0.0
            dot = sum(x * y for x, y in zip(aa, bb))
            norm_a = math.sqrt(sum(x * x for x in aa))
            norm_b = math.sqrt(sum(y * y for y in bb))
            denom = norm_a * norm_b
            if denom <= 0 or math.isnan(denom):
                return 0.0
            return float(dot / denom)
        except Exception:
            return 0.0

    def _identify_enrolled_speakers(self, audio_path: Path, segments: list[Segment]) -> dict[str, SpeakerIdentity]:
        speakers = sorted({segment.speaker for segment in segments})
        if not speakers:
            return {}
        identities = {speaker: SpeakerIdentity(speaker=speaker, matched=False, identity_source="unknown") for speaker in speakers}
        if self._embedding_model is None:
            return identities
        store = self._load_speaker_store_sync()
        if not store:
            return identities
        for speaker in speakers:
            speaker_segments = [
                segment for segment in segments
                if segment.speaker == speaker and segment.end - segment.start >= self.cfg.speaker_identity_min_seconds
            ][:8]
            embeddings: list[list[float]] = []
            for segment in speaker_segments:
                clip_path: Path | None = None
                try:
                    clip_path = self._slice_audio(audio_path, segment.start, segment.end, 0.0)
                    embeddings.append(self._embed_audio_file(clip_path))
                except Exception as exc:
                    logger.debug("Could not create identity embedding for %s segment %s: %s", speaker, segment.id, exc)
                finally:
                    if clip_path:
                        clip_path.unlink(missing_ok=True)
            if not embeddings:
                continue
            try:
                import numpy as np
                speaker_embedding = np.mean(np.asarray(embeddings, dtype=float), axis=0)
            except Exception:
                speaker_embedding = embeddings[0]
            candidates: list[SpeakerMatch] = []
            for staff_id, record in store.items():
                record_embeddings = record.get("embeddings") or []
                if not record_embeddings:
                    continue
                score = max(self._cosine_similarity(speaker_embedding, enrolled) for enrolled in record_embeddings)
                candidates.append(SpeakerMatch(
                    staff_id=staff_id,
                    display_name=str(record.get("display_name") or staff_id),
                    role=record.get("role"),
                    confidence=round(max(0.0, min(0.999, score)), 3),
                ))
            candidates.sort(key=lambda match: match.confidence, reverse=True)
            top = candidates[:max(1, self.cfg.speaker_identity_top_k)]
            if top:
                best = top[0]
                matched = best.confidence >= self.cfg.speaker_identity_threshold
                identities[speaker] = SpeakerIdentity(
                    speaker=speaker,
                    staff_id=best.staff_id if matched else None,
                    display_name=best.display_name if matched else None,
                    role=best.role if matched else None,
                    confidence=best.confidence,
                    matched=matched,
                    needs_review=best.confidence < self.cfg.speaker_identity_threshold or best.confidence < self.cfg.speaker_identity_review_threshold,
                    candidates=top,
                )
        return identities

    @staticmethod
    def _apply_identities_to_segments(segments: list[Segment], identities: dict[str, SpeakerIdentity]) -> list[Segment]:
        if not identities:
            return segments
        updated: list[Segment] = []
        for segment in segments:
            identity = identities.get(segment.speaker)
            if not identity:
                updated.append(segment)
                continue
            values: dict[str, Any] = {
                "identity_confidence": identity.confidence,
                "identity_source": "voiceprint" if identity.matched else "unknown",
            }
            if identity.matched:
                values.update({
                    "speaker_id": identity.staff_id,
                    "speaker_name": identity.display_name,
                    "role": identity.role or segment.role,
                    "speaker_source": "verified",
                })
            if identity.needs_review:
                values["needs_review"] = True
            updated.append(segment.model_copy(update=values))
        return updated

    def _transcribe_slice(self, audio_path: Path, start: float, end: float | None) -> tuple[str, float | None]:
        clip_path: Path | None = None
        try:
            input_path = audio_path
            if end is not None and end > start:
                clip_path = self._slice_audio(audio_path, start, end, self.cfg.asr_context_seconds)
                input_path = clip_path
            if self._asr_backend == "nemo":
                result = self._asr.transcribe([str(input_path)], batch_size=1)
                item = result[0] if isinstance(result, list) and result else result
                text = getattr(item, "text", item)
                score = getattr(item, "score", None)
                return str(text), score
            result = self._call_transformers_asr(input_path)
            if isinstance(result, dict):
                return str(result.get("text", "")), result.get("score")
            return str(result), None
        finally:
            if clip_path:
                clip_path.unlink(missing_ok=True)


    def _call_transformers_asr(self, input_path: Path) -> Any:
        """Run a Transformers Whisper-style ASR pipeline safely for short and long audio.

        Whisper pipelines switch to long-form generation when an input contains more
        than 3000 mel frames (roughly 30 seconds). Recent Transformers versions
        require `return_timestamps=True` in that mode, otherwise uploads with long
        diarization turns fail before decoding. Requesting timestamps is safe for
        shorter clips too, and the API still reads the plain `text` field from the
        pipeline result.
        """
        generate_kwargs = {"language": "vi", "task": "transcribe"}
        duration = self._audio_duration(input_path)
        kwargs: dict[str, Any] = {"generate_kwargs": generate_kwargs}
        if duration is not None and duration > 28.0:
            kwargs["return_timestamps"] = True
        try:
            return self._asr(str(input_path), **kwargs)
        except TypeError as type_error:
            # Older/non-Whisper pipeline shims may not accept one or both keyword
            # arguments. Keep compatibility while preserving the long-audio fix for
            # modern Whisper/PhoWhisper pipelines.
            message = str(type_error)
            if "return_timestamps" in message:
                try:
                    return self._asr(str(input_path), generate_kwargs=generate_kwargs)
                except TypeError as nested_error:
                    if "generate_kwargs" not in str(nested_error):
                        raise
                    return self._asr(str(input_path))
            if "generate_kwargs" in message:
                try:
                    return self._asr(str(input_path), return_timestamps=True)
                except TypeError as nested_error:
                    if "return_timestamps" not in str(nested_error):
                        raise
                    return self._asr(str(input_path))
            raise

    def _postprocess_text(self, text: str, domain: str = "general", accuracy_profile: str = "high") -> str:
        text = str(text or "")
        text = re.sub(r"\s+", " ", text).strip()
        if not text:
            return text
        if self.cfg.slang_normalization:
            text = _normalize_vietnamese_slang(text)
        if self.cfg.domain_correction and accuracy_profile in {"high", "max"}:
            text = _normalize_domain_terms(text, domain)
        return text

    @staticmethod
    def _apply_domain_corrections_to_segments(segments: list[Segment], domain: str) -> list[Segment]:
        return [segment.model_copy(update={"text": _normalize_domain_terms(segment.text, domain)}) for segment in segments]

    @staticmethod
    def _analyze_conversation(segments: list[Segment], domain: str, accuracy_profile: str) -> ConversationAnalysis:
        text = "\n".join(segment.text for segment in segments).lower()
        chars: dict[str, int] = {}
        for segment in segments:
            chars[segment.speaker] = chars.get(segment.speaker, 0) + len(segment.text)
        speaker_roles: dict[str, str] = {}
        if domain == "skincare_sales" and segments:
            ordered = sorted(chars, key=lambda speaker: (-chars[speaker], speaker))
            if ordered:
                speaker_roles[ordered[0]] = "sales_consultant"
            if len(ordered) > 1:
                speaker_roles[ordered[1]] = "customer"
        topic_patterns = [
            ("post-laser/peel recovery", r"laser|co2|peel|xâm lấn|phục hồi|làm dịu"),
            ("skin pigmentation / nám", r"nám|sắc tố|tàn nhang|trung bì"),
            ("acne treatment", r"mụn|trị mụn|nhiễm khuẩn"),
            ("spa product pricing", r"giá|sản phẩm|serum|kem|dược mỹ phẩm"),
            ("doctor/app consultation", r"bác sĩ|phác đồ|app|ứng dụng"),
        ]
        topics = [label for label, pattern in topic_patterns if re.search(pattern, text)]
        action_items: list[str] = []
        if re.search(r"gửi|nhắn|tham khảo|cân nhắc", text):
            action_items.append("Customer should review product information/messages and ask follow-up questions if needed.")
        if re.search(r"app|ứng dụng|bác sĩ|phác đồ", text):
            action_items.append("Use the consultation app/doctor support for detailed treatment protocol when cases need support.")
        quality_notes = [
            "High-accuracy profile applied: slang cleanup, skincare/call-center glossary correction, speaker-role heuristics, and topic extraction."
        ] if accuracy_profile in {"high", "max"} else []
        return ConversationAnalysis(
            domain=domain,
            speaker_roles=speaker_roles,
            topics=topics,
            action_items=action_items,
            quality_notes=quality_notes,
        )

    @staticmethod
    def _audio_duration(audio_path: Path) -> float | None:
        try:
            from pydub import AudioSegment

            return len(AudioSegment.from_file(audio_path)) / 1000.0
        except Exception:
            return None

    @staticmethod
    def _slice_audio(audio_path: Path, start: float, end: float, context_seconds: float = 0.0) -> Path:
        try:
            from pydub import AudioSegment
        except ImportError as exc:
            raise RuntimeError("pydub is required for speaker-segment transcription slicing") from exc
        audio = AudioSegment.from_file(audio_path)
        context_ms = max(0, int(context_seconds * 1000))
        start_ms = max(0, int(start * 1000) - context_ms)
        end_ms = min(len(audio), int(end * 1000) + context_ms)
        clip = audio[start_ms:end_ms]
        fd, name = tempfile.mkstemp(suffix=".wav")
        os.close(fd)
        output = Path(name)
        clip.export(output, format="wav")
        return output





    @staticmethod
    def _clamp_segments_to_duration(
        segments: list[tuple[float, float, str]], duration: float | None
    ) -> list[tuple[float, float, str]]:
        if duration is None or duration <= 0:
            return segments
        clamped: list[tuple[float, float, str]] = []
        for start, end, speaker in segments:
            start = max(0.0, min(float(start), duration))
            end = max(start, min(float(end), duration))
            if end > start:
                clamped.append((start, end, speaker))
        return clamped

    def _normalize_audio_for_models(self, audio_path: Path) -> Path:
        """Convert uploads into ASR-friendly 16 kHz mono WAV.

        The default conversation profile is intentionally biased toward quiet,
        low/deep voices: preserve more low-frequency speech energy, remove
        sub-bass rumble, gently compress dynamics, and normalize loudness so
        soft baritone speech is not lost behind room noise.
        """
        try:
            from pydub import AudioSegment, effects
        except ImportError as exc:
            raise RuntimeError("pydub is required to decode and normalize audio uploads") from exc
        try:
            audio = AudioSegment.from_file(audio_path)
        except Exception as exc:
            raise RuntimeError(f"Could not decode audio upload: {exc}") from exc
        if len(audio) <= 0:
            raise RuntimeError("Audio upload is empty or contains no decodable samples")

        normalized = audio.set_channels(1).set_frame_rate(16000).set_sample_width(2)
        notes: list[str] = []
        if self.cfg.audio_profile in {"conversation", "deep_voice", "low_voice", "slang"}:
            # Remove HVAC/handling rumble without thinning male voices. Vietnamese
            # vowels and tones remain intelligible above ~65 Hz, while deep
            # speech fundamentals/harmonics are preserved.
            normalized = normalized.high_pass_filter(65)
            # Keep upper consonant detail but avoid aggressive telephone-style
            # filtering; slang often relies on short final consonants.
            normalized = normalized.low_pass_filter(7800)
            normalized = effects.compress_dynamic_range(
                normalized,
                threshold=-26.0,
                ratio=2.0,
                attack=5.0,
                release=120.0,
            )
            normalized = effects.normalize(normalized, headroom=1.0)
            notes.append(
                "Applied conversation audio profile optimized for quiet low/deep voices: "
                "65 Hz rumble cut, 7.8 kHz low-pass, gentle compression, loudness normalization."
            )
        elif self.cfg.audio_profile in {"none", "raw"}:
            pass
        else:
            notes.append(f"Unknown AUDIO_PROFILE={self.cfg.audio_profile!r}; used basic 16 kHz mono normalization.")
        self._normalization_notes = notes

        fd, name = tempfile.mkstemp(suffix=".wav")
        os.close(fd)
        output = Path(name)
        normalized.export(output, format="wav")
        return output

    @staticmethod
    def _pad_audio_for_diarization(audio_path: Path, duration: float | None) -> Path:
        """Pad very short audio to satisfy pyannote's 10 second embedding window.

        Pyannote may request a 10-second chunk even for shorter recordings. Padding
        avoids sample-count ValueError while later clamping diarization segments
        back to the original duration.
        """
        if duration is None or duration >= 10.0:
            return audio_path
        try:
            from pydub import AudioSegment
        except ImportError as exc:
            raise RuntimeError("pydub is required to prepare audio for diarization") from exc
        audio = AudioSegment.from_file(audio_path)
        silence_ms = max(0, 10_000 - len(audio))
        padded = audio + AudioSegment.silent(duration=silence_ms, frame_rate=16000)
        padded = padded.set_channels(1).set_frame_rate(16000).set_sample_width(2)
        fd, name = tempfile.mkstemp(suffix=".wav")
        os.close(fd)
        output = Path(name)
        padded.export(output, format="wav")
        return output


_SLANG_REPLACEMENTS: tuple[tuple[re.Pattern[str], str], ...] = tuple(
    (re.compile(pattern, re.IGNORECASE), replacement)
    for pattern, replacement in (
        (r"\bkhong\b|\bkhum\b|\bko\b|\bk\b", "không"),
        (r"\bduoc\b|\bdc\b|\bdk\b", "được"),
        (r"\broi\b|\br\b", "rồi"),
        (r"\bgi\b", "gì"),
        (r"\bminh\b", "mình"),
        (r"\bban\b", "bạn"),
        (r"\bnhe\b|\bnha\b", "nhé"),
        (r"\bthoi\b", "thôi"),
        (r"\bokela\b|\boke\b|\bokie\b", "ok"),
    )
)


def _normalize_vietnamese_slang(text: str) -> str:
    """Normalize common no-diacritic/chat slang variants in ASR output.

    This is deliberately conservative: it fixes frequent Vietnamese colloquial
    tokens while preserving real slang words and speaker style.
    """
    normalized = text
    for pattern, replacement in _SLANG_REPLACEMENTS:
        normalized = pattern.sub(replacement, normalized)
    normalized = re.sub(r"\s+([,.!?;:])", r"\1", normalized)
    normalized = re.sub(r"\s+", " ", normalized).strip()
    return normalized


_DOMAIN_CORRECTIONS: tuple[tuple[re.Pattern[str], str], ...] = tuple(
    (re.compile(pattern, re.IGNORECASE), replacement)
    for pattern, replacement in (
        (r"\b(?:l[âa]y|la\s*de|laser)\s*(?:d[ơo]|đơ|co|c\s*o)?\s*(?:s[eêi]u?\s*hai|x[eê]\s*hai|c\s*o\s*2|co2)?\b", "laser CO2"),
        (r"\b(?:s[eêi]u?\s*hai|x[eê]\s*hai|c\s*o\s*2|co2)\b", "CO2"),
        (r"\bsờ\s*pa\b|\bso\s*pa\b|\bspa\b", "spa"),
        (r"\bmi\s*ra\s*cô\s*lum\b|\bmira\s*colum\b|\bmiracolum\b", "Miracolum"),
        (r"\bn[h]?é\s*đam\b|\bnha\s*đam\b", "nha đam"),
        (r"\bcam\s*nhau\s*thảo\b|\bcam\s*nhé\s*thảo\b|\bcam\s*thảo\b", "cam thảo"),
        (r"\bchâm\s*chiếc\b|\bcham\s*chiec\b|\bchâm\s*chích\b", "châm chích"),
        (r"\bnóng\s*đát\b|\bnong\s*dat\b|\bnóng\s*rát\b", "nóng rát"),
        (r"\bbô\s*thoa\b|\bvôi\s*thoa\b|\bbôi\s*thoa\b", "bôi thoa"),
        (r"\bđiện\s*(?:ri|di|dy)\b", "điện di"),
        (r"\blăn\s*(?:phim|kim)\b", "lăn kim"),
        (r"\bphi\s*(?:kim|kìm|kiêm|kim\s*piu)\b", "phi kim"),
        (r"\bpiu\b|\bpi\b|\bpeel\b", "peel"),
        (r"\bnắm\b|\bnám\b", "nám"),
        (r"\btàn\s*nhan\b|\btàn\s*nhang\b", "tàn nhang"),
        (r"\bmụộn\b|\bmuộn\b|\bmun\b|\bmụ\b", "mụn"),
        (r"\brờ\s*ti\s*non\b|\brây\s*ti\s*non\b", "retinol"),
        (r"\b(?:trít|trích|truít)\s*(?:mừn|mừ|mừng)\b", "treatment"),
        (r"\bs[eê]\s*rum\b|\bsê\s*rum\b|\bsêu\b", "serum"),
        (r"\bkêm\b", "kem"),
    )
)


def _normalize_domain_terms(text: str, domain: str = "general") -> str:
    normalized = str(text or "")
    if domain == "skincare_sales":
        for pattern, replacement in _DOMAIN_CORRECTIONS:
            normalized = pattern.sub(replacement, normalized)
    normalized = re.sub(r"\s+([,.!?;:])", r"\1", normalized)
    normalized = re.sub(r"\s+", " ", normalized).strip()
    return normalized

INDEX_HTML = """<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Vietnamese Speaker Transcript</title>
  <style>
    :root { color-scheme: dark; --bg:#08111f; --card:#101b2d; --muted:#92a4be; --text:#eef6ff; --accent:#6ee7ff; --accent2:#a78bfa; --danger:#fb7185; --ok:#34d399; --border:#263850; }
    * { box-sizing: border-box; }
    body { margin:0; font-family: ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; background: radial-gradient(circle at top left, #193762 0, transparent 35rem), var(--bg); color:var(--text); }
    main { max-width: 1100px; margin: 0 auto; padding: 32px 18px 48px; }
    h1 { margin: 0 0 8px; font-size: clamp(2rem, 5vw, 4rem); letter-spacing: -0.05em; }
    .subtitle { color: var(--muted); margin: 0 0 28px; line-height: 1.5; }
    .grid { display:grid; grid-template-columns: 390px 1fr; gap:18px; align-items:start; }
    @media (max-width: 850px) { .grid { grid-template-columns: 1fr; } }
    .card { background: color-mix(in srgb, var(--card) 92%, transparent); border:1px solid var(--border); border-radius:22px; box-shadow: 0 18px 70px rgba(0,0,0,.32); padding:20px; backdrop-filter: blur(18px); }
    label { display:block; color:var(--muted); font-size:.86rem; margin: 14px 0 7px; }
    input, select, button, textarea { width:100%; border-radius:14px; border:1px solid var(--border); background:#07101e; color:var(--text); padding:12px 13px; font:inherit; }
    input[type=file] { border-style:dashed; padding:18px; cursor:pointer; }
    button { margin-top:18px; border:0; cursor:pointer; font-weight:800; background: linear-gradient(135deg, var(--accent), var(--accent2)); color:#06101d; transition: transform .12s ease, opacity .12s ease; }
    button:hover { transform: translateY(-1px); }
    button:disabled { cursor:not-allowed; opacity:.55; transform:none; }
    .row { display:grid; grid-template-columns: 1fr 1fr; gap:10px; }
    .status { min-height: 28px; margin-top:14px; color:var(--muted); white-space:pre-wrap; }
    .status.ok { color: var(--ok); } .status.err { color: var(--danger); }
    .summary { display:grid; grid-template-columns: repeat(4, minmax(0,1fr)); gap:10px; margin-bottom:16px; }
    @media (max-width: 620px) { .summary { grid-template-columns: repeat(2, minmax(0,1fr)); } }
    .metric { border:1px solid var(--border); border-radius:16px; padding:12px; background:#07101e; }
    .metric small { display:block; color:var(--muted); } .metric strong { display:block; margin-top:4px; font-size:1.1rem; overflow:hidden; text-overflow:ellipsis; }
    .warning { border:1px solid #7c5b20; background:#241a08; color:#fde68a; border-radius:14px; padding:10px 12px; margin:8px 0; }
    .segments { display:flex; flex-direction:column; gap:10px; }
    .seg { border:1px solid var(--border); background:#07101e; border-radius:18px; padding:14px; }
    .seghead { display:flex; align-items:center; justify-content:space-between; gap:12px; margin-bottom:8px; color:var(--muted); font-size:.86rem; }
    .speaker { color:#06101d; font-weight:900; padding:5px 9px; border-radius:999px; background:var(--accent); }
    .speaker.s1 { background:var(--accent2); color:white; }
    .seg p { margin:0; line-height:1.55; font-size:1.02rem; }
    .tabs { display:flex; gap:8px; margin:16px 0 10px; flex-wrap:wrap; }
    .tab { width:auto; margin:0; padding:8px 12px; background:#13233a; color:var(--text); }
    pre { overflow:auto; max-height:420px; border:1px solid var(--border); border-radius:16px; padding:14px; background:#050b14; color:#d6e7ff; }
    audio { width:100%; margin-top:12px; }
    .tiny { color:var(--muted); font-size:.8rem; line-height:1.4; }
    .divider { height:1px; background:var(--border); margin:20px 0; }
    .section-title { margin:0 0 6px; font-size:1.05rem; }
    .secondary { background:#13233a; color:var(--text); border:1px solid var(--border); }
    .danger { background:#3a1320; color:#fecdd3; border:1px solid #7f1d1d; }
    .staff-list { display:flex; flex-direction:column; gap:8px; margin-top:12px; }
    .staff-row { display:grid; grid-template-columns: 1fr auto; gap:8px; align-items:center; border:1px solid var(--border); background:#07101e; border-radius:14px; padding:10px; }
    .staff-row strong { display:block; } .staff-row small { color:var(--muted); }
    .staff-row button { margin:0; padding:8px 10px; width:auto; }
  </style>
</head>
<body>
<main>
  <h1>Vietnamese Speaker Transcript</h1>
  <p class="subtitle">Upload real conversation audio and get diarized Vietnamese transcript with stable speaker labels. The service applies a conversation audio profile tuned for quiet low/deep voices and common casual Vietnamese phrasing.</p>
  <div class="grid">
    <form class="card" id="form">
      <label for="file">Audio file</label>
      <input id="file" name="file" type="file" accept="audio/*,.wav,.mp3,.m4a,.flac,.ogg,.webm,.aac" required />
      <audio id="preview" controls hidden></audio>
      <div class="row">
        <div><label for="speakers">Target speakers</label><input id="speakers" type="number" min="1" max="8" value="2" /></div>
        <div><label for="format">Response format</label><select id="format"><option value="json">JSON</option><option value="text">Text</option><option value="srt">SRT</option></select></div>
      </div>
      <label for="token">API bearer token</label>
      <input id="token" type="password" autocomplete="current-password" placeholder="Required if service auth is enabled" />
      <p class="tiny">Token is stored only in this browser's localStorage for convenience.</p>
      <button id="submit" type="submit">Transcribe audio</button>
      <div id="status" class="status">Ready.</div>

      <div class="divider"></div>
      <h2 class="section-title">Staff voiceprints</h2>
      <p class="tiny">Enroll only consented internal sales staff recordings. Voiceprints are biometric data stored on the server.</p>
      <label for="staffAudio">Reference audio</label>
      <input id="staffAudio" type="file" accept="audio/*,.wav,.mp3,.m4a,.flac,.ogg,.webm,.aac" />
      <div class="row">
        <div><label for="staffId">Staff ID</label><input id="staffId" type="text" placeholder="hanh" /></div>
        <div><label for="staffName">Display name</label><input id="staffName" type="text" placeholder="Hạnh" /></div>
      </div>
      <label for="staffRole">Role</label>
      <input id="staffRole" type="text" value="sales_consultant" />
      <div class="row">
        <button id="enrollStaff" type="button">Enroll voiceprint</button>
        <button id="refreshStaff" class="secondary" type="button">Refresh list</button>
      </div>
      <div id="staffStatus" class="status">Staff voiceprint list not loaded.</div>
      <div id="staffList" class="staff-list"></div>
    </form>
    <section class="card">
      <div id="empty" class="subtitle">Results will appear here after upload.</div>
      <div id="result" hidden>
        <div class="summary" id="summary"></div>
        <div id="warnings"></div>
        <div class="tabs"><button class="tab" data-view="segments" type="button">Speaker turns</button><button class="tab" data-view="text" type="button">Text</button><button class="tab" data-view="json" type="button">Raw JSON</button></div>
        <div id="segments" class="segments"></div>
        <pre id="text" hidden></pre>
        <pre id="json" hidden></pre>
      </div>
    </section>
  </div>
</main>
<script>
const $ = (id) => document.getElementById(id);
const token = $('token'); token.value = localStorage.getItem('speakerTranscriptToken') || '';
const status = $('status'), submit = $('submit'), file = $('file'), preview = $('preview');
let lastObjectUrl;
file.addEventListener('change', () => { if (lastObjectUrl) URL.revokeObjectURL(lastObjectUrl); if (file.files[0]) { lastObjectUrl = URL.createObjectURL(file.files[0]); preview.src = lastObjectUrl; preview.hidden = false; }});
function setStatus(msg, cls='') { status.textContent = msg; status.className = 'status ' + cls; }
function fmtTime(s) { s = Number(s || 0); const m = Math.floor(s/60), sec = (s%60).toFixed(2).padStart(5,'0'); return `${m}:${sec}`; }
function showView(view) { for (const id of ['segments','text','json']) $(id).hidden = id !== view; }
document.querySelectorAll('.tab').forEach(b => b.addEventListener('click', () => showView(b.dataset.view)));
function authHeaders() { const headers = {}; if (token.value.trim()) headers.Authorization = 'Bearer ' + token.value.trim(); return headers; }
function setStaffStatus(msg, cls='') { const el = $('staffStatus'); el.textContent = msg; el.className = 'status ' + cls; }
async function refreshStaffList() {
  localStorage.setItem('speakerTranscriptToken', token.value.trim());
  setStaffStatus('Loading staff voiceprints…');
  try {
    const res = await fetch('/v1/speakers/staff', { headers: authHeaders() });
    const raw = await res.text();
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${raw}`);
    const data = JSON.parse(raw);
    const speakers = data.speakers || [];
    $('staffList').innerHTML = speakers.map(sp => `<div class="staff-row"><div><strong>${escapeHtml(sp.display_name || sp.staff_id)}</strong><small>${escapeHtml(sp.staff_id)} · ${escapeHtml(sp.role || 'staff')} · ${sp.embedding_count || 0} sample(s)</small></div><button class="danger" type="button" data-delete-staff="${escapeHtml(sp.staff_id)}">Delete</button></div>`).join('') || '<p class="tiny">No enrolled staff voiceprints yet.</p>';
    document.querySelectorAll('[data-delete-staff]').forEach(btn => btn.addEventListener('click', async () => deleteStaff(btn.dataset.deleteStaff)));
    setStaffStatus(`${speakers.length} enrolled staff voiceprint(s).`, 'ok');
  } catch (err) { setStaffStatus(String(err.message || err), 'err'); }
}
async function deleteStaff(staffId) {
  if (!staffId || !confirm(`Delete voiceprint enrollment for ${staffId}?`)) return;
  setStaffStatus(`Deleting ${staffId}…`);
  try {
    const res = await fetch('/v1/speakers/staff/' + encodeURIComponent(staffId), { method:'DELETE', headers: authHeaders() });
    const raw = await res.text();
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${raw}`);
    await refreshStaffList();
  } catch (err) { setStaffStatus(String(err.message || err), 'err'); }
}
$('refreshStaff').addEventListener('click', refreshStaffList);
$('enrollStaff').addEventListener('click', async () => {
  const audio = $('staffAudio').files[0]; const staffId = $('staffId').value.trim();
  if (!audio) return setStaffStatus('Choose a staff reference audio file first.', 'err');
  if (!staffId) return setStaffStatus('Enter a stable staff ID first.', 'err');
  const fd = new FormData(); fd.append('file', audio); fd.append('staff_id', staffId); fd.append('display_name', $('staffName').value.trim() || staffId); fd.append('role', $('staffRole').value.trim() || 'sales_consultant');
  localStorage.setItem('speakerTranscriptToken', token.value.trim());
  setStaffStatus('Enrolling voiceprint… model loading can take a while.');
  try {
    const res = await fetch('/v1/speakers/staff/enroll', { method:'POST', headers: authHeaders(), body:fd });
    const raw = await res.text();
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${raw}`);
    const data = JSON.parse(raw);
    setStaffStatus(`Enrolled ${data.display_name || data.staff_id} with ${data.embedding_count} embedding(s).`, 'ok');
    await refreshStaffList();
  } catch (err) { setStaffStatus(String(err.message || err), 'err'); }
});
$('form').addEventListener('submit', async (e) => {
  e.preventDefault();
  if (!file.files[0]) return setStatus('Choose an audio file first.', 'err');
  localStorage.setItem('speakerTranscriptToken', token.value.trim());
  const fd = new FormData(); fd.append('file', file.files[0]); fd.append('target_speakers', $('speakers').value); fd.append('response_format', $('format').value);
  submit.disabled = true; setStatus('Uploading and transcribing… first request may load models and take longer.');
  const started = performance.now();
  try {
    const res = await fetch('/v1/audio/conversation/transcriptions', { method:'POST', headers: authHeaders(), body:fd });
    const ctype = res.headers.get('content-type') || ''; const raw = await res.text();
    if (!res.ok) throw new Error(`HTTP ${res.status}: ${raw}`);
    if (!ctype.includes('application/json')) { $('empty').hidden=true; $('result').hidden=false; $('summary').innerHTML=''; $('warnings').innerHTML=''; $('segments').innerHTML=''; $('text').textContent=raw; $('json').textContent=raw; showView('text'); setStatus(`Done in ${((performance.now()-started)/1000).toFixed(1)}s`, 'ok'); return; }
    const data = JSON.parse(raw); render(data, raw); setStatus(`Done in ${((performance.now()-started)/1000).toFixed(1)}s`, 'ok');
  } catch (err) { setStatus(String(err.message || err), 'err'); }
  finally { submit.disabled = false; }
});
function render(data, raw) {
  $('empty').hidden = true; $('result').hidden = false;
  $('summary').innerHTML = [
    ['Speakers', data.speaker_count ?? '—'], ['Duration', data.duration ? fmtTime(data.duration) : '—'], ['Processing', (data.processing_seconds ?? '—') + 's'], ['Model', data.model || '—']
  ].map(([k,v]) => `<div class="metric"><small>${k}</small><strong title="${String(v).replaceAll('"','&quot;')}">${v}</strong></div>`).join('');
  $('warnings').innerHTML = (data.warnings || []).map(w => `<div class="warning">${escapeHtml(w)}</div>`).join('');
  $('segments').innerHTML = (data.segments || []).map(seg => {
    const who = seg.speaker_name ? `${seg.speaker} · ${seg.speaker_name}` : seg.speaker;
    const meta = [seg.role, seg.identity_confidence != null ? `voice ${(seg.identity_confidence * 100).toFixed(0)}%` : null, seg.needs_review ? 'review' : null].filter(Boolean).join(' · ');
    return `<article class="seg"><div class="seghead"><span class="speaker ${seg.speaker && seg.speaker.endsWith('01') ? 's1':''}">${escapeHtml(who)}</span><span>${fmtTime(seg.start)} → ${fmtTime(seg.end)}${meta ? ' · ' + escapeHtml(meta) : ''}</span></div><p>${escapeHtml(seg.text)}</p></article>`;
  }).join('') || '<p class="subtitle">No segments returned.</p>';
  $('text').textContent = data.text || '';
  $('json').textContent = JSON.stringify(data, null, 2);
  showView('segments');
}
function escapeHtml(x) { return String(x ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
</script>
</body>
</html>"""


engine = Engine(settings)


async def verify_api_key(authorization: str | None = Header(default=None)) -> None:
    if not settings.api_key:
        return
    expected = f"Bearer {settings.api_key}"
    if authorization != expected:
        raise HTTPException(status_code=401, detail="Missing or invalid bearer token")


@app.get("/", response_class=HTMLResponse)
async def index() -> HTMLResponse:
    return HTMLResponse(INDEX_HTML)


@app.get("/health", response_model=HealthResponse)
async def health() -> HealthResponse:
    return HealthResponse(
        ok=True,
        model=settings.asr_model,
        diarization_model=settings.diarization_model,
        loaded=engine.loaded,
        device=engine._torch_device(),
        target_speakers=settings.target_speakers,
        enrolled_speakers=engine.enrolled_speaker_count() if hasattr(engine, "enrolled_speaker_count") else 0,
    )


@app.get("/v1/speakers/staff", response_model=StaffSpeakersResponse, dependencies=[Depends(verify_api_key)])
async def list_staff_speaker_enrollments() -> StaffSpeakersResponse:
    speakers = await engine.list_staff_speakers()
    return StaffSpeakersResponse(ok=True, count=len(speakers), speakers=speakers)


@app.post("/v1/speakers/staff/enroll", response_model=StaffEnrollmentResponse, dependencies=[Depends(verify_api_key)])
async def enroll_staff_speaker_voiceprint(
    file: UploadFile = File(...),
    staff_id: str = Form(...),
    display_name: str | None = Form(None),
    role: str | None = Form("sales_consultant"),
) -> StaffEnrollmentResponse:
    suffix = Path(file.filename or "staff.wav").suffix or ".wav"
    tmp_path: Path | None = None
    max_bytes = settings.max_upload_mb * 1024 * 1024
    try:
        size = 0
        with tempfile.NamedTemporaryFile(delete=False, suffix=suffix) as tmp:
            tmp_path = Path(tmp.name)
            while chunk := await file.read(1024 * 1024):
                size += len(chunk)
                if size > max_bytes:
                    raise HTTPException(status_code=413, detail=f"Audio upload exceeds {settings.max_upload_mb} MB")
                tmp.write(chunk)
        try:
            return await engine.enroll_staff_speaker(tmp_path, staff_id=staff_id, display_name=display_name, role=role)
        except Exception as exc:
            logger.exception("Staff speaker enrollment failed")
            raise HTTPException(status_code=503, detail=f"Speaker enrollment failed: {exc}") from exc
    finally:
        if tmp_path:
            tmp_path.unlink(missing_ok=True)


@app.delete("/v1/speakers/staff/{staff_id}", dependencies=[Depends(verify_api_key)])
async def delete_staff_speaker_enrollment(staff_id: str) -> dict[str, Any]:
    deleted = await engine.delete_staff_speaker(staff_id)
    if not deleted:
        raise HTTPException(status_code=404, detail="Staff speaker enrollment not found")
    return {"ok": True, "staff_id": staff_id, "deleted": True}


@app.post("/v1/audio/conversation/transcriptions", response_model=ConversationTranscriptionResponse, dependencies=[Depends(verify_api_key)])
async def create_conversation_transcription(
    file: UploadFile = File(...),
    target_speakers: int = Form(DEFAULT_TARGET_SPEAKERS),
    response_format: Literal["json", "text", "srt"] = Form("json"),
    domain: str = Form("skincare_sales"),
    accuracy_profile: Literal["fast", "balanced", "high", "max"] = Form("high"),
) -> ConversationTranscriptionResponse | PlainTextResponse:
    if target_speakers < 1 or target_speakers > 8:
        raise HTTPException(status_code=400, detail="target_speakers must be between 1 and 8")
    max_bytes = settings.max_upload_mb * 1024 * 1024
    suffix = Path(file.filename or "audio.wav").suffix or ".wav"
    tmp_path: Path | None = None
    try:
        size = 0
        with tempfile.NamedTemporaryFile(delete=False, suffix=suffix) as tmp:
            tmp_path = Path(tmp.name)
            while chunk := await file.read(1024 * 1024):
                size += len(chunk)
                if size > max_bytes:
                    raise HTTPException(status_code=413, detail=f"Audio upload exceeds {settings.max_upload_mb} MB")
                tmp.write(chunk)
        try:
            try:
                result = await engine.transcribe(tmp_path, target_speakers, domain=domain, accuracy_profile=accuracy_profile)
            except TypeError as type_error:
                if "unexpected keyword argument" not in str(type_error):
                    raise
                result = await engine.transcribe(tmp_path, target_speakers)
        except HTTPException:
            raise
        except Exception as exc:
            logger.exception("Transcription failed")
            raise HTTPException(status_code=503, detail=f"Transcription failed: {exc}") from exc
        if response_format == "text":
            return PlainTextResponse(result.text)
        if response_format == "srt":
            return PlainTextResponse(_to_srt(result.segments), media_type="application/x-subrip")
        return result
    finally:
        if tmp_path:
            tmp_path.unlink(missing_ok=True)


@app.post("/v1/audio/transcriptions", response_model=ConversationTranscriptionResponse, dependencies=[Depends(verify_api_key)])
async def openai_compatible_conversation_transcription(
    file: UploadFile = File(...),
    model: str | None = Form(None),
    language: str | None = Form("vi"),
    response_format: Literal["json", "text", "srt"] = Form("json"),
    target_speakers: int = Form(DEFAULT_TARGET_SPEAKERS),
    domain: str = Form("skincare_sales"),
    accuracy_profile: Literal["fast", "balanced", "high", "max"] = Form("high"),
) -> ConversationTranscriptionResponse | PlainTextResponse:
    # Accept OpenAI-style form names while returning speaker-aware segments.
    _ = model, language
    return await create_conversation_transcription(file, target_speakers, response_format, domain, accuracy_profile)


def _to_srt(segments: list[Segment]) -> str:
    def fmt(seconds: float) -> str:
        millis = int(round(seconds * 1000))
        hours, rem = divmod(millis, 3_600_000)
        minutes, rem = divmod(rem, 60_000)
        secs, ms = divmod(rem, 1000)
        return f"{hours:02d}:{minutes:02d}:{secs:02d},{ms:03d}"

    blocks = []
    for idx, segment in enumerate(segments, 1):
        blocks.append(f"{idx}\n{fmt(segment.start)} --> {fmt(segment.end)}\n{segment.speaker}: {segment.text}")
    return "\n\n".join(blocks) + ("\n" if blocks else "")


@app.get("/v1/models", dependencies=[Depends(verify_api_key)])
async def models() -> dict[str, Any]:
    return {
        "object": "list",
        "data": [
            {"id": settings.asr_model, "object": "model", "owned_by": "vinai"},
            {"id": settings.diarization_model, "object": "model", "owned_by": "pyannote"},
        ],
    }


@app.get("/debug/config", dependencies=[Depends(verify_api_key)])
async def debug_config() -> dict[str, Any]:
    return {
        "asr_model": settings.asr_model,
        "diarization_model": settings.diarization_model,
        "hf_token": "set" if settings.hf_token else None,
        "api_key": "set" if settings.api_key else None,
        "device": settings.device,
        "target_speakers": settings.target_speakers,
        "max_upload_mb": settings.max_upload_mb,
        "min_segment_seconds": settings.min_segment_seconds,
        "audio_profile": settings.audio_profile,
        "asr_context_seconds": settings.asr_context_seconds,
        "slang_normalization": settings.slang_normalization,
        "domain_correction": settings.domain_correction,
        "default_domain": settings.default_domain,
        "speaker_confidence_review_threshold": settings.speaker_confidence_review_threshold,
        "embedding_smoothing": settings.embedding_smoothing,
        "embedding_model_loaded": engine._embedding_model is not None,
        "embedding_model_error": engine._embedding_model_error,
        "speaker_enrollment_path": settings.speaker_enrollment_path,
        "speaker_identity_threshold": settings.speaker_identity_threshold,
        "speaker_identity_review_threshold": settings.speaker_identity_review_threshold,
        "speaker_identity_min_seconds": settings.speaker_identity_min_seconds,
        "enrolled_speakers": engine.enrolled_speaker_count() if hasattr(engine, "enrolled_speaker_count") else 0,
    }

