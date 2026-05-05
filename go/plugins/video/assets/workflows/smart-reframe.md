# Smart 9:16 Reframe Workflow

Use this when the user has a local source video and wants a vertical short.

## Pipeline

1. Probe video dimensions, frame rate, duration, and audio.
2. Detect action focus every few frames:
   - faces/people when present,
   - mouse pointer or insertion caret for macOS/desktop recordings,
   - active app/browser windows,
   - keyboard typing, menu changes, dragged windows, and other UI motion.
3. Blend those signals into an automatic focus point, preferring cursor/action
   for screen recordings while still honoring people/face subjects.
4. Compute a padded focus box and adjust crop scale so the subject/window fits.
5. Smooth pan and zoom with separate dead zones so the camera does not jitter or pulse.
6. Crop to the requested aspect ratio, usually 9:16.
7. If the subject/window is too large for a vertical crop, use contain fit over
   a blurred background so it remains inside the frame.
8. Resize to the target platform size, usually 1080x1920.
9. Mux the original audio back with FFmpeg.
10. Write a reframe QA report under `.planning/video/reframes/`.

## Smart Zoom Options

- `zoom_mode=auto|fit|off`: enable or disable dynamic zoom.
- `fit_mode=auto|contain|crop|off`: choose whether oversized focus regions
  should be contained over a blurred background.
- `focus_mode=window`: prioritize fitting an active app/browser window.
- `subject_padding`, `min_zoom`, `max_zoom`, `zoom_smoothing`, and
  `zoom_dead_zone` tune framing and motion.

## Fallback

If OpenCV is unavailable but FFmpeg exists, use the background-fill strategy:
blurred full-frame background plus centered foreground. This preserves all
visual content but is less subject-aware than tracking.

## Quality Gates

- Mouse/cursor, keyboard typing, or active UI motion remains visible for desktop or macOS screen recordings.
- Subject or active window remains visible across fast movement.
- Crop and zoom do not jitter during small subject movement.
- Output dimensions match target width and height.
- Audio is preserved when the input has audio.
- The report records warnings, frame count, detections, zoom stats, contain-fit
  frames, and output path.
