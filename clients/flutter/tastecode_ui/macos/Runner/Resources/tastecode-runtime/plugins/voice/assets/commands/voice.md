# /voice

Use the TasteCode voice plugin for speech recognition, translation, TTS, voice cloning planning, vocal isolation, YouTube audio extraction, and dubbing workflows.

## Common Commands

```text
/voice list
/voice status
/voice plan "Create English dubbed audio from a Korean interview"
/voice run dub-video
/voice tts text="Hello world" engine=edge-tts voice=en-US-AriaNeural
/voice stt input_path=audio.mp3 engine=faster-whisper language=auto
/voice youtube url=https://youtube.com/watch?v=... format=mp3 dry_run=true
```

## Operating Rules

1. Prefer planning mode before heavy model downloads or GPU workflows.
2. Keep generated artifacts under `.planning/voice` unless explicitly requested.
3. For voice cloning, require user-controlled source material and consent.
4. Do not copy Voice-Pro GPL implementation code into TasteCode.
5. Record dependencies, model choices, and outputs in the session manifest.
