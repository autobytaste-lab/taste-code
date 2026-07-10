# vLLM goai Compatible Provider Design

Date: 2026-07-10

## Summary

Add `vllm-goai` as an opt-in provider type for TasteCode's Go API layer. This mode uses `github.com/zendev-sh/goai` for vLLM API communication while preserving the existing vLLM OpenAI-compatible implementation as the default path and fallback.

The feature is intentionally additive. Existing `vllm`, `vmlx`, `openai-compatible`, OpenAI, xAI, DashScope, DeepSeek, and Z.ai behavior must remain unchanged unless the user explicitly selects `type: "vllm-goai"` or an accepted alias.

## Goals

- Let users select a goai-backed vLLM provider with provider type `vllm-goai`.
- Preserve full behavioral parity with the current vLLM path where possible.
- Fall back to the current vLLM OpenAI-compatible adapter with a warning when goai cannot safely preserve a request's behavior.
- Keep goai-specific types isolated behind a focused `/go/internal/api` adapter boundary.
- Add tests that prove routing isolation, conversion correctness, fallback behavior, and live vLLM parity.

## Non-goals

- Do not replace the existing `OpenAiCompatClient` for other providers.
- Do not make goai the default vLLM path.
- Do not change Flutter conversation rendering or display-mode semantics.
- Do not silently retry through another path after a goai stream has already emitted chunks.

## Configuration

Users select this mode with a provider endpoint whose type is `vllm-goai`:

```json
{
  "defaultProvider": "local-goai",
  "providers": {
    "local-goai": {
      "type": "vllm-goai",
      "baseURL": "http://127.0.0.1:8000/v1",
      "model": "nvidia/Qwen3.6-35B-A3B-NVFP4"
    }
  }
}
```

Accepted aliases should include:

- `vllm-goai`
- `vllm_goai`
- `goai-vllm`

The broad config provider remains `openai` internally because vLLM is still an OpenAI-compatible local provider class. The selected backend is tracked separately as the goai-backed vLLM adapter.

Base URL resolution should follow existing local-provider precedence:

1. Named provider `baseURL`.
2. Feature-level `baseURL` when applicable.
3. `VLLM_BASE_URL` when no explicit config base URL exists.
4. Default `http://127.0.0.1:8000/v1`.

Authentication remains optional for local vLLM. If `VLLM_API_KEY` is empty, the goai adapter omits authorization.

## Architecture

Add a new optional backend path in `/go/internal/api`:

- Existing `vllm` and local OpenAI-compatible requests continue to use `OpenAiCompatClient`.
- Existing `vmlx` requests continue to use the current vMLX path.
- New `vllm-goai` requests dispatch to a goai-backed adapter.

`Client` should carry a private backend marker such as `goaiVLLMAPI bool` or an internal enum. This marker is resolved in `NewClient` from the selected named provider type or default provider string.

The goai-backed adapter should live in a focused file such as `goai_vllm.go`. It is the only normal API-layer file that imports `github.com/zendev-sh/goai` packages. It converts between TasteCode request/stream types and goai provider types.

## Components and Boundaries

### Provider detection helpers

Add `valueLooksVLLMGoAI(value string) bool` near existing local-provider detection helpers. It normalizes case, whitespace, underscores, and hyphens, then recognizes the accepted aliases.

### Client routing state

Add private routing state to `Client` so chat dispatch can identify the goai vLLM backend without changing public provider identity. `Provider()` should continue to return `config.ProviderOpenAI` for this mode.

### goai vLLM adapter

The adapter builds a goai vLLM language model, conceptually:

```go
vllm.Chat(
    model,
    vllm.WithBaseURL(baseURL),
    vllm.WithHTTPClient(httpClient),
    vllm.WithAPIKey(apiKey), // only when non-empty
)
```

It maps TasteCode conversation messages, tools, request options, and model settings into `provider.GenerateParams`.

### Stream conversion layer

The adapter converts goai chunks into the same internal stream events used by the current API path:

- `ChunkText` becomes assistant text deltas.
- `ChunkReasoning` becomes reasoning deltas.
- `ChunkToolCall`, `ChunkToolCallDelta`, and tool-call start chunks become TasteCode tool-call events.
- `ChunkFinish` becomes finish metadata, including usage when present.
- `ChunkError` becomes existing TasteCode API error handling.

