"""Native Kokoro TTS inference module for pronunciation-mcp.

Uses the `kokoro` package (hexgrad/Kokoro-82M) for in-process TTS
synthesis. Model weights and voice embeddings are loaded from a local
directory, avoiding external API calls.
"""

from __future__ import annotations

import logging
import tempfile
from pathlib import Path
from typing import Any

import numpy as np
import torch

logger = logging.getLogger(__name__)


def _to_wav_bytes(tensor: torch.Tensor, sample_rate: int = 24000) -> bytes:
    """Convert a 1D float tensor to 16-bit WAV bytes."""
    import wave
    from io import BytesIO

    arr = tensor.squeeze().detach().cpu().numpy().astype(np.float64)
    # Normalize
    peak = np.max(np.abs(arr))
    if peak > 0 and peak != 1.0:
        arr = arr / peak
    int16 = (arr * 32767).clip(-32768, 32767).astype(np.int16)
    buf = BytesIO()
    with wave.open(buf, "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(sample_rate)
        wf.writeframes(int16.tobytes())
    return buf.getvalue()


# ---------------------------------------------------------------------------
# Main Kokoro TTS engine — wraps kokoro.KModel + KPipeline
# ---------------------------------------------------------------------------


class KokoroTTSEngine:
    """In-process Kokoro TTS engine backed by the official kokoro package.

    Loads the Kokoro-82M model from a local checkpoint directory and
    supports multiple voices. All processing (phonemization → tokenization
    → waveform generation) happens entirely in-process.
    """

    REPO_ID = "hexgrad/Kokoro-82M"
    DEFAULT_SAMPLE_RATE = 24000

    def __init__(
        self, model_dir: str | Path, device: str | None = None
    ) -> None:
        self.model_dir = Path(model_dir).expanduser().resolve()
        if not self.model_dir.exists():
            raise FileNotFoundError(
                f"Kokoro model directory does not exist: {self.model_dir}"
            )
        self.device = device or (
            "cuda"
            if torch.cuda.is_available()
            else "mps"
            if hasattr(torch.backends, "mps") and torch.backends.mps.is_available()
            else "cpu"
        )
        self._model: Any = None
        self._pipeline: Any = None
        self._sample_rate = self.DEFAULT_SAMPLE_RATE

    @property
    def model(self) -> Any:
        if self._model is None:
            self._load()
        return self._model

    @property
    def pipeline(self) -> Any:
        if self._pipeline is None:
            self._init_pipeline()
        return self._pipeline

    def _checkpoint_path(self) -> Path:
        return self.model_dir / "kokoro-v1_0.pth"

    def _config_path(self) -> Path:
        return self.model_dir / "config.json"

    def _load(self) -> None:
        """Load Kokoro KModel from local checkpoint."""
        ckpt = self._checkpoint_path()
        if not ckpt.exists():
            raise FileNotFoundError(
                f"Kokoro checkpoint not found: {ckpt}. "
                "Download from https://huggingface.co/hexgrad/Kokoro-82M"
            )
        cfg = self._config_path()
        if not cfg.exists():
            raise FileNotFoundError(f"Kokoro config not found: {cfg}")

        from kokoro import KModel

        model = KModel(config=str(cfg), model=str(ckpt))
        model = model.to(self.device).eval()
        self._model = model

    def _init_pipeline(self) -> None:
        """Initialize KPipeline for phonemization."""
        from kokoro import KPipeline

        self._pipeline = KPipeline(
            lang_code="a",  # American English
            model=False,  # Don't create another model instance
            trf=False,
            device=self.device,
        )

    def synthesize(self, text: str, voice: str = "bm_george") -> bytes:
        """Synthesize speech from text.

        Returns WAV audio bytes.
        """
        pipe = self.pipeline
        model = self.model

        # Load voice embedding
        voice_tensor = self._load_voice(voice)

        # Phonemize + generate via pipeline
        # KPipeline yields (graphemes, phonemes, audio) tuples
        audio_chunks: list[torch.Tensor] = []
        for g, ps, audio in pipe(
            text, voice=voice, model=model, speed=1.0
        ):
            if audio is not None:
                audio_chunks.append(audio)

        if not audio_chunks:
            # Fallback: generate directly
            phonemes = self._phonemize_fallback(text)
            if not phonemes:
                raise ValueError(
                    f"Could not phonemize text: {text!r}"
                )
            tokens = self._tokenize(phonemes)
            if not tokens:
                raise ValueError(
                    f"Could not tokenize text: {text!r}"
                )
            token_tensor = torch.tensor(
                [tokens], dtype=torch.long, device=self.device
            )
            with torch.no_grad():
                waveform = model(token_tensor, voice_tensor)
            audio_chunks = [waveform.squeeze(0).cpu()]

        # Concatenate all audio chunks
        full_audio = torch.cat(audio_chunks) if len(audio_chunks) > 1 else audio_chunks[0]
        return _to_wav_bytes(full_audio, self._sample_rate)

    def _phonemize_fallback(self, text: str) -> str:
        """Phonemize text using the pipeline's G2P directly."""
        g2p = self.pipeline.g2p
        result = g2p(text)
        if result is None:
            return ""
        if isinstance(result, tuple):
            return result[0] if result[0] else ""
        if hasattr(result, "phonemes"):
            return str(result.phonemes)
        return str(result)

    def _tokenize(self, phonemes: str) -> list[int]:
        """Convert phoneme string to token IDs."""
        vocab = self.model.vocab
        sorted_tokens = sorted(vocab.keys(), key=len, reverse=True)
        ids: list[int] = []
        i = 0
        while i < len(phonemes):
            matched = False
            for token in sorted_tokens:
                if phonemes[i : i + len(token)] == token:
                    tid = vocab[token]
                    if isinstance(tid, (list, tuple)):
                        ids.extend(tid)
                    else:
                        ids.append(tid)
                    i += len(token)
                    matched = True
                    break
            if not matched:
                i += 1
        return ids

    def _load_voice(self, voice: str) -> torch.Tensor:
        """Load voice embedding from local .pt file or pipeline cache."""
        # Try pipeline voice cache first
        if voice in self.pipeline.voices:
            return self.pipeline.voices[voice].to(self.device)

        # Try loading from local directory
        candidates = [
            self.model_dir / "voices" / f"{voice}.pt",
            self.model_dir / f"voices-{voice}.pt",
        ]
        for path in candidates:
            if path.exists():
                emb = torch.load(
                    path, map_location=self.device, weights_only=True
                )
                if emb.ndim == 1:
                    emb = emb.unsqueeze(0)
                self.pipeline.voices[voice] = emb
                return emb

        # Fallback to bm_george
        fallback = "bm_george"
        for path in [
            self.model_dir / "voices" / f"{fallback}.pt",
            self.model_dir / f"voices-{fallback}.pt",
        ]:
            if path.exists():
                logger.warning(
                    "Voice %r not found, falling back to %r", voice, fallback
                )
                emb = torch.load(
                    path, map_location=self.device, weights_only=True
                )
                if emb.ndim == 1:
                    emb = emb.unsqueeze(0)
                self.pipeline.voices[fallback] = emb
                return emb

        raise FileNotFoundError(
            f"No voice embedding found for {voice!r} or fallback {fallback!r}"
        )

    def list_voices(self) -> list[str]:
        """List available voices from local files."""
        voices: list[str] = []
        for pattern in ("voices/*.pt", "voices-*.pt"):
            for f in sorted(self.model_dir.glob(pattern)):
                stem = f.stem
                name = stem.replace("voices-", "", 1) if stem.startswith("voices-") else stem
                if name not in voices:
                    voices.append(name)
        return sorted(voices)


# ---------------------------------------------------------------------------
# Convenience factory
# ---------------------------------------------------------------------------

_ENGINE_INSTANCE: KokoroTTSEngine | None = None


def get_kokoro_engine(model_dir: str | Path | None = None) -> KokoroTTSEngine:
    """Get or create the global Kokoro TTS engine instance."""
    global _ENGINE_INSTANCE
    if _ENGINE_INSTANCE is None:
        if model_dir is None:
            from pronunciation_api.json_config import PLUGIN_ROOT, env_str

            model_dir = env_str(
                "LEARNING_KOKORO_MODEL_DIR",
                str(PLUGIN_ROOT / "models" / "kokoro"),
            )
        _ENGINE_INSTANCE = KokoroTTSEngine(model_dir)
    return _ENGINE_INSTANCE


def reset_engine() -> None:
    """Reset the global engine instance (useful for testing)."""
    global _ENGINE_INSTANCE
    _ENGINE_INSTANCE = None
