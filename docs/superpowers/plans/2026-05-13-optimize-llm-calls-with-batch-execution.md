# Optimize LLM Calls with Batch Execution

Date: 2026-05-13

## Goal

Reduce LLM latency, request overhead, repeated prompt tokens, and rate-limit pressure by adding batch execution paths for independent non-streaming LLM calls.

This plan targets the current Go API layer while preserving existing interactive streaming behavior.

## Current Relevant Code Paths

- Unified client:
  - `go/internal/api/client.go`
  - `Client.SendMessage(...)` streams assistant events.
  - `Client.GenerateText(...)` performs non-streaming text generation.
- Shared request/response DTOs:
  - `go/internal/api/request_types.go`
- Provider adapters:
  - Anthropic Messages API via `/v1/messages`
  - OpenAI-compatible APIs via `/chat/completions` or `/responses`
- Existing functionality already includes:
  - request building
  - provider dispatch
  - preflight checks
  - streaming parsers
  - usage parsing
  - provider/model selection errors

## Non-Goals

- Do not batch interactive `SendMessage` streaming conversations initially.
- Do not batch active tool-call loops initially.
- Do not require provider-native batch APIs in the first implementation.
- Do not change the public semantics of existing `GenerateText` or `SendMessage`.

Interactive chat and tool loops are stateful, order-sensitive, cancellation-sensitive, and UI-visible. They should continue using one request per conversation turn until a separate design covers stream multiplexing and tool-call routing.

## Recommended Implementation Strategy

Implement batching in three incremental layers:

1. Local concurrent batch wrapper around `GenerateText`.
2. Synthetic prompt batching for compatible short internal prompts.
3. Provider-native asynchronous batch APIs where available.

Phase 1 should ship first because it is low-risk and immediately useful.

---

# Phase 1: Concurrent Batch Wrapper

## Summary

Add an internal API that accepts many independent non-streaming generation requests and runs them concurrently with bounded parallelism.

This reduces total wall-clock latency for workflows that currently perform sequential calls.

## Proposed Types

```go
type BatchGenerateTextItem struct {
    ID       string
    Messages []types.ConversationMessage
    Options  SendOptions
}

type BatchGenerateTextResult struct {
    ID    string
    Text  string
    Error error
    Usage *Usage
}

type BatchGenerateTextOptions struct {
    MaxConcurrency int
    ProviderNative bool
    FailFast bool
}
```

## Proposed Client Method

```go
func (c *Client) GenerateTextBatch(
    ctx context.Context,
    items []BatchGenerateTextItem,
    opts BatchGenerateTextOptions,
) []BatchGenerateTextResult
```

## Behavior

- Preserve result order to match input order.
- Preserve stable per-item IDs.
- If an item has no ID, generate `item_<index>`.
- Return per-item errors instead of failing the whole batch.
- Respect `ctx` cancellation.
- Use bounded concurrency via semaphore.
- Default `MaxConcurrency` should be conservative, e.g. `3`.
- If `FailFast` is true, cancel remaining work on first error.

## Implementation Location

Add:

```text
go/internal/api/batch.go
go/internal/api/batch_test.go
```

Avoid large changes to `client.go` in the initial pass.

## Pseudocode

```go
func (c *Client) GenerateTextBatch(ctx context.Context, items []BatchGenerateTextItem, opts BatchGenerateTextOptions) []BatchGenerateTextResult {
    if ctx == nil {
        ctx = context.Background()
    }
    if opts.MaxConcurrency <= 0 {
        opts.MaxConcurrency = 3
    }

    results := make([]BatchGenerateTextResult, len(items))
    if len(items) == 0 {
        return results
    }

    runCtx := ctx
    cancel := func() {}
    if opts.FailFast {
        runCtx, cancel = context.WithCancel(ctx)
        defer cancel()
    }

    sem := make(chan struct{}, opts.MaxConcurrency)
    var wg sync.WaitGroup

    for i, item := range items {
        i, item := i, item
        wg.Add(1)
        go func() {
            defer wg.Done()

            id := item.ID
            if id == "" {
                id = fmt.Sprintf("item_%d", i)
            }
            results[i].ID = id

            select {
            case <-runCtx.Done():
                results[i].Error = runCtx.Err()
                return
            case sem <- struct{}{}:
            }
            defer func() { <-sem }()

            text, err := c.GenerateText(runCtx, item.Messages, item.Options)
            results[i].Text = text
            results[i].Error = err
            if err != nil && opts.FailFast {
                cancel()
            }
        }()
    }

    wg.Wait()
    return results
}
```

## Advantages

- Minimal provider-specific code.
- No prompt-shape changes.
- No output parsing risk.
- No quality regression from combining tasks.
- Good immediate speedup for sequential independent calls.

