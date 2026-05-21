# Render Plan

## Target

- Aspect ratio: 9:16
- Platform: YouTube Shorts, X/Twitter, LinkedIn, website hero crop
- Duration: 60 seconds
- Resolution: 1080×1920
- FPS: 30
- Style: polished dark SaaS product intro with neon accent, animated UI cards, readable captions

## Composition Data

```json
{
  "title": "TasteCode Product Introduction",
  "durationInFrames": 1800,
  "fps": 30,
  "width": 1080,
  "height": 1920,
  "safeZone": {
    "top": 180,
    "bottom": 300,
    "left": 72,
    "right": 72
  },
  "brand": {
    "name": "TasteCode",
    "tagline": "Your AI workspace for getting software done",
    "palette": ["#0B1020", "#111827", "#7C3AED", "#22D3EE", "#F8FAFC"]
  },
  "scenes": [
    {"start": 0, "end": 4, "caption": "What if your coding workspace could plan, build, and organize with you?"},
    {"start": 4, "end": 9, "caption": "Meet TasteCode — an AI-powered development workspace."},
    {"start": 9, "end": 18, "caption": "Turn ideas into plans, tasks, files, and reviewable work."},
    {"start": 18, "end": 31, "caption": "Coordinate agents for code, QA, docs, debugging, and automation."},
    {"start": 31, "end": 42, "caption": "Connect tools and MCP servers in one workflow."},
    {"start": 42, "end": 52, "caption": "Go from prompt → plan → implementation → proof."},
    {"start": 52, "end": 60, "caption": "TasteCode — your AI workspace for getting software done."}
  ]
}
```

## Render Options

### Option A — fastest local demo render

Use the `/video demo` tool or equivalent local FFmpeg pipeline to create a generated motion-graphics proof from the script. This is best when no live product screen recording is available.

Recommended output:

`/Users/dev/autobytaste/taste-code/.planning/video/video-20260520T232343Z-tastecode-product-introduction-video/tastecode-intro.mp4`

### Option B — product UI render

1. Launch TasteCode UI locally.
2. Record 5–8 second clips of:
   - home/chat workspace
   - composer prompt
   - plan/tasks/files
   - workforce/agent activity
   - MCP/plugin marketplace
   - review panel
3. Reframe/compose clips in vertical 9:16.
4. Add narration, captions, and final CTA.

### Option C — Remotion implementation

Create a typed composition with:

- `TasteCodeIntroComposition`
- scene cards driven by the JSON above
- generated captions
- audio narration sidecar
- exported `mp4` and poster frame

## Verification

- `ffprobe` confirms 1080×1920 or intended vertical output.
- Duration is 45–60 seconds.
- Captions stay readable on a phone viewport.
- Audio is present, not clipped, and synchronized enough for social publishing.
- Product claims remain accurate: AI workspace, agents, automation, review, MCP/tool connections.