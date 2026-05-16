# Pixelle-Video Backend Integration Design

## Purpose

Integrate [AIDC-AI/Pixelle-Video](https://github.com/AIDC-AI/Pixelle-Video) as a callable video-generation backend inside TasteCode's existing `/video` workflow/plugin.

The first version should let users run local Pixelle-Video jobs end to end from TasteCode with an explicit `/video pixelle` action and a full right-sidebar workflow panel. TasteCode manages the Pixelle checkout and local API process, while Pixelle's own `config.yaml` remains the source of truth for LLM, ComfyUI, RunningHub, TTS, template, and media settings.

## Scope

In scope:

- Add an explicit `/video pixelle` action to the existing video plugin.
- Auto-clone Pixelle-Video into a TasteCode-managed service directory.
- Verify local prerequisites: `git`, `uv`, Python 3.11 compatibility, `ffmpeg`, and Pixelle `config.yaml`.
- Start and reuse Pixelle's local FastAPI service via `uv run python api/app.py --host 127.0.0.1 --port <managed-port>`.
- Submit asynchronous Pixelle video-generation jobs through the local API.
- Support both topic-only generation and fixed-script generation.
- Persist Pixelle job sessions under `.planning/video/pixelle/<session-id>/`.
- Add full right-sidebar Pixelle workflow UX: setup status, config status, start/cancel/rerun, progress/logs, and generated video preview.
- Keep Pixelle secrets/configuration in Pixelle's own `config.yaml`; TasteCode stores only redacted diagnostics and request/session metadata.

Out of scope for v1:

- TasteCode-managed Pixelle secrets or migration of Pixelle config into TasteCode settings.
- Cloud deployment of Pixelle.
- Vendoring Pixelle Python code into TasteCode.
- Replacing the existing `/video generate` workflow.
- Supporting every Pixelle advanced pipeline beyond standard topic and fixed-script video generation.
- Automatically deleting Pixelle outputs.

## Current Context

Pixelle-Video is an Apache-2.0 Python 3.11 project for automated short-video generation. It includes:

- a Streamlit web UI;
- a FastAPI API under `api/`;
- a service layer under `pixelle_video/service.py`;
- async task management under `api/tasks`;
- output file serving under `api/files`;
- `uv`-based development/run workflow;
- dependencies including `fastapi`, `uvicorn`, `fastmcp`, `edge-tts`, `ffmpeg-python`, `moviepy`, `playwright`, `openai`, and `comfykit`.

Important Pixelle API facts:

- FastAPI app starts with `uv run python api/app.py`.
- Video request schema is `VideoGenerateRequest`.
- `text` is required.
- `mode` is either `generate` or `fixed`.
- `mode="generate"` lets Pixelle generate narration/content from the input text.
- `mode="fixed"` uses the input text as-is.
- Optional request fields include `title`, `n_scenes`, `tts_workflow`, `ref_audio`, `media_workflow`, `video_fps`, `frame_template`, `template_params`, `prompt_prefix`, `bgm_path`, and `bgm_volume`.
- Async generation returns a `task_id`.
- Task status is available through `/api/tasks/{task_id}`.
- Cancellation is available through `DELETE /api/tasks/{task_id}`.
- Generated files are served through `/api/files/{file_path}` or returned video URLs.

TasteCode already has a `video` plugin that exposes workflow assets, planning sessions, and local video processing helpers. This integration should extend that plugin instead of creating a separate top-level Pixelle plugin.

## Chosen Approach

Use a managed Pixelle API backend inside the existing `/video` plugin.

TasteCode will:

1. expose `/video pixelle`;
2. manage a local Pixelle checkout;
3. verify setup and config;
4. start Pixelle's FastAPI service on `127.0.0.1`;
5. call Pixelle's async video generation API;
6. poll Pixelle task status;
7. mirror progress and logs into TasteCode session files and right-sidebar events;
8. preview the generated video in the right sidebar.

This approach matches the requested product behavior while keeping Pixelle behind a clean external process/API boundary.

Alternatives considered:

- A thin connector to a manually started Pixelle server: simpler, but does not meet the requirement for TasteCode-managed end-to-end execution.
- Direct Python service invocation through `uv run` and an import-based runner: avoids server lifecycle concerns, but is more tightly coupled to Pixelle internals and does not match the requested API-first direction.

## Architecture

### Pixelle Service Manager

The service manager owns local Pixelle process lifecycle and setup checks.

Responsibilities:

- resolve service directory, defaulting to a TasteCode-managed path such as `$HOME/.tastecode/services/pixelle-video`;
- clone Pixelle-Video from `https://github.com/AIDC-AI/Pixelle-Video` when missing;
- optionally update the managed checkout through an explicit future action, not implicitly during every run;
- verify `git`, `uv`, Python 3.11 compatibility, `ffmpeg`, and `config.yaml`;
- allocate or reuse a localhost port;
- start Pixelle with `uv run python api/app.py --host 127.0.0.1 --port <managed-port>`;
- poll Pixelle health/readiness;
- capture stdout/stderr to a log file;
- persist PID, port, checkout path, health URL, and log path.

Machine-local service state should live under:

```text
.tastecode/video/pixelle/service.json
.tastecode/video/pixelle/api.log
```

The service manager must stop only processes it started and recorded.

### Pixelle API Client

The API client wraps HTTP calls to the local Pixelle service.

Responsibilities:

- health check;
- submit async generation through `POST /api/video/generate/async`;
- poll task state through `GET /api/tasks/{task_id}`;
- cancel through `DELETE /api/tasks/{task_id}`;
- normalize returned task/result fields;
- preserve raw Pixelle responses in session artifacts for debugging;
- resolve generated video preview URLs from Pixelle `video_url`, task result fields, or `/api/files` paths.

The client should tolerate minor Pixelle response-shape changes by keeping raw responses alongside normalized TasteCode fields.

### Video Plugin Action

The existing `video` tool gets a new explicit action:

```text
/video pixelle
```

Accepted fields:

- `topic`: topic for AI-generated content;
- `script`: fixed narration/script text;
- `mode`: optional `generate` or `fixed` override;
- `title`: optional video title;
- `n_scenes`: optional scene count for generated mode;
- `frame_template`: optional Pixelle template path;
- `tts_workflow`: optional Pixelle TTS workflow path;
- `media_workflow`: optional Pixelle image/video workflow path;
- `prompt_prefix`: optional visual style prefix;
- `bgm_path`: optional Pixelle background music path;
- `bgm_volume`: optional background music volume;
- `session`: optional session ID for status, cancellation, or rerun flows.

Validation:

- A new job must provide exactly one of `topic` or `script`.
- `topic` maps to Pixelle `mode="generate"` and `text=<topic>`.
- `script` maps to Pixelle `mode="fixed"` and `text=<script>`.
- If both `topic` and `script` are provided, reject the request with a clear validation error.
- If neither is provided for a new job, reject the request with a clear validation error.
- In fixed mode, `n_scenes` should be ignored or de-emphasized because Pixelle ignores it.

### Pixelle Job Session Store

Each Pixelle job creates a durable project-local session:

```text
.planning/video/pixelle/<session-id>/
  request.json
  status.json
  events.jsonl
  pixelle-task.json
  result.json
```

Session files are user-facing job history. They are separate from machine-local service state.

`request.json` stores the normalized Pixelle request body and selected TasteCode options.

`status.json` stores the latest normalized job status.

`events.jsonl` stores timestamped lifecycle events, progress updates, warnings, errors, and output discoveries.

`pixelle-task.json` stores raw Pixelle task responses.

`result.json` stores normalized output metadata, including video preview URL/path when available.

### Right-Sidebar Workflow Panel

The right sidebar adds Pixelle controls under the existing video workflow area.

The panel should support:

- setup/check action;
- Pixelle checkout/config status;
- open Pixelle config action when safe and supported;
- topic/script mode selection;
- advanced options for Pixelle request fields;
- start job;
- cancel job;
- rerun from saved request;
- live progress and logs;
- generated MP4 preview when complete.

The Flutter UI must not call Pixelle directly. It should call TasteCode's existing web/plugin action routes. The Go/web runtime remains the broker for local process management, path security, and event streaming.

## Data Flow

1. User starts `/video pixelle topic="..."` or starts a Pixelle job from the right sidebar.
2. TasteCode validates that exactly one of `topic` or `script` was provided.
3. TasteCode checks the managed Pixelle checkout.
4. If the checkout is missing, TasteCode clones Pixelle-Video into the managed service directory.
5. TasteCode verifies required commands and Pixelle `config.yaml`.
6. If setup is blocked, TasteCode returns a structured readiness error with recovery steps.
7. If setup is ready, TasteCode starts or reuses the local Pixelle FastAPI server.
8. TasteCode writes `.planning/video/pixelle/<session-id>/request.json`.
9. TasteCode posts the mapped request to `POST /api/video/generate/async`.
10. Pixelle returns a `task_id`.
11. TasteCode writes the task ID and begins polling `GET /api/tasks/{task_id}`.
12. Each task response updates `status.json`, `pixelle-task.json`, and `events.jsonl`, and emits UI events.
13. On completion, TasteCode records `result.json` with video URL/path, duration, and file size when available.
14. The right sidebar previews the generated MP4.
15. Cancel calls `DELETE /api/tasks/{task_id}`.
16. Rerun creates a new Pixelle task from the saved request body and preserves previous session history.

Generated media stays in Pixelle's `output/` directory by default. TasteCode links and previews the result rather than copying it.

## Error Handling and Safety

### Readiness States

TasteCode should classify Pixelle setup with explicit states:

- `missing_checkout`: managed Pixelle repo has not been cloned yet;
- `missing_git`: cannot clone or update Pixelle;
- `missing_uv`: cannot install or run Pixelle;
- `missing_ffmpeg`: video generation cannot proceed;
- `missing_config`: Pixelle `config.yaml` does not exist;
- `invalid_config`: config exists but Pixelle fails to initialize or reports config errors;
- `server_starting`: process launched but health check has not passed;
- `server_ready`: API health check passes;
- `server_failed`: process exited or health check timed out.

Blocked states should include concrete recovery steps. For `missing_config`, TasteCode should show the expected path and instruct the user to copy `config.example.yaml` to `config.yaml`, then edit it.

### Runtime Job Failures

Pixelle failures should normalize into:

- `failed_step` when Pixelle exposes a stage or step;
- `message` from Pixelle task error or HTTP error body;
- `raw_error` stored in session artifacts;
- `log_tail` from the managed Pixelle API log.

The right sidebar should show a concise message and expandable logs.

### Server Lifecycle

TasteCode should:

- reuse an existing managed process when health checks pass;
- detect and clear stale PID files;
- choose a new local port if the saved port is occupied by an unrelated process;
- record the selected port in `service.json`;
- avoid launching duplicate Pixelle servers;
- mark active jobs as `unknown` or `interrupted` if the server crashes.

### Security Boundaries

- Pixelle binds to `127.0.0.1` only.
- TasteCode must not expose arbitrary Pixelle files.
- Preview/download should be limited to Pixelle-returned `video_url` values or known output paths.
- TasteCode must not log full secret values from Pixelle config.
- TasteCode should store redacted config diagnostics only.
- The managed clone URL is fixed to `https://github.com/AIDC-AI/Pixelle-Video` in v1.
- Editing/opening Pixelle `config.yaml` requires an explicit user action.

## Testing and Acceptance

### Unit Tests

Add focused tests that do not require real AI generation.

Request mapping tests:

- `topic` creates `mode="generate"` and `text=<topic>`.
- `script` creates `mode="fixed"` and `text=<script>`.
- both `topic` and `script` rejects with a clear validation error.
- neither rejects with a clear validation error.
- optional fields map to Pixelle API names correctly.

Service readiness tests:

- missing checkout maps to `missing_checkout`.
- missing `uv` maps to `missing_uv`.
- missing `ffmpeg` maps to `missing_ffmpeg`.
- missing `config.yaml` maps to `missing_config`.
- stale PID is recovered by clearing stale state.
- health timeout maps to `server_failed`.

Task normalization tests:

- async response with `task_id` stores a session.
- Pixelle task statuses map into TasteCode statuses.
- completed task with `video_url` becomes previewable result metadata.
- failed task stores raw error and log tail.

Session persistence tests:

- expected session files are written under `.planning/video/pixelle/<session-id>/`.
- secret-like config diagnostics are redacted.

### Integration-Style Tests With Fake Pixelle Server

Use a local fake HTTP server instead of real Pixelle generation to test:

- health check;
- async job creation;
- polling from pending to running to completed;
- cancellation;
- failed task response with log propagation;
- output URL handling.

This keeps CI deterministic and fast.

### Manual Acceptance

A successful manual v1 test:

1. Run `/video pixelle topic="A short explanation of compounding habits"`.
2. TasteCode clones Pixelle if needed.
3. TasteCode detects or prompts for Pixelle `config.yaml`.
4. TasteCode starts Pixelle FastAPI on localhost.
5. The right sidebar shows setup, running progress, and logs.
6. On completion, the right sidebar previews the generated MP4.
7. Rerun creates a new task using the previous request.
8. Cancel stops a running Pixelle task.

## Implementation Notes

The implementation should preserve a process boundary between TasteCode and Pixelle. Pixelle remains an external service with its own config and outputs. TasteCode owns orchestration, session persistence, and UI integration.

If Pixelle's exact async video endpoint shape changes, the implementation should adapt in the API client while preserving the public TasteCode `/video pixelle` contract and session schema.

The design intentionally avoids broad refactors of the existing video plugin. Any file splitting or helper extraction should be limited to what is necessary to keep the Pixelle service manager, API client, session store, and UI response shaping independently understandable and testable.
