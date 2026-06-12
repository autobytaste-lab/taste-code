# English Learning API Design

Date: 2026-06-12

## Summary

Build an API-first English learning MVP by extending the existing `pronunciation-mcp` FastAPI service into a stateless learning API with a separate minimal Vite/React test UI. The MVP covers three student practice areas: Writing, Speaking, and Pronunciation.

The API exposes dedicated learning endpoints for the student UI while using local OpenAI-compatible vLLM-MLX services for chat-based scoring and text-to-speech. Pronunciation scoring must include true per-word and per-phoneme scores from a local open-source forced-alignment and phoneme-scoring provider. The existing pronunciation MCP and compatibility endpoints remain available.

## Goals

- Provide stateless API endpoints for Writing, Speaking, and Pronunciation checks.
- Return 0-100 numeric scores for all scoring categories.
- Return English-only feedback and explanations.
- Judge writing and speaking relevancy against the provided prompt/question text.
- Use both transcript and audio-derived pronunciation metrics for Speaking evaluation.
- Provide true phoneme-level pronunciation breakdown in the MVP.
- Generate English-speaker reference audio through a local OpenAI-compatible `/v1/audio/speech` endpoint when available.
- Provide a small separate test web UI for API validation.

## Non-goals

- Student login or account management.
- Persistent student attempt history.
- Lesson database or predefined task IDs.
- Permanent audio or result storage.
- Teacher dashboard.
- Multi-language feedback.
- Hosted SpeechAce or Azure dependency.
- Replacing the existing pronunciation MCP tool contract.

## Existing Context

The repository already includes `go/plugins/pronunciation-mcp/python/pronunciation_api/app.py`, a FastAPI application with audio normalization, local ASR transcription, OpenAI-style `/v1/audio/transcriptions`, `/assess`, and `/assess-transcript` endpoints. It also includes `go/internal/inference/vllm_mlx/server.py`, an OpenAI-compatible vLLM-MLX server with `/v1/chat/completions`, `/v1/audio/transcriptions`, `/v1/audio/speech`, MCP integration, and model lifecycle support.

The new learning API will extend the pronunciation API service because it already owns audio normalization and pronunciation-related flows.

## Architecture

```text
Vite/React Test UI
        |
        v
Pronunciation MCP FastAPI service
`go/plugins/pronunciation-mcp/python/pronunciation_api`
        |
        |-- existing audio normalization + transcription endpoints
        |-- new /v1/learning/writing/check
        |-- new /v1/learning/speaking/check
        |-- new /v1/learning/pronunciation/check
        |-- new /v1/learning/pronunciation/speech
        |
        |-- vLLM-MLX OpenAI-compatible chat API
        |      /v1/chat/completions
        |
        |-- vLLM-MLX OpenAI-compatible TTS API
        |      /v1/audio/speech
        |
        |-- local pronunciation assessment provider
               forced alignment + phoneme dictionary/scoring
```

Key boundaries:

- The UI calls domain-specific learning endpoints, not raw chat completions.
- vLLM-MLX remains the generic inference backend and is accessed by HTTP through OpenAI-compatible endpoints.
- The local pronunciation provider has a stable Python interface so the implementation can improve without changing API response shapes.
- Existing endpoints such as `/transcribe`, `/assess`, `/assess-transcript`, and `/v1/audio/transcriptions` remain available for compatibility.
- The MVP is stateless. The API does not store attempts, results, or audio files beyond temporary request processing.

## Proposed Module Layout

Within `go/plugins/pronunciation-mcp/python/pronunciation_api`:

```text
app.py                         # FastAPI app creation, route registration, compatibility endpoints
learning_models.py             # Pydantic request and response schemas
learning_routes.py             # /v1/learning/* route handlers
llm_client.py                  # vLLM-MLX /v1/chat/completions client
tts_client.py                  # vLLM-MLX /v1/audio/speech client
pronunciation_provider.py      # phoneme-level scoring interface and forced-alignment implementation
scoring_prompts.py             # strict JSON prompts for writing and speaking scoring
audio_utils.py                 # shared audio/base64/upload normalization helpers
errors.py                      # consistent JSON error helpers
```

`app.py` should stay small enough to register routes and preserve existing compatibility behavior. New learning logic should live in focused modules.

## API Design

### Writing Check

`POST /v1/learning/writing/check`

Request body:

```json
{
  "prompt": "Describe your favorite food.",
  "answer": "My favorite food is pizza because it is delicious.",
  "level": "A2"
}
```

Required fields:

- `prompt`
- `answer`

Optional fields:

- `level`

Response body:

