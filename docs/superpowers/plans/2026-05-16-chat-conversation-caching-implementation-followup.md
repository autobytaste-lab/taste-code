# Chat Conversation Caching Implementation Follow-up

Date: 2026-05-16

## Goal

Improve performance when multiple chat sessions are active and conversations are long by keeping full conversation detail only where it is needed, while the Go runtime remains the source of truth for persisted conversation data.

This plan continues the implementation started in the first caching slice. It separates what is already implemented from the remaining phases so follow-up work can proceed without re-discovering scope.

## Current Implemented Slice

The following pieces are already implemented and verified:

- Inactive assistant text can update summaries without retaining every streamed text chunk in Flutter message detail.
- Final `done` / `error` output restores compacted inactive assistant text so completed turns still show the full assistant result.
- Chat performance diagnostics now track inactive stream text received vs retained.
- Chat performance diagnostics now track hydration-buffered events plus replayed/skipped events at the hydration boundary.
- `/api/chat-history` now uses repository summaries first and falls back to full session load only when the summary is incomplete.
- Repository summaries now carry created time plus user/assistant counts for history sorting and sidebar counts.
- Hydrating chats now buffer live events while detail is loading, replace the placeholder with hydrated detail, then replay only events newer than `loadedThroughSeq`.
- `/api/chat-history/{id}` and Flutter runtime models now carry `loadedThroughSeq`. The server currently returns `0` for persisted session hydration because detail responses do not yet include live stream hub events; this intentionally replays all buffered live events instead of skipping events that were not present in the hydrated detail.
- Inactive non-interactive chats now compact reasoning, tool payloads, workforce snapshots, UI error summaries, and compaction notices down to summary-safe metadata instead of retaining large detail objects in Flutter.
- The Go web UI layer now has an in-memory chat summary projection cache keyed by `workspaceRoot + sessionID`, with metadata fingerprints to avoid repeated full-session fallback loads.
- Flutter detail caching now has explicit protected detail IDs for hydrating chats, excludes protected details from the inactive cache budget, and evicts completed inactive details before incomplete inactive details.

Validated commands:

```bash
go test ./internal/webui ./internal/session/persist/jsonl ./internal/session/persist/sqlite
go test ./internal/session/persist/postgres
go test ./internal/webui -run 'TestChatHistory(SummaryCacheAvoidsRepeatedFallbackLoads|DTOFromSummaryUsesPersistedProjection|EndpointUsesInjectedSessionRepository|EndpointSkipsEmptyRepositorySessions|SummaryIncludesLiveCompatibleFields)'
flutter test test/chat_performance_diagnostics_test.dart
flutter test test/runtime_models_test.dart --plain-name loadedThrough
flutter test test/runtime_models_test.dart --plain-name ConversationStore
flutter test test/runtime_models_test.dart --plain-name summaryOnly
flutter test test/runtime_models_test.dart --plain-name ConversationSummary
flutter analyze lib/src/app/taste_code_home_turn_events.dart lib/src/data/runtime_models.dart
flutter analyze lib/src/data/runtime_models.dart lib/src/app/taste_code_home.dart
```

Known unrelated test status:

- Full `flutter test test/runtime_models_test.dart` currently has two failures in existing UI-mode/welcome-question tests unrelated to the caching implementation.

## Phase 1: Complete Diagnostics Coverage

Status: partially done.

Add the remaining counters needed to prove the full caching story:

- summary list request duration
- summary list item count
- full session hydration duration
- full session hydration byte/message count
- background text chunks compacted
- background text final-output restoration count
- detail cache evictions as deltas
- hydration retry/failure count
- prompt cache read/write token counts where providers expose them

Implementation targets:

- `clients/flutter/tastecode_ui/lib/src/data/chat_performance_diagnostics.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- `go/internal/webui/chat_history_store.go`
- `go/internal/api/prompt_cache.go`

Acceptance:

- Diagnostics remain privacy-safe: no prompt text, assistant text, file content, or tool arguments.
- Tests assert counters increment without logging message content.

## Phase 2: Runtime Summary Cache

Status: implemented in conservative form.

Add an in-memory summary projection cache in the Go web UI layer.

Recommended shape:

```go
type chatSummaryCacheKey struct {
    workspaceRoot string
    sessionID     string
}

