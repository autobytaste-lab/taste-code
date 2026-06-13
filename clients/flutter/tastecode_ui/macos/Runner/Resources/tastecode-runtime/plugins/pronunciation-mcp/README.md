# Pronunciation MCP Plugin

`pronunciation-mcp` is a bundled TasteCode plugin-owned MCP server for assistant-led pronunciation practice. It lets an assistant give a learner a short sentence, accept a recorded audio clip, transcribe the audio with a local speech model, and return a pronunciation score plus coaching feedback.

The plugin is designed for private local use by default: the Go MCP server runs over stdio and calls a local FastAPI model service at `http://127.0.0.1:18765/transcribe`.

## What it provides

- A Go stdio MCP server: `bin/pronunciation-mcp`.
- MCP tools for status and pronunciation checking.
- A local Python FastAPI speech-to-text service.
- Local model setup/download helpers for `KoelLabs/xlsr-english-01`.
- Audio normalization for common recording formats, including phone `.m4a`/AAC files when `ffmpeg` is installed.
- Word-level assessment against the sentence the learner was asked to speak.

## Architecture

```text
Assistant / TasteCode
        |
        | MCP stdio JSON-RPC
        v
Go MCP server: bin/pronunciation-mcp
        |
        | HTTP POST audio bytes
        v
Python FastAPI API: python/pronunciation_api
        |
        | local model inference
        v
Hugging Face wav2vec2/XLS-R model
```

Key paths:

| Item | Path / value |
| --- | --- |
| Plugin root | `go/plugins/pronunciation-mcp` |
| Manifest | `plugin.json` |
| MCP binary | `bin/pronunciation-mcp` |
| Go entry point | `main.go` |
| Local API package | `python/pronunciation_api` |
| Default model endpoint | `http://127.0.0.1:18765/transcribe` |
| Default model id | `KoelLabs/xlsr-english-01` |
| Default model directory | `models/xlsr-english-01` |

The Go server does not run the model directly. It reads audio from `audio_path` or `audio_base64`, sends the audio to the configured model API, and scores the returned transcript against `expected_text`.

## MCP server details

- **Plugin name:** `pronunciation-mcp`
- **Manifest server key:** `pronunciation`
- **Runtime server name:** `pronunciation-mcp`
- **Transport:** `stdio`
- **Framing:** line-delimited JSON-RPC
- **Default toolsets:** `status`, `analysis`

## Tools

### `pronunciation_status`

Safe read-only configuration check. Use this first when validating the plugin.

It reports:

- plugin/server version information,
- configured model URL,
- local API URL,
- model id and model directory,
- timeout and max audio payload size,
- whether a Hugging Face token is present,
- discovery/setup guidance.

It must not expose token values.

Example MCP call:

```json
{
  "server": "pronunciation",
  "tool": "pronunciation_status",
  "arguments": {}
}
```

### `pronunciation_check`

Pronunciation teaching/checking tool. The intended flow is:

1. Ask the learner to speak one short target sentence.
2. Receive an audio recording.
3. Call `pronunciation_check` with the exact sentence as `expected_text`.
4. Turn the returned score and recommendations into brief teacher feedback.

Inputs:

| Field | Required | Description |
| --- | --- | --- |
| `audio_path` | One of `audio_path` or `audio_base64` | Path to a local audio file. Relative paths resolve under `TASTECODE_CWD`, then `TASTECODE_WORKSPACE`. |
| `audio_base64` | One of `audio_path` or `audio_base64` | Base64-encoded audio bytes. Use this for in-memory recordings. |
| `expected_text` | Recommended | The short target sentence the learner was asked to say. Required for scoring and word feedback. |
| `content_type` | Recommended | MIME type such as `audio/wav`, `audio/flac`, `audio/mpeg`, `audio/m4a`, `audio/mp4`, or `application/octet-stream`. |
| `language` | Optional | Reporting hint. Actual language support depends on the configured model. |

Supported audio formats include WAV, FLAC, MP3, M4A, AAC, and MP4 audio containers. M4A/AAC/MP4 audio requires `ffmpeg` for normalization by the local API.

Example MCP call:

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

Typical output includes:

- `score` from 0 to 100,
- `recognized_text`,
- `incorrect`,
- `missing_words`,
- `unexpected_words`,
- word-level details when available,
- `recommendations`,
- model and audio-normalization metadata.

If `expected_text` is omitted, the tool can still return transcription data, but it cannot provide meaningful pronunciation scoring.

## Local FastAPI setup

From the plugin root:

```bash
cd go/plugins/pronunciation-mcp
./scripts/setup_local_api.sh
```

The setup script creates a Python virtual environment, installs dependencies, and downloads the default Hugging Face model into the plugin-local model directory.

