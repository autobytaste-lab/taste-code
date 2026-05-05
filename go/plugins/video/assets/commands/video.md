# /video

Create or continue a short-form video production session in the current
workspace.

## Usage

```text
/video new "<objective>"
/video short "<topic or campaign>"
/video ugc product_url=<url> objective="<product video>"
/video clip <youtube-or-local-source> [focus]
/video youtube "<topic>"
/video storyboard
/video render-plan
/video reframe input_path=<local-video> [output_path=<output.mp4>] [zoom_mode=auto] [fit_mode=auto]
/video demo input_path=<desktop-recording> [output_path=<output.mp4>] [objective="<demo goal>"] [script="<narration>"] [mux_subtitles=true]
/video status
/video workflow <name>
```

## Behavior

1. Creates `.planning/video/<session>/` and `.tastecode/video/session.json`.
2. Records the video goal, mode, source, target platform, aspect ratio, script
   contract, storyboard, asset registry, render plan, QA checklist, and
   OpenShorts-inspired implementation notes.
3. Returns the next assistant instructions for live implementation or content
   generation.

## Reference Model

Use OpenShorts as a product-pattern reference:

- Long video to vertical clips.
- Website or product analysis to UGC short.
- Script, actor/voice, b-roll, captions, hook overlays, render, gallery, and
  publishing metadata.
- Remotion-style composition props and FFmpeg fallback render plan.
- Smart 9:16 reframing with OpenCV subject/window tracking, dynamic zoom, contain-fit for oversized focus regions, and FFmpeg audio muxing.
- Desktop recording to mobile demo processing with smart window tracking,
  generated SRT captions, burned or muxed FFmpeg subtitles, local TTS
  narration, and demo QA reports.

Do not copy proprietary assets or protected copy from a referenced source.
