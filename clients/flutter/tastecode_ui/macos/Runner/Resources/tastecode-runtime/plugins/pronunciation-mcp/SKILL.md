---
name: pronunciation-mcp
description: Use as an assistant pronunciation teacher and checker: choose a short sentence, ask the user to speak/record it, then assess WAV/FLAC/MP3/M4A audio through the bundled TasteCode Pronunciation MCP server and local FastAPI wav2vec2 model API.
---

# Pronunciation MCP Guide

Use this guide for the bundled plugin-owned MCP server implemented under `go/plugins/pronunciation-mcp`. Act like a pronunciation teacher: give the learner one short target sentence, wait for their recording/audio attachment, then call the checker with that exact sentence as `expected_text`.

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
- Downloaded model default: `go/plugins/pronunciation-mcp/models/xlsr-english-01`

## Local FastAPI setup

Before live pronunciation checks, set up and start the bundled local API:

```bash
cd go/plugins/pronunciation-mcp
./scripts/setup_local_api.sh
./scripts/run_local_api.sh
```

`setup_local_api.sh` creates a Python venv, installs FastAPI/uvicorn/torch/transformers/audio dependencies, and downloads `KoelLabs/xlsr-english-01` into the plugin-local model directory. For `.m4a` / AAC phone recordings, install `ffmpeg` or set `PRONUNCIATION_FFMPEG_BIN` so the API can convert audio to mono 16 kHz WAV for the local model.

Use `curl http://127.0.0.1:18765/health` to verify the service. The model loads lazily on first transcription.

## Tools

### `pronunciation_status`

Safe read/status tool. Returns model URL, local API URL, model id/dir, timeout, max audio bytes, whether an HF token is present, and discovery instructions. It must not return token values.

### `pronunciation_check`

Sends audio bytes to the configured local FastAPI/model endpoint and returns a structured pronunciation assessment. Use this after asking the user to speak a short sentence and receiving their audio recording.

Inputs:

- `audio_path`: local audio file path. Relative paths resolve under `TASTECODE_CWD`, then `TASTECODE_WORKSPACE`. `.wav`, `.flac`, `.mp3`, `.m4a`, `.aac`, and `.mp4` audio containers are supported; `.m4a`/AAC are converted by the local API when ffmpeg is available.
- `audio_base64`: base64 audio bytes. Use instead of `audio_path`; set `content_type` for `.m4a`/AAC bytes so conversion is selected.
- `expected_text`: the short sentence you asked the user to speak. Required for score/incorrect-word feedback and coaching.
- `content_type`: audio MIME type such as `audio/wav`, `audio/flac`, `audio/mpeg`, `audio/m4a`, or `audio/mp4`.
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

Output includes `score`, `recognized_text`, `incorrect`, `missing_words`, `unexpected_words`, `recommendations`, and raw model metadata when expected text is provided. Turn the recommendations into concise teacher feedback and invite the learner to retry the same sentence or a shorter chunk. If `expected_text` is omitted, the tool returns model-only transcription information and asks for expected text.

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
- `PRONUNCIATION_FFMPEG_BIN`: optional path/name for ffmpeg used to normalize `.m4a`/AAC to model-compatible WAV.
- `HF_API_TOKEN`: optional for Hugging Face download or hosted endpoint overrides. Never place literal token values in committed settings or manifests.

## Troubleshooting

1. If the plugin is missing, verify `go/plugins/pronunciation-mcp/plugin.json` exists and the plugin is enabled in the plugin manager.
2. If MCP discovery fails, verify `go/plugins/pronunciation-mcp/bin/pronunciation-mcp` exists and is executable, and that the manifest command resolves relative to the plugin root.
3. If initialize/tools-list hangs, verify stdio framing is line/jsonl as declared.
4. If `MODEL_INFERENCE_FAILED` returns connection refused, start `./scripts/run_local_api.sh` or set `PRONUNCIATION_MODEL_URL` to a running compatible endpoint.
5. If setup/download fails with Hugging Face auth/permission errors, configure `HF_API_TOKEN` without printing it.
6. If model loading is slow, wait for the first request; the local API loads the model lazily.
7. If audio is rejected, keep only one of `audio_path` or `audio_base64`, check file size against `PRONUNCIATION_MAX_AUDIO_BYTES`, and set an accurate `content_type`. For `.m4a`/AAC errors, install ffmpeg or set `PRONUNCIATION_FFMPEG_BIN`.
8. If scoring seems wrong, provide the exact `expected_text`; the score is a word-match assessment over the model-recognized text.