Start the local API:

```bash
./scripts/run_local_api.sh
```

Health check:

```bash
curl http://127.0.0.1:18765/health
```

The model may load lazily on the first transcription request, so the first request can be slower than later ones.

### API endpoints

The local API exposes these endpoints:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | Reports API/model status, model directory, max audio bytes, and ffmpeg availability. |
| `POST` | `/transcribe` | Raw audio transcription endpoint used by the Go MCP server. Accepts raw audio bytes or JSON with base64 audio. |
| `POST` | `/v1/audio/transcriptions` | OpenAI-style file upload transcription endpoint for compatibility testing. |
| `POST` | `/assess` | Base64 audio + expected text assessment endpoint. |
| `POST` | `/assess-transcript` | Assess an already-recognized transcript against expected text. |
| `GET` | `/test-data` | Returns deterministic pronunciation test fixtures used by local tests. |
| `POST` | `/v1/learning/writing/check` | Stateless writing relevancy and grammar scoring. |
| `POST` | `/v1/learning/speaking/check` | Speaking prompt scoring using STT, pronunciation metrics, and chat feedback. |
| `POST` | `/v1/learning/pronunciation/check` | Target-text pronunciation scoring with word and phoneme breakdown. |
| `POST` | `/v1/learning/pronunciation/speech` | Reference English speaker audio from local OpenAI-compatible TTS. |

Raw transcription example:

```bash
curl -X POST \
  -H 'Content-Type: audio/wav' \
  --data-binary @recordings/practice.wav \
  http://127.0.0.1:18765/transcribe
```

Base64 JSON transcription example:

```bash
curl -X POST \
  -H 'Content-Type: application/json' \
  -d '{"audio_base64":"BASE64_AUDIO_HERE","content_type":"audio/wav"}' \
  http://127.0.0.1:18765/transcribe
```

OpenAI-style upload example:

```bash
curl -X POST \
  -F file=@recordings/practice.wav \
  http://127.0.0.1:18765/v1/audio/transcriptions
```


## English learning API examples

Writing check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/writing/check \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Describe your favorite food.","answer":"My favorite food is pizza because it is delicious.","level":"A2"}'
```

Speaking check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/speaking/check \
  -F 'prompt=What food do you like?' \
  -F 'level=A2' \
  -F 'audio=@recordings/practice.wav;type=audio/wav'
```

Pronunciation check:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/pronunciation/check \
  -F 'target_text=Do you like cookies?' \
  -F 'audio=@recordings/practice.wav;type=audio/wav'
```

Reference speech:

```bash
curl -X POST http://127.0.0.1:18765/v1/learning/pronunciation/speech \
  -H 'Content-Type: application/json' \
  -d '{"text":"Do you like cookies?","voice":"default"}' \
  --output reference.wav
```

Reference/native-speaker speech is cached by the Python API after the first synthesis, so the 20 UI example sentences replay quickly during repeated checks. The default cache directory is `go/plugins/pronunciation-mcp/.cache/tts`; set `LEARNING_TTS_CACHE_DIR` to move it or `LEARNING_TTS_CACHE_ENABLED=0` to disable it. The browser UI also keeps a Cache API copy for instant local replays.

## Audio normalization

The local API normalizes phone-friendly formats before inference:

- `.m4a`, `.aac`, and MP4 audio containers are converted through `ffmpeg`.
- Audio is normalized to mono 16 kHz WAV for model compatibility.
- Set `PRONUNCIATION_FFMPEG_BIN` if `ffmpeg` is not on `PATH`.

Install ffmpeg if phone recordings fail:

```bash
brew install ffmpeg
```

## Environment variables

A `.env` file can be placed beside the binary, in the plugin root, or supplied with `PRONUNCIATION_MCP_ENV_FILE`.

| Variable | Required | Secret | Default | Purpose |
| --- | --- | --- | --- | --- |
| `PRONUNCIATION_MODEL_URL` | No | No | `http://127.0.0.1:18765/transcribe` | Endpoint called by the Go MCP server. Override only for another compatible endpoint. |
| `PRONUNCIATION_LOCAL_API_URL` | No | No | `http://127.0.0.1:18765/transcribe` | Local API URL reported by status output. |
| `PRONUNCIATION_MODEL_ID` | No | No | `KoelLabs/xlsr-english-01` | Hugging Face model id downloaded/loaded by the local API. |
| `PRONUNCIATION_MODEL_DIR` | No | No | `models/xlsr-english-01` | Optional local model directory. |
| `PRONUNCIATION_API_HOST` | No | No | `127.0.0.1` | Host used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_API_PORT` | No | No | `18765` | Port used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_VENV_DIR` | No | No | `python/.venv` | Optional virtualenv location for setup/run scripts. |
| `PRONUNCIATION_FFMPEG_BIN` | No | No | `ffmpeg` | ffmpeg executable used to normalize `.m4a`/AAC/MP4 audio. |
| `PRONUNCIATION_MAX_AUDIO_BYTES` | No | No | `10485760` | Maximum accepted audio file/base64 size. |
| `PRONUNCIATION_HTTP_TIMEOUT_SECONDS` | No | No | `60` | Inference request timeout used by the Go MCP client. |
| `PRONUNCIATION_MCP_ENV_FILE` | No | No | unset | Explicit path to an env file for the Go MCP server. |
| `HF_API_TOKEN` | No | Yes | unset | Optional Hugging Face token for model download or authenticated hosted endpoints. |
| `LEARNING_TTS_CACHE_ENABLED` | No | No | `1` | Enables the Python API disk cache for generated reference speech. Set to `0`/`false` to disable. |
| `LEARNING_TTS_CACHE_DIR` | No | No | `.cache/tts` | Directory for cached native-speaker/example audio. |
| `TASTECODE_CWD` | No | No | current working directory | First base directory for resolving relative `audio_path` values. |
| `TASTECODE_WORKSPACE` | No | No | unset | Fallback base directory for resolving relative `audio_path` values. |

