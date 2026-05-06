# Voice Clone Workflow

Plan zero-shot voice cloning using engines such as F5-TTS, E2-TTS, or CosyVoice.

## Inputs

- `reference_audio`: user-controlled reference voice audio
- `reference_text`: transcript of the reference audio
- `target_text`: text to synthesize
- `engine`: `f5`, `e2`, or `cosyvoice`
- `language`: target/source language

## Safety Gate

Before execution, confirm:

1. The user owns or has permission to use the reference voice.
2. The output will not be used for impersonation, fraud, harassment, or deception.
3. Model downloads, GPU requirements, and runtime costs are acceptable.

## Acceptance Criteria

- Missing consent leaves the workflow in planning mode.
- Reference audio path is validated before execution.
- Generated artifacts are clearly marked as synthetic.
