from __future__ import annotations

import os
from pathlib import Path

from transformers import AutoModelForCTC, AutoProcessor

DEFAULT_MODEL_ID = "moxeeeem/wav2vec2-finetuned-pronunciation-correction"
DEFAULT_MODEL_DIR = Path(__file__).resolve().parents[2] / "models" / "wav2vec2-finetuned-pronunciation-correction"


def main() -> None:
    model_id = os.getenv("PRONUNCIATION_MODEL_ID", DEFAULT_MODEL_ID).strip() or DEFAULT_MODEL_ID
    model_dir = Path(os.getenv("PRONUNCIATION_MODEL_DIR", str(DEFAULT_MODEL_DIR))).expanduser()
    model_dir.mkdir(parents=True, exist_ok=True)
    print(f"Downloading {model_id} to {model_dir}")
    processor = AutoProcessor.from_pretrained(model_id)
    model = AutoModelForCTC.from_pretrained(model_id)
    processor.save_pretrained(model_dir)
    model.save_pretrained(model_dir)
    print("Done")


if __name__ == "__main__":
    main()
