# Auto-Compaction Session Continuation Design

## Problem

TasteCode UI conversations can stop after automatic context compaction without showing a clear reason. The observed symptom is that the chat returns to `ready` after a normal-looking assistant message, but the current task has not actually continued. This affects all TasteCode UI conversations, including normal chat, AutoByTaste mode, and long tool-using tasks.

The root behavior to fix is not the UI status transition by itself. The runtime is treating a weak post-compaction assistant response as a completed turn. From the user's perspective, this silently stops the current session.

## Goal

Auto-compaction should be a runtime-internal continuation checkpoint, not a stopping point.

After auto-compaction during a turn, the runtime should continue the same turn until one of these outcomes occurs:

1. the assistant provides a real final answer,
2. the assistant calls tools or otherwise continues substantive work,
3. a clear runtime, provider, or tool error occurs,
4. a bounded continuation limit is reached and reported explicitly.

The UI should not silently show `ready` after weak progress text such as “I'll continue...” when the task has not resumed. If the runtime cannot safely continue, the user should see an explicit reason.

## Recommended Approach

Implement the primary fix in the Go runtime. Keep Flutter as a streaming client that displays runtime state rather than deciding when model continuation is needed.

Rejected alternatives:

- **UI auto-resubmission:** Flutter could detect compaction plus weak output and queue a hidden “continue” prompt. This is brittle because continuation semantics would live in one client and could duplicate visible history.
- **Manual continue after compaction:** The UI could show “Context compacted; click Continue.” This avoids hidden loops but worsens UX and does not satisfy automatic current-session continuation.

## Runtime Architecture

The core change belongs in `go/internal/runtime/conversation.go`, near the existing assistant/tool loop and auto-compaction handling.

Each turn should track whether auto-compaction occurred and whether assistant output after that point was substantive. If compaction occurred and the latest assistant response appears progress-only, the runtime should inject an internal continuation instruction and continue inside the same `RunTurn`.

The implementation should reuse and tighten existing runtime concepts:

- `progressOnlyContinuationPrompt`
- `maxProgressOnlyAutoContinuations`
- the assistant/tool iteration loop
- `summary.AutoCompaction`
- existing stream callbacks for assistant, tool, context, and compaction events

The compacted session remains the durable session state. Any synthetic continuation instruction should be transient or stored in a way that does not appear as a normal user-authored prompt in the UI. Durable history should preserve the real user prompt, real assistant messages, tool calls/results, and the compacted session summary.

## Continuation Criteria

The runtime may auto-continue after compaction only when all conditions are true:

- auto-compaction occurred during the active turn,
- the latest assistant response appears progress-only or non-final,
- no tool call was made after compaction,
- the user did not stop the turn,
- the normal max-iteration limit has not been reached,
- the auto-continuation attempt count is below its limit.

The runtime must not auto-continue after real provider errors, explicit permission denials, clear final answers, or normal tool-complete final answers.

Progress-only detection should be conservative. It should identify outputs that describe intended future work without doing it, such as “I will continue,” “I'll inspect,” or “Next I need to...,” especially when no tool calls follow. It should not classify substantive answers, explicit blockers, or final summaries as progress-only.

## Stream and UI Behavior

Flutter should keep the current `/api/turn` streaming model. It should mark the chat `ready` only after a terminal event from the runtime.

Two small stream/UI expectations improve observability:

1. **Compaction activity is visible.** When the runtime emits a compaction event, the UI can show lightweight activity such as “Context compacted; continuing...” rather than appearing paused. This should not create a full assistant message unless the runtime streams assistant text.
2. **Continuation failure is explicit.** If bounded auto-continuation cannot complete the task, the terminal event should include a clear reason. Flutter should render that reason in the assistant bubble or status area rather than silently returning to `ready`.

The UI should not decide whether to continue the model. That decision remains in the Go runtime so all clients behave consistently.

## Data Flow

1. The user sends a prompt from TasteCode UI.
2. Flutter opens `/api/turn` and streams runtime events.
3. The Go web UI server calls chat-scoped `SubmitChat`.
4. `ConversationRuntime.RunTurn` appends the real user message and enters the assistant/tool loop.
5. Auto-compaction may compact durable session history before or after provider calls.
6. If compaction happened and the next assistant response is weak progress text, the runtime emits or records compaction activity, injects an internal continuation instruction, and continues the same turn.
7. If continuation produces tool calls, those tool events stream normally.
8. If continuation produces a real final answer, the turn ends with `done`.
9. If continuation cannot proceed safely, the turn ends with an explicit diagnostic message or error.

This preserves chat identity, workspace identity, and session identity. It avoids duplicate UI turns and avoids extra visible user prompts.

## Error Handling and Limits

Auto-continuation must be bounded to prevent hidden runaway loops. The existing `maxProgressOnlyAutoContinuations` limit is the preferred starting point.

If the limit is reached, the runtime should produce an explicit message such as:

> Context was compacted, but the model stopped without continuing the task after 2 retry attempts.

Logs and telemetry should include:

- compaction reason,
- continuation attempt count,
- whether continuation succeeded,
- stop reason if continuation failed,
- estimated token counts before and after compaction when available.

Provider, tool, and permission errors should remain explicit errors. Auto-continuation should not hide or retry errors that need user attention.

## Testing Strategy

### Go Runtime Tests

- A conversation that triggers auto-compaction and then receives progress-only assistant text auto-continues within the same turn.
- The synthetic continuation prompt does not appear as a normal visible user-authored message in the persisted session.
- If the continuation response calls a tool, the tool call executes and streams normally.
- If the model keeps returning progress-only text, the runtime stops after the bounded limit and returns an explicit reason.
- Existing compaction and session persistence tests continue to pass.

### Go Web UI Tests

- `/api/turn` does not send successful `done` for the silent-stop case until runtime continuation completes or an explicit diagnostic is produced.
- Compaction and continuation events serialize through existing stream DTOs without breaking existing clients.
- Existing stream reconnect/resume tests continue to pass.

### Flutter Tests

- A compaction event displays continuing activity/status.
- A bounded auto-continuation failure displays an explicit message instead of silently returning to `ready`.
- Existing turn stream retry, resume, and queued-input behavior continue to work.

## Scope

In scope:

- all TasteCode UI conversations,
- Go runtime continuation behavior after auto-compaction,
- stream observability for compaction and bounded continuation failure,
- focused Go and Flutter regression tests.

Out of scope:

- changing provider routing policy,
- changing the user-facing chat history model beyond displaying explicit continuation status/errors,
- adding manual “continue after compaction” controls,
- broad refactoring unrelated to auto-compaction continuation.

## Success Criteria

The fix is successful when a long UI conversation that triggers auto-compaction no longer returns to `ready` after weak progress text unless the task has genuinely completed or an explicit diagnostic is displayed. The current chat/session continues automatically, tool work resumes when needed, and users receive a clear reason if automatic continuation cannot proceed.
