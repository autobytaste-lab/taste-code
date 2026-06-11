---
name: pronunciation-mcp
description: Use when checking pronunciation from recorded audio through the bundled TasteCode Pronunciation MCP server and local FastAPI wav2vec2 model API.
---

# Pronunciation MCP Guide

Use this guide for the bundled plugin-owned MCP server implemented under `go/plugins/pronunciation-mcp`.

## First check

Discover the server and tools before guessing tool names:

```json
{"server":"pronunciation","tool":"__list_tools"}
```

Then run the safe status tool:

```json
{"server":"pronunciation","tool":"pronunciation_status","arguments":{}}
```

Do not print `HF_API_TOKEN`, Authorization headers, signed/private audio URLs, or base64 audio unless the user explicitly needs a tiny synthetic sample for debugging.

## Server contract

- Manifest plugin: `pronunciation-mcp`
- Manifest server name: `pronunciation`
- Runtime server name: `pronunciation-mcp`
- Transport: stdio
- Framing: line-delimited JSON-RPC
- Binary: `go/plugins/pronunciation-mcp/bin/pronunciation-mcp`
- Default model endpoint: `http://127.0.0.1:18765/transcribe`
- Local API: `go/plugins/pronunciation-mcp/python/pronunciation_api`
- Downloaded model default: `go/plugins/pronunciation-mcp/models/wav2vec2-finetuned-pronunciation-correction`

## Local FastAPI setup

Before live pronunciation checks, set up and start the bundled local API:

```bash
cd go/plugins/pronunciation-mcp
./scripts/setup_local_api.sh
./scripts/run_local_api.sh
```

`setup_local_api.sh` creates a Python venv, installs FastAPI/uvicorn/torch/transformers/audio dependencies, and downloads `moxeeeem/wav2vec2-finetuned-pronunciation-correction` into the plugin-local model directory.

Use `curl http://127.0.0.1:18765/health` to verify the service. The model loads lazily on first transcription.

## Tools

### `pronunciation_status`

Safe read/status tool. Returns model URL, local API URL, model id/dir, timeout, max audio bytes, whether an HF token is present, and discovery instructions. It must not return token values.

### `pronunciation_check`

Sends audio bytes to the configured local FastAPI/model endpoint and returns a structured pronunciation assessment.

Inputs:

- `audio_path`: local audio file path. Relative paths resolve under `TASTECODE_CWD`, then `TASTECODE_WORKSPACE`.
- `audio_base64`: base64 audio bytes. Use instead of `audio_path`.
- `expected_text`: reference text the user intended to pronounce. Required for score/incorrect-word feedback.
- `content_type`: audio MIME type such as `audio/wav`, `audio/flac`, or `audio/mpeg`.
- `language`: optional reporting hint; the configured model controls actual language support.

Safe example:

```json
{
  "server": "pronunciation",
  "tool": "pronunciation_check",
  "arguments": {
    "audio_path": "recordings/practice.wav",
    "content_type": "audio/wav",
    "expected_text": "hello taste code"
  }
}
```

Output includes `score`, `recognized_text`, `incorrect`, `missing_words`, `unexpected_words`, and `recommendations` when expected text is provided. If `expected_text` is omitted, the tool returns model-only transcription information and asks for expected text.

## Config

Optional overrides:

- `PRONUNCIATION_MODEL_URL`: endpoint called by the Go MCP server. Defaults to local FastAPI `/transcribe`.
- `PRONUNCIATION_MODEL_ID`: Hugging Face model id downloaded by setup script.
- `PRONUNCIATION_MODEL_DIR`: local model directory for the FastAPI app.
- `PRONUNCIATION_API_HOST` / `PRONUNCIATION_API_PORT`: FastAPI bind address.
- `PRONUNCIATION_VENV_DIR`: virtualenv location used by setup/run scripts.
- `PRONUNCIATION_MAX_AUDIO_BYTES`
- `PRONUNCIATION_HTTP_TIMEOUT_SECONDS`
- `PRONUNCIATION_MCP_ENV_FILE`
- `HF_API_TOKEN`: optional for Hugging Face download or hosted endpoint overrides. Never place literal token values in committed settings or manifests.

## Troubleshooting

1. If the plugin is missing, verify `go/plugins/pronunciation-mcp/plugin.json` exists and the plugin is enabled in the plugin manager.
2. If MCP discovery fails, verify `go/plugins/pronunciation-mcp/bin/pronunciation-mcp` exists and is executable, and that the manifest command resolves relative to the plugin root.
3. If initialize/tools-list hangs, verify stdio framing is line/jsonl as declared.
4. If `MODEL_INFERENCE_FAILED` returns connection refused, start `./scripts/run_local_api.sh` or set `PRONUNCIATION_MODEL_URL` to a running compatible endpoint.
5. If setup/download fails with Hugging Face auth/permission errors, configure `HF_API_TOKEN` without printing it.
6. If model loading is slow, wait for the first request; the local API loads the model lazily.
7. If audio is rejected, keep only one of `audio_path` or `audio_base64`, check file size against `PRONUNCIATION_MAX_AUDIO_BYTES`, and set an accurate `content_type`.
8. If scoring seems wrong, provide the exact `expected_text`; the score is a word-match assessment over the model-recognized text.
