# SPDX-License-Identifier: Apache-2.0
"""
Text-to-Speech (TTS) engine using mlx-audio.

Supports:
- Kokoro (fast, lightweight)
- Chatterbox (multilingual, expressive)
- VibeVoice (realtime, low latency)
- VoxCPM (Chinese/English, high quality)
"""

import io
import logging
from dataclasses import dataclass
from pathlib import Path
from typing import Iterator, Union

import numpy as np

logger = logging.getLogger(__name__)

# Default models
DEFAULT_TTS_MODEL = "mlx-community/Kokoro-82M-bf16"

# Available voices per model family
KOKORO_VOICES = [
    "af_heart",
    "af_bella",
    "af_nicole",
    "af_sarah",
    "af_sky",
    "am_adam",
    "am_michael",
    "bf_emma",
    "bf_isabella",
    "bm_george",
    "bm_lewis",
]

CHATTERBOX_VOICES = ["default"]  # Uses reference audio for voice

# OpenAI-compatible voice aliases accepted by many clients. Map them to
# stable local Kokoro voices instead of passing unsupported voice names through
# to mlx-audio, where they fail later as a generic 500.
OPENAI_KOKORO_VOICE_ALIASES = {
    "alloy": "af_heart",
    "ash": "am_adam",
    "ballad": "af_bella",
    "coral": "af_sarah",
    "echo": "am_michael",
    "fable": "bf_emma",
    "nova": "af_nicole",
    "onyx": "bm_george",
    "sage": "af_sky",
    "shimmer": "bf_isabella",
}


@dataclass
class AudioOutput:
    """Output from TTS generation."""

    audio: np.ndarray
    sample_rate: int
    duration: float


