# TasteCode Video Plugin

This bundled plugin adds `/video` as a short-form video workflow driver for
TasteCode. It is inspired by OpenShorts concepts: clip generation, AI UGC
shorts, captions, hook overlays, Remotion/FFmpeg rendering, QA, and publishing
handoff.

The plugin does not vendor OpenShorts application code. It also does not vendor
Pixelle-Video; Pixelle integration is a local lifecycle handoff layer that writes
plans, setup helpers, readiness checks, and redacted run artifacts. Plain
`/video pixelle` submits a local Pixelle job when a checkout and config are
ready; otherwise it bootstraps checkout/config state and explains the next
step. It creates structured
planning sessions under `.planning/video/` and durable metadata under
`.tastecode/video/`, then returns assistant instructions so TasteCode can build,
adapt, or generate the requested video feature in the active repository.

Example slash commands:

```text
/video new "launch short for our AI notes app"
/video ugc product_url=https://example.com objective="30 second founder ad"
/video clip https://youtube.com/watch?v=... "extract 3 best moments"
/video youtube "title and thumbnail package for release demo"
/video storyboard
/video render-plan
/video reframe input_path=media/source.mp4 output_path=media/source-9x16.mp4 zoom_mode=auto fit_mode=auto
/video demo input_path=media/desktop-recording.mov output_path=media/app-demo-9x16.mp4 objective="mobile app walkthrough"
/video pixelle topic="Why reading changes your brain"
/video pixelle_plan topic="Why reading changes your brain"
/video pixelle topic="Why reading changes your brain" dry_run=true
/video pixelle_setup service_dir="$HOME/.tastecode/services/pixelle-video"
/video pixelle_check
/video pixelle_run topic="Launch teaser"
/video status
/video workflow ai-shorts
```

Generic plugin calls also work:

```text
/plugin run video {"action":"plan","objective":"Build a short-form video generator"}
```

Session artifacts include:

- `PLAN.md`
- `SCRIPT.md`
- `STORYBOARD.md`
- `ASSETS.md`
- `RENDER_PLAN.md`
- `QA.md`
- `OPENSHORTS_REFERENCE.md`

Pixelle-Video handoff artifacts are written under `~/.tastecode/tmp/video/pixelle/` by default so generated video files and run artifacts do not land in the repository planning tree. Override with `pixelle_output_dir`, `output_dir`, or `TASTECODE_VIDEO_TMP` when needed:

- `job.json` records the normalized topic, style/template, aspect ratio,
  duration, backend mode, service directory, config path, checkout/config
  lifecycle result, expected output directory, and whether the job is
  dry-run/live-requested.
- `status.json` records readiness checks, warnings, checkout/config/submit
  results, and a redacted local command or remote request preview.
- `README.md` explains the next manual commands for the session.
- `pixelle.config.example.yaml` is an example only; keep real secrets in your
  Pixelle config or environment and never paste secret values into prompts.
- `~/.tastecode/tmp/video/pixelle/bin/pixelle-helper status` checks local readiness
  without network access and redacts known model/API key environment variables.
  The helper also exposes `ensure-checkout`, `ensure-config`, `submit`, `watch`,
  and `dry-run-job` lifecycle commands.

Troubleshooting Pixelle checks:

- `service dir missing` means Pixelle-Video has not been cloned to the selected
  `service_dir` yet. Plain `/video pixelle` attempts an auto-clone when it needs
  a checkout; `pixelle_plan` and `pixelle_check` never clone or generate.
- `config missing` means no Pixelle config file exists at `config_path`; plain
  `/video pixelle` creates a no-secret template when a checkout exists, then asks
  you to fill it locally before submission.
- `backend_url not configured` is expected for local handoff mode. Add
  `backend=remote backend_url=https://...` only for a service you control.
- Local generation no longer requires `confirm_live=true`; `dry_run=true` forces
  preview/planning only, and `pixelle_plan` remains the safest no-run action.
- GPU, model weights, TTS, ComfyUI, and other Pixelle runtime dependencies are
  external to TasteCode.

Smart reframing writes an additional `REFRAME.md` report under
`.planning/video/reframes/` and produces a vertical video output. OpenCV enables
action-aware tracking: faces/people, mouse pointers or carets, keyboard typing
changes, active windows, menu movement, dragged windows, and other active UI
motion. Smart zoom adjusts the crop scale over time so a small subject can zoom
in and a larger subject/window can zoom back out. When a focus region is too
wide or tall for a true vertical crop, `fit_mode=auto` can place that
subject/window over a blurred background so it remains visible in the 9:16
frame. FFmpeg is used for audio muxing and the background-fill fallback
strategy.

Useful reframe options:

- `zoom_mode=auto|fit|off`
- `fit_mode=auto|contain|crop|off`
- `focus_mode=auto|subject|action|cursor|motion|window`
- `subject_padding=0.22`, `min_zoom=1.0`, `max_zoom=2.4`
- `zoom_smoothing=0.16`, `zoom_dead_zone=0.04`

Mobile app demo processing:

- `action=demo` or `/video demo` takes a desktop recording and produces a
  mobile-ready 9:16 demo video.
- It defaults to `focus_mode=window`, `zoom_mode=auto`, and `fit_mode=auto` so
  app/browser windows stay readable on mobile.
- It can generate a sidecar SRT file, burn subtitles into the video, and
  synthesize narration audio with local text-to-speech (`say` on macOS or
  `espeak` when available).
- When the local FFmpeg build cannot burn subtitles because the `subtitles`
  filter is missing, it muxes the generated SRT as an MP4 timed-text subtitle
  track by default (`mux_subtitles=true`).
- Provide `script`, `narration`, `voiceover`, or `objective` to control the
  generated captions and audio. Without explicit script text, the tool derives
  a short demo narration from the objective and source metadata.
- Demo reports are written under `.planning/video/demos/`.

Local media dependencies:

- `ffmpeg` and `ffprobe` for fallback rendering, audio muxing, and metadata.
- `opencv-python` for `strategy=smart` action-aware tracking of faces/people, cursor/caret focus, keyboard typing, and UI motion.
- `say` on macOS or `espeak` for automatic narration audio generation.

The resulting instructions bias the assistant toward the current project stack
and only add dependencies when the repository needs them.
