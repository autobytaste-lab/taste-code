# Pronunciation MCP Layered Service Architecture Design

Date: 2026-06-16

## Summary

Design a layered architecture for the pronunciation MCP plugin that supports both MCP and HTTP transports while positioning it as a reliable local-first standalone service. The Go runtime becomes the product shell (transport, config, supervision), and the Python FastAPI service remains the domain owner (STT, scoring, assessment). The design is implemented in phases: Phase 1 refactors boundaries with minimal behavior change; later phases add production-style process supervision and desktop polish.

## Goals

- Separate transport, application service, model client, config, and packaging responsibilities into clear files and modules.
- Keep Python as the pronunciation domain owner (scoring, STT, audio normalization, learning routes).
- Enable Go to eventually supervise the Python API lifecycle for local standalone use.
- Unify MCP and HTTP contracts so both transports call one shared service interface.
- Preserve existing endpoints, env vars, scripts, and standalone packaging behavior during Phase 1.

## Non-goals (Phase 1)

- No new public features or endpoint changes.
- No Linux/Windows-specific supervisor logic yet.
- No full rewrite of Python scoring algorithms.
- No hosted infrastructure deployment in Phase 1.

---

## Architecture Shape

The system is a local-first standalone service with two runtimes:

1. **Go runtime = product shell**
   - Owns startup mode selection (MCP stdio, HTTP API, future CLI/service modes).
   - Owns transport adapters: MCP tools and Go HTTP wrapper.
   - Owns auth/CORS/request limits for Go-exposed HTTP.
   - Owns configuration, bundle path discovery, readiness aggregation, and process supervision.

2. **Python FastAPI runtime = pronunciation domain engine**
   - Owns audio normalization.
   - Owns STT/transcription.
   - Owns pronunciation scoring and rich assessment.
   - Owns learning API domain routes.
   - Owns model loading, diagnostics, warmup, and ML-specific health details.

Conceptual stack:

```text
MCP stdio adapter        Go HTTP adapter        future CLI adapter
        \                    |                    /
         \                   |                   /
          +-------- Go application service ------+
                            |
                    Python API client
                            |
                 Python FastAPI domain engine
                            |
                  models / ffmpeg / transformers
```

---

## Go Package/File Boundaries

The current Go code is small but responsibilities are mixed across `server.go`, `http_server.go`, `client.go`, and `config.go`. The design splits by responsibility.

Proposed layout (initially all in `package main`):

```text
go/plugins/pronunciation-mcp/
  main.go

  config/runtime:
    config.go              # env/dotenv parsing, structured sub-configs
    runtime.go             # Runtime struct, lifecycle helpers

  application service:
    service.go             # Status, CheckPronunciation, Warmup operations

  transport adapters:
    mcp_transport.go       # MCP tool registration and handlers
    http_transport.go      # HTTP route handlers (/health, /status, /check)
    http_security.go       # Auth, CORS, security headers, preflight
    http_learning.go       # Learning endpoints mapping to service

  Python/API boundary:
    python_client.go       # Typed client for /health, /assess, /transcribe
    python_contracts.go    # Request/response structs matching Python API

  supervisor:
    supervisor.go          # Start/stop/restart Python process
    supervisor_status.go   # Status reporting from supervisor state
    supervisor_logs.go     # Log capture and redaction

  audio/input helpers:
    audio_input.go         # Read audio path or base64, size checks
    content_type.go        # MIME type inference from paths/headers

  packaging/runtime scripts stay under:
    scripts/
```

Key rules for Phase 1:

- `service.go` exposes typed operations; MCP and HTTP adapters translate requests into service calls.
- `python_client.go` is the only Go layer that knows Python endpoint URLs and payload formats.
- `supervisor.go` is the only Go layer that starts/stops/restarts the Python process.
- `config.go` produces structured sub-configs: `HTTPConfig`, `PythonAPIConfig`, `SupervisorConfig`, `StandaloneConfig`, `SecurityConfig`.

---

## Python Service Boundaries

`app.py` currently mixes FastAPI setup, route handlers, env config usage, model loading, transcription, scoring fixtures, assessment, diagnostics, and startup behavior. The design splits by domain responsibility.

Proposed layout:

```text
python/pronunciation_api/
  app.py                    # FastAPI app assembly only
  routes/
    health.py               # /health, /ready, /warmup
    transcription.py        # /transcribe, /v1/audio/transcriptions
    assessment.py           # /assess, /assess-transcript
    learning.py             # Learning API domain routes
    diagnostics.py          # /diagnostics when enabled
  config/
    env.py                  # Env/dotenv parsing, defaults
    models.py               # Model IDs, paths, inventory, readiness states
  services/
    transcription_service.py
    assessment_service.py
    audio_normalization.py
    model_registry.py       # Model loading and status tracking
    readiness_service.py    # /ready logic
  providers/
    whisper_provider.py     # Whisper-based STT implementation
    ctc_pronunciation_provider.py  # CTC scoring implementation
    learning_stt_client.py  # Learning-specific STT client
  contracts/
    requests.py             # Pydantic request models
    responses.py            # Response schemas used by Go expectations
    errors.py               # Domain error types and messages
  fixtures/
    pronunciation_test_data.py
    speaking_test_data.py
```

Key rules:

- Routes validate HTTP input and call services.
- Services own pronunciation workflows.
- Providers own model-specific implementation details.
- Contracts define stable request/response models used by tests and Go expectations.
- Health/readiness is explicit: `/health` (alive), `/ready` (model/service ready), `/diagnostics` (debug info), `/warmup` (explicit load trigger).

---

## Supervisor and Standalone Lifecycle

The long-term local-first goal is one Go binary that runs the whole standalone service reliably.

Supervisor responsibilities:

- Resolve the standalone bundle root from config or executable location.
- Find Python executable:
  - Prefer bundled/created `python/.venv/bin/python`.
  - Fallback to configured `PRONUNCIATION_PYTHON_BIN`.
  - Fail with setup instructions if unavailable.
- Build Python environment:
  - Set `PYTHONPATH=<bundle>/python`.
  - Load model/env config from `.env`.
  - Use host/port from config.
- Start Python via `-m pronunciation_api.app`.
- Poll readiness:
  - `/health` proves process is responding.
  - `/ready` proves model/service ready if required.
- Restart policy:
  - Restart on crash up to a configurable limit/window.
  - Report degraded state when restart limit is exceeded.
- Log policy:
  - Write rotating local logs under `runtime/logs/`.
  - Keep recent lines in memory for `/status`.
  - Never expose secrets or tokens.
- Shutdown policy:
  - Graceful terminate first.
  - Force kill after timeout.

Existing separate scripts remain as escape hatches/debug tools during Phase 1 and early Phase 2.

---

## API/MCP Contracts and Data Flow

Both MCP and HTTP use one shared application contract.

### Input contract

A shared Go request model represents pronunciation checks:

```text
PronunciationCheckRequest
  audio_base64 | audio_path (mutually exclusive)
  content_type
  expected_text
  language
  mode: pronunciation | speaking
```

Transport adapters convert into that model:

- MCP `pronunciation_check` reads tool arguments.
- HTTP `/check` reads JSON body.
- Learning endpoints read multipart forms and map to the same request.
- Future CLI can read file paths and map to the same request.

### Service flow

```text
transport input
  -> validate audio source and size
  -> resolve/read audio if needed
  -> call Python assessment client
  -> sanitize/normalize Python assessment response
  -> return transport-specific envelope
```

### Output contract

The application service returns a stable internal result:

```text
PronunciationCheckResult
  assessment (rich domain object)
  assessment_source: python
  language?
  diagnostics?
```

Transport envelopes may differ, but the inner assessment stays consistent. Python `/assess` remains the source of truth for rich domain assessment.

### Error model

Errors are typed at the service boundary:

```text
AUDIO_INPUT_INVALID
AUDIO_TOO_LARGE
PYTHON_API_UNAVAILABLE
PYTHON_API_NOT_READY
MODEL_ASSESSMENT_FAILED
CHECK_RESULT_INVALID
AUTH_NOT_CONFIGURED
UNAUTHORIZED
ORIGIN_FORBIDDEN
```

Adapters choose status codes or MCP error payloads, but error codes remain consistent across transports.

---

## Phasing and Implementation Order

### Phase 1 — Layer boundaries, no major behavior change

Goal: make the code understandable and safe to evolve.

- Split Go responsibilities into focused files (service layer, adapters, client/contracts, audio helpers).
- Split Python responsibilities enough to reduce `app.py` coupling (route modules, contracts, transcription service, assessment service, readiness/health service).
- Preserve all existing routes, env vars, scripts, tests, and standalone packaging behavior.
- Add contract tests so MCP, Go HTTP, and Python `/assess` stay aligned.

Acceptance: existing standalone smoke checks still pass; code now has clear seams for supervision.

### Phase 2 — Production-style local supervisor

Goal: one Go command can run the full local standalone stack.

- Add supervisor config (`SupervisorConfig`).
- Start Python process from Go.
- Poll health/readiness.
- Capture and redact logs.
- Restart on unexpected crash within configured limits.
- Stop Python on Go shutdown.
- Add aggregate `/status` and health details reflecting supervisor state.

Acceptance: `pronunciation-mcp serve --supervise-python` starts both services, survives one Python crash/restart, and shuts down cleanly.

### Phase 3 — Local desktop polish

Goal: standalone operation feels reliable for non-developer local use.

- Better status output and setup-repair guidance.
- Log bundle/export command.
- Optional UI launch/status integration.
- Improved verify script for supervisor mode.

### Phase 4 — Hosted compatibility

Goal: keep the architecture compatible with single-server hosting without making hosted operations the primary focus.

- Harden external deployment docs.
- Add observability hooks (structured logs, metrics-ready).
- Improve auth/deployment config.
- Container/process-manager recommendations.

---

## Testing, Verification, and Success Criteria

### Go tests

- **Service tests**: `CheckPronunciation` accepts valid audio input and calls a fake Python client; typed errors for invalid input, oversized audio, missing readiness, bad payloads.
- **Transport adapter tests**: MCP maps tool args to service requests; HTTP `/check` maps JSON; learning endpoints map forms.
- **Security tests**: auth required for protected endpoints; CORS/origin behavior strict; audio path disabled in HTTP mode unless enabled.
- **Supervisor tests** (Phase 2+): fake process runner starts/stops; readiness polling succeeds/fails deterministically; restart limit behavior correct; logs captured/redacted.

### Python tests

- **Contract tests**: `/assess`, `/transcribe`, `/health`, `/ready`, `/diagnostics` return stable schemas.
- **Service tests**: assessment service scores transcript fixtures without heavy models; transcription service uses fake providers; model readiness reports correct states.
- **Provider tests**: Whisper/CTC provider loading isolated behind interfaces where practical; audio normalization tests deterministic.

### Standalone verification

Extend the current standalone verifier to check:

- Go binary executable.
- Python venv exists or setup instructions are clear.
- Required models present.
- Go can start Python in supervisor mode (Phase 2+).
- `/health`, `/ready`, `/status`, and `/check` pass on local ports.
- Generated runtime logs/PIDs not accidentally packaged.

### Success criteria

The design is successful when a developer can understand the system by reading layer names rather than entire files, and a local user can eventually run one Go command to start a reliable standalone pronunciation service.
