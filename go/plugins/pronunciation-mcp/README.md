# Pronunciation MCP Plugin

`pronunciation-mcp` is a bundled TasteCode plugin-owned MCP server for assistant-led pronunciation practice. It lets an assistant give a learner a short sentence, accept a recorded audio clip, transcribe the audio with a local speech model, and return a pronunciation score plus coaching feedback.

The plugin is designed for private local use by default: the Go MCP server runs over stdio and calls a local FastAPI model service at `http://127.0.0.1:18765/transcribe`.

## Standalone macOS folder bundle

This plugin can be exported as a macOS standalone folder that runs outside the TasteCode repository. The standalone package includes the Go MCP binary, Python FastAPI service source, UI source, scripts, docs, manifest, and bundled local model directories.

To create a bundle from this source tree:

```bash
scripts/package_standalone.sh /path/to/pronunciation-mcp-standalone
```

See `STANDALONE.md` for setup, launcher, MCP client, UI, and troubleshooting instructions.

## What it provides

- A Go stdio MCP server: `bin/pronunciation-mcp`.
- MCP tools for status and pronunciation checking.
- A local Python FastAPI speech-to-text service.
- Local model setup/download helpers for ASR plus real local wav2vec2 CTC/GOP pronunciation scoring.
- Audio normalization for common recording formats, including phone `.m4a`/AAC files when `ffmpeg` is installed.
- Word-level and phoneme-level assessment against the sentence the learner was asked to speak.
- Optional fully-local Hugging Face CTC acoustic scoring with per-sound posterior/GOP values.

## Current architecture

`pronunciation-mcp` has two runtime surfaces:

1. **Go MCP server** (`bin/pronunciation-mcp`) for TasteCode/assistant tool calls.
2. **Python FastAPI service** (`python/pronunciation_api`) for local speech, scoring, learning API, and test UI integration.

The Go MCP server is intentionally thin. It does not load PyTorch or model weights. It accepts MCP JSON-RPC tool calls over stdio, reads audio from a file or base64 payload, and always delegates pronunciation scoring to the Python FastAPI `/assess` endpoint. Python is the single source of truth for assessment; if `/assess` is unavailable or returns an invalid assessment, the Go layer returns an error instead of using a fallback scorer.

The Python API owns the heavier pipeline: audio normalization, speech-to-text, learning routes, word/phoneme scoring, optional CTC/GOP acoustic scoring, LLM feedback, and TTS reference speech.

```text
TasteCode / Assistant / MCP client
        |
        | stdio, line-delimited JSON-RPC
        v
Go MCP server: bin/pronunciation-mcp
  - main.go starts mark3labs/mcp-go stdio server
  - config.go reads .env and PRONUNCIATION_* settings
  - server.go exposes pronunciation_status and pronunciation_check
  - client.go POSTs raw audio to PRONUNCIATION_MODEL_URL
        |
        | HTTP POST audio bytes
        | default: http://127.0.0.1:18765/transcribe
        v
Python FastAPI API: python/pronunciation_api/app.py
  - /transcribe and /v1/audio/transcriptions for STT
  - /assess and /assess-transcript for transcript scoring
  - /v1/learning/* routes for LMS-style learning checks
  - ffmpeg normalization for M4A/AAC/MP4 phone recordings
        |
        +--> STT provider path
        |      default LEARNING_STT_PROVIDER=local_transformers_whisper
        |      loads openai/whisper-large-v3-turbo from ./models/whisper-large-v3-turbo
        |      LEARNING_STT_FALLBACK=none by default; set wav2vec2 only to opt in to CTC fallback
        |
        +--> Pronunciation provider path
        |      LocalForcedAlignmentPronunciationProvider
        |      aligns target words to recognized text
        |      emits word scores, IPA/sound chunks, vowel/consonant summaries
        |
        +--> Optional local acoustic scoring
        |      LocalWav2Vec2CTCScorer
        |      loads PRONUNCIATION_ALIGNMENT_MODEL_DIR or MODEL_ID
        |      returns per-sound ctc_posterior, GOP, acoustic_score, frame windows
        |
        +--> Optional feedback/reference services
               LearningChatClient for writing/speaking/pronunciation feedback
               LearningTTSClient for native/reference speech with disk cache
```

