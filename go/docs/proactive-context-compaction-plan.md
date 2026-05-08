# Proactive Context Compaction Plan

## Goal

TasteCode should not wait until the context window is near a fixed threshold before compacting. Before each turn, the runtime should estimate the next task's expected context needs, preserve task-relevant history, compact or summarize unrelated history early, and keep recoverable backups outside the provider prompt.

The target behavior is:

- Proactively compact when the next task is likely to need a large working set.
- Avoid compacting old context that is still relevant to the next task.
- Preserve enough free context for tool output, follow-up tool calls, and model output.
- Keep a disk-backed backup/checkpoint before aggressive compaction so lost detail can be recovered.
- Keep the existing threshold compaction as a final safety net.

## Current Implementation Research

Current compaction paths:

- `internal/runtime/conversation.go`
  - `RunTurn` pushes user input, checks oversized first input, runs `maybeRelevanceCompaction`, then threshold pre-flight compaction.
  - `maybePreflightCompaction` compacts only when estimated prompt tokens exceed `autoCompactionThreshold`.
  - `maybePostTurnCompaction` compacts after cumulative input tokens exceed threshold.
  - `maybeRelevanceCompaction` compacts before the threshold when old compactable history is lexically unrelated to the new task and dominates token share.
  - Graph-aware protection already exists through `promptTaskContextProvider.GetTaskContext`.
- `internal/session/compaction.go`
  - `CompactSession` preserves a recent tail, avoids splitting tool-use/tool-result boundaries, writes a synthetic continuation system message, and records compaction metadata.
  - Summary generation is heuristic and local, not LLM-based.
- `internal/runtime/context_budget.go`
  - Tool result compaction bounds provider-facing tool output, but does not plan future context use before the turn.
- `internal/compact/threshold.go`
  - Dynamic thresholds exist, including codebase-aware thresholds, but runtime turn compaction still mostly uses `autoCompactionThreshold`.
- `internal/prompt/explorer_provider.go`
  - `GetTaskContext` can provide knowledge graph related context for task-aware relevance.
- `docs/runtime-package.md`
  - Documents current relevance pre-flight and fixed threshold safety compaction.

Important existing tests:

- `TestMaybeRelevanceCompactionCompactsUnrelatedOldContext`
- `TestMaybeRelevanceCompactionKeepsRelatedOldContext`
- `TestMaybeRelevanceCompactionUsesGraphTaskContext`
- `TestMaybePreflightCompactionCompactsBeforeRequest`
- `TestMaybePostTurnCompactionRecordsSingleAutoEvent`
- `internal/session/compaction_test.go`
- `internal/compact/threshold_test.go`

## Gaps

1. The relevance compactor is binary and local to old/recent lexical overlap. It does not estimate whether the next task will need more free context.
2. The runtime does not reserve prompt budget for expected tool output, multi-step tool loops, or model output before sending the provider request.
3. The runtime does not classify the next task into small/medium/large/research/debug/review/automation to drive compaction policy.
4. Aggressive compaction has no sidecar backup/checkpoint beyond normal session persistence.
5. Compaction summaries are generic. They do not produce task capsules keyed by objective, files, decisions, tool evidence, and pending work.
6. The fixed threshold remains the dominant safety mechanism for many same-task long-running sessions.
7. The TUI/status path does not explain why proactive compaction happened or what was backed up.

## Proposed Algorithm

Add a proactive budget planner that runs before provider request construction.

```text
new user turn
  |
  v
build task signal
  - user input
  - latest user/assistant messages
  - GSD/autonomous/team/debug markers
  - mentioned files/symbols
  - knowledge graph related context
  |
  v
estimate next-turn budget
  - current prompt tokens
  - model context window
  - max output tokens
  - expected tool loop count
  - expected tool result tokens
  - task complexity reserve
  |
  v
decide action
  - no_op
  - backup_only
  - relevance_compact
  - reserve_compact
  - task_shift_compact
  - emergency_threshold_compact
  |
  v
write optional backup checkpoint
  |
  v
compact selected ranges into task-aware capsule
  |
  v
send provider request with reserved headroom
```

### Task Signal

Create `internal/runtime/context_planner.go` with:

```go
type ContextTaskSignal struct {
    Query string
    TaskKind string
    Complexity string
    Mentions []string
    Files []string
    Symbols []string
    ToolLikely bool
    GraphTerms map[string]struct{}
}
```

Task kind inference:

| Signal | TaskKind |
| --- | --- |
| `/gsd`, `autonomous`, `team_create`, roadmap phase | `automation` |
| `debug`, `root cause`, stack trace, error | `debug` |
| `review`, `diff`, `qa`, `verify`, test output | `review` |
| `research`, `compare`, `architecture`, `plan` | `research` |
| file edits, `implement`, `fix`, `build` | `implement` |
| `summary`, `handoff`, `compact` | `summary` |

Use existing model routing responsibility names where possible: research, plan, architecture, implement, qa, review, debug, summary, docs.

### Budget Forecast

Create:

