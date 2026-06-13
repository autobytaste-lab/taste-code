# Translate Subtitles Workflow

Translate subtitle or text artifacts while preserving structure where possible.

## Inputs

- `input_path`: SRT/VTT/TXT file
- `source_language`: source language or `auto`
- `target_language`: target language
- `translator`: `deep-translator`, `azure`, or `local`

## Steps

1. Validate the input file.
2. Parse subtitle timestamps when applicable.
3. Translate caption text in chunks while preserving ordering.
4. Rebuild SRT/VTT with original timing.
5. Save translated output under `.planning/voice/.../subtitles`.
6. Record translator, source/target languages, and line counts.

## Acceptance Criteria

- Translated artifact exists.
- SRT/VTT timing remains valid.
- Original file is not overwritten.
- API keys are never printed in logs.