### Runtime components

| Layer | Main files | Responsibility |
| --- | --- | --- |
| Plugin manifest | `plugin.json` | Declares the bundled MCP server and plugin metadata. |
| Go MCP entry point | `main.go` | Builds runtime config and serves the MCP server over stdio. |
| Go configuration | `config.go` | Loads `.env`, `PRONUNCIATION_*`, `TASTECODE_*`, model URL, token presence, limits, and timeouts. |
| Go tools/runtime | `server.go` | Registers `pronunciation_status` and `pronunciation_check`; resolves audio paths/base64; runs compact transcript assessment for MCP responses. |
| Go HTTP client | `client.go` | Sends audio bytes to the model API, adds optional bearer token, extracts transcript fields from JSON. |
| FastAPI app | `python/pronunciation_api/app.py` | Defines `/health`, `/transcribe`, `/assess`, `/test-data`, OpenAI-style transcription, audio normalization, model loading, and router mounting. |
| Learning API router | `python/pronunciation_api/learning_routes.py` | Implements `/v1/learning/writing/check`, `/speaking/check`, `/pronunciation/check`, and `/pronunciation/speech`. |
| Pronunciation scorer | `python/pronunciation_api/pronunciation_provider.py` | Word alignment, IPA/sound breakdown, fluency features, SpeechAce/MFA optional seams, local wav2vec2 CTC/GOP scorer. |
| Model downloader | `python/pronunciation_api/download_model.py` | Downloads model assets for ASR and/or scoring into plugin-local `models/` directories. |
| Test UI | `ui/src/App.tsx`, `ui/src/api.ts` | Local browser UI for recording, example sentences, reference speech, and endpoint validation. |

### Current model stack

There are several model roles. The active values are controlled by environment variables and reported by `GET /health`.

| Role | Code default | Environment variable | Purpose |
| --- | --- | --- | --- |
| Go MCP model id label | `KoelLabs/xlsr-english-01` | `PRONUNCIATION_MODEL_ID` | Informational label returned by `pronunciation_status` and MCP output. The Go server does not load this model directly. |
| FastAPI fallback CTC ASR model | `facebook/wav2vec2-finetuned-pronunciation-correction` | `PRONUNCIATION_MODEL_ID` | Loaded by `transformers.AutoProcessor` + `AutoModelForCTC` if the configured learning STT provider is unavailable or fallback is used. |
| Recommended ASR model | `openai/whisper-large-v3-turbo` | `PRONUNCIATION_ASR_MODEL_ID` / `PRONUNCIATION_ASR_MODEL_DIR` | Downloaded to `./models/whisper-large-v3-turbo` and loaded in-process by the FastAPI service for user-visible transcripts. |
| Default STT provider | `local_transformers_whisper` | `LEARNING_STT_PROVIDER` | Fully local Transformers Whisper pipeline. `LEARNING_STT_FALLBACK=none` by default; set `wav2vec2` only if you accept CTC transcripts that may omit word spaces. |
| Local CTC/GOP scoring model | `facebook/wav2vec2-large-960h-lv60-self` | `PRONUNCIATION_ALIGNMENT_MODEL_ID` / `PRONUNCIATION_ALIGNMENT_MODEL_DIR` | Optional frame-level acoustic scorer for per-sound posterior/GOP/acoustic scores. |
| Learning feedback LLM | `google/gemma-4-e4b` | `LEARNING_CHAT_MODEL` / `LEARNING_CHAT_MODEL_DIR` | Downloaded as a local Hugging Face snapshot. Serve it with a local OpenAI-compatible server for JSON feedback; route code has deterministic fallbacks. |
| Vision-language model label | `Qwen/Qwen2.5-VL-7B-Instruct` | `PRONUNCIATION_VLM_MODEL_ID` / `PRONUNCIATION_VLM_MODEL_DIR` | Downloaded as a local Hugging Face snapshot for image/context-rich learning tasks. |
| Reference speech/TTS | OpenAI-compatible local TTS client | `LEARNING_TTS_*` variables | Generates `/v1/learning/pronunciation/speech` native/reference audio and caches it under `.cache/tts`. |