## Tradeoffs

- Does not reduce token usage.
- May increase rate-limit pressure if concurrency is too high.
- Needs conservative defaults and eventual adaptive throttling.

---

# Phase 2: Synthetic Prompt Batching

## Summary

For compatible short internal prompts, combine several tasks into a single LLM request and ask the model to return structured JSON keyed by task ID.

This can reduce repeated system/context tokens and HTTP overhead.

## When to Use

Only use synthetic batching when all items are compatible:

- same provider
- same model
- same system prompt
- same temperature/top-p/reasoning options
- no tools
- non-streaming
- small expected outputs
- independent tasks
- JSON output is acceptable

## Proposed Types

```go
type BatchPromptItem struct {
    ID     string `json:"id"`
    Prompt string `json:"prompt"`
}

type BatchPromptResult struct {
    ID    string `json:"id"`
    Text  string `json:"text"`
    Error string `json:"error,omitempty"`
}
```

## Proposed Method

```go
func (c *Client) GenerateStructuredBatch(
    ctx context.Context,
    systemPrompt string,
    items []BatchPromptItem,
    opts SendOptions,
) ([]BatchPromptResult, error)
```

## Prompt Template

```text
You are completing multiple independent tasks.

Rules:
- Return only valid JSON.
- Return an array with one object per task.
- Preserve each task id exactly.
- Do not omit tasks.
- Do not include markdown fences.
- Each object must have:
  - id: string
  - text: string
  - error: string|null

Tasks:
[
  {"id": "task_1", "prompt": "..."},
  {"id": "task_2", "prompt": "..."}
]
```

## Failure Handling

If parsing fails or any item is missing:

1. Retry once with a repair prompt, or
2. Fall back to Phase 1 concurrent individual calls.

Recommended first implementation: fallback to individual calls.

## Limits

Add safeguards:

- `MaxItemsPerSyntheticBatch`, default `8`.
- `MaxSyntheticInputTokens`, default conservative, e.g. `24000`.
- Disable synthetic batching when tools are present.
- Disable synthetic batching for long-form generation.

## Advantages

- Can reduce input token cost.
- Can reduce repeated system/context prompt tokens.
- One HTTP request for several small tasks.
- Useful for classification, route previews, summaries, labels, titles, and short analyses.

## Tradeoffs

- JSON can be malformed.
- One bad request can affect many items.
- Model quality may degrade if too many tasks are packed.
- Larger request can hit provider context/body limits.

---

# Phase 3: Provider-Native Batch APIs

## Summary

Add provider-native asynchronous batch support behind capability checks.

This is best for large offline jobs, not interactive chat.

## Proposed Interface

```go
type BatchProvider interface {
    CreateBatch(ctx context.Context, requests []MessageRequest) (*BatchJob, error)
    GetBatch(ctx context.Context, batchID string) (*BatchJobStatus, error)
    CancelBatch(ctx context.Context, batchID string) error
}
```

## Capability Metadata

Extend model/provider capabilities with batch support details:

```go
type ModelCapabilities struct {
    // existing fields...
    SupportsBatch bool
    MaxBatchItems int
    BatchMode string // "none", "synthetic", "native"
}
```

## Provider Notes

- OpenAI-compatible:
  - Some OpenAI endpoints support asynchronous batch jobs.
  - Usually requires JSONL upload and polling.
- Anthropic:
  - Message batch APIs are asynchronous.
  - Requires separate request/response mapping.

## Recommended Selection Order

`GenerateTextBatch` can eventually choose:

1. Native provider batch if enabled and suitable.
2. Synthetic single-call batch if compatible.
3. Local concurrent batch fallback.

---

# Configuration

Add runtime config for LLM batching.

## Proposed JSON Shape

```json
{
  "llmBatch": {
    "enabled": true,
    "mode": "concurrent",
    "maxConcurrency": 3,
    "maxItemsPerSyntheticBatch": 8,
    "maxSyntheticInputTokens": 24000,
    "nativeProviderBatch": false,
    "timeoutMs": 120000
  }
}
```

## Modes

- `off`: always use individual calls.
- `concurrent`: run individual calls concurrently.
- `synthetic`: combine compatible tasks into one structured LLM request.
- `native`: use provider-native asynchronous batch where available.
- `auto`: choose based on provider capability, task count, token estimate, and compatibility.

## Initial Default

Use the safest default:

```json
{
  "enabled": true,
  "mode": "concurrent",
  "maxConcurrency": 3
}
```

## Config Files to Touch

Likely:

```text
go/internal/config/types.go
go/internal/config/validate.go
go/internal/config/config_test.go
```

---

# Metrics and Observability

Add lightweight metrics/debug information to evaluate effectiveness.

## Proposed Metrics