Never commit real `HF_API_TOKEN` values or private endpoint credentials.

## Build

From the Go module root:

```bash
cd go
go build -o plugins/pronunciation-mcp/bin/pronunciation-mcp ./plugins/pronunciation-mcp
```

## Test

Go tests:

```bash
cd go
go test ./plugins/pronunciation-mcp ./internal/plugin
```

Python tests:

```bash
cd go/plugins/pronunciation-mcp
python -m pytest python/tests
```

Most tests use local fixtures/mocks and do not require live Hugging Face credentials, a running local API, or network access.

## Raw MCP smoke test

After building the binary, use TasteCode MCP discovery or a JSON-RPC stdio harness to send:

1. `initialize`,
2. `notifications/initialized`,
3. `tools/list`,
4. `tools/call` for `pronunciation_status`.

The manifest declares line-delimited JSON-RPC framing.

## Recommended assistant behavior

When using this plugin in a chat flow:

1. Choose a short sentence, usually 3–8 words.
2. Ask the learner to record themselves saying exactly that sentence.
3. Call `pronunciation_check` with the recording and exact `expected_text`.
4. Summarize the result kindly and briefly.
5. Give one concrete retry tip, such as slowing down, repeating a missed word, or practicing a shorter chunk.
6. Avoid printing raw base64 audio, secrets, Authorization headers, or private recording URLs.

Example teaching prompt:

> Please say: “The green train is late.” Record yourself once, then send the audio here.

## Troubleshooting

| Problem | Fix |
| --- | --- |
| Plugin is not discovered | Verify `plugin.json` exists and the plugin is enabled in the TasteCode plugin manager. |
| MCP server fails to start | Build `bin/pronunciation-mcp` and confirm it is executable. |
| `tools/list` hangs | Confirm the server uses line-delimited stdio JSON-RPC as declared in the manifest. |
| `MODEL_INFERENCE_FAILED` or connection refused | Start `./scripts/run_local_api.sh` or set `PRONUNCIATION_MODEL_URL` to a running compatible endpoint. |
| Model download fails | Check network access and configure `HF_API_TOKEN` if the model endpoint requires authentication. |
| First transcription is slow | Wait for lazy model loading to complete. Later requests should be faster. |
| M4A/AAC recording fails | Install ffmpeg or set `PRONUNCIATION_FFMPEG_BIN` to the ffmpeg executable. |
| Audio rejected as too large | Increase `PRONUNCIATION_MAX_AUDIO_BYTES` or use a shorter recording. |
| Score seems wrong | Make sure `expected_text` exactly matches the sentence the learner was asked to say. |
| Relative `audio_path` is not found | Use an absolute path or set `TASTECODE_CWD` / `TASTECODE_WORKSPACE`. |

## Privacy and safety

By default, audio is sent only to `http://127.0.0.1:18765/transcribe`, so recordings stay on the machine running the local FastAPI service. If `PRONUNCIATION_MODEL_URL` is changed to a remote endpoint, treat audio as sensitive and send it only to approved services.

Tool responses redact token-like values and must not expose `HF_API_TOKEN` or Authorization headers.


## English learning test UI

The optional test UI lives in `go/plugins/pronunciation-mcp/ui`.

```bash
cd go/plugins/pronunciation-mcp/ui
npm install
VITE_LEARNING_API_BASE=http://127.0.0.1:18765 npm run dev
```

Open the Vite URL in a browser. The UI is for local API validation only and does not store login, attempts, or recordings.
