# Smart 9:16 Reframe

Input: `/Users/dev/autobytaste/taste-code/go/.tastecode/recordings/shopee_flash_vietnam_demo.mov`
Output: `/Users/dev/autobytaste/taste-code/go/.tastecode/videos/shopee_flash_vietnam_9x16.mp4`
Method: opencv_action_aware_tracking_zoom_fit
Focus mode: auto
Zoom mode: fit
Fit mode: contain
Target: 1080x1920
Frames: 599
Detections: 150
Sampled frames: 150

## Source

- Width: 3840
- Height: 2160
- FPS: 30.0
- Duration: 19.942
- Audio copied: True

## Focus Tracking

- subject_hits: 0
- cursor_hits: 150
- window_hits: 0
- motion_or_keyboard_hits: 109
- last_focus: cursor
- sample_interval: 4
- smoothing: 0.2
- dead_zone: 0.06

## Smart Zoom

- min_zoom: 1.034
- max_zoom: 1.746
- avg_zoom: 1.223
- configured_min_zoom: 1.0
- configured_max_zoom: 2.2
- subject_padding: 0.2
- zoom_smoothing: 0.15000000000000002
- zoom_dead_zone: 0.04
- oversized_focus_samples: 107
- contain_fit_frames: 427

## Warnings

- Used contain fit on oversized focus regions so the active subject/window could remain visible inside the vertical frame.

## Quality Checks

- [ ] Mouse/cursor, keyboard typing, or primary screen action remains inside the vertical crop for desktop recordings.
- [ ] Subject or active window remains inside the vertical frame after pan and zoom.
- [ ] Zoom changes are smooth and do not pulse during minor movement.
- [ ] Output aspect ratio is correct.
- [ ] Captions and overlays stay inside safe zones.
- [ ] Audio is present and synchronized when the input has audio.
