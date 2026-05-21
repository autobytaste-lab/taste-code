# Assets

## Required Inputs

- Objective: TasteCode product introduction video
- Source URL: none
- Input path: none

## Asset Registry

| Asset | Type | Source | Status | Notes |
| --- | --- | --- | --- | --- |
| Source video/product | input | user/repository/web | pending | Needed before final render |
| Script | text | assistant | pending | Generate from context |
| Captions | timed text | transcript/script | pending | Word or phrase timing |
| Hook overlay | graphic/text | assistant/design | pending | Mobile readable |
| B-roll | image/video | generated/captured | pending | Match claims |
| Render output | video | renderer | pending | Verify duration/aspect/audio |

## Service Options

- Local FFmpeg for cutting, compositing, and subtitle burning.
- Remotion for composition previews and richer overlays.
- Optional model providers for script, images, voice, or video depending on
  configured model capabilities.
