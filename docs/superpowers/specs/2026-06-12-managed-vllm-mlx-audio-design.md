# Managed vLLM-MLX Audio Server Design

Date: 2026-06-12

## Summary

TasteCode will add a managed local vLLM-MLX audio server for one combined STT/TTS service. The first milestone focuses on recorded voice input transcription with Whisper Large v3 Turbo, plus a basic TTS proxy. TasteCode's Go web runtime will manage the local server lifecycle, expose status/start/stop HTTP APIs, auto-start the service on first STT/TTS request when enabled, and preserve the existing `/api/voice/transcribe` UI-facing behavior.

The implementation will keep Python/MLX model logic inside the existing vendored vLLM-MLX code under `go/internal/inference`. Go will own configuration, dependency detection/setup, process lifecycle, health checks, logs, and HTTP proxying.

## Goals

- Manage one combined local vLLM-MLX audio server from TasteCode's Go runtime.
- Default to the vendored inference directory at `/Users/dev/autobytaste/taste-code/go/internal/inference`.
- Support explicit HTTP controls for status/start/stop.
- Auto-start the local server on first STT/TTS request when enabled.
- Preserve existing voice transcription behavior for browser/desktop mic recordings.
- Use `mlx-community/whisper-large-v3-turbo` as the default STT model.
- Add a basic TTS proxy using `mlx-community/Kokoro-82M-bf16` and voice `af_heart`.
- Auto-install missing dependencies only when TasteCode's existing auto-install policy allows it.
- Keep defaults local and safe: bind to `127.0.0.1`, avoid `sudo`, and never kill external processes.

## Non-goals

- Chat response read-aloud.
- CLI or slash-command controls.
- Separate STT and TTS services.
- Remote/cloud vLLM-MLX orchestration.
- A full local inference dashboard.
- Real model downloads or MLX imports in normal Go CI tests.

## Existing context

The vendored inference area already includes vLLM-MLX audio support:

- `go/internal/inference/vllm_mlx/audio/stt.py` supports Whisper and Parakeet, including `mlx-community/whisper-large-v3-turbo`.
- `go/internal/inference/vllm_mlx/audio/tts.py` supports Kokoro and other TTS families.
- `go/internal/inference/vllm_mlx/server.py` exposes OpenAI-compatible audio endpoints:
  - `POST /v1/audio/transcriptions`
  - `POST /v1/audio/speech`
- `go/internal/inference/docs/guides/audio.md` documents STT/TTS usage and supported models.

The Go web runtime already includes voice endpoints:

- `/api/voice/upload` persists browser mic recordings and converts them to WAV for local tools.
- `/api/voice/transcribe` proxies multipart audio to a Whisper-compatible service configured by `TASTECODE_WHISPER_MLX_URL`, defaulting to `http://127.0.0.1:8766`.

The new design builds on these paths instead of replacing them.

## User-facing behavior

The Go web runtime will expose HTTP APIs for the first milestone:

- `GET /api/inference/audio/status`
- `POST /api/inference/audio/start`
- `POST /api/inference/audio/stop`
- Existing `POST /api/voice/transcribe` remains the main STT endpoint for UI voice input.
- `POST /api/inference/audio/speech` forwards text to vLLM-MLX `/v1/audio/speech` for basic TTS.

When local auto-start is enabled, voice transcription and TTS requests will ensure the audio server is healthy before proxying. If the service is stopped, TasteCode starts it and waits for readiness. If startup cannot succeed, the API returns structured setup/status guidance.

## Configuration

Defaults:

- `cwd`: `/Users/dev/autobytaste/taste-code/go/internal/inference`
- `host`: `127.0.0.1`
- `port`: `8766`
- `baseURL`: `http://127.0.0.1:8766`
- `sttModel`: `mlx-community/whisper-large-v3-turbo`
- `ttsModel`: `mlx-community/Kokoro-82M-bf16`
- `ttsVoice`: `af_heart`
- `maxAudioUploadBytes`: keep the current Go limit of 64 MiB unless overridden.