class TTSEngine:
    """
    Text-to-Speech engine supporting multiple model families.

    Usage:
        engine = TTSEngine("mlx-community/Kokoro-82M-bf16")
        engine.load()
        audio = engine.generate("Hello world!", voice="af_heart")
        engine.save(audio, "output.wav")
    """

    def __init__(
        self,
        model_name: str = DEFAULT_TTS_MODEL,
    ):
        """
        Initialize TTS engine.

        Args:
            model_name: HuggingFace model name. Supported families:
                - Kokoro: mlx-community/Kokoro-82M-bf16, Kokoro-82M-4bit
                - Chatterbox: mlx-community/chatterbox-turbo-fp16
                - VibeVoice: mlx-community/VibeVoice-Realtime-0.5B-4bit
                - VoxCPM: mlx-community/VoxCPM1.5
        """
        self.model_name = model_name
        self.model = None
        self._loaded = False
        self._model_family = self._detect_family(model_name)

    def _detect_family(self, model_name: str) -> str:
        """Detect model family from name."""
        name_lower = model_name.lower()
        if "kokoro" in name_lower:
            return "kokoro"
        elif "chatterbox" in name_lower:
            return "chatterbox"
        elif "vibevoice" in name_lower:
            return "vibevoice"
        elif "voxcpm" in name_lower:
            return "voxcpm"
        elif "csm" in name_lower:
            return "csm"
        elif "cosyvoice" in name_lower:
            return "cosyvoice"
        else:
            return "kokoro"  # Default

    def load(self) -> None:
        """Load the TTS model."""
        if self._loaded:
            return

        try:
            from mlx_audio.tts.generate import load_model

            self.model = load_model(self.model_name)
            self._loaded = True
            logger.info(
                f"TTS model loaded: {self.model_name} (family: {self._model_family})"
            )
        except ImportError as e:
            logger.error(f"mlx-audio not installed: {e}")
            raise ImportError(
                "mlx-audio is required for TTS. Install with: pip install mlx-audio"
            ) from e

    def _ensure_kokoro_espeak_compat(self) -> None:
        """Patch Kokoro runtime compatibility issues in mlx-audio.

        Kokoro depends on optional phonemizer/espeak glue and on a harmonic
        source generator whose tensor lengths can diverge on newer MLX/mlx-audio
        combinations. Keep these shims local to Kokoro so other TTS engines are
        untouched.
        """
        if self._model_family != "kokoro":
            return
        self._ensure_kokoro_espeak_data_path()
        self._ensure_kokoro_sinegen_shape_compat()
        self._ensure_kokoro_generator_shape_compat()

    def _ensure_kokoro_espeak_data_path(self) -> None:
        """Patch phonemizer for misaki/Kokoro on newer releases.

        misaki imports ``EspeakWrapper.set_data_path()``, but newer phonemizer
        exposes ``data_path`` as a class attribute instead. Add the missing
        setter before Kokoro lazily imports misaki.espeak.
        """
        try:
            import os

            import espeakng_loader
            from phonemizer.backend.espeak.wrapper import EspeakWrapper

            os.environ.setdefault("ESPEAK_DATA_PATH", espeakng_loader.get_data_path())
        except ImportError:
            return
        if hasattr(EspeakWrapper, "set_data_path"):
            return

        def set_data_path(cls, path):
            cls.data_path = path

        EspeakWrapper.set_data_path = classmethod(set_data_path)

    def _ensure_kokoro_sinegen_shape_compat(self) -> None:
        """Patch mlx-audio Kokoro SineGen length mismatch with recent MLX.

        Some mlx-audio/Kokoro releases generate ``sine_waves`` with a time axis
        that differs slightly from ``uv``/``noise_amp`` after interpolation
        (for example 33600 vs 33900 samples), causing MLX broadcasting failures.
        Align the conditioning tensors to the generated sine length before noise
        injection. This mirrors the intended broadcast shape and preserves the
        generated audio path.
        """
        try:
            import mlx.core as mx
            from mlx_audio.tts.models.kokoro import istftnet
        except ImportError:
            return

        sine_gen = getattr(istftnet, "SineGen", None)
        if sine_gen is None or getattr(sine_gen, "_tastecode_shape_patch", False):
            return

        def _align_time_axis(value, target_len: int):
            current_len = value.shape[1]
            if current_len == target_len:
                return value
            if current_len > target_len:
                return value[:, :target_len, :]
            pad_len = target_len - current_len
            tail = value[:, -1:, :]
            return mx.concatenate([value, mx.broadcast_to(tail, (value.shape[0], pad_len, value.shape[2]))], axis=1)

        def patched_call(self, f0):
            fn = f0 * mx.arange(1, self.harmonic_num + 2)[None, None, :]
            sine_waves = self._f02sine(fn) * self.sine_amp
            target_len = sine_waves.shape[1]

            uv = _align_time_axis(self._f02uv(f0), target_len)
            noise_amp = uv * self.noise_std + (1 - uv) * self.sine_amp / 3
            noise = noise_amp * mx.random.normal(sine_waves.shape)

            sine_waves = sine_waves * uv + noise
            return sine_waves, uv, noise

        sine_gen.__call__ = patched_call
        sine_gen._tastecode_shape_patch = True

    def _ensure_kokoro_generator_shape_compat(self) -> None:
        """Patch Kokoro generator residual additions with mismatched time axes."""
        try:
            import mlx.core as mx
            from mlx_audio.tts.models.kokoro import istftnet
        except ImportError:
            return

        generator = getattr(istftnet, "Generator", None)
        if generator is None or getattr(generator, "_tastecode_shape_patch", False):
            return

        def _align_last_axis(value, target_len: int):
            current_len = value.shape[-1]
            if current_len == target_len:
                return value
            if current_len > target_len:
                return value[:, :, :target_len]
            pad_len = target_len - current_len
            tail = value[:, :, -1:]
            return mx.concatenate(
                [value, mx.broadcast_to(tail, (value.shape[0], value.shape[1], pad_len))],
                axis=2,
            )

        original_call = generator.__call__

        def patched_call(self, x, s, f0):
            f0 = self.f0_upsamp(f0[:, None].transpose(0, 2, 1))
            har_source, noi_source, uv = self.m_source(f0)
            har_source = mx.squeeze(har_source.transpose(0, 2, 1), axis=1)
            har_spec, har_phase = self.stft.transform(har_source)
            har = mx.concatenate([har_spec, har_phase], axis=1)
            har = har.swapaxes(2, 1)
            for i in range(self.num_upsamples):
                x = istftnet.leaky_relu(x, negative_slope=0.1)
                x_source = self.noise_convs[i](har)
                x_source = x_source.swapaxes(2, 1)
                x_source = self.noise_res[i](x_source, s)

                x = x.swapaxes(2, 1)
                x = self.ups[i](x, mx.conv_transpose1d)
                x = x.swapaxes(2, 1)

                if i == self.num_upsamples - 1:
                    x = self.reflection_pad(x)
                x_source = _align_last_axis(x_source, x.shape[-1])
                x = x + x_source

                xs = None
                for j in range(self.num_kernels):
                    block = self.resblocks[i * self.num_kernels + j](x, s)
                    xs = block if xs is None else xs + block
                x = xs / self.num_kernels

            x = istftnet.leaky_relu(x, negative_slope=0.01)

            x = x.swapaxes(2, 1)
            x = self.conv_post(x, mx.conv1d)
            x = x.swapaxes(2, 1)

            spec = mx.exp(x[:, : self.post_n_fft // 2 + 1, :])
            phase = mx.sin(x[:, self.post_n_fft // 2 + 1 :, :])
            return self.stft.inverse(spec, phase)

        patched_call._tastecode_original_call = original_call
        generator.__call__ = patched_call
        generator._tastecode_shape_patch = True

    def normalize_voice(self, voice: str | None) -> str:
        """Return a voice supported by the active TTS model family.

        Local TTS is exposed through an OpenAI-compatible endpoint, so clients
        often send OpenAI voices such as ``alloy``. Kokoro does not understand
        those names directly. Normalize known aliases and fall back to a safe
        default for unsupported values to keep the endpoint usable.
        """
        requested = (voice or "").strip()
        requested_lower = requested.lower()
        if self._model_family == "kokoro":
            if requested in KOKORO_VOICES:
                return requested
            if requested_lower in OPENAI_KOKORO_VOICE_ALIASES:
                mapped = OPENAI_KOKORO_VOICE_ALIASES[requested_lower]
                logger.info("Mapped OpenAI TTS voice %r to Kokoro voice %r", requested, mapped)
                return mapped
            logger.warning("Unsupported Kokoro TTS voice %r; falling back to af_heart", requested)
            return "af_heart"
        if self._model_family == "chatterbox":
            return requested if requested in CHATTERBOX_VOICES else "default"
        return requested or "default"

    def generate(
        self,
        text: str,
        voice: str = "af_heart",
        speed: float = 1.0,
        lang_code: str = "a",
    ) -> AudioOutput:
        """
        Generate speech from text.

        Args:
            text: Text to synthesize
            voice: Voice ID (model-specific)
            speed: Speech speed (0.5 to 2.0)
            lang_code: Language code (a=English, e=Spanish, f=French, etc.)

        Returns:
            AudioOutput with audio data and metadata
        """
        if not self._loaded:
            self.load()

        try:
            import mlx.core as mx

            self._ensure_kokoro_espeak_compat()
            voice = self.normalize_voice(voice)
            audio_chunks = []
            sample_rate = 24000  # Default for most models

            for result in self.model.generate(
                text=text,
                voice=voice,
                speed=speed,
                lang_code=lang_code,
            ):
                audio_data = result.audio
                if hasattr(result, "sample_rate"):
                    sample_rate = result.sample_rate

                # Convert mlx array to numpy
                if isinstance(audio_data, mx.array):
                    audio_np = np.array(audio_data.tolist(), dtype=np.float32)
                elif hasattr(audio_data, "tolist"):
                    audio_np = np.array(audio_data.tolist(), dtype=np.float32)
                else:
                    audio_np = np.array(audio_data, dtype=np.float32)

                audio_chunks.append(audio_np)

            if not audio_chunks:
                raise RuntimeError("No audio generated")

            # Concatenate all chunks
            full_audio = (
                np.concatenate(audio_chunks)
                if len(audio_chunks) > 1
                else audio_chunks[0]
            )
            duration = len(full_audio) / sample_rate

            return AudioOutput(
                audio=full_audio,
                sample_rate=sample_rate,
                duration=duration,
            )
        except Exception as e:
            logger.error(f"TTS generation failed: {e}")
            raise

    def stream_generate(
        self,
        text: str,
        voice: str = "af_heart",
        speed: float = 1.0,
    ) -> Iterator[AudioOutput]:
        """
        Stream speech generation chunk by chunk.

        Args:
            text: Text to synthesize
            voice: Voice ID
            speed: Speech speed

        Yields:
            AudioOutput chunks
        """
        if not self._loaded:
            self.load()

        sample_rate = 24000
        voice = self.normalize_voice(voice)

        for result in self.model.generate(
            text=text,
            voice=voice,
            speed=speed,
        ):
            audio_data = result.audio
            if hasattr(result, "sample_rate"):
                sample_rate = result.sample_rate

            if hasattr(audio_data, "tolist"):
                audio_np = np.array(audio_data.tolist(), dtype=np.float32)
            else:
                audio_np = np.array(audio_data, dtype=np.float32)

            yield AudioOutput(
                audio=audio_np,
                sample_rate=sample_rate,
                duration=len(audio_np) / sample_rate,
            )

    def save(
        self,
        audio: AudioOutput,
        path: Union[str, Path],
        format: str = "wav",
    ) -> None:
        """
        Save audio to file.

        Args:
            audio: AudioOutput to save
            path: Output file path
            format: Output format (wav, mp3)
        """
        try:
            from mlx_audio.tts import save_audio

            save_audio(audio.audio, str(path), sample_rate=audio.sample_rate)
            logger.info(f"Audio saved to {path}")
        except ImportError:
            # Fallback to scipy
            import scipy.io.wavfile as wav

            # Ensure audio is in correct format
            audio_int16 = (audio.audio * 32767).astype(np.int16)
            wav.write(str(path), audio.sample_rate, audio_int16)
            logger.info(f"Audio saved to {path} (scipy fallback)")

    def to_bytes(
        self,
        audio: AudioOutput,
        format: str = "wav",
    ) -> bytes:
        """
        Convert audio to bytes.

        Args:
            audio: AudioOutput to convert
            format: Output format (wav, mp3)

        Returns:
            Audio data as bytes
        """
        import scipy.io.wavfile as wav

        buffer = io.BytesIO()
        audio_int16 = (audio.audio * 32767).astype(np.int16)
        wav.write(buffer, audio.sample_rate, audio_int16)
        return buffer.getvalue()

    def get_voices(self) -> list:
        """Get available voices for current model."""
        if self._model_family == "kokoro":
            return KOKORO_VOICES
        elif self._model_family == "chatterbox":
            return CHATTERBOX_VOICES
        else:
            return ["default"]

    def unload(self) -> None:
        """Unload model to free memory."""
        self.model = None
        self._loaded = False
        logger.info("TTS model unloaded")


def generate_speech(
    text: str,
    model_name: str = DEFAULT_TTS_MODEL,
    voice: str = "af_heart",
    speed: float = 1.0,
) -> AudioOutput:
    """
    Convenience function to generate speech without managing engine.

    Args:
        text: Text to synthesize
        model_name: Model to use
        voice: Voice ID
        speed: Speech speed

    Returns:
        AudioOutput
    """
    engine = TTSEngine(model_name)
    engine.load()
    return engine.generate(text, voice=voice, speed=speed)
