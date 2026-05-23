# DeepSeek Dedicated Chat Completions Client Design

Date: 2026-05-23

## Summary

Add a dedicated DeepSeek chat-completions client in `go/internal/api/deepseek.go`. The client will be a first-class provider adapter, not a thin wrapper around the existing generic OpenAI-compatible client. It will support non-streaming and streaming DeepSeek chat completions, integrate with the existing `api.Client` provider dispatch, and expose DeepSeek-specific request and response fields such as thinking mode, reasoning content, tool calls, JSON output, and streamed usage chunks.

This design is scoped to DeepSeek chat completions via `POST /chat/completions`. It does not include beta prefix completion or FIM completion.

## Goals

- Add a standalone `DeepSeekClient` in `go/internal/api/deepseek.go`.
- Support `POST /chat/completions` for both streaming and non-streaming requests.
- Use DeepSeek defaults:
  - base URL: `https://api.deepseek.com`
  - API key environment variable: `DEEPSEEK_API_KEY`
  - base URL override environment variable: `DEEPSEEK_BASE_URL`
  - default model: `deepseek-v4-pro`
- Support first-version DeepSeek features:
  - core chat messages and model selection
  - `max_tokens`, `temperature`, `top_p`, `stop`, and streaming
  - thinking mode with overrideable `type` and `reasoning_effort`
  - `reasoning_content` in non-streaming and streaming responses
  - function tools and `tool_choice`
  - JSON output through `response_format`
  - streamed usage chunks via `stream_options.include_usage`
- Route `config.ProviderDeepSeek` through the dedicated client in the existing app-level `api.Client`.
- Preserve behavior for Anthropic, OpenAI, DashScope, xAI, local OpenAI-compatible providers, and existing DeepSeek configuration entry points.

## Non-goals

- Do not implement DeepSeek beta prefix completion in this pass.
- Do not implement DeepSeek FIM completion in this pass.
- Do not redesign the whole `api.Client` abstraction.
- Do not remove existing OpenAI-compatible DeepSeek constants unless that can be done safely without changing unrelated behavior.

## Architecture

The new adapter will live in `go/internal/api/deepseek.go` and will own DeepSeek-specific wire types and request behavior.

`DeepSeekClient` will hold:

- `httpClient`
- `apiKey`
- `baseURL`
- retry policy fields
- provider defaults and constants

It will expose a familiar API consistent with existing clients:

- `NewDeepSeekClient(apiKey string) *DeepSeekClient`
- `NewDeepSeekClientFromEnv() (*DeepSeekClient, error)`
- `WithBaseURL(baseURL string) *DeepSeekClient`
- `WithRetryPolicy(...) *DeepSeekClient`
- `SendMessage(messages []types.ConversationMessage, opts SendOptions) ([]types.AssistantEvent, error)`
- `StreamMessage(messages []types.ConversationMessage, opts SendOptions) (<-chan types.AssistantEvent, error)`

The top-level `api.Client` will dispatch `config.ProviderDeepSeek` to this dedicated client. Provider parsing and routing should continue to recognize:

- `defaultProvider: "deepseek"`
- provider endpoint type `deepseek`
- `DEEPSEEK_API_KEY`
- `DEEPSEEK_BASE_URL`
- DeepSeek model aliases and prefixes

## Wire types

`deepseek.go` will define DeepSeek-specific request and response structs for the documented chat-completions API.

Request types should cover:

- `DeepSeekChatCompletionRequest`
- DeepSeek message variants for `system`, `user`, `assistant`, and `tool`
- `DeepSeekThinkingConfig` with:
  - `type`: `enabled` or `disabled`
  - `reasoning_effort`: `high` or `max`
- `DeepSeekResponseFormat`, including `type: "text"` and `type: "json_object"`
- function tool definitions
- `tool_choice` variants
- `stream_options.include_usage`

Response types should cover:

- normal `chat.completion` responses
- streamed `chat.completion.chunk` responses
- `message.content`
- `message.reasoning_content`
- `message.tool_calls`
- streamed `delta.content`
- streamed `delta.reasoning_content`
- streamed tool-call deltas, where compatible with the internal event model
- `finish_reason`
- `usage`, including:
  - `prompt_tokens`
  - `completion_tokens`
  - `total_tokens`
  - `prompt_cache_hit_tokens`
  - `prompt_cache_miss_tokens`
  - `completion_tokens_details.reasoning_tokens`

## Request construction

The request builder will convert `types.ConversationMessage` and `SendOptions` into a DeepSeek chat-completions JSON body.

Rules:

- If the user selects the DeepSeek provider without a model, use `deepseek-v4-pro`.
- Use `POST <baseURL>/chat/completions`.
- Send `Authorization: Bearer <api key>`.
- Set `Content-Type: application/json`.
- For streaming requests, set `stream: true` and `stream_options.include_usage: true`.
- For non-streaming requests, set `stream: false`.
- Support core generation controls from existing options where available.
- Support JSON output by rendering `response_format: {"type":"json_object"}` when requested by existing app configuration or options.
- Support tools and tool choice when existing internal data structures provide them.
- Default thinking behavior follows DeepSeek's default-enabled behavior, but request/config options may disable thinking or set `reasoning_effort` to `high` or `max`.

