---
name: video
description: Use when creating, planning, editing, rendering, QA'ing, or smart-reframing short-form video workflows in TasteCode, including UGC shorts, long-video clip extraction, YouTube metadata packages, 9:16 mobile reframing, desktop recording demo processing, captions, narration audio, hooks, storyboard, render plans, and OpenShorts-inspired video features.
---

# Video

Use TasteCode's built-in `video` tool as the entry point for video work. It creates persistent planning artifacts under `.planning/video`, loads bundled workflow references, and can smart-reframe local videos to vertical formats or process desktop recordings into mobile demo videos with captions and narration.

## Workflow

1. Inspect the project first when implementing video features, render pipelines, or UI.
2. Call `video` with the smallest fitting action:
   - `{"action":"status"}` to inspect the latest video session.
   - `{"action":"plan","objective":"..."}` or `{"action":"ugc","product_url":"...","objective":"..."}` to create a production plan.
   - `{"action":"clip","url":"...","args":"..."}` for long-form source-to-short planning.
   - `{"action":"run","name":"ai-shorts"}` or `{"action":"run","name":"render-pipeline"}` to load bundled workflow instructions.
   - `{"action":"reframe","input_path":"media/source.mp4","output_path":"media/source-9x16.mp4","strategy":"smart","zoom_mode":"auto","fit_mode":"auto"}` for local 9:16 reframing with tracking and smart zoom.
   - `{"action":"demo","input_path":"media/desktop.mov","output_path":"media/app-demo-9x16.mp4","objective":"mobile app walkthrough"}` to create a 9:16 desktop app demo with generated subtitles and narration audio.
3. Read generated planning files before implementing: `PLAN.md`, `SCRIPT.md`, `STORYBOARD.md`, `ASSETS.md`, `RENDER_PLAN.md`, and `QA.md`.
4. For production code, prefer the repository's existing stack. Use FFmpeg for reliable media operations and Remotion or the app's frontend stack only when a composition layer is useful.
5. Verify outputs with real evidence: dimensions, duration, audio presence, captions/readability, first/mid/final frame checks, and saved output paths.

## Rules

- Do not invent final script copy from templates alone; derive it from user context, source analysis, and project context.
- Keep mobile 9:16 safe zones in mind for captions, hooks, and platform UI.
- Record unresolved media risks in the video session QA artifact.
- When `reframe` needs dependencies, use `strategy:"background"` with FFmpeg as a fallback if OpenCV tracking is unavailable.
- For desktop recordings or large windows, prefer `focus_mode:"window"` or `focus_mode:"action"` plus `fit_mode:"auto"` so the active window can zoom out into the frame instead of being cropped away.
- For desktop app demos, pass user-approved `script`, `narration`, or `voiceover` text when available; otherwise provide a specific `objective` so generated subtitles and audio are context-aware.
- Keep `mux_subtitles:true` for demo videos unless the user explicitly wants sidecar-only subtitles; it preserves FFmpeg subtitle output even when burn-in is unavailable.
- If a user asks to build video support in a codebase, load the relevant workflow first, then implement the feature and update tests/docs.