```go
type BatchMetrics struct {
    Items int
    Mode string
    Groups int
    HTTPRequests int
    DurationMs int64
    Successes int
    Failures int
    InputTokens uint32
    OutputTokens uint32
}
```

## Example Debug Log

```text
llm batch: mode=synthetic items=6 groups=1 http_requests=1 duration=2400ms successes=6 failures=0
```

## Measurements to Compare

Before and after batching:

- total wall-clock time
- number of HTTP requests
- input tokens
- output tokens
- error rate
- rate-limit frequency
- output quality for synthetic mode

---

# Candidate Call Sites

After implementing Phase 1, search for sequential internal generation patterns:

```bash
rg "GenerateText\\(" /Users/dev/autobytaste/taste-code/go
```

Good candidates are loops that:

- call `GenerateText` repeatedly
- do not depend on previous call outputs
- use short prompts
- do not require streaming
- do not use tools

Possible use cases:

- title/summary generation
- route previews
- planning subtasks
- codebase/context summaries
- agent preflight prompts
- short classification tasks

---

# Testing Plan

## Unit Tests

Add tests in:

```text
go/internal/api/batch_test.go
```

Test cases:

1. Empty batch returns empty results.
2. Results preserve input order.
3. IDs are preserved.
4. Empty IDs are generated deterministically.
5. Per-item errors are captured.
6. One item error does not fail unrelated items when `FailFast=false`.
7. `FailFast=true` cancels remaining work.
8. `MaxConcurrency` is respected.
9. Context cancellation propagates.
10. Nil client returns item errors instead of panicking.

## Synthetic Batch Tests

When Phase 2 is implemented:

1. Builds expected JSON batch prompt.
2. Parses valid JSON array.
3. Detects missing IDs.
4. Detects duplicate IDs.
5. Falls back on malformed JSON.
6. Splits batches over `MaxItemsPerSyntheticBatch`.
7. Rejects incompatible options.
8. Rejects tool-enabled requests.

## Mock HTTP Tests

Use existing API test style to verify:

- concurrent mode makes N HTTP calls for N items
- synthetic mode makes one HTTP call for compatible N items
- provider errors map to per-item errors
- 429/500 behavior is observable
- cancellation stops outstanding calls

## Config Tests

Validate:

- `maxConcurrency >= 1`
- `maxItemsPerSyntheticBatch >= 1`
- `maxSyntheticInputTokens > 0`
- unknown mode is rejected or normalized
- defaults are applied correctly

---

# Rollout Plan

## Step 1

Implement `GenerateTextBatch` with concurrent execution only.

Keep it internal to `go/internal/api`.

## Step 2

Add config for batch settings, defaulting to conservative concurrent mode.

## Step 3

Replace one or two safe sequential internal loops with `GenerateTextBatch`.

Do not modify interactive chat flow.

## Step 4

Add metrics/debug logging.

Measure request count and wall-clock improvements.

## Step 5

Implement synthetic structured batching for one narrow use case.

Gate it behind config.

## Step 6

Evaluate quality and reliability.

Only expand synthetic mode after metrics show stable output quality.

## Step 7

Research and implement provider-native batch APIs if there is a clear large-offline-job use case.

---

# Risks

## Rate Limits

Concurrent calls can increase short-term request rate.

Mitigation:

- conservative default concurrency
- config override
- future adaptive throttling based on 429s

## Synthetic JSON Failures

Model may return invalid JSON.

Mitigation:

- strict prompt
- JSON repair retry
- fallback to individual calls

## Quality Regression

Combining too many tasks can reduce quality.

Mitigation:

- small batch sizes
- short prompts only
- compare outputs before wider rollout

## Context Window Overflow

Synthetic batches can become too large.

Mitigation:

- preflight token estimates
- split batches
- cap max synthetic input tokens

## Shared Failure Domain

One synthetic request failure can affect all tasks in the group.

Mitigation:

- per-item fallback
- keep groups small
- use concurrent mode by default

---

# Recommended First PR Scope

Implement only Phase 1.

Files:

```text
go/internal/api/batch.go
go/internal/api/batch_test.go
```

Optional config files if desired in the same PR:

```text
go/internal/config/types.go
go/internal/config/validate.go
go/internal/config/config_test.go
```

Acceptance criteria:

- `Client.GenerateTextBatch` exists.
- Batch results preserve order and IDs.
- Bounded concurrency is tested.
- Per-item errors are tested.
- Context cancellation is tested.
- Existing `GenerateText` and `SendMessage` behavior remains unchanged.

---

# Final Recommendation

Start with the safe concurrent batch wrapper, then add synthetic batching only for short, structured, internal prompts. Defer provider-native asynchronous batch support until there is a specific large offline workflow that needs it.