If the current internal option types do not yet expose every DeepSeek-specific field directly, implementation should add minimal, focused extension points rather than overloading unrelated fields.

## Response and event conversion

The client will convert DeepSeek responses into `types.AssistantEvent` values so existing downstream code can consume DeepSeek output like other providers.

For non-streaming responses:

1. Parse the `chat.completion` JSON.
2. Convert assistant content to assistant events.
3. Preserve `reasoning_content` separately from final answer text where the internal event model supports it.
4. Convert tool calls to the existing internal tool-call representation where possible.
5. Capture token usage, including cache and reasoning-token details where the internal model supports them.

For streaming responses:

1. Read DeepSeek server-sent events line by line.
2. Parse `data:` chunks until `data: [DONE]`.
3. Emit content deltas for `delta.content`.
4. Preserve `delta.reasoning_content` separately from normal answer text.
5. Handle final `finish_reason`.
6. Handle the additional usage chunk produced by `stream_options.include_usage`.
7. Close the event channel cleanly on `[DONE]` or emit a useful error event on malformed streams.

Reasoning content must not be silently mixed into normal assistant answer text. If the existing event model lacks a precise field for it, implementation should introduce a focused representation or consistent event type.

## Error handling and retries

The DeepSeek client should follow existing `go/internal/api` package conventions.

- Missing credentials return a `MissingCredentials("DeepSeek", []string{"DEEPSEEK_API_KEY"})` style error.
- `.env` fallback should work consistently with existing provider clients.
- HTTP/network failures are wrapped consistently with existing clients.
- DeepSeek API error JSON is parsed through shared error parsing where possible, with provider name `DeepSeek`.
- Retry behavior mirrors existing OpenAI-compatible behavior:
  - retry transient network failures
  - retry retryable API statuses such as rate limit and service unavailable
  - use jittered exponential backoff
  - do not retry auth or validation errors
- Request body size should keep the existing DeepSeek-specific max-body behavior unless a tighter documented DeepSeek limit is added later.

## Compatibility

Existing configuration should keep working:

- `defaultProvider: "deepseek"` selects the dedicated DeepSeek client.
- `model: "deepseek"` remains a supported alias and should resolve toward the DeepSeek default path.
- `DEEPSEEK_API_KEY` is used for auth.
- `DEEPSEEK_BASE_URL` overrides the default base URL.
- Custom provider endpoint entries with type `deepseek` route to the dedicated client.
- Existing OpenAI-compatible providers remain unchanged.

The existing DeepSeek entries in `openai_compat.go` may remain during rollout if removing them risks unrelated regressions. The dedicated client becomes the app dispatch path for `config.ProviderDeepSeek`.

## Testing plan

Add tests around the new dedicated client, likely in `go/internal/api/deepseek_test.go`.

### Request construction tests

Verify that the client:

- uses `POST /chat/completions`
- sends `Authorization: Bearer <key>`
- defaults model to `deepseek-v4-pro`
- includes `stream: false` or `stream: true` correctly
- includes `stream_options.include_usage: true` for streaming
- serializes thinking config correctly
- serializes JSON response format correctly
- serializes tools and tool choice correctly
- serializes stop, max tokens, temperature/top_p, user messages, assistant messages, and tool messages correctly

### Non-streaming response tests

Verify that the client:

- converts assistant content to `types.AssistantEvent`
- handles `reasoning_content` separately from answer text
- handles `tool_calls`
- captures usage, including cache hit/miss and reasoning-token details where supported
- handles DeepSeek finish reasons including `stop`, `length`, `content_filter`, `tool_calls`, and `insufficient_system_resource`

### Streaming response tests

Verify that the client:

- parses DeepSeek SSE `data:` chunks
- emits deltas for content
- handles `reasoning_content` deltas separately from answer text
- handles final usage chunks before `[DONE]`
- stops cleanly on `[DONE]`
- emits a useful error event or parse error for malformed stream data

### Error and retry tests

Verify that:

- missing `DEEPSEEK_API_KEY` reports a DeepSeek credential error
- 400 and 401 responses are not retried
- 429 and 5xx responses are retried according to policy
- malformed JSON produces a useful parse error
- malformed SSE produces a useful stream error event

### Routing tests

Update or add provider/routing tests to confirm:

- `defaultProvider: "deepseek"` dispatches through `DeepSeekClient`
- `DEEPSEEK_BASE_URL` is honored
- DeepSeek model aliases and prefixes route to `config.ProviderDeepSeek`
- Anthropic, OpenAI, DashScope, xAI, and local OpenAI-compatible behavior is unchanged

## Acceptance criteria

Implementation is complete when:

- `go/internal/api/deepseek.go` contains a standalone DeepSeek chat-completions client.
- DeepSeek non-streaming and streaming chat completions work through the existing `api.Client`.
- The first-version DeepSeek features are supported:
  - thinking config
  - `reasoning_content`
  - tool calls and tool choice
  - JSON output
  - streamed usage chunks
- Existing provider behavior remains backward compatible.
- Relevant Go tests pass for `go/internal/api`.

## Open implementation notes

The design intentionally leaves exact internal option-field names to the implementation plan. The implementation should inspect current `SendOptions`, `types.AssistantEvent`, and tool-call representations before adding fields. Any new fields should be small, provider-neutral where possible, and covered by tests.