```json
{
  "kind": "writing",
  "scores": {
    "relevancy": 92,
    "grammar": 86
  },
  "feedback": {
    "relevancy": "Your answer directly addresses the prompt and gives a clear reason.",
    "grammar": "Good sentence structure. Minor improvement: add more detail if possible."
  },
  "metadata": {
    "model": "local-chat-model",
    "feedback_language": "en"
  }
}
```

Behavior:

- Relevancy is scored only against the provided prompt.
- Grammar is scored for English correctness, using `level` as a difficulty hint when provided.
- The API calls vLLM-MLX `/v1/chat/completions` and requires strict JSON output.

### Speaking Check

`POST /v1/learning/speaking/check`

Request format: multipart form data.

Fields:

- `prompt`: required question/topic text.
- `audio`: required learner recording.
- `level`: optional level hint.
- `content_type`: optional audio MIME type hint.

Response body:

```json
{
  "kind": "speaking",
  "recognized_text": "I like pizza because it delicious",
  "scores": {
    "relevancy": 88,
    "grammar": 72,
    "pronunciation": 81,
    "accuracy": 79,
    "fluency": 83,
    "completeness": 90
  },
  "feedback": {
    "relevancy": "Your answer matches the question.",
    "grammar": "You should say: 'because it is delicious.'",
    "suggested_correction": "I like pizza because it is delicious."
  },
  "pronunciation_breakdown": {
    "words": [
      {
        "word": "delicious",
        "score": 76,
        "phonemes": [
          { "phoneme": "d", "score": 90 },
          { "phoneme": "ɪ", "score": 72 }
        ]
      }
    ]
  },
  "recording": {
    "replay_available": true
  }
}
```

Behavior:

1. Normalize the uploaded audio.
2. Transcribe it with local STT.
3. Run phoneme-level pronunciation assessment.
4. Send prompt, transcript, and pronunciation metrics to vLLM-MLX chat for relevancy, grammar, explanation, and correction.
5. Return one combined result.

The API must not invent acoustic pronunciation metrics with the LLM. Pronunciation, accuracy, fluency, completeness, word scores, and phoneme scores come from the local pronunciation provider.

Because the MVP is stateless, `recording.replay_available` means the browser can replay the locally held recording. It does not mean the backend stored the audio.

### Pronunciation Check

`POST /v1/learning/pronunciation/check`

Request format: multipart form data.

Fields:

- `target_text`: required text the learner should repeat.
- `audio`: required learner recording.
- `level`: optional level hint.

Response body:

```json
{
  "kind": "pronunciation",
  "target_text": "Do you like cookies?",
  "recognized_text": "do you like cookies",
  "scores": {
    "pronunciation": 87,
    "accuracy": 85,
    "fluency": 88,
    "completeness": 91
  },
  "words": [
    {
      "word": "do",
      "score": 90,
      "phonemes": [
        { "phoneme": "d", "score": 94 },
        { "phoneme": "u", "score": 86 }
      ]
    }
  ],
  "feedback": {
    "summary": "Good pronunciation. Practice the vowel sound in 'do'."
  }
}
```

Behavior:

- The endpoint focuses on `target_text` plus learner audio.
- It uses the local pronunciation provider and must return true per-word and per-phoneme scores.
- Existing `/assess` behavior can continue using its current approach, but `/v1/learning/pronunciation/check` requires the new phoneme-level provider.

### English Speaker Audio

`POST /v1/learning/pronunciation/speech`

Request body:

```json
{
  "text": "Do you like cookies?",
  "voice": "default"
}
```

Behavior:

- The endpoint calls vLLM-MLX `/v1/audio/speech`.
- On success, it returns audio directly as `audio/mpeg` or `audio/wav` for browser playback.
- If TTS is not running or unsupported, it returns a JSON error with code `tts_unavailable`.
- Pronunciation checks do not depend on successful TTS.

## Scoring and Inference Rules

All scores are integer values from 0 to 100.

Suggested interpretation:

- 90-100: excellent
- 75-89: good
- 50-74: needs practice
- 0-49: try again

The MVP requires numeric scores. Band labels are not part of the first-version response contract.

### Writing Scoring

The learning API sends a strict JSON-output prompt to vLLM-MLX. The model grades:

- `relevancy`: how well the answer addresses the prompt.
- `grammar`: English correctness for the provided level.
- short English explanations for each score.

If the model returns invalid JSON, the API retries once with a stricter repair prompt. If the second attempt fails, the endpoint returns a structured 502 error and does not guess scores.

### Speaking Scoring

Speaking uses both transcript and audio-derived pronunciation evidence.

- STT provides `recognized_text`.
- The pronunciation provider provides acoustic/phoneme metrics.
- The LLM receives the prompt, recognized text, and pronunciation metrics for text-facing scoring and correction.
- The LLM produces relevancy, grammar, explanation, and suggested correction.
- The LLM does not produce per-phoneme or acoustic scores.

### Pronunciation Scoring