Important note: older docs and runtime status can show `KoelLabs/xlsr-english-01` because the Go MCP layer keeps that historical default as an MCP-facing model label. The current Python API code defaults to `facebook/wav2vec2-finetuned-pronunciation-correction` for the built-in wav2vec2 fallback ASR path and reports the full recommended stack in `/health.recommended_open_source_stack`.

### Request flows

#### MCP `pronunciation_check`

1. Assistant calls `pronunciation_check` over MCP stdio.
2. Go validates exactly one of `audio_path` or `audio_base64`.
3. Relative `audio_path` is resolved under `TASTECODE_CWD`, then `TASTECODE_WORKSPACE`.
4. Go enforces `PRONUNCIATION_MAX_AUDIO_BYTES` and infers `content_type` from extension when needed.
5. Go sends raw bytes to `PRONUNCIATION_MODEL_URL` (`/transcribe` by default).
6. FastAPI normalizes audio if needed, runs STT, and returns JSON with `text` plus model/provider metadata.
7. Go extracts a transcript from `text`, `transcription`, `transcript`, `generated_text`, `label`, or `chunks[].text`.
8. FastAPI `/assess` compares the transcript/audio with `expected_text` and returns the MCP assessment: score, recognized text, incorrect/missing/unexpected words, IDA-style insertion/deletion/alteration details, and recommendations.

#### Learning pronunciation API `/v1/learning/pronunciation/check`

1. Browser/UI or tests submit `multipart/form-data` with `target_text` and `audio`.
2. FastAPI runs `transcribe_bytes()` and obtains `recognized_text`.
3. `LocalForcedAlignmentPronunciationProvider` aligns target words to heard words.
4. It estimates word timings, splits words into IPA/sound chunks, and scores words/sounds.
5. If local CTC scoring is enabled and available, `LocalWav2Vec2CTCScorer` computes frame-level posterior, GOP, and acoustic scores for sound windows.
6. Exact short-word guardrails cap scores to zero when the learner says a completely different target word.
7. The response returns `scores`, `words`, `pronunciation_breakdown`, feedback, context, recording metadata, and provider/model metadata.

#### Learning speaking API `/v1/learning/speaking/check`

1. FastAPI transcribes the submitted audio.
2. The pronunciation provider scores the recognized text/audio for pronunciation metrics.
3. Text relevance/grammar/fluency scoring uses `LearningChatClient` when available and deterministic fallbacks otherwise.
4. The response combines speaking scores with pronunciation breakdown and teacher-style feedback.

### Audio handling

- Maximum audio payload defaults to `10485760` bytes (10 MiB).
- WAV, FLAC, MP3, M4A, AAC, MP4 audio, and browser blobs can be accepted depending on installed decoders.
- M4A/AAC/MP4 containers are converted by `ffmpeg` to mono 16 kHz WAV before model inference.
- Set `PRONUNCIATION_FFMPEG_BIN` when `ffmpeg` is not on `PATH`.
- Temporary normalized audio files are created under a system temp directory and deleted after each request.

### Health, readiness, and diagnostics

`GET /health` is redacted by default so the private Python model API can be safely probed by local process managers. It reports only service liveness, model-loaded state, max audio bytes, ffmpeg availability, and whether diagnostics are enabled.

Set `PRONUNCIATION_DIAGNOSTICS=1` only on a private/dev API to include detailed model ids, model directories, source file paths, chat settings, and scorer status.

`GET /ready` returns 200 by default after the API process starts. Set `PRONUNCIATION_READY_REQUIRES_MODEL=1` when orchestration should treat the API as ready only after the ASR model is loaded.

`POST /warmup` loads the ASR model on demand. Set `PRONUNCIATION_PRELOAD_MODEL=1` to warm on startup, or `PRONUNCIATION_ENABLE_WARMUP_ENDPOINT=0` to disable the warmup endpoint.

With diagnostics enabled, `GET /health` also reports:

