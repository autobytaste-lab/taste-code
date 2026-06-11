# Pronunciation MCP

Bundled TasteCode plugin-owned Go stdio MCP server for checking pronunciation from recorded audio using a local FastAPI server around [`moxeeeem/wav2vec2-finetuned-pronunciation-correction`](https://huggingface.co/moxeeeem/wav2vec2-finetuned-pronunciation-correction).

## Architecture

- **MCP server:** Go stdio JSON-RPC binary at `./bin/pronunciation-mcp`.
- **Local model API:** Python FastAPI app in `python/pronunciation_api`.
- **Default model endpoint:** `http://127.0.0.1:18765/transcribe`.
- **Model cache/download location:** `models/wav2vec2-finetuned-pronunciation-correction` unless `PRONUNCIATION_MODEL_DIR` is set.

The Go MCP server does not run the model directly. It reads audio from `audio_path` or `audio_base64`, posts bytes to the configured API endpoint, then scores the returned transcript against `expected_text`.

## MCP server

- Plugin: `pronunciation-mcp`
- Manifest server key: `pronunciation`
- Runtime server name: `pronunciation-mcp`
- Transport: stdio
- Framing: line-delimited JSON-RPC
- Binary: `./bin/pronunciation-mcp`

## Tools

- `pronunciation_status`: safe configuration/status check. Reports endpoint, timeout, model id/dir, token presence, and discovery instructions without exposing token values.
- `pronunciation_check`: sends audio bytes to the configured local API/model endpoint, reads a transcription response, and compares it with `expected_text` to return:
  - `score` (0-100 word-match score when expected text is provided),
  - `recognized_text`,
  - `incorrect`, `missing_words`, `unexpected_words`,
  - `recommendations`.

## Local FastAPI setup

From the plugin directory:

```bash
cd go/plugins/pronunciation-mcp
./scripts/setup_local_api.sh
```

This creates `python/.venv`, installs FastAPI/transformers/torch dependencies, and downloads the Hugging Face model into the plugin-local model directory.

Start the API:

```bash
./scripts/run_local_api.sh
```

Health check:

```bash
curl http://127.0.0.1:18765/health
```

Raw transcription check:

```bash
curl -X POST \
  -H 'Content-Type: audio/wav' \
  --data-binary @recordings/practice.wav \
  http://127.0.0.1:18765/transcribe
```

The API also exposes an OpenAI-style file endpoint at `/v1/audio/transcriptions` for compatibility testing.

## Environment

| Variable | Required | Secret | Default | Purpose |
| --- | --- | --- | --- | --- |
| `PRONUNCIATION_MODEL_URL` | No | No | `http://127.0.0.1:18765/transcribe` | Endpoint called by the Go MCP server. Override for hosted Hugging Face or another compatible API. |
| `PRONUNCIATION_MODEL_ID` | No | No | `moxeeeem/wav2vec2-finetuned-pronunciation-correction` | Hugging Face model id downloaded/loaded by the local FastAPI app. |
| `PRONUNCIATION_MODEL_DIR` | No | No | `models/wav2vec2-finetuned-pronunciation-correction` | Optional local model directory. |
| `PRONUNCIATION_API_HOST` | No | No | `127.0.0.1` | Host used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_API_PORT` | No | No | `18765` | Port used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_VENV_DIR` | No | No | `python/.venv` | Optional virtualenv location for setup/run scripts. |
| `HF_API_TOKEN` | No | Yes | unset | Optional Hugging Face token for model download or hosted endpoint overrides. |
| `PRONUNCIATION_MAX_AUDIO_BYTES` | No | No | `10485760` | Max audio file/base64 size. |
| `PRONUNCIATION_HTTP_TIMEOUT_SECONDS` | No | No | `60` | Inference request timeout for the Go MCP client. |

A `.env` file can be placed beside the binary, in the plugin root, or supplied via `PRONUNCIATION_MCP_ENV_FILE`.

## Build

From the Go module root:

```bash
cd go
go build -o plugins/pronunciation-mcp/bin/pronunciation-mcp ./plugins/pronunciation-mcp
```

## Test

```bash
cd go
go test ./plugins/pronunciation-mcp ./internal/plugin
```

Default tests use `httptest` and do not require live Hugging Face credentials, the local API, or network access.

## Raw protocol smoke

After building, use TasteCode MCP discovery or a JSON-RPC stdio harness to send `initialize`, `notifications/initialized`, then `tools/list`. The manifest declares line framing.

## Privacy and safety

`pronunciation_check` sends audio to `PRONUNCIATION_MODEL_URL`. By default that is localhost, so recordings stay on the machine running the FastAPI service. If you override the URL to a remote endpoint, do not send private recordings unless that endpoint is approved for the data. Tool output redacts token-like values and never returns `HF_API_TOKEN` or Authorization headers.
