# Isolate Vocals Workflow

Separate vocals and accompaniment stems with Demucs or another local separator.

## Inputs

- `input_path`: source audio/video file
- `engine`: `demucs`
- `stems`: requested stems, usually `vocals,accompaniment`
- `output_path` or output directory

## Steps

1. Validate input file.
2. Check Demucs availability and hardware constraints.
3. Run separation into a session output directory.
4. Record generated stem paths.

## Acceptance Criteria

- Stem files exist when executed.
- Missing Demucs returns install guidance.
- Large-file/GPU warnings are visible in the plan.