- active fallback ASR model id and model directory,
- whether the local model directory exists,
- whether the fallback ASR pipeline has been loaded,
- API source file and modification time,
- max audio bytes,
- ffmpeg availability and normalized audio formats,
- configured chat base URL/model,
- `recommended_open_source_stack`,
- `local_ctc_scorer` status, including model id/dir/source, enabled/available/loaded flags, sample rate, frame shift, selected device, scoring method, last score summary, and last error,
- required score fields and pronunciation guardrails.

Key paths:

| Item | Path / value |
| --- | --- |
| Plugin root | `go/plugins/pronunciation-mcp` |
| Manifest | `plugin.json` |
| MCP binary | `bin/pronunciation-mcp` |
| Go entry point | `main.go` |
| Local API package | `python/pronunciation_api` |
| Default model endpoint | `http://127.0.0.1:18765/transcribe` |
| Python fallback ASR model directory | `models/wav2vec2-finetuned-pronunciation-correction` |
| Default CTC scoring model directory | `models/wav2vec2-large-960h-lv60-self` |
| TTS cache directory | `.cache/tts` |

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

The setup script creates a Python virtual environment, installs dependencies, and downloads the fully-local recommended open-source stack into plugin-local `./models/*` directories:

```json
{
  "asr_model_id": "openai/whisper-large-v3-turbo",
  "alignment_model_id": "facebook/wav2vec2-large-960h-lv60-self",
  "llm_model_id": "google/gemma-4-e4b",
  "vision_language_model_id": "Qwen/Qwen2.5-VL-7B-Instruct"
}
```

Download everything and serve the pronunciation API locally:

```bash
cd go/plugins/pronunciation-mcp
PRONUNCIATION_DOWNLOAD_MODE=all ./scripts/setup_local_api.sh
./scripts/run_local_api.sh
```

For smaller incremental downloads, set `PRONUNCIATION_DOWNLOAD_MODE=asr`, `alignment`, `llm`, `vlm`, `fallback`, or a comma-separated subset such as `asr,alignment`. The API itself loads Whisper locally for `/transcribe`; the Gemma and Qwen snapshots are downloaded for local OpenAI-compatible LLM/VLM servers to serve from disk.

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


### Real local pronunciation scoring

The `/v1/learning/pronunciation/check` service now runs a fully-local scoring path when the CTC model is available:

1. The local API transcribes audio with the configured STT/ASR provider.
2. The pronunciation provider aligns target words and sound windows to the recording.
3. `LocalWav2Vec2CTCScorer` loads `PRONUNCIATION_ALIGNMENT_MODEL_DIR` or `PRONUNCIATION_ALIGNMENT_MODEL_ID` and computes frame-level CTC token posteriors.
4. Each target IPA/sound chunk is mapped to likely CTC grapheme tokens, for example `/θ/ -> th`, `/ʃ/ -> sh`, `/iː/ -> i/ee`.
5. GOP is computed as a bounded log ratio between the expected target-token posterior and the best non-blank, non-target competitor in the same frame window. If no token mapping is available, it falls back to log target posterior.
6. Per-sound `ctc_posterior`, `gop`, `acoustic_score`, frame indexes, and timings are returned in `pronunciation_breakdown`.

This is an approximate local R&D scorer rather than a production phoneme recognizer. It uses estimated sound windows unless a true forced aligner is configured, and wav2vec2 CTC vocabularies are grapheme-oriented for most English models. The competitor-aware GOP path is still useful for private local feedback because it detects whether the expected sound's likely token family dominates nearby alternatives.

Download only the scoring model:

```bash
cd go/plugins/pronunciation-mcp
PRONUNCIATION_DOWNLOAD_MODE=scoring PYTHONPATH=python python -m pronunciation_api.download_model
```

Check readiness:

```bash
curl http://127.0.0.1:18765/health | jq .local_ctc_scorer
```

