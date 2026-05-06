# Dub Video Workflow

Create a translated/dubbed media pipeline.

## Pipeline

1. Ingest local video/audio or download from a URL.
2. Extract audio with ffmpeg.
3. Optionally isolate vocals with Demucs.
4. Transcribe source speech.
5. Translate subtitles/script.
6. Generate target-language TTS or consent-gated cloned voice.
7. Export dubbed audio and optional muxed video.
8. Write manifest and QA notes.

## Inputs

- `input_path` or `video_url`
- `source_language`
- `target_language`
- `stt_engine`
- `translator`
- `tts_engine`
- `voice`

## Acceptance Criteria

- Source subtitles exist.
- Translated subtitles exist.
- Dubbed audio exists or is planned with missing dependency reasons.
- Manifest records every engine and artifact path.
