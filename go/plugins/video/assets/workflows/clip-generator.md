# Clip Generator Workflow

Use this for turning a long video or local file into short clips.

## Pipeline

1. Ingest a YouTube URL or local video file.
2. Transcribe with word timestamps.
3. Detect scene boundaries.
4. Identify high-potential moments with start/end seconds.
5. Cut clips precisely.
6. Reframe to 9:16 with face or subject tracking when possible.
7. Add captions, hook overlays, and optional effects.
8. Export platform-ready files and metadata.

## Quality Gates

- Clip times use absolute seconds.
- Each clip has a clear hook and payoff.
- Captions stay readable on mobile.
- Subject stays in frame after reframing.
- Audio is normalized and not clipped.
- The reframe report records detections, warnings, output path, and audio mux status.