When the scoring model is unavailable, the API stays usable and reports the fallback in `raw.ctc_scorer.error` / `/health.local_ctc_scorer`.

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
| `PRONUNCIATION_MODEL_ID` | No | No | Go status default: `KoelLabs/xlsr-english-01`; Python fallback ASR default: `facebook/wav2vec2-finetuned-pronunciation-correction` | Model id label in the Go MCP layer and fallback CTC ASR id in the Python API. Set explicitly in `.env` when you want both layers to report/use the same fallback ASR id. |
| `PRONUNCIATION_MODEL_DIR` | No | No | Python fallback default: `models/wav2vec2-finetuned-pronunciation-correction`; Go default: unset | Optional local fallback ASR model directory. The Python API loads this directory when it exists and is non-empty. |
| `PRONUNCIATION_ASR_MODEL_ID` | No | No | `openai/whisper-large-v3-turbo` | Recommended/open-source ASR role reported by `/health.recommended_open_source_stack`; used by surrounding STT setup when configured. |
| `LEARNING_STT_PROVIDER` | No | No | `vllm_mlx_whisper` | Primary transcription provider used by `transcribe_bytes()` before wav2vec2 fallback. |
| `LEARNING_STT_MODEL` | No | No | `whisper-large-v3-turbo` | Model name sent to the OpenAI-compatible `/v1/audio/transcriptions` STT endpoint by `LearningSTTClient`. |
| `LEARNING_STT_FALLBACK` | No | No | `wav2vec2` | Fallback behavior when the primary learning STT provider fails. Use `none`, `false`, or `0` to disable fallback. |
| `PRONUNCIATION_ALIGNMENT_MODEL_ID` | No | No | `facebook/wav2vec2-large-960h-lv60-self` | Hugging Face CTC model id used for local acoustic/GOP scoring. |
| `PRONUNCIATION_ALIGNMENT_MODEL_DIR` | No | No | `models/wav2vec2-large-960h-lv60-self` | Optional local CTC acoustic scoring model directory. |
| `PRONUNCIATION_WAV2VEC2_CTC` | No | No | `auto` | Enable local wav2vec2 CTC posterior/GOP scoring (`1`, `true`, `auto`) or disable (`0`, `false`). |
| `PRONUNCIATION_DOWNLOAD_MODE` | No | No | `all` | Model download helper mode: `all`, `asr`, or `scoring`. |
| `PRONUNCIATION_API_HOST` | No | No | `127.0.0.1` | Host used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_API_PORT` | No | No | `18765` | Port used by `scripts/run_local_api.sh`. |
| `PRONUNCIATION_VENV_DIR` | No | No | `python/.venv` | Optional virtualenv location for setup/run scripts. |
| `PRONUNCIATION_FFMPEG_BIN` | No | No | `ffmpeg` | ffmpeg executable used to normalize `.m4a`/AAC/MP4 audio. |
| `PRONUNCIATION_MAX_AUDIO_BYTES` | No | No | `10485760` | Maximum accepted audio file/base64 size. |
| `PRONUNCIATION_HTTP_TIMEOUT_SECONDS` | No | No | `60` | Inference request timeout used by the Go MCP client. |
| `PRONUNCIATION_MCP_ENV_FILE` | No | No | unset | Explicit path to an env file for the Go MCP server. |
| `LEARNING_CHAT_BASE_URL` | No | No | client default | OpenAI-compatible chat endpoint used by `LearningChatClient` for learning feedback. |
| `LEARNING_CHAT_MODEL` | No | No | `Qwen/Qwen2.5-7B-Instruct` in health recommendation | Chat/feedback model name used by learning routes. |
| `PRONUNCIATION_VLM_MODEL_ID` | No | No | `Qwen/Qwen2.5-VL-7B-Instruct` | Vision-language model label reported in the recommended stack. |
| `SPEECHACE_API_KEY` | No | Yes | unset | Optional SpeechAce integration seam for pronunciation scoring. Not required for local scoring. |
| `SPEECHACE_API_URL` | No | No | `https://api.speechace.co/api/scoring/text/v9/json` | Optional SpeechAce endpoint if `SPEECHACE_API_KEY` is set. |
| `PRONUNCIATION_MFA_COMMAND` | No | No | unset | Optional Montreal Forced Aligner command template. Not required for default estimated alignment. |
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
