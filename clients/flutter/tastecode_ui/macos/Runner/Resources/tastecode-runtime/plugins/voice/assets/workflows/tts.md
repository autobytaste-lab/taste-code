# Text-to-Speech Workflow

Generate speech audio from text or script files.

## Inputs

- `text` or `text_path`: source script
- `engine`: `edge-tts` or `kokoro` for MVP; later F5/E2/CosyVoice for cloning
- `voice`: engine-specific voice identifier
- `rate`, `pitch`, `volume`: optional prosody controls
- `output_path`: target audio file

## Steps

1. Validate script input and normalize whitespace.
2. Check engine availability with `/voice status`.
3. Generate audio under `.planning/voice/.../audio` by default.
4. Record engine, voice, text length, and output path.

## Acceptance Criteria

- Audio file exists when dependencies are installed and execution is requested.
- Dry run creates a plan/session when dependencies are missing.
- Output path stays within the workspace.
