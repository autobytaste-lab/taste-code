# Pronunciation MCP Standalone Bundle

This folder can run the pronunciation MCP plugin outside the TasteCode repository on macOS.

## Host prerequisites

Install these before setup:

- Python 3
- pip for Python 3 (`python3 -m pip --version`)
- ffmpeg
- Node.js
- npm

The package does not include a Python runtime, Python virtualenv, or `node_modules`.

## Included components

- `bin/pronunciation-mcp`: Go stdio MCP server.
- `python/pronunciation_api`: local FastAPI model service.
- `models/`: bundled local model assets.
- `ui/`: editable browser test UI source and optional built `dist` assets.
- `scripts/`: setup, run, verification, and UI helper scripts.
- `plugin.json`: MCP server manifest.

## Setup

From the bundle root:

```bash
scripts/verify_standalone.sh
scripts/setup_local_api.sh
scripts/setup_ui.sh
```

`setup_local_api.sh` creates `python/.venv` and installs Python dependencies. If required model directories are already bundled, it skips model downloads.

## Start the local API

```bash
scripts/start_standalone.sh
```

The launcher validates the bundle, checks prerequisites, and starts the FastAPI API at:

```text
http://127.0.0.1:18765
```

Health check:

```bash
curl http://127.0.0.1:18765/health
```

## MCP client command

Configure an MCP client to launch this command over stdio:

```text
/path/to/pronunciation-mcp-standalone/bin/pronunciation-mcp
```

Default model endpoint:

```text
PRONUNCIATION_MODEL_URL=http://127.0.0.1:18765/transcribe
```

## Browser UI

In a second terminal:

```bash
scripts/run_ui.sh
```

The UI uses the local API URL:

```text
http://127.0.0.1:18765
```

Override with:

```bash
VITE_PRONUNCIATION_API_URL=http://127.0.0.1:18765 scripts/run_ui.sh
```

## Local-only inference

The core pronunciation flow is local:

1. MCP client calls `pronunciation_check`.
2. `bin/pronunciation-mcp` sends audio bytes to `http://127.0.0.1:18765/transcribe`.
3. The Python API loads bundled models from `models/`.
4. The MCP server returns transcript scoring and feedback.

No hosted third-party inference is required for the core pronunciation flow.

## Optional LLM and TTS services

The bundle includes optional LLM, VLM, and TTS model directories when they were present at packaging time. The v1 launcher does not start separate OpenAI-compatible chat or TTS servers.

Default local endpoint expectations:

- Chat/LLM: `http://127.0.0.1:1234`
- TTS: `http://127.0.0.1:8000`

Start compatible local services separately if you need routes that depend on those endpoints. Routes with deterministic fallback behavior continue to use the fallback when the optional service is unavailable.

## Troubleshooting

### Missing Python virtualenv

Run:

```bash
scripts/setup_local_api.sh
```

### Missing required model directory

Recreate the standalone bundle from a source plugin that already has model assets under `models/`.

### FastAPI health check fails

Check whether port `18765` is already in use:

```bash
lsof -nP -iTCP:18765 -sTCP:LISTEN
```

Stop the conflicting process or set `PRONUNCIATION_API_PORT` consistently in `.env` and MCP configuration.

### UI setup fails

Check Node and npm:

```bash
node --version
npm --version
```

Then rerun:

```bash
scripts/setup_ui.sh
```

### Optional TTS or chat endpoint unavailable

Start a compatible local service at the configured endpoint, or use routes that do not require that optional service.
