# Render Pipeline Workflow

Use this to implement or verify the rendering layer.

## Data Contract

Render input should describe:

- `videoUrl`
- `durationInFrames`
- `fps`
- `width`
- `height`
- `subtitles`
- `hook`
- `effects`

## Rendering Options

- Remotion composition for browser/native rendering.
- FFmpeg fallback for cutting, subtitle burning, hook overlays, and final mux.
- Queue-based worker when rendering is long-running.

## Verification

- Render a short sample.
- Check first frame, midpoint, and final frame.
- Verify audio duration matches video duration.
- Verify captions do not overlap critical visuals.
- Record command, output path, and failure logs.