The local pronunciation provider must provide:

- pronunciation score
- accuracy score
- fluency score
- completeness score
- per-word scores
- per-phoneme scores

The implementation target is a local Python provider based on forced alignment, a phoneme dictionary, and scoring logic. Transcript-only similarity is insufficient for the MVP pronunciation endpoint.

## Configuration

New environment variables:

```text
LEARNING_CHAT_BASE_URL=http://127.0.0.1:8000
LEARNING_CHAT_MODEL=<served-model-name>
LEARNING_TTS_BASE_URL=http://127.0.0.1:8000
LEARNING_TTS_MODEL=<tts-model-name>
LEARNING_HTTP_TIMEOUT_SECONDS=60
LEARNING_ENABLE_UI=true
LEARNING_CORS_ORIGINS=http://127.0.0.1:5173
PRONUNCIATION_PROVIDER=forced_alignment
```

Existing relevant variables remain supported:

```text
PRONUNCIATION_MAX_AUDIO_BYTES
PRONUNCIATION_FFMPEG_BIN
PRONUNCIATION_MODEL_ID
PRONUNCIATION_MODEL_DIR
HF_API_TOKEN
HUGGING_FACE_HUB_TOKEN
```

No secret values should be committed.

## Error Handling

The API returns consistent JSON errors:

```json
{
  "error": {
    "code": "tts_unavailable",
    "message": "The local speech endpoint is not available.",
    "details": {}
  }
}
```

Important error codes include:

- `missing_prompt`
- `missing_answer`
- `missing_target_text`
- `missing_audio`
- `audio_too_large`
- `unsupported_audio_format`
- `stt_unavailable`
- `chat_unavailable`
- `tts_unavailable`
- `pronunciation_provider_unavailable`
- `invalid_model_json`
- `phoneme_scoring_failed`

Partial failure rules:

- Writing fails if chat scoring fails.
- Speaking fails if STT or the pronunciation provider fails, because the MVP requires audio-based scoring.
- Pronunciation fails if phoneme scoring fails.
- TTS failure only affects `/v1/learning/pronunciation/speech` and does not block pronunciation checks.

## Minimal Test UI

The MVP UI is a separate small Vite/React application for validating the API. It is not a polished LMS.

The UI has three tabs or panels.

### Writing Panel

Inputs:

- prompt/question
- student written answer
- optional level

Action:

- Check Writing

Displays:

- relevancy score and explanation
- grammar score and explanation

### Speaking Panel

Inputs:

- prompt/question
- record or upload audio
- optional level

Actions:

- Record
- Stop
- Listen your recording again
- Check Speaking

Displays:

- recognized text
- relevancy score and explanation
- grammar score and explanation
- suggested correction
- pronunciation, accuracy, fluency, and completeness scores
- word and phoneme breakdown table

### Pronunciation Panel

Inputs:

- target text
- optional level

Actions:

- Listen English speaker
- Record
- Stop
- Repeat / Check Pronunciation
- Listen your recording again

Displays:

- recognized text
- pronunciation, accuracy, fluency, and completeness scores
- word-level scores
- phoneme-level scores such as `do` -> `/d/`, `/u/`

UI constraints:

- No login.
- No persistence.
- Browser keeps recordings only long enough to replay and submit.
- API base URL is configurable through `VITE_LEARNING_API_BASE`.
- Errors are displayed in plain English.

## Testing Strategy

Backend tests:

- Writing endpoint validates request and response shape with a mocked chat client.
- Writing endpoint handles invalid JSON from the model and returns `invalid_model_json` after retry failure.
- Speaking endpoint combines mocked STT, mocked pronunciation provider, and mocked chat client.
- Pronunciation endpoint returns the required word and phoneme response schema.
- TTS endpoint handles success and unavailable cases.
- Error response schema is consistent.
- Existing pronunciation MCP tests continue passing.

Frontend tests and smoke checks:

- App renders Writing, Speaking, and Pronunciation tabs.
- Writing form submits and displays scores.
- Speaking and pronunciation recording controls create a replayable browser-held recording.
- Mocked API responses render word and phoneme breakdown correctly.
- Service errors are visible to the user.

## Acceptance Criteria

- A developer can start the pronunciation API service and call all three learning endpoints.
- Writing returns relevancy and grammar scores with English explanations.
- Speaking returns recognized text, relevancy, grammar, suggested correction, pronunciation scores, and word/phoneme breakdown.
- Pronunciation returns pronunciation, accuracy, fluency, completeness, word scores, and phoneme scores.
- The speech endpoint returns playable reference audio when vLLM-MLX TTS is available and a structured error when unavailable.
- The separate test UI can exercise all three learning flows without login or persistence.
- Existing pronunciation MCP compatibility endpoints and tests remain functional.
