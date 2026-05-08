# QA

## Commands run

- `go test ./internal/runtime -run 'TestMessagesForProviderContext|TestRunTurnPreservesFirstTextDelta' -count=1`
  - Result: `ok github.com/autobytaste-lab/tastecode-go/internal/runtime 0.558s` (tool wrapper reported timeout after output, but Go test completed OK).
- `go test ./internal/runtime -run 'TestMessagesForProviderContext' -count=1`
  - Result: `ok github.com/autobytaste-lab/tastecode-go/internal/runtime 0.484s` (tool wrapper reported timeout after output, but Go test completed OK).
- `go test ./internal/api -run 'TestClientEstimateTokensIncludesToolResultOutput|TestDefaultBaseURL' -count=1`
  - Result: `ok github.com/autobytaste-lab/tastecode-go/internal/api 0.441s` (tool wrapper reported timeout after output, but Go test completed OK).
- `go test ./internal/runtime ./internal/api -count=1`
  - Result: `ok github.com/autobytaste-lab/tastecode-go/internal/runtime 5.204s`; `ok github.com/autobytaste-lab/tastecode-go/internal/api 0.402s` (tool wrapper reported timeout after output, but Go test completed OK).

## Verification evidence

- Added provider-context projection tests verifying:
  - oversized user text is compacted with markers, head, and tail in provider copy
  - oversized tool result output is compacted with markers and tool name in provider copy
  - original message slice remains unchanged
  - small messages return unchanged
- Added API token-estimation test verifying tool-result output contributes to estimated token count.

## Bugs found/fixed

- Found that `api.Client.EstimateTokens` only used `TextContent()`, which ignores `tool_result.Output`. This undercounted tool-heavy sessions and weakened context-window management. Fixed by estimating all block content fields.

## Status

Satisfied for targeted scope. No blocked checks. Full repository test suite was not run because this session changed focused runtime/API context behavior and the workspace already had broad unrelated modifications.
