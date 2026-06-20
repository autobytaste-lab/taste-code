from __future__ import annotations

import os
from pathlib import Path

from transformers import AutoModelForCTC, AutoModelForSpeechSeq2Seq, AutoProcessor, AutoTokenizer

from pronunciation_api.json_config import (
    DEFAULT_ALIGNMENT_MODEL_DIR,
    DEFAULT_ALIGNMENT_MODEL_ID,
    DEFAULT_FALLBACK_ASR_MODEL_DIR,
    DEFAULT_FALLBACK_ASR_MODEL_ID,
    DEFAULT_LLM_MODEL_DIR,
    DEFAULT_LLM_MODEL_ID,
    DEFAULT_PRIMARY_ASR_MODEL_DIR,
    DEFAULT_PRIMARY_ASR_MODEL_ID,
    DEFAULT_TTS_MODEL_DIR,
    DEFAULT_TTS_MODEL_ID,
    DEFAULT_TTS_VOCODER_MODEL_DIR,
    DEFAULT_TTS_VOCODER_MODEL_ID,
    DEFAULT_VLM_MODEL_DIR,
    DEFAULT_VLM_MODEL_ID,
    env_path,
    env_str,
)

DEFAULT_ASR_MODEL_ID = DEFAULT_PRIMARY_ASR_MODEL_ID
DEFAULT_ASR_MODEL_DIR = DEFAULT_PRIMARY_ASR_MODEL_DIR


def _token_kwargs() -> dict[str, str]:
    token = os.getenv("HF_API_TOKEN", "").strip() or os.getenv("HUGGING_FACE_HUB_TOKEN", "").strip()
    return {"token": token} if token else {}


def _download_processor_only_model(*, model_id: str, model_dir: Path, label: str) -> None:
    """Download a generic model snapshot without requiring optional model classes.

    Some snapshots (for example SpeechT5) require optional tokenizer backends such
    as sentencepiece to instantiate AutoProcessor/AutoTokenizer. The downloader
    should still be able to mirror the Hugging Face snapshot so setup can finish
    and the runtime can install/use the optional backend later.
    """
    model_dir.mkdir(parents=True, exist_ok=True)
    print(f"Downloading {label} model snapshot {model_id} to {model_dir}")
    kwargs = _token_kwargs()
    try:
        from huggingface_hub import snapshot_download
    except ImportError as exc:  # pragma: no cover - dependency is installed with transformers in normal setup
        raise RuntimeError("huggingface_hub is required to download local model snapshots") from exc

    snapshot_download(
        repo_id=model_id,
        local_dir=str(model_dir),
        local_dir_use_symlinks=False,
        **kwargs,
    )

    try:
        processor = AutoProcessor.from_pretrained(model_dir, trust_remote_code=True)
        processor.save_pretrained(model_dir)
    except Exception as processor_exc:  # noqa: BLE001 - optional processor deps should not abort snapshot download
        try:
            tokenizer = AutoTokenizer.from_pretrained(model_dir, trust_remote_code=True)
            tokenizer.save_pretrained(model_dir)
        except Exception as tokenizer_exc:  # noqa: BLE001 - snapshot files are already present
            print(f"Warning: downloaded {label} snapshot but could not instantiate processor/tokenizer: {processor_exc}; {tokenizer_exc}")
    print(f"Done: {label}")


def _download_ctc_model(*, model_id: str, model_dir: Path, label: str) -> None:
    model_dir.mkdir(parents=True, exist_ok=True)
    print(f"Downloading {label} CTC model {model_id} to {model_dir}")
    kwargs = _token_kwargs()
    processor = AutoProcessor.from_pretrained(model_id, **kwargs)
    model = AutoModelForCTC.from_pretrained(model_id, **kwargs)
    processor.save_pretrained(model_dir)
    model.save_pretrained(model_dir)
    print(f"Done: {label}")


def _download_whisper_model(*, model_id: str, model_dir: Path, label: str) -> None:
    model_dir.mkdir(parents=True, exist_ok=True)
    print(f"Downloading {label} Whisper model {model_id} to {model_dir}")
    kwargs = _token_kwargs()
    processor = AutoProcessor.from_pretrained(model_id, **kwargs)
    model = AutoModelForSpeechSeq2Seq.from_pretrained(model_id, **kwargs)
    processor.save_pretrained(model_dir)
    model.save_pretrained(model_dir)
    print(f"Done: {label}")


