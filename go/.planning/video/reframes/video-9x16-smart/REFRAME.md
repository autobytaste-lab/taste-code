# Smart 9:16 Reframe

Input: `/Users/dev/Desktop/video.mov`
Output: `/Users/dev/Desktop/video_9x16_smart.mp4`
Method: opencv_action_aware_tracking
Focus mode: auto
Target: 1080x1920
Frames: 1302
Detections: 651
Sampled frames: 651

## Source

- Width: 3840
- Height: 2160
- FPS: 13.095
- Duration: 99.448
- Audio copied: False

## Focus Tracking

- subject_hits: 33
- cursor_hits: 651
- motion_or_keyboard_hits: 479
- last_focus: cursor
- sample_interval: 2
- smoothing: 0.25
- dead_zone: 0.08

## Warnings

- FFmpeg was unavailable or muxing failed; output may not include source audio.

## Quality Checks

- [ ] Mouse/cursor, keyboard typing, or primary screen action remains inside the vertical crop for desktop recordings.
- [ ] Subject remains inside the vertical crop.
- [ ] Output aspect ratio is correct.
- [ ] Captions and overlays stay inside safe zones.
- [ ] Audio is present and synchronized when the input has audio.
