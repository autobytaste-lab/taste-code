# YouTube Audio Workflow

Download or extract audio from a web video URL with `yt-dlp` and ffmpeg.

## Inputs

- `url`, `source_url`, or `video_url`
- `format`: `mp3`, `wav`, `m4a`, or original media format
- `output_path`: optional output directory/path

## Steps

1. Validate URL scheme and host.
2. Check `yt-dlp` and ffmpeg availability.
3. Download with `--no-playlist` by default.
4. Extract audio if requested.
5. Save output under `.planning/voice/outputs/downloads`.

## Acceptance Criteria

- Downloaded artifact path is recorded.
- Dry run plans the command without network/download execution.
- Copyright/user-rights caveats are visible when relevant.
