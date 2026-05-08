# Batch Pipeline Workflow

Coordinate multi-step voice/audio processing jobs.

## Typical Uses

- Batch transcribe multiple recordings.
- Generate multiple TTS files from scripts.
- Translate subtitle folders.
- Plan full dubbing pipelines for several clips.

## Rules

1. Create one session per batch.
2. Record each input and output in `OUTPUTS.json`.
3. Prefer dry-run planning before long-running execution.
4. Keep partial failures isolated per item.
