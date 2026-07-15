# Design: Hide Old Activity Behind Completed Worked-For Summary

Date: 2026-07-15

## Problem

Completed assistant turns can now show a compact `Worked for …` summary, but old run content can still appear above that summary. The confusing layout is:

```text
old assistant activity
old tool call
Worked for 1m 24s
final assistant answer
```

The worked-for duration is correct, but the old assistant activity and tool call should not remain visible above it. In collapsed mode, the old run should be hidden behind the worked-for disclosure.

## Goals

- For qualifying completed assistant turns, show the compact worked-for summary before the final answer.
- Hide old assistant activity text and old tool-call UI while the worked-for disclosure is collapsed.
- Reveal old reasoning, old assistant activity, and tool calls only when the worked-for row is expanded.
- Keep the final assistant answer visible as the primary chat content.
- Preserve existing behavior for running turns and non-qualifying completed turns.
- Keep copy text final-answer-only.

## Non-goals

- Do not redesign tool rows, reasoning blocks, or the visual styling of the worked-for row.
- Do not change live/running turn rendering.
- Do not change the runtime protocol or persisted transcript schema.
- Do not hide the final assistant answer.

## Chosen approach

Use the existing message transcript data, but make completed worked-for mode own the old activity cluster in the UI. `_MessageView` should partition a qualifying completed assistant turn into:

1. **Work transcript**: old reasoning, old assistant activity text, tool calls, and tool-derived details that happened before the final answer.
2. **Final answer**: the assistant response that should remain visible in the chat.

The collapsed renderer should show:

```text
Worked for 1m 24s
final assistant answer
```

The expanded renderer should show:

```text
Worked for 1m 24s
  reasoning / thinking detail
  old assistant activity text
  tool call rows
final assistant answer
```

This keeps `ChatMessage` as the transcript source, `_MessageView` as the place that decides whether worked-for partitioning applies, and `_TurnActivitySummary` as the owner of the compact row plus expanded work transcript.

## Rendering rules

### Collapsed qualifying completed turn

- Render the `Worked for …` row first.
- Render the final assistant answer below it.
- Do not render old assistant activity above the summary.
- Do not render old tool-call chips or rows above the summary.
- Do not render raw tool output.
- Keep undo/reapply controls reachable from the summary row when available.
- Do not show file-change counts or tool labels in the compact label for worked-for mode.

### Expanded qualifying completed turn

- Keep the `Worked for …` row at the top.
- Reveal the work transcript under the summary in chronological order.
- Keep the final assistant answer outside and below the disclosure.
- Avoid duplicating the same tool label as both a collapsed chip and an expanded row.
- Preserve final-answer-only copy text.

### Non-qualifying completed turns

Use the existing inline summary behavior when a turn does not have a separable final answer or does not qualify for worked-for mode.

### Running turns

Keep existing live mixed rendering. Running turns should not collapse into worked-for mode before completion.

## Edge cases

- **Completed old activity plus final answer:** collapsed view is `Worked for …` followed by final answer; old activity is hidden until expansion.
- **Completed old activity without final answer:** keep existing summary/tool rendering because there is no final answer to separate from the work transcript.
- **Streaming continuation after a tool:** preserve existing behavior while running; compact only after the turn is complete and the final answer is identifiable.
- **Repeated text blocks:** do not hide legitimate final answer text solely because similar text appeared earlier in the transcript.
- **Loaded history / compact conversation:** render loaded completed turns the same way as live-completed turns.

## Testing

Update focused Flutter widget tests for `completed_tool_turn_summary_display_test.dart` or adjacent coverage to prove:

1. Collapsed worked-for turns do not show old assistant activity above the summary.
2. Collapsed worked-for turns do not show old tool-call chips or rows above the summary.
3. Collapsed ordering is `Worked for …` before the final assistant answer.
4. Tapping `Worked for …` reveals old reasoning/tool activity in chronological order.
5. Copy text contains only the final assistant answer.
6. Running and non-qualifying turns keep existing behavior.

## Success criteria

The chat no longer renders this collapsed layout:

```text
old assistant activity
old tool call
Worked for 1m 24s
final answer
```

It renders this instead:

```text
Worked for 1m 24s
final answer
```

Old activity remains available only after expanding the worked-for row.
