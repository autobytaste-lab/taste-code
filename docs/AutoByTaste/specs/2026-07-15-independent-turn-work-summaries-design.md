# Independent Turn Work Summaries Design

## Goal

Ensure every user prompt in a chat conversation owns an independent compact work summary. When a session contains multiple user prompts, completing or starting a later turn must not replace, hide, or erase compact work summaries from earlier completed turns.

The visible result should be a transcript and Worked tab that can represent multiple compact work units in one conversation:

- user prompt 1
- assistant response 1 with its final answer and its own `Worked for ...` summary
- user prompt 2
- assistant response 2 with its final answer and its own `Worked for ...` summary

## Context

The existing compact-worked behavior already defines how a completed assistant turn can hide noisy reasoning/tool activity behind a `Worked for {duration}` disclosure row. That design is message-local in the transcript, but the current Worked tab behavior appears to use a latest-work model, such as returning the active assistant workforce or the newest historical workforce for the whole chat.

That single-latest model is not enough for multi-prompt conversations. If a user sends prompt A, gets a compact summary, and then sends prompt B, the UI must keep prompt A's compact work available while prompt B runs or completes.

## Chosen Approach

Use each assistant message as the ownership boundary for one turn's work summary.

A completed assistant message that qualifies for compact-work rendering keeps its own compact row and expandable transcript. Later user prompts and assistant messages do not mutate that earlier message's compact state. The chat-level Worked tab should use a multi-turn derivation that walks loaded assistant messages and returns all loaded work-bearing turns, rather than asking only for the newest workforce in the chat.

This approach is preferred because it matches the existing transcript data model, avoids a backend schema change, and fixes the bug at the boundary where it appears: frontend turn selection and rendering.

## Alternatives Considered

### Snapshot old turns into chat-level state

When a new prompt starts, the UI could copy the previous active workforce or work summary into a `completedTurnSummaries` list on `ChatConversation`.

This is straightforward for the right panel but creates more mutable state. It also risks losing summaries after reload unless the snapshots are reconstructed from messages anyway.

### Persist explicit backend turn-summary records

The runtime could emit stable turn IDs and persisted summary payloads for each user prompt and assistant turn.

This would be a strong long-term model, but it is larger than this bug fix. It would touch runtime/API schemas and persistence when the loaded message stream already contains enough information for the current UI fix.

## Component Responsibilities

### Chat messages and conversation data

- Treat each assistant message as one possible turn-summary owner.
- Preserve completed assistant message activity needed for compact display and expansion.
- Do not clear or overwrite earlier completed assistant message summaries when a later user prompt starts.
- Keep existing completion timing behavior, including `markTurnDone()` and elapsed-duration display.

### Transcript turn summary UI

- Continue rendering compact `Worked for ...` rows through the existing message rendering path.
- Render one row per qualifying completed assistant message.
- Keep each row's expansion state local to that row.
- Keep the assistant final answer visible next to its own compact work row.
- Do not create compact rows for plain text-only assistant replies with no work activity.

### Worked tab and workforce selection

- Stop using a single latest-workforce lookup as the only source for the Worked tab.
- Add or use a multi-turn helper, conceptually `turnWorkSummariesForChat(chat)`, that walks loaded assistant messages and returns all loaded work-bearing turns.
- Include the active/current turn if it has live work activity.
- Include completed historical turns that have compact-summary data.
- Preserve the existing single-workforce helper only for call sites that truly need one latest workforce.

## Data Flow

1. The user sends prompt A.
2. Assistant message A streams text, reasoning, tools, asks, and any workforce data.
3. Assistant message A completes and finalizes timing and tool state.
4. If assistant message A qualifies, it renders its own compact `Worked for ...` summary and expandable work transcript.
5. The user sends prompt B in the same conversation.
6. Assistant message B becomes the active turn and may stream live work.
7. Assistant message A's compact summary remains attached to message A and visible when its part of the transcript is loaded.
8. The Worked tab builds from all loaded work-bearing turns: completed turn A plus active or completed turn B.
9. Reloading a chat reconstructs the visible work summaries from loaded messages rather than relying on transient active-workforce state.

For paged or windowed chat history, this is best-effort based on loaded messages. If an older assistant message is outside the loaded window, the UI does not need to invent its summary. If the message is loaded and contains work-summary data, it should appear.

## Display Rules

### Transcript

- Each qualifying completed assistant message displays its own `Worked for ...` row.
- Multiple completed work turns in one chat can produce multiple `Worked for ...` rows.
- A later turn must not remove an earlier turn's compact row.
- Plain text assistant messages do not gain compact rows unless they have qualifying work activity under existing rules.

### Worked tab

- The tab can represent multiple work turns for the selected chat.
- The active turn should remain easy to find while running.
- Completed turn summaries should remain available as compact historical entries.
- Ordering should follow existing right-panel conventions where possible. If no convention is established, show active/current work first and completed historical turns newest-first.
- Repeated tool names, team IDs, or similar labels across turns must not be deduplicated across turns. Turn ownership comes from the assistant message boundary.

## Error Handling and Edge Cases

- Interrupted or failed turns with work activity may still own compact summaries when enough data exists to render them.
- Negative or missing elapsed durations should use the existing safe elapsed-duration fallback.
- Empty or non-renderable work data should not produce a misleading expandable row.
- Loaded history should not depend on stale global active-workforce state.
- Existing streaming-performance optimizations should remain unchanged for active turns.
- Copy and speak actions should continue using the assistant final answer, not the compact work transcript.

## Testing Plan

Add focused Flutter model and widget coverage:

1. A chat with two completed assistant tool/work turns exposes two independent turn work summaries.
2. Starting a second user prompt does not remove or overwrite the first assistant message's compact summary.
3. The Worked tab input model receives all loaded work-bearing turns, not only the newest one.
4. A plain text-only assistant response between two work turns does not create an extra compact work item.
5. Loaded chat history with multiple assistant work turns reconstructs multiple summaries from the loaded messages.
6. If practical, add a transcript widget test that renders two `Worked for ...` rows in the same conversation.

## Out of Scope

- Backend schema changes for explicit persisted turn summary records.
- Persisting compact-row expansion state across app reloads.
- Inventing summaries for unloaded history pages.
- Redesigning the visual style of tool rows, workforce rows, or artifact links.
- Changing tool parsing, tool storage, or copy/speak semantics except where required to preserve per-turn ownership.
