# Speech-to-Text Workflow

Transcribe local audio or video into text and subtitle artifacts.

## Inputs

- `input_path`: source audio/video path
- `engine`: `whisper`, `faster-whisper`, `whisper-timestamped`, or `whisperx`
- `language`: source language or `auto`
- `model_size`: `tiny`, `base`, `small`, `medium`, `large`, or engine-specific profile
- `compute_type`: `auto`, `float16`, `int8`, etc.
- `format`: `srt`, `vtt`, `txt`, or `json`

## Steps

1. Validate `input_path` and available disk space.
2. Check `/voice status` dependency results.
3. Select the lightest model meeting quality needs.
4. Extract audio with ffmpeg when the input is video.
5. Run the selected transcription engine.
6. Write subtitle/text outputs under `.planning/voice/.../subtitles`.
7. Record model, language, duration, and command metadata.

## Acceptance Criteria

- Transcript output exists.
- Subtitle output is valid if requested.
- Metadata records engine/model/language.
- Missing dependencies fail with install guidance, not stack traces.