def _mode_enabled(mode: str, names: set[str]) -> bool:
    selected = {part.strip().lower() for part in mode.split(",") if part.strip()}
    return "all" in selected or bool(selected & names)


def main() -> None:
    asr_model_id = env_str("PRONUNCIATION_ASR_MODEL_ID", env_str("PRONUNCIATION_MODEL_ID", DEFAULT_ASR_MODEL_ID))
    asr_model_dir = env_path("PRONUNCIATION_ASR_MODEL_DIR", DEFAULT_ASR_MODEL_DIR)
    fallback_model_id = env_str("PRONUNCIATION_FALLBACK_ASR_MODEL_ID", DEFAULT_FALLBACK_ASR_MODEL_ID)
    fallback_model_dir = env_path("PRONUNCIATION_FALLBACK_ASR_MODEL_DIR", DEFAULT_FALLBACK_ASR_MODEL_DIR)
    alignment_model_id = env_str("PRONUNCIATION_PRONUNCIATION_MODEL_ID", env_str("PRONUNCIATION_ALIGNMENT_MODEL_ID", DEFAULT_ALIGNMENT_MODEL_ID))
    alignment_model_dir = env_path("PRONUNCIATION_PRONUNCIATION_MODEL_DIR", env_path("PRONUNCIATION_ALIGNMENT_MODEL_DIR", DEFAULT_ALIGNMENT_MODEL_DIR))
    llm_model_id = env_str("PRONUNCIATION_LLM_MODEL_ID", env_str("LEARNING_CHAT_MODEL", DEFAULT_LLM_MODEL_ID))
    llm_model_dir = env_path("PRONUNCIATION_LLM_MODEL_DIR", env_path("LEARNING_CHAT_MODEL_DIR", DEFAULT_LLM_MODEL_DIR))
    vlm_model_id = env_str("PRONUNCIATION_VLM_MODEL_ID", DEFAULT_VLM_MODEL_ID)
    vlm_model_dir = env_path("PRONUNCIATION_VLM_MODEL_DIR", DEFAULT_VLM_MODEL_DIR)
    tts_model_id = env_str("PRONUNCIATION_TTS_MODEL_ID", DEFAULT_TTS_MODEL_ID)
    tts_model_dir = env_path("PRONUNCIATION_TTS_MODEL_DIR", DEFAULT_TTS_MODEL_DIR)
    tts_vocoder_model_id = env_str("PRONUNCIATION_TTS_VOCODER_MODEL_ID", DEFAULT_TTS_VOCODER_MODEL_ID)
    tts_vocoder_model_dir = env_path("PRONUNCIATION_TTS_VOCODER_MODEL_DIR", DEFAULT_TTS_VOCODER_MODEL_DIR)
    mode = env_str("PRONUNCIATION_DOWNLOAD_MODE", "all").lower()

    if _mode_enabled(mode, {"asr", "whisper", "transcribe", "transcription", "primary"}):
        _download_whisper_model(model_id=asr_model_id, model_dir=asr_model_dir, label="primary ASR/transcription")
    if _mode_enabled(mode, {"fallback", "fallback-asr", "pronunciation-correction"}):
        _download_ctc_model(model_id=fallback_model_id, model_dir=fallback_model_dir, label="fallback ASR/pronunciation correction")
    if _mode_enabled(mode, {"alignment", "aligner", "ctc", "scoring", "pronunciation"}):
        _download_ctc_model(model_id=alignment_model_id, model_dir=alignment_model_dir, label="CTC acoustic scoring")
    if _mode_enabled(mode, {"llm", "chat", "gemma"}):
        _download_processor_only_model(model_id=llm_model_id, model_dir=llm_model_dir, label="local chat/LLM")
    if _mode_enabled(mode, {"tts", "speech", "speecht5"}):
        _download_processor_only_model(model_id=tts_model_id, model_dir=tts_model_dir, label="local TTS")
    if _mode_enabled(mode, {"tts", "speech", "vocoder", "hifigan"}):
        _download_processor_only_model(model_id=tts_vocoder_model_id, model_dir=tts_vocoder_model_dir, label="local TTS vocoder")
    if _mode_enabled(mode, {"vlm", "vision", "vision-language", "qwen"}):
        _download_processor_only_model(model_id=vlm_model_id, model_dir=vlm_model_dir, label="local vision-language")


if __name__ == "__main__":
    main()
