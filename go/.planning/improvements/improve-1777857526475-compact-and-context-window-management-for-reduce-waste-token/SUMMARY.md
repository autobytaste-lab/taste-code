# Summary

Implemented a small context-window/token-waste improvement: provider requests now use a bounded, request-local projection of conversation messages.

## Chosen idea

Request-local provider context projection with bounded historical text/tool-result compaction.

## Changes made

- `internal/runtime/context_budget.go`
  - Added `messagesForProviderContext` and `compactMessageForProviderContext`.
  - Added oversized text-block compaction for provider context with head/tail excerpts and explicit markers.
  - Reused tool-result compaction for historical/provider-bound tool result blocks.
- `internal/runtime/conversation.go`
  - `sendStreamMessage` now sends projected provider-context messages instead of raw session messages when compaction is needed.
  - Logs `turn.provider_context_compacted` when provider projection reduces context.
- `internal/runtime/conversation_test.go`
  - Added tests for projection compaction and non-mutation.
- `internal/api/client.go`
  - Fixed token estimation to include text, tool input, and tool result output blocks.
- `internal/api/client_test.go`
  - Added test proving tool-result output contributes to estimated tokens.

## Verification

Focused and affected package tests passed:

- `go test ./internal/runtime -run 'TestMessagesForProviderContext|TestRunTurnPreservesFirstTextDelta' -count=1`
- `go test ./internal/runtime -run 'TestMessagesForProviderContext' -count=1`
- `go test ./internal/api -run 'TestClientEstimateTokensIncludesToolResultOutput|TestDefaultBaseURL' -count=1`
- `go test ./internal/runtime ./internal/api -count=1`

## Follow-up

Potential next phase: model-aware context budgets and visible TUI token-savings telemetry. Not required for this session because the implemented change is already bounded and verified.