The manager will support a vendored default plus configurable overrides. Candidate environment/config names:

- `TASTECODE_AUDIO_INFERENCE_ENABLED`
- `TASTECODE_AUDIO_INFERENCE_AUTOSTART`
- `TASTECODE_AUDIO_INFERENCE_URL`
- `TASTECODE_AUDIO_INFERENCE_HOST`
- `TASTECODE_AUDIO_INFERENCE_PORT`
- `TASTECODE_AUDIO_INFERENCE_COMMAND`
- `TASTECODE_AUDIO_INFERENCE_CWD`
- `TASTECODE_AUDIO_STT_MODEL`
- `TASTECODE_AUDIO_TTS_MODEL`
- `TASTECODE_AUDIO_TTS_VOICE`

`TASTECODE_WHISPER_MLX_URL` remains accepted as a compatibility alias for the transcription base URL.

## Launch strategy

The manager will resolve the command in this order:

1. Use `TASTECODE_AUDIO_INFERENCE_COMMAND` or equivalent explicit config when set.
2. Use a repository-supported script or entrypoint if one exists.
3. Fall back to a conservative launcher from the vendored inference directory, such as `uv run vllm-mlx serve ...` or `python -m vllm_mlx.server ...`, selected during implementation after confirming the current supported entrypoint.

Launch arguments must ensure:

- the server binds to `127.0.0.1` by default;
- the server uses the selected port;
- audio endpoints are available;
- request-level model selection works for STT/TTS.

If vLLM-MLX primarily accepts a generic model argument for LLM serving, Go should keep STT/TTS model selection request-level by sending `model` in transcription/speech requests. That avoids coupling server startup to one audio model.

## Go architecture

Add a focused `AudioInferenceManager`. It can live under `go/internal/webui` for a narrow first patch, or under a small package such as `go/internal/inference/audio` if implementation needs easier unit testing outside web handlers.

Responsibilities:

1. Resolve config.
2. Detect dependencies and setup needs.
3. Report structured status.
4. Start the local server.
5. Stop only TasteCode-owned processes.
6. Provide a ready base URL to proxy handlers.
7. Capture bounded stdout/stderr logs.

Status should include:

- resolved config: command, cwd, host, port, base URL, models, voice;
- dependency status: available/missing/installable/guidance;
- process status: stopped, starting, running, unhealthy, exited;
- health status from an HTTP endpoint;
- ownership: TasteCode-owned process vs compatible external service;
- pid for owned process;
- startedAt;
- lastError;
- bounded recent logs.

Start behavior:

- If already healthy, return current status.
- If a compatible service is already healthy at the target base URL, mark it as external/running and do not spawn a duplicate.
- If dependencies are missing and auto-install is allowed, run conservative setup commands before launching.
- Launch the configured command with `exec.CommandContext` or an equivalent pattern.
- Capture stdout/stderr into a bounded ring buffer.
- Poll health until ready or timeout.

Stop behavior:

- Stop only the process started by the current TasteCode runtime.
- Never kill a process that merely happens to be listening on the configured URL.

## Dependency detection and auto-install

The manager will separate detection, guidance, and installation.

Detection checks:

- configured cwd exists;
- configured executable exists or resolves from `PATH`;
- Python/uv environment can run vLLM-MLX;
- `mlx_audio` support is available;
- platform is supported or clearly marked degraded/unsupported;
- selected port is free or already serving a compatible audio server.

Guidance response fields should include:

- `missing`: names of missing dependencies;
- `installable`: whether TasteCode can install them under current policy;
- `commands`: suggested setup commands;
- `detail`: human-readable explanation;
- `retryable`: whether retrying after setup makes sense.

Auto-install policy:

- Run setup only when TasteCode's existing auto-install setting permits it.
- Install only inside the vendored inference environment/cwd.
- Never use `sudo`.
- Never modify global shell profiles.
- Prefer repo-local `uv sync` or extras install if supported.
- Capture setup logs in the manager's bounded log buffer.
- If setup fails, return guidance and do not retry indefinitely.

