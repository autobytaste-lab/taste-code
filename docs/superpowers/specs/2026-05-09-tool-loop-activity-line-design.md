# TasteCode UI Tool Loop Activity Line Design

Date: 2026-05-09

## Goal

Update the TasteCode Flutter conversation UI so a contiguous loop of tool calls renders as one compact activity line instead of adding a new visible row for each tool. The intended flow is:

```text
assistant message → one-line tools activity → assistant message → one-line tools activity
```

Within a single tool loop, each new tool call updates the same visible line. The collapsed line should keep the existing compact tool-call style, while expanded details preserve access to the individual tools.

## Current Context

The relevant UI is in `clients/flutter/tastecode_ui/lib/src/components/conversation.dart` and display helpers are in `clients/flutter/tastecode_ui/lib/src/domain/presentation_helpers.dart`.

`_buildConversationElementWidgets` already walks ordered conversation elements and buffers contiguous `RuntimeTool` elements in `toolBuffer`. It flushes that buffer when text or ask elements appear. That existing buffering behavior provides the correct boundary for a tool loop.

There is already compact turn-activity work in progress, including `TurnActivitySummaryDisplay`, `TurnActivityToolDisplay`, `TurnActivityStatus`, and related helper tests. This design narrows the behavior to one visible line per contiguous tool loop rather than one row per tool.

## Scope

In scope:

- Render one collapsed activity row for each contiguous group of tool elements.
- Use assistant text or ask elements as boundaries between tool loops.
- Make the collapsed label reflect the latest tool in the loop.
- Preserve loop-level status, file-change metadata, expansion, artifact actions, and stop-running-tool behavior.
- Add helper and widget regressions for loop-level rendering.

Out of scope:

- Backend/runtime protocol changes.
- Changing how tools are streamed or persisted.
- Redesigning the whole conversation model.
- Removing expanded detail access to previous tools in the same loop.

## Chosen Approach

Use the existing `toolBuffer` flush boundary in `_buildConversationElementWidgets` as the definition of a tool loop. When the buffer flushes, render exactly one compact activity-line widget for that buffer.

This is preferred over a broader segment-model refactor because it matches the current architecture, minimizes risk, and directly satisfies the UI behavior: a contiguous sequence of tool calls appears as one updating row.

## Rendering Behavior

A tool loop is the contiguous set of `RuntimeTool` elements between two non-tool conversation elements. The visual order becomes:

```text
assistant text block
single tool-loop activity line
assistant text block
single tool-loop activity line
```

Collapsed display rules:

- A contiguous tool loop renders as one row.
- The visible action label comes from the latest tool in that loop.
- If a new tool arrives in the same loop during streaming, the existing line updates instead of adding a new row.
- If assistant text arrives, the current loop is complete. Later tools start a new one-line activity row.
- The line keeps the compact tool style: status indicator, friendly action label, muted metadata, and expansion affordance.

Example progression for one loop:

```text
read conversation.dart · running
search TurnActivitySummary · 2 tools · running
edited presentation_helpers.dart · 3 tools · 1 file changed · +5 -1 · success
```

## Components and Data Flow

### `presentation_helpers.dart`

Display helpers should continue to derive UI data from runtime models. The key helper shape is:

```text
List<RuntimeTool> contiguous loop + optional TurnToolSummary → TurnActivitySummaryDisplay
```

`TurnActivitySummaryDisplay` should represent the current tool loop. Its collapsed label should prioritize the latest tool label, then append useful loop metadata such as tool count, changed-file count, diff totals, and status.

Status precedence should be:

1. `running` if any tool in the loop is still running.
2. `failed` if none are running and any tool failed or timed out.
3. `success` if at least one tool completed successfully.
4. `none` only when there are no completed/running/error tool signals.

### `conversation.dart`

`_buildConversationElementWidgets` should keep collecting contiguous tools in `toolBuffer`. Its `flushTools()` function should render one compact expandable activity-line widget for the whole buffer instead of a section that displays multiple visible rows.

The existing `suppressToolBlocks` behavior should remain intact. When suppression is active, flushing clears the buffer without rendering tool activity.

The activity-line widget may reuse the existing `TurnActivitySummary` widget or introduce a narrowly scoped wrapper such as `_ToolLoopActivityLine` if that makes boundaries clearer. In either case, the public behavior is one collapsed visible line per flushed tool buffer.

## Expanded Details

Collapsed mode is one line per loop, but expanded mode should preserve debuggability:

- Show individual tools from the loop when expanded.
- Preserve friendly details already derived from tool inputs/outputs.
- Preserve changed-file rows and review/open artifact actions.
- Preserve browser-target and artifact-opening callbacks.
- Preserve stop-running-turn behavior for running tools.

This keeps history compact without hiding information from users who need to inspect the loop.

## Changed Files and Summaries

If a tool loop includes file-changing tools or receives a `TurnToolSummary`, the collapsed label may include file metadata:

```text
edited main.dart · 3 tools · 1 file changed · +5 -1 · success
```

Changed-file details should remain available in expanded content. If file metadata is unavailable, the line should still render with tool count and status.

## Error Handling

Failures and timeouts must not be hidden by the latest-tool label. The latest label describes the visible action, but loop status reflects the whole loop.

Examples:

- Any running tool: `search foo · 2 tools · running`
- Completed loop with one failed tool: `run flutter test · 3 tools · failed`
- Completed successful loop: `edited main.dart · 3 tools · success`

If a tool has malformed or missing input/output payloads, existing fallback labels and metadata should be used. The activity row should still render rather than throwing or disappearing.

## Testing Plan

Helper tests should cover:

- Multiple tools in one loop produce one `TurnActivitySummaryDisplay`.
- The collapsed label uses the latest tool label.
- Running status takes precedence over failed/success.
- Failed status takes precedence over success after running is complete.
- File-change counts and diff totals are preserved.
- Malformed tool payloads fall back to safe labels.

Widget tests should cover:

- One contiguous tool loop renders as one visible activity row.
- Text between tools creates two separate activity rows.
- Multiple tools in one loop do not add additional visible rows.
- Expanded details can still expose individual tool information.
- Narrow layout does not overflow when the latest-tool label is long.

## Acceptance Criteria

- Conversation history follows `assistant message → one tool activity line → assistant message → one tool activity line` for contiguous tool loops.
- Adding a new tool to the same live loop updates the existing line instead of adding another visible row.
- Completed conversation history remains compact: one collapsed row per contiguous tool loop.
- Expanded details retain access to all tools in that loop.
- Existing artifact/review/browser/open actions continue to work.
- Tests cover helper behavior and widget rendering regressions.
