# Compact "Worked For" Turn Summary Design

## Goal

Make completed coding turns calmer and easier to scan by replacing completed tool/thinking activity with a compact duration-first disclosure row. The assistant's final answer stays visible. The detailed thinking/tool transcript remains available on click.

## Context

The Flutter chat UI already has the main pieces needed for this behavior:

- `_MessageView` decides how assistant messages render.
- `ChatMessage.displayElements` stores chronological text, reasoning, tool, and ask elements.
- `_MessageView` already computes when old activity should be cleared for final output through `clearOldActivityForFinalOutput` and `shouldShowFinalChangeSummary`.
- `_TurnActivitySummary` and `_TurnActivityChips` already provide compact turn-summary UI with expandable details.
- Tool rows already support per-tool expansion.

This design should extend those existing boundaries instead of creating a parallel transcript system.

## Approved UX Behavior

During a running turn, the UI keeps current live behavior: assistant deltas, thinking/reasoning, asks, and tool calls can appear as progress feedback.

After a turn completes, if it qualifies for the existing final change-summary behavior:

- The assistant's final answer remains visible as normal message content.
- The noisy work transcript is compacted. This includes prior assistant deltas before tool calls, thinking/reasoning blocks, and tool-call rows.
- The compact row reads only `Worked for {duration}`, for example `Worked for 1m 24s`.
- Clicking the row expands the completed work transcript.
- The expanded view shows thinking/reasoning and tool calls in chronological order.
- Expansion state is local and temporary. It may reset when Flutter rebuilds, the chat is reselected, or the app reloads.
- Plain text-only assistant responses do not get this row.
- Completed turns that do not currently show the final change summary should not gain new summary UI in this pass.

## Chosen Approach

Use the existing final turn-summary path and make its collapsed header duration-first.

`_MessageView` remains the policy layer. It decides when a completed turn should compact old activity and show a final summary. When compaction applies, it preserves the original chronological activity elements as expandable transcript data, renders the final assistant answer normally, and renders the compact work row as the disclosure control.

`_TurnActivitySummary` and `_TurnActivityChips` remain the display layer. They render the compact disclosure row and expanded details. The collapsed label becomes duration-only. Expanded details prioritize chronological work transcript order over grouped tool/file summaries.

This approach is preferred because it uses existing rendering boundaries, limits scope, and matches the current rule that only qualifying completed tool/change turns show final summary UI.

## Component Responsibilities

### `_MessageView`

- Continue rendering live turns through the existing `displayElements` path.
- Continue computing final assistant output after the last tool.
- Continue deciding when final summary UI replaces old inline activity.
- When replacement applies, pass a chronological work transcript into the summary component.
- Keep copy and speak actions based on the final assistant answer, not on the compact work transcript.

### `_TurnActivitySummary` / `_TurnActivityChips`

- Render a collapsed row labeled `Worked for {duration}`.
- Show a clear disclosure affordance when expandable details exist.
- On click, reveal chronological reasoning, tool, and ask elements.
- Keep existing tool-row behavior inside the expanded transcript, including per-tool detail expansion and artifact links.
- Keep undo/redo controls reachable without crowding the duration label.

### Existing tool rows and artifact widgets

- Continue rendering tool summaries and detailed input/output expansion.
- Continue handling file/artifact links in expanded details.
- Avoid changing tool parsing, tool storage, or artifact-opening behavior unless strictly necessary for this UX.

## Data Flow

1. A running assistant turn streams text, reasoning, asks, and tools into `ChatMessage.displayElements`.
2. The running UI displays those elements as it does today.
3. When the turn completes, `ChatMessage.markTurnDone()` sets completion time, ends reasoning, and finishes running tools.
4. `_MessageView` computes elapsed duration using existing `message.elapsed(now)` behavior.
5. If the message qualifies for final summary compaction, `_MessageView`:
   - identifies final assistant output after the last tool;
   - preserves chronological work elements for the expandable transcript;
   - renders the final answer normally;
   - renders the compact `Worked for {duration}` disclosure row;
   - suppresses noisy old inline activity while collapsed.
6. If the user expands the row, the summary displays the preserved chronological work transcript.

## Display Rules

### Collapsed state

- Label format is duration-only: `Worked for 12s`, `Worked for 1m 24s`, or similar.
- The collapsed row does not show tool count, file-change stats, or assistant preview text.
- The row should look clickable when details exist through a subtle chevron, hover effect, ink response, or existing disclosure affordance.
- If no renderable transcript details exist, the row should not present as expandable.

### Expanded state

- Expanded details render in chronological order from the preserved work transcript.
- Reasoning/thinking blocks and tool rows both appear.
- Asks may appear if present in the same element stream and relevant.
- Tool rows keep their existing per-tool detail expansion.
- Expanded state does not need persistence.

### Non-qualifying turns

- Plain completed assistant answers do not show `Worked for ...`.
- Completed turns that do not currently qualify for final change-summary UI do not show the new compact row.

## Error Handling and Edge Cases

- Clamp negative elapsed durations to zero and render a valid label such as `Worked for 0s`.
- If elapsed duration is otherwise unavailable, use the existing elapsed calculation fallback rather than hiding the row.
- If a qualifying turn has no renderable transcript details, avoid showing a misleading expandable affordance.
- If undo/redo controls are present, keep them reachable while preserving the duration label as the primary content.
- Copy and speak actions continue using final assistant answer text.
- Existing artifact and file-link interactions continue to work in expanded details.
- Existing streaming-performance optimizations remain unchanged for running turns.

## Testing Plan

Add or update focused Flutter tests around conversation message rendering:

- A completed qualifying tool/change turn shows the final assistant answer and a `Worked for ...` row.
- The collapsed completed turn does not show old noisy tool/thinking activity.
- Tapping the compact row reveals chronological reasoning and tool rows.
- A plain text-only completed assistant response does not show `Worked for ...`.
- Copy text remains the final assistant answer, not the work transcript.
- Undo/redo controls remain reachable when available.

## Out of Scope

- Persisting expansion state across rebuilds, chat reselection, or app reload.
- Showing `Worked for ...` on every assistant response.
- Redesigning all tool rows or tool parser behavior.
- Adding a separate global transcript panel.
- Changing backend message/event schemas unless existing UI data is insufficient.