No Flutter changes should be required. The UI should see the same conversation event semantics it already sees for vLLM.

### Fallback preflight

Before making a goai network request, the adapter checks whether the request can preserve current vLLM behavior. Unsupported or unverified request shapes are routed through the existing vLLM path instead.

Fallback must happen before side effects. Once streaming has started, fallback is not attempted.

## Data Flow

For a compatible request:

1. Runtime config selects a provider endpoint whose type is `vllm-goai`.
2. `NewClient` resolves provider `openai`, base URL, optional vLLM API key, model, and `goaiVLLMAPI` routing state.
3. Chat dispatch checks `goaiVLLMAPI`.
4. The adapter runs preflight compatibility checks.
5. The adapter converts the TasteCode request to goai `GenerateParams`.
6. The adapter calls `DoStream` on a goai vLLM language model.
7. The adapter converts each goai stream chunk into TasteCode stream events.
8. Existing downstream runtime and UI code consume those events unchanged.

For an incompatible request:

1. Steps 1 through 4 are the same.
2. Preflight returns an unsupported-feature reason.
3. TasteCode logs a warning.
4. The request is sent through the existing vLLM `OpenAiCompatClient` path.

## Request Mapping Requirements

The goai adapter should support the request features used by the existing vLLM path:

- system, user, assistant, and tool history
- max output tokens
- temperature
- top-p
- stop sequences
- JSON mode and JSON schema response formats where applicable
- tool definitions and tool choice
- reasoning/thinking support
- vLLM provider options such as `enable_thinking` and `chat_template_kwargs`
- usage metadata when emitted by the provider

Provider-specific options that do not have first-class goai fields should be passed through `GenerateParams.ProviderOptions` when goai and the vLLM provider support that path.

## Error Handling

`vllm-goai` uses preflight fallback with warning.

Example warning:

```text
vllm-goai fallback: unsupported request feature "raw_qwen_xml_tool_parser"; using existing vLLM OpenAI-compatible adapter
```

Error categories:

- Configuration errors fail clearly during setup or before dispatch.
- Missing API key is allowed for local vLLM and results in no auth header.
- Unsupported request shapes log a warning and fall back before the network request.
- goai provider/API errors are converted to existing TasteCode API errors, preserving status and message where possible.
- Stream chunk conversion errors fail the in-flight request if streaming has already started.
- Fallback path errors surface normally as current vLLM errors.

## Testing Strategy

### Unit tests

Add tests for provider detection and routing:

- `vllm-goai`, `vllm_goai`, and `goai-vllm` are recognized.
- `type: "vllm-goai"` enables the goai backend.
- Existing `type: "vllm"` still uses the current vLLM path.
- Existing `type: "vmlx"` still uses the current vMLX path.
- Provider base URL wins over environment base URL.
- `VLLM_BASE_URL` works when config has no explicit base URL.
- Empty `VLLM_API_KEY` omits auth.

Add preflight fallback tests:

- Unsupported features log a warning and route to the existing vLLM path.
- Supported features use the goai adapter.

### Adapter tests

Use fake or stub goai language models where possible. Validate conversion for:

- text chunks
- reasoning chunks
- tool-call chunks and deltas
- finish reasons
- token usage
- JSON/schema response format
- stop sequences
- provider options including `enable_thinking` and `chat_template_kwargs`

### Integration tests

Extend the live vLLM suite with an opt-in goai mode, for example:

```bash
VLLM_TEST_API=goai go test -run TestVLLMIntegration_ ./internal/api -timeout 300s
```

Parity checks should cover:

- streaming text
- reasoning/thinking display
- prompt-based or structured tool loops
- system message ordering
- stop sequences
- JSON mode
- truncation/context behavior where applicable
- error handling
- usage metadata when available

Existing vLLM and vMLX tests should remain intact and continue passing.

## Acceptance Criteria

- Users can configure a provider with `type: "vllm-goai"`.
- Existing providers are unaffected unless `vllm-goai` is selected.
- Compatible vLLM chat requests use goai for API communication.
- Unsupported goai requests fall back to the current vLLM adapter with a warning before any goai network request.
- Streaming text, reasoning, tool calls, finish state, and usage are converted to existing TasteCode stream semantics.
- Unit and integration tests cover routing, conversion, fallback, and parity.