## Request/data flow

### STT transcription

1. Browser/desktop UI records microphone audio.
2. Existing flow sends multipart audio to `POST /api/voice/transcribe`.
3. Handler asks `AudioInferenceManager` for a ready base URL.
4. If healthy, proceed. If stopped and auto-start is enabled, start and wait. If unavailable, return structured setup/status guidance.
5. Handler forwards multipart file to `{baseURL}/v1/audio/transcriptions`.
6. Forwarded fields include:
   - `file`: uploaded audio;
   - `model`: configured STT model, default `mlx-community/whisper-large-v3-turbo`;
   - `language`: request language, with `auto` translated to omitted/empty if vLLM-MLX expects that.
7. Handler normalizes the upstream response to the existing `voiceTranscribeResponse` shape: `ok`, `text`, `language`, `model`, and `segments`.

### Basic TTS proxy

1. Client sends text to the new basic runtime TTS endpoint.
2. Handler validates input length and model/voice/speed options.
3. Manager ensures the audio server is ready.
4. Handler forwards to `{baseURL}/v1/audio/speech` with:
   - `model`: configured TTS model, default `mlx-community/Kokoro-82M-bf16`;
   - `input`: text;
   - `voice`: configured voice, default `af_heart`;
   - optional `speed` and format fields.
5. Handler returns upstream audio bytes and content type, defaulting to `audio/wav` if upstream omits it.

## Error handling and safety

Structured errors should cover:

- disabled audio inference management;
- missing dependencies;
- failed auto-install;
- compatible external service detected;
- incompatible port conflict;
- start timeout;
- process exited during startup or request;
- upstream transcription/speech failure;
- invalid upstream response;
- oversized upload or TTS input.

Safety rules:

- Bind to `127.0.0.1` by default.
- Never kill a process not started by the current TasteCode runtime.
- Never run `sudo` or global installers during auto-install.
- Keep uploaded mic files in runtime temp dirs with restrictive permissions, preserving current behavior.
- Treat remote configured URLs as proxy-only; do not attempt lifecycle management for them.
- Bound logs and upstream response bodies to avoid memory growth and reduce accidental secret leakage.

## Testing strategy

Normal Go tests must not require MLX hardware, model downloads, or real `mlx_audio` imports.

Unit tests should cover:

- config resolution for defaults, env overrides, compatibility aliases, disabled mode, and auto-start;
- manager lifecycle with fake commands and fake HTTP servers;
- reuse of an already healthy external service without killing it;
- command construction;
- start timeout with log reporting;
- stop behavior for owned vs external processes;
- dependency-missing guidance;
- STT proxy preservation and request fields;
- language `auto` handling;
- TTS proxy validation and forwarding;
- upstream bad status, invalid JSON, unavailable service, and incompatible port responses.

Manual Apple Silicon verification:

1. Start TasteCode web runtime.
2. Call `/api/inference/audio/status`; confirm dependency guidance or healthy state.
3. Call `/api/inference/audio/start`; confirm vLLM-MLX starts on `127.0.0.1:8766`.
4. Record/upload a short mic sample and call `/api/voice/transcribe`; confirm Whisper Large v3 Turbo transcription.
5. Call the new TTS endpoint with a short phrase; confirm audio bytes are returned.
6. Stop via `/api/inference/audio/stop`; confirm only the TasteCode-owned process stops.
7. Repeat with an already-running external vLLM-MLX server; confirm TasteCode reuses it and does not kill it.

## Open implementation decisions

These are intentionally deferred to implementation planning, not left as product ambiguity:

- exact Go package location for `AudioInferenceManager`;
- exact vLLM-MLX launch command after confirming the current vendored entrypoint;
- exact health endpoint used to identify a compatible audio server;
- exact config plumbing path for persistent settings beyond environment variables.