type cachedChatSummary struct {
    summary   chatHistoryDTO
    updatedAt time.Time
}
```

Rules:

- Cache key is `workspaceRoot + sessionID`.
- Populate from `persist.SessionSummary` when complete, or from full-session fallback when summary metadata is incomplete.
- Use a metadata fingerprint over summary fields, counts, timestamps, active/status, parent/branch to detect stale projections.
- Invalidate on chat turn start/completion and archive/remove operations.
- Prune cache entries for sessions missing from the latest repository list.
- Fall back to repository summary or full load if the cache is missing or stale.
- Do not cache full message bodies in this layer.

Implementation targets:

- `go/internal/webui/chat_history_store.go`
- `go/internal/webui/turn_handlers.go`
- `go/internal/webui/server.go`
- `go/internal/session/persist/*/repository.go` if additional summary metadata is needed

Tests:

- `TestChatHistorySummaryCacheAvoidsRepeatedFallbackLoads`
- `TestChatHistoryDTOFromSummaryUsesPersistedProjection`
- `TestChatHistoryEndpointUsesInjectedSessionRepository`
- `TestChatHistoryEndpointSkipsEmptyRepositorySessions`
- `TestChatHistorySummaryIncludesLiveCompatibleFields`
- Remaining suggested test: explicit turn-completion invalidation against a repository whose summary changes inside `SubmitChat`.

Acceptance:

- `/api/chat-history` remains fast with many long sessions.
- Payload size stays bounded to summary fields.
- Full message bodies are not stored in the summary cache.

## Phase 3: Finish Flutter Summary-only Background Sessions

Status: mostly implemented.

Implemented:

- Ensure all inactive event types avoid retaining large payloads when detail is compacted:
  - reasoning
  - large tool output
  - workforce conversation preview lines
  - UI error summaries
  - compaction notices
- Keep only summary-safe metadata for inactive compacted chats:
  - status
  - preview
  - tool count
  - waiting/running flags
  - last activity time

Current rules:

- Active chats always retain full detail.
- Queued chats, waiting chats, and chats with pending asks keep detail needed for interaction.
- Normal background chats keep text previews and summary-safe tool/status metadata only.
- `RuntimeTool.summaryOnly()` strips tool input, output, and image assets while preserving id/name/error/running state for counts and live status.

Remaining work:

- App-level `_applyInactiveEventToSummary` remains private, but its inactive detail-retention and tool-payload compaction decisions are now extracted into testable runtime-model helpers and covered by focused regression tests.
- Consider diagnostics for non-text compacted payload counts, similar to inactive stream text received/retained.

Implementation targets:

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/test/chat_performance_diagnostics_test.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

Tests:

- `RuntimeTool summaryOnly drops payload fields for compacted chats`
- `ConversationSummary` focused tests for tool counts/running state
- `ConversationStore` focused tests for compact background streams and protected waiting/queued details
- `ChatPerformanceProbe` diagnostics tests for inactive text retention
- `shouldRetainInactiveAssistantDetail` protects active, queued, waiting, and ask/approval chats while allowing normal background chats to compact detail.
- `runtimeToolForInactiveSummary` strips tool input/output/image assets for compacted inactive chats and preserves full tool detail when interaction state is protected.
- Remaining suggested app-level tests:
  - Inactive reasoning does not append unlimited reasoning text when compacted.
  - Inactive tool output updates tool count/status without retaining large output.
  - Waiting/ask events still preserve enough detail after activation.
  - Final output restoration still works after text compaction.

Acceptance:

- 6-10 inactive streaming sessions do not grow Flutter memory linearly with every text/tool chunk.

## Phase 4: Detail Hydration and Reconciliation

Status: implemented in conservative form.

Use runtime-owned detail hydration when a compacted chat becomes active.

Required metadata:

- `loadedThrough` timestamp exists and is parsed by Flutter.
- `loadedThroughSeq` exists in the API DTO and Flutter models.
- `turnEventHub.LastSeq()` exists as a future server hook, but `LoadedThroughSeq` remains `0` for persisted session detail until the detail response includes live stream events up to a specific sequence.
- Event source generation is still deferred until reconnect semantics need it.

Activation flow:

1. User opens compacted chat.
2. Flutter shows summary immediately.
3. Flutter fetches `/api/chat-history/{id}`.
4. Runtime returns full messages plus `loadedThrough` / `loadedThroughSeq`.
5. Flutter replaces compact detail with hydrated detail.
6. Live events older than the hydration marker are ignored.
7. Newer live events are applied once.

Current behavior:

- While a chat ID is in `_hydratingChatIds`, live events are buffered in `_hydrationBufferedEvents`. Positive event sequences are used for de-duplication and hydration-boundary skipping; seq-less events are replayed after hydration so they are not lost when the placeholder is replaced.
- Buffered events still update the sidebar summary/status so the UI does not appear stale during hydration.
- On successful hydration, Flutter removes the hydrating marker, hydrates/caches the detail, then replays buffered events with `seq > loadedThroughSeq`.
- On hydration failure, Flutter keeps the summary/error state visible and replays buffered events against the local failed placeholder when available.
- Hydration replay diagnostics count buffered, replayed, and skipped events without logging message content.

Implementation targets:

- `go/internal/webui/api_types.go`
- `go/internal/webui/chat_history_store.go`
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`

Tests:

- `ProjectChatConversation parses loadedThrough metadata`
- API fetch parsing includes `loadedThroughSeq`
- `TestTurnEventHubLastSeqTracksPublishedEvents`
- `ChatPerformanceProbe records hydration buffer and replay boundaries without content`
- Existing `ConversationStore` cache-pressure tests still cover protected running/queued/waiting inactive details.

Acceptance:

- Switching from summary-only background chat to full detail is correct even while live events continue.
- Because the server currently returns `loadedThroughSeq: 0`, no buffered live event is skipped unless a future detail response can prove it already contains events through that sequence.

## Phase 5: Tighten Adaptive Detail Cache

Status: implemented.

Make cache pressure explicit and test platform defaults.

Defaults:

- Desktop: active chat plus 3 inactive hydrated details.
- Mobile: active chat plus 1 inactive hydrated detail.

Eviction priority:

1. inactive
2. completed
3. largest retained text
4. least recently accessed

Protected details:

- active chat
- running chat
- queued chat
- waiting ask/approval chat
- hydration in progress

Current behavior:

- Desktop uses active chat plus 3 inactive hydrated details.
- Mobile uses active chat plus 1 inactive hydrated detail.
- Explicit `protectedDetailIds` are passed from the active `_hydratingChatIds` set.
- Protected details are not counted against the inactive detail budget.
- Eviction considers only evictable inactive details, then sorts by:
  1. completed before incomplete
  2. largest retained text
  3. least recently accessed

Implementation targets:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`

Tests:

- `desktop and mobile cache policies use expected defaults`
- `evicts inactive completed large details first while preserving summaries`
- `prefers completed inactive details before incomplete details`
- `does not evict running queued or waiting inactive chats`
- `excludes protected hydrating chats from inactive cache budget`
- `enforceCachePressure evicts inactive details only under pressure`

Acceptance:

- Hydrated detail count remains bounded under multi-chat pressure.
- Protected running/queued/waiting/hydrating details may temporarily exceed the inactive budget because evicting them would risk correctness.

## Phase 6: Provider Prompt Cache Discipline

Status: partially implemented.

Improve provider-side latency/cost separately from UI memory caching.

Prompt ordering:

```text
system instructions
tool definitions
stable project context
durable conversation summary
recent message tail
new user input
volatile tool/RAG results last
```

OpenAI work:

- Track cached-token usage fields. Implemented for:
  - OpenAI Responses `usage.input_tokens_details.cached_tokens`
  - OpenAI-compatible chat completions `usage.prompt_tokens_details.cached_tokens`
- OpenAI-compatible SSE usage chunks with `prompt_tokens_details.cached_tokens`
- Runtime `TokenUsage.InputTokens` now receives the non-cached prompt-token portion, while `TokenUsage.CacheReadInput` receives cached prompt tokens. This keeps existing cost/summary totals from double-counting cached tokens.
- Non-streaming OpenAI-compatible chat completions now emit usage via `types.NewUsageEvent`, so runtime usage aggregation can read the same `Usage` pointer shape as streaming providers.
- Direct OpenAI Responses and Chat Completions requests now include `prompt_cache_key` for cache routing. The key is derived from stable request metadata: API mode, routed model, tool definitions, and the stable portion of the system prompt before `__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__`. It does not include the newest user input or raw prompt text.
- Runtime system-prompt enrichment now guarantees `__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__` exists before workspace context, task/RAG context, and host-environment context. This keeps volatile context after the stable cacheable prefix even when callers provide a plain base system prompt.
- Remaining:
  - Consider `prompt_cache_retention` once model/account eligibility and data-retention policy are explicit.

Anthropic work:

- Use `cache_control` around reusable system/tool/project context.
- Consider longer TTL for long user sessions where supported.
- Track cache creation/read tokens.

Implementation targets:

- `go/internal/runtime/prompt_builder.go`
- `go/internal/api/prompt_cache.go`
- provider-specific request builders under `go/internal/api` or runtime provider adapters

Tests:

- Implemented:
  - OpenAI Responses cached-token usage maps to non-cached input plus cache-read tokens without prompt content.
  - OpenAI-compatible non-streaming chat completions map `prompt_tokens_details.cached_tokens`.
  - OpenAI-compatible SSE usage chunks map `prompt_tokens_details.cached_tokens`.
  - OpenAI Responses requests include a non-empty `prompt_cache_key`.
  - The OpenAI Responses `prompt_cache_key` stays stable when only newest user input changes and changes when the stable prompt prefix changes.
  - The OpenAI Responses `prompt_cache_key` stays stable when only the dynamic suffix after `__SYSTEM_PROMPT_DYNAMIC_BOUNDARY__` changes.
  - OpenAI Chat Completions requests include a non-empty `prompt_cache_key`.
  - Volatile tool/RAG content is placed after stable cacheable blocks.
  - End-to-end OpenAI Responses cached-token usage reaches runtime `llm_usage` telemetry as aggregate counts without prompt/message content.
- Remaining: none for the current OpenAI cached-token metrics slice.

Validated commands:

```bash
cd go
go test ./internal/api -run 'Test(ClientSendMessageDisplaysResponsesAPIStreamingTextAndToolCalls|ParseChatCompletionResponseTracksCachedPromptTokens|OpenAISSEMParserTracksCachedPromptTokens|ParseChatCompletionResponse|OpenAISSEMParser)'
go test ./internal/api -run 'Test(BuildOpenAIResponsesRequestUsesCreateResponseShape|BuildOpenAIResponsesPromptCacheKeyIgnoresNewestUserInput|BuildRequestOpenAI|ClientSendMessageDisplaysResponsesAPIStreamingTextAndToolCalls|ParseChatCompletionResponseTracksCachedPromptTokens|OpenAISSEMParserTracksCachedPromptTokens)'
go test ./internal/runtime -run 'Test(EnrichedSystemPromptPlacesVolatileContextAfterDynamicBoundary|EnrichedSystemPromptIncludesTaskContext|EnrichedSystemPromptIncludesHostEnvironmentWithoutWorkspaceContext|RunTurnEnrichesSystemPromptWithWorkspaceContext)'
go test ./internal/runtime -run 'TestRunTurnRecordsOpenAIResponsesCacheUsageTelemetryWithoutPromptContent'
go test ./internal/api
```

Acceptance:

- Repeated long-session calls report provider cache hits or cached-token reads where supported.

## Phase 7: Long-term Conversation Strategy

Status: partially implemented.

Do not send unlimited transcript to providers.

Implemented:

- Provider-facing context projection now has a second reducer after large message/tool-output compaction.
- When projected messages still exceed the provider window threshold, the runtime sends a bounded synthetic summary for older messages plus a recent tail.
- The persisted local session remains unchanged by this provider-only projection.
- Recent tool-use/tool-result pairs are kept together at the tail boundary, and orphaned leading tool results are dropped when shrinking the tail further.
- `ProviderContextEstimatedTokens()` now reflects this same provider projection, so UI/token telemetry estimates the payload the provider actually receives.

Reducer strategy:

- Always keep system prompt. Existing behavior keeps base system instructions in request options; provider projection may add a synthetic summary system message for older transcript content.
- Keep unresolved tool/ask pairs. Partially implemented for recent tool-use/tool-result pairs; explicit ask/approval pair preservation still needs a targeted pass.
- Keep durable summary of older turns. Partially implemented as provider-only synthetic summary; persisted durable summary remains the existing session compaction path.
- Keep recent tail by token budget. Implemented for provider projection.
- Compact large tool outputs independently. Already implemented by provider-context block compaction.
- Preserve valid tool-call/tool-result pairing. Implemented for recent tail boundaries and tail shrinking.

Implementation targets:

- `go/internal/session/compaction.go`
- `go/internal/runtime/prompt_builder.go`
- `go/internal/runtime/context_budget.go`
- `go/internal/runtime/conversation.go`

Tests:

- Implemented:
  - Long history is summarized plus tailed under budget.
  - Latest user input remains verbatim in the recent tail.
  - Provider projection does not mutate persisted session messages.
  - Recent tool call/result pairs are not split.
  - Large tool outputs are still compacted without mutating the original session messages.
  - End-to-end runtime send path uses the projected summary-tail payload when a configured provider window is exceeded.
- Remaining:
  - Explicit unresolved WebUI ask/approval state preservation, if/when that state is represented in persisted runtime transcripts. Current `ask` prompts are WebUI stream events/Flutter elements, and permission approvals are runtime decisions rather than `ConversationMessage` blocks.

Validated commands:

```bash
cd go
go test ./internal/runtime -run 'Test(ProjectMessagesForProviderContextReducesLongHistoryUnderBudget|ProjectMessagesForProviderContextKeepsRecentToolPairTogether|MessagesForProviderContextCompactsWithoutMutatingSessionMessages|MessagesForProviderContextReturnsOriginalWhenWithinBudget)'
go test ./internal/runtime -run 'Test(SendStreamMessageUsesProjectedSummaryTailPayload|ProjectMessagesForProviderContextReducesLongHistoryUnderBudget|ProjectMessagesForProviderContextKeepsRecentToolPairTogether)'
go test ./internal/runtime
```

Acceptance:

- Long-running sessions stay under provider context budgets without losing task continuity.

## Suggested Next Task Order

1. Add the remaining app-level Phase 3/4 regression harness when private home-state extensions are easier to instantiate.
2. Define whether WebUI ask/approval state should be persisted into runtime transcripts; if yes, add reducer preservation for that explicit shape.
3. Decide whether to enable OpenAI `prompt_cache_retention`; this needs explicit model/account eligibility and data-retention policy.
4. Later, set nonzero `LoadedThroughSeq` only when hydrated detail includes live stream events through that sequence.

## Definition of Done

The full plan is complete only when all of these are true:

- 6-10 background sessions can stream without Flutter retaining every text/tool chunk.
- Active typing and scrolling remain responsive during background activity.
- `/api/chat-history` does not load full sessions for normal summary listing.
- Opening a compacted chat hydrates full detail without duplicate text/tools.
- Hydrated detail count stays bounded by platform defaults.
- Provider cache metrics show cache reads/hits where supported.
- Long conversations are summarized and tailed under provider context budgets.
