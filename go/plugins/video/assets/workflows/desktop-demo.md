# Desktop Recording Demo Workflow

Use this when the user has a desktop, browser, or app recording and wants a
mobile-ready 9:16 product demo.

## Pipeline

1. Probe the source recording and preserve source metadata.
2. Smart-reframe to 9:16 using `focus_mode=window`, `zoom_mode=auto`, and
   `fit_mode=auto` unless the user asks for a different focus strategy.
3. Keep the active app window, cursor, typing, and primary UI motion visible in
   the mobile viewport.
4. Generate or accept a short narration script from `script`, `narration`,
   `voiceover`, `subtitle_text`, `objective`, or `topic`.
5. Split the script into readable SRT subtitle lines and time them across the
   video duration.
6. Generate local narration audio with macOS `say` or `espeak` when available.
7. Compose the final MP4 with burned subtitles when FFmpeg supports the
   `subtitles` filter; otherwise mux the generated SRT as an MP4 timed-text
   subtitle track.
8. Mux generated narration audio into the final MP4.
9. Save sidecar assets and a QA report under `.planning/video/demos/`.

## Useful Inputs

- `input_path`: required local desktop recording.
- `output_path`: optional final MP4 path.
- `objective`: app demo goal, used when no script is provided.
- `script`, `narration`, or `voiceover`: exact subtitle and audio text.
- `generate_subtitles=true|false`
- `burn_subtitles=true|false`
- `mux_subtitles=true|false`
- `generate_audio=true|false`
- `voice=<local-tts-voice>`

## Quality Gates

- Output is 9:16 and suitable for mobile display.
- Important app controls and text are not cropped away.
- Captions are readable and stay inside lower safe zones.
- Generated narration is present when local TTS is available.
- Report records subtitle path, subtitle burn/mux status, narration path,
  warnings, and final output.