```go
type ContextBudgetForecast struct {
    ModelContextWindow int
    CurrentInputTokens int
    MaxOutputTokens int
    ReservedOutputTokens int
    ReservedToolTokens int
    ReservedSafetyTokens int
    RequiredFreeTokens int
    AvailableFreeTokens int
    Pressure float64
}
```

Reserve policy:

| TaskKind | Tool Reserve | Output Reserve | Safety |
| --- | ---:| ---:| ---:|
| summary/docs | 4k | 6k | 5% |
| implement | 24k | 12k | 10% |
| debug | 32k | 12k | 12% |
| review/qa | 36k | 12k | 12% |
| research/architecture | 40k | 16k | 15% |
| automation/GSD | 48k | 16k | 15% |

Formula:

```text
required_free = output_reserve + tool_reserve + safety_reserve
available_free = model_context_window - current_input_tokens
pressure = required_free / max(available_free, 1)
```

Trigger proactive compaction when:

- `pressure >= 1.0`: not enough free context for the likely next task.
- `pressure >= 0.65` and compactable old history is weakly relevant.
- `TaskKind=automation|debug|review|research` and old compactable history consumes more than 35% of the prompt.
- explicit task-shift language is present and old history is weakly relevant.

Keep the fixed threshold compaction as `emergency_threshold_compact`.

### Relevance Scoring

Replace the current binary relevance decision with range scoring:

```go
type ContextRangeScore struct {
    Start int
    End int
    Tokens int
    LexicalScore float64
    GraphScore float64
    FileMentionScore float64
    RecencyScore float64
    ToolEvidenceScore float64
    Preserve bool
}
```

Score message ranges by:

- Lexical overlap with task terms.
- Graph overlap from `GetTaskContext`.
- Mentioned files/symbols.
- Recent user decisions and assistant conclusions.
- Tool evidence: file reads, test results, diffs, errors.
- Recency.

Default compaction target:

- Preserve current compacted summary prefix.
- Preserve all pinned/system messages.
- Preserve recent tail.
- Preserve ranges with high task score.
- Compact low-score, high-token ranges first until free budget is restored.

### Context Backup

Add sidecar checkpointing before aggressive or reserve-driven compaction:

```text
.tastecode/context-backups/
  session-<id>/
    2026-05-03T...Z-<reason>.json
```

Backup fields:

```json
{
  "session_id": "...",
  "created_at": "...",
  "reason": "reserve_compact",
  "task_kind": "debug",
  "current_tokens": 143000,
  "required_free_tokens": 60000,
  "message_count": 88,
  "messages": [...]
}
```

Retention:

- Keep last 5 backups per session by default.
- Never put backup body into the provider prompt.
- Add a slash command later: `/context backups` and `/context restore <backup-id>` if needed.

### Task-Aware Capsules

Improve `session.CompactSession` with an optional plan:

```go
type CompactionPlan struct {
    Reason string
    TaskSignal ContextTaskSignal
    PreserveRanges []MessageRange
    CompactRanges []MessageRange
    BackupBefore bool
    TargetTokens int
}
```

Summary should produce a capsule with stable sections:

```text
Context capsule:
- Reason:
- Active task:
- Decisions preserved:
- Files and symbols:
- Tool evidence:
- Errors and failed commands:
- Pending work:
- Irrelevant compacted history:
- How to recover full backup:
```

This is better than a generic timeline for proactive compaction because the assistant can resume useful work without rereading unrelated history.

## Implementation Phases

### Phase 1: Planner Data Structures and Pure Tests

Files:

- `internal/runtime/context_planner.go`
- `internal/runtime/context_planner_test.go`

Build:

- Task kind classifier.
- Budget forecast calculation.
- Decision enum: `no_op`, `backup_only`, `relevance_compact`, `reserve_compact`, `task_shift_compact`, `emergency_threshold_compact`.
- Range scoring functions using current lexical helpers.

Tests:

- Debug/review/automation tasks reserve more context than summary tasks.
- Low free budget triggers `reserve_compact` before fixed threshold.
- Related graph/file ranges are preserved.
- Unrelated old ranges are selected for compaction.

### Phase 2: Backup Checkpoints

Files:

- `internal/session/context_backup.go`
- `internal/session/context_backup_test.go`

Build:

- Disk checkpoint writer.
- Retention cleanup.
- Metadata-only listing.
- Safe path handling under `.tastecode/context-backups`.

Tests:

- Backup is written before reserve compaction.
- Retention keeps latest N.
- Backup contains full message transcript and reason metadata.

### Phase 3: Planned Compaction Execution

Files:

- `internal/session/compaction.go`
- `internal/runtime/conversation.go`

Build:

- `CompactSessionWithPlan`.
- Preserve selected high-score ranges and compact only selected low-score ranges.
- Generate task-aware capsule summary.
- Keep existing `CompactSession` for threshold fallback and compatibility.

Tests:

- Tool-use/tool-result pairs are never split.
- Recent tail and high-score file ranges survive.
- Capsule includes active task, files, decisions, pending work, and backup pointer.

### Phase 4: Runtime Integration

Files:

- `internal/runtime/conversation.go`
- `internal/runtime/prompt_builder.go`
- `internal/prompt/explorer_provider.go`

