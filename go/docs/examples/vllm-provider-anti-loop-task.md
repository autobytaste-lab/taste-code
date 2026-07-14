# Example Task: Verify vLLM Provider Anti-Loop Protection

## Summary

Verify that the TasteCode `vllm` provider sends anti-loop sampling defaults and interrupts a repeated reasoning/thinking stream instead of waiting forever.

This example is intentionally hermetic: it uses the mock vLLM server in `TestVLLMIntegration_MockThinkingLoopIsInterrupted`, so no GPU, live vLLM process, model download, or network access is required.

## Task Packet

```json
{
  "objective": "Verify that the vLLM provider applies anti-loop request defaults and interrupts repeated reasoning streams promptly.",
  "scope": "module",
  "scope_path": "go/internal/api",
  "repo": "taste-code",
  "branch_policy": "work on the current feature/refactor branch only; do not rewrite unrelated history",
  "acceptance_tests": [
    "cd go && go test ./internal/api -run TestVLLMIntegration_MockThinkingLoopIsInterrupted -count=1 -v",
    "cd go && go test ./internal/api -run 'TestOpenAICompatVLLMAntiLoop|TestOpenAICompatStreamRepeatBreaker|TestProviderAdapterSelection' -count=1 -v"
  ],
  "commit_policy": "commit only after the focused vLLM anti-loop tests pass",
  "reporting_contract": "Report the exact go test commands, whether the mock vLLM request contained anti-loop defaults, and whether the repeated reasoning stream ended before context timeout.",
  "escalation_policy": "Escalate only if the mock stream hangs, the vLLM provider is not selected, or anti-loop defaults are absent from the outgoing request.",
  "responsibility": "qa",
  "privacy": "local",
  "complexity": "low",
  "model_entry_id": "vllm_local",
  "provider": "vllm",
  "model": "mock-qwen3-vllm",
  "base_url": "httptest://mock-vllm/v1",
  "required_capabilities": ["tool_using", "code_execution"],
  "preferred_capabilities": ["go", "testing"],
  "capabilities": ["openai_compatible_chat_completions", "streaming_sse", "reasoning_content"],
  "fallback_chain": ["openai_compatible"]
}
```

## What the Mock Test Proves

`TestVLLMIntegration_MockThinkingLoopIsInterrupted` covers the full high-level client path:

```text
Client.SendMessage
  -> provider config type: vllm
  -> OpenAI-compatible chat/completions request
  -> SSE stream parser
  -> repeat breaker
  -> final message event
```

The mock server asserts the outgoing request includes:

- `stream: true`
- `frequency_penalty` set to the vLLM anti-loop default
- `presence_penalty` set to the vLLM anti-loop default
- `temperature` set to the vLLM anti-loop default
- `top_p` set to the vLLM anti-loop default
- hard stop sequences including:
  - `<|im_end|>`
  - `<|endoftext|>`
  - `</tool_call>`
  - `\nObservation:`
  - `\nFinal answer:`

Then it streams the same `reasoning_content` chunk more than the repeat-breaker limit and deliberately never sends `data: [DONE]`.

The expected client behavior is:

1. Emits reasoning deltas for the first repeated chunks.
2. Detects the repeated reasoning loop.
3. Emits the Vietnamese loop-interruption text.
4. Emits a final message delta/stop path.
5. Closes the event channel promptly, before the test context timeout.

## Run The Hermetic Mock Verification

```bash
cd go
go test ./internal/api -run TestVLLMIntegration_MockThinkingLoopIsInterrupted -count=1 -v
```

Expected result:

```text
--- PASS: TestVLLMIntegration_MockThinkingLoopIsInterrupted
PASS
ok  github.com/autobytaste-lab/tastecode-go/internal/api
```

## Run The Focused Regression Set

```bash
cd go
go test ./internal/api -run 'TestOpenAICompatVLLMAntiLoop|TestOpenAICompatStreamRepeatBreaker|TestProviderAdapterSelection|TestVLLMIntegration_MockThinkingLoopIsInterrupted' -count=1 -v
```

## Optional Live vLLM Smoke Test

Use this only when a real local/remote vLLM server is available:

```bash
cd go
VLLM_TEST_LIVE=1 \
VLLM_TEST_URL=http://localhost:8000/v1 \
VLLM_TEST_MODEL=<your-model-id> \
go test ./internal/api -run 'TestVLLMIntegration_SimpleStream|TestVLLMIntegration_ToolCallPromptFormat|TestVLLMIntegration_JSONMode' -count=1 -v -timeout 300s
```

The mock anti-loop test is the required acceptance test. The live test is an optional smoke test because live model behavior, model templates, GPU availability, and server flags vary by environment.
