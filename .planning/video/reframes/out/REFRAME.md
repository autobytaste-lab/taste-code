# Smart 9:16 Reframe

Input: `/private/var/folders/5z/28d35tkx061_64bkkcpddwc80000gn/T/tmp.OBmkroEjOE/source.mp4`
Output: `/private/var/folders/5z/28d35tkx061_64bkkcpddwc80000gn/T/tmp.OBmkroEjOE/out.mp4`
Method: opencv_action_aware_tracking_zoom_fit
Focus mode: window
Zoom mode: auto
Fit mode: auto
Target: 180x320
Frames: 36
Detections: 36
Sampled frames: 36

## Source

- Width: 320
- Height: 180
- FPS: 12.0
- Duration: 3.0
- Audio copied: True

## Focus Tracking

- subject_hits: 0
- cursor_hits: 0
- window_hits: 36
- motion_or_keyboard_hits: 0
- last_focus: window
- sample_interval: 1
- smoothing: 0.22
- dead_zone: 0.06

## Smart Zoom

- min_zoom: 1.0
- max_zoom: 1.0
- avg_zoom: 1.0
- configured_min_zoom: 1.0
- configured_max_zoom: 2.0
- subject_padding: 0.22
- zoom_smoothing: 0.165
- zoom_dead_zone: 0.04
- oversized_focus_samples: 36
- contain_fit_frames: 36

## Warnings

- Used contain fit on oversized focus regions so the active subject/window could remain visible inside the vertical frame.

## Quality Checks

- [ ] Mouse/cursor, keyboard typing, or primary screen action remains inside the vertical crop for desktop recordings.
- [ ] Subject or active window remains inside the vertical frame after pan and zoom.
- [ ] Zoom changes are smooth and do not pulse during minor movement.
- [ ] Output aspect ratio is correct.
- [ ] Captions and overlays stay inside safe zones.
- [ ] Audio is present and synchronized when the input has audio.
