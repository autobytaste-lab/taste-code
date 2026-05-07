# TasteCode Voice Plugin

The `voice` plugin adds workflow-first voice and audio production capabilities to TasteCode, inspired by the open-source Voice-Pro project without vendoring Voice-Pro implementation code.

## Capabilities

- Speech-to-text planning and execution wrappers for Whisper-family engines.
- Subtitle/text translation workflows.
- Text-to-speech workflows, starting with lightweight Edge-TTS support when installed.
- Voice cloning workflow planning for F5-TTS, E2-TTS, and CosyVoice with explicit consent/safety gates.
- YouTube/media download planning and optional `yt-dlp` wrappers.
- Vocal isolation planning for Demucs.
- End-to-end dubbing pipeline planning.

## Example Usage

```text
/voice list
/voice plan "Create English dubbed version of a Korean interview"
/voice status
/voice build profile=full
/voice tts text="Hello world" engine=edge-tts voice=en-US-AriaNeural
/voice stt input_path=audio.mp3 engine=faster-whisper language=auto
/voice dub input_path=video.mp4 source_language=ko target_language=en
```

## Production Build

Use `/voice build` to generate a reviewable local production-runtime scaffold under `.planning/voice/build`:

- `requirements-voice.txt` for the selected dependency profile.
- `install_voice_runtime.sh` to create a local Python virtual environment.
- `voice_tool.sh` launcher bound to the bundled plugin.
- `BUILD_MANIFEST.json` with dependency status, model notes, safety notes, and next steps.

Supported profiles are `core`, `stt`, `isolation`, `clone`, and `full`. Heavy model downloads and cloning engines remain manual/consent-gated so production setup is explicit and license-aware.

## Planning Artifacts

The plugin writes state under:

```text
.planning/voice/
  sessions/<session-id>/
    PLAN.md
    INPUTS.json
    OUTPUTS.json
    STATUS.md
    artifacts/
    audio/
    media/
    subtitles/
```

## Licensing Note

Voice-Pro is GPL-3.0. This plugin uses Voice-Pro as a feature and workflow reference only. Do not copy Voice-Pro implementation code into TasteCode unless the project intentionally accepts the resulting license obligations.

## Safety Note

Voice cloning can be misused. The plugin should require user-controlled input, consent confirmation, and explicit model download/runtime choices before executing zero-shot cloning workflows.