Build:

- Replace `maybeRelevanceCompaction(userInput)` with `maybeProactiveCompaction(ctx, userInput)`.
- Use model context window from provider routing when available.
- Use `maxTokens` and expected tool reserve to forecast pressure.
- Keep existing threshold compaction after planner as safety.
- Log structured events:
  - `turn.context_forecast`
  - `turn.proactive_compacted`
  - `turn.context_backup_written`
  - `turn.context_compaction_skipped_relevant`

Tests:

- Proactive compaction runs below fixed threshold when next task needs reserve.
- No compaction when old context is related and enough reserve exists.
- Threshold compaction still runs when forecast misses.
- Unlimited fixed threshold does not disable provider-window proactive compaction; the planner still protects the model's real context limit.

### Phase 5: TUI and Commands

Files:

- `internal/commands/slash_commands.go`
- `internal/tui/*`
- `cmd/tastecode/main.go`

Build:

- `/context` or extend `/compact`:
  - `/compact status`
  - `/compact backups`
  - `/compact restore <id>` if restore is safe enough.
- Footer/status event when proactive compaction occurs:
  - reason
  - removed message count
  - backup ID
  - estimated tokens saved

Tests:

- TUI/command rendering is compact and non-noisy.
- Backup listing omits full transcript content.

### Phase 6: GSD and Automation Policy

Files:

- `internal/runtime/autonomous.go`
- `internal/runtime/automation.go`
- `plugins/gsd/tools/gsd.py`
- `plugins/gsd/assets/workflows/*.md`

Build:

- Mark GSD/autonomous/debug/review turns with task kind hints.
- Before GSD phase execution, require reserve compaction if pressure is high.
- Keep planning artifacts and current phase files protected by file mention scoring.

Tests:

- GSD debug keeps `.planning/debug/*` and current error evidence.
- GSD execute keeps current phase plan and changed files.
- GSD improve can compact older unrelated roadmap/discovery history.

## Acceptance Criteria

- A large debug/review/automation task can trigger compaction before the fixed threshold.
- The compactor does not compact old context when graph/file relevance says it is still needed.
- Aggressive proactive compaction writes a disk backup before mutating the active session.
- The active prompt keeps enough free context for expected tool output and model output.
- The assistant can recover from a compacted session using the task-aware capsule.
- Existing threshold behavior and single-model workflows continue to pass.
- Full tests pass:

```text
go test ./internal/runtime ./internal/session ./internal/compact ./internal/commands ./...
```

## Recommended Build Order

1. Build the pure planner and tests first.
2. Add disk backups second so aggressive compaction is reversible.
3. Add planned compaction execution.
4. Wire runtime pre-flight.
5. Add TUI/command visibility.
6. Tune GSD/autonomous hints.

## Current Implementation Status

Implemented:

- `internal/runtime/context_planner.go`
  - Task signal inference for summary, implement, debug, review, research, architecture, automation, and general turns.
  - Budget forecasting from model context window, current input tokens, max output tokens, task complexity, tool reserve, output reserve, and safety reserve.
  - Proactive decisions for no-op, backup-only, relevance compaction, reserve compaction, task-shift compaction, and emergency threshold compaction.
  - Range scoring by lexical overlap, graph terms, file/symbol mentions, recency, and tool/error evidence.
  - Provider-window based compaction even when the fixed app threshold is set to unlimited.
- `internal/session/compaction.go`
  - `CompactSessionWithPlan` preserves high-score ranges and the recent tail while compacting low-score ranges.
  - Task-aware capsules include reason, task kind, active task, and backup checkpoint.
- `internal/session/context_backup.go`
  - Sidecar JSON backups under `.tastecode/context-backups/session-<id>/` with retention cleanup.
  - Metadata-only backup listing and safe transcript restore.
- `internal/runtime/conversation.go`
  - Runtime pre-flight now runs the proactive planner before the older relevance fallback and before hard threshold compaction.
  - All automatic compaction paths record turn-summary metadata with reason, task kind, backup path, token deltas, required free tokens, available free tokens, and pressure.
- `internal/commands/slash_commands.go`
  - `/compact status`, `/compact backups`, and `/compact restore <id>`.
- `internal/tui/bubble_repl.go`
  - Proactive compaction notices are displayed in the conversation and footer/status area.
- `internal/types/event.go`
  - `AutoCompactionEvent` now carries proactive compaction metadata.
- Tests:
  - Planner classification and reserve policy.
  - Reserve compaction before threshold pressure.
  - No compaction for related history with enough budget.
  - Task-shift compaction.
  - Backup writing and snapshot metadata.
  - Metadata-only backup listing and restore.
  - Planned compaction preserves selected file/graph/tool ranges and does not split tool-use/tool-result pairs.
  - Graph task context preservation.
  - Runtime turn summary metadata.
  - TUI compaction notice rendering.

Remaining:

- No known implementation gaps in the plan. Future tuning can adjust scoring thresholds from real GSD/autonomous traces.

This order keeps provider-facing behavior stable until the planner and backup path are tested.
