# OpenShorts Reference Notes

Reference repo: https://github.com/mutonby/openshorts

This TasteCode session uses OpenShorts as a workflow and architecture reference,
not as copied implementation code.

## Relevant Reference Summary

# OpenShorts Reference

OpenShorts is an open source AI video platform combining three product patterns:

- Clip Generator: turn long videos into vertical shorts.
- AI Shorts: create UGC-style marketing videos from a product URL or brief.
- YouTube Studio: generate thumbnails, titles, descriptions, and publishing
  metadata.

Important implementation ideas to reuse at the product-pattern level:

- A job queue for long media tasks.
- Website or source-video analysis before script generation.
- Word-level transcription for accurate captions.
- Scene or moment detection before cutting clips.
- 9:16 reframing with subject tracking or background fill.
- Smooth crop movement with a dead zone to avoid jitter.
- Hook text overlays.
- Subtitle styling with mobile readability checks.
- A structured render input for video, subtitles, hooks, and effects.
- FFmpeg for practical media assembly.
- Optional Remotion composition for richer preview/render flows.
- Gallery and metadata output for review and publishing.

Do not vendor code, copy protected assets, or assume the user's project should
adopt the full OpenShorts stack. Use the current repository's architecture first.
