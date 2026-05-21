# Completed Tool Turn Clean Summary Display Design

Date: 2026-05-21

## Context

TasteCode's Flutter conversation UI renders assistant messages through `_MessageView` in `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`. Assistant content is represented as ordered `ConversationElement` entries: text, reasoning, tool activity, and asks. `_buildConversationElementWidgets` in `conversation_markdown.dart` renders those mixed elements. `_TurnActivitySummary` in `conversation_activity.dart` renders compact turn activity summaries for tool turns.

Current tests and implementation preserve full assistant text for completed tool turns while also showing a compact activity summary. The requested behavior is cleaner: after a tool turn completes, the chat should show only the compact turn summary, with no visible assistant-message detail or tool-call detail.

This spec supersedes the earlier copy-behavior assumption in `2026-05-16-completed-tool-turn-summary-only-design.md`: for this change, copy text remains transcript-oriented unless a separate future design changes copy behavior.

## Goals

- For completed assistant turns with tool activity, show only the compact turn activity summary in the visible chat body.
- Hide completed-turn assistant text details, tool-call rows, tool input JSON, raw tool output, and expandable tool detail panels from the chat UI.
- Keep running/streaming tool turns unchanged.
- Keep assistant turns without tools unchanged.
- Preserve existing copy-text behavior: `formatChatMessageCopyText(message)` can continue to include hidden assistant text while excluding raw tool output.
- Keep raw data in `ChatMessage` unchanged so persistence, copy helpers, debugging, and future features still have access to the transcript.

## Non-goals

- Do not remove assistant text, tool input, or tool output from stored message data.
- Do not add a user setting for this display mode in this iteration.
- Do not provide an expand, click, or menu path in the main chat UI to reveal hidden completed-turn details.
- Do not change running-turn rendering, ask prompt rendering, user messages, or plain assistant messages.
- Do not redesign the visual style of `_TurnActivitySummary` beyond disabling hidden details for this path.

## User-visible behavior

For a completed assistant turn that includes one or more tools, the visible message body becomes the compact turn activity summary. The assistant's detailed prose and individual tool-call rows are not rendered for that completed turn. Tapping the summary does not reveal tool rows or raw results.

For running turns, the UI remains live and mixed: assistant text, running tool activity, stop controls, and progress indicators keep working as they do now. The summary-only replacement applies only once the turn is complete.

For assistant messages without tools, the normal assistant text remains visible and no turn summary is introduced.

The compact summary may continue to show safe high-level activity that already belongs in summaries: changed files, line deltas, image/video previews, artifact links, and undo/reapply controls. It must not expose full assistant details or raw tool payloads.

## Architecture

The change belongs at the assistant message rendering boundary in `_MessageView`, because that code already determines message role, turn completion, display elements, tool activity, and turn summary availability.

Add a completed tool-turn summary-only render branch before the normal call to `_buildConversationElementWidgets`. The branch should apply when:

1. the message is an assistant message,
2. `message.turnDone` is true,
3. the message has tool activity in display elements or stored tools,
4. a `TurnActivitySummaryDisplay` can be built with visible activity.

When the branch applies, `_MessageView` renders only `_TurnActivitySummary` inside the normal assistant message chrome. It passes configuration that prevents expanded details from being available. The normal mixed element renderer is skipped for that message, which prevents assistant text and tool rows from leaking through secondary rendering paths.

Lower-level widgets should remain mostly unchanged. `_buildConversationElementWidgets` continues handling live/running turns, plain assistant text, reasoning blocks, asks, and normal mixed rendering for cases not covered by the summary-only branch. `_TurnActivitySummary` continues owning the compact summary UI.

## Data flow

1. `_MessageView` computes `displayElements`, `hasToolActivity`, `toolLoopCount`, and `turnSummary` as it does today.
2. If a completed assistant message has tool activity, `_MessageView` builds a `TurnActivitySummaryDisplay` from completed tools, `turnSummary`, and `workspacePath`.
3. If the display has activity, `_MessageView` renders only `_TurnActivitySummary` for that message body.
4. The summary-only path disables expanded details, so tapping the summary does not reveal `tool-row` widgets or raw tool output.
5. `_MessageView` does not call `_buildConversationElementWidgets` for that message, so assistant text blocks and tool buffers cannot render.
6. `formatChatMessageCopyText(message)` remains the copy source unless a future design changes copy behavior. Hidden assistant text may remain copyable; raw tool output remains excluded as today.

## Error handling and fallbacks

The feature should fail safe toward preserving information. If the summary display cannot be built, or if it would have no visible activity, the UI falls back to the current detailed rendering rather than hiding the entire assistant turn.

A completed assistant turn with tools but no usable summary should therefore still show existing content. A completed file-change-only turn can continue to render the existing file/change summary. Running turns and plain assistant responses remain unchanged.

## Testing plan

Update `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart` to reflect the new desired behavior.

Rendering coverage:

- A completed assistant tool turn renders `turn-activity-summary`.
- Completed assistant text such as `FULL ASSISTANT MESSAGE...` and final assistant text are not visible.
- `tool-row` is not visible before or after tapping the summary.
- Raw tool output is not visible.
- Running assistant tool turns still show live assistant text and a running summary.
- Plain assistant messages without tools still show normal assistant text and no turn summary.

Copy coverage:

- `formatChatMessageCopyText(message)` still includes assistant conversation text for completed tool turns.
- Raw tool output remains excluded from copy text.

Regression coverage should preserve existing tests for browser preview artifacts, image/video summary previews, undo/reapply controls, and light neutral display rules where applicable.

## Acceptance criteria

- Completed assistant turns with tool activity display as compact summary-only chat entries.
- The visible chat UI exposes no assistant-message details, tool-call rows, tool input JSON, raw tool output, or expanded tool details for those completed turns.
- Running tool turns preserve current live mixed rendering.
- Assistant turns without tools preserve current text rendering.
- Copy text remains transcript-oriented and continues excluding raw tool output.
- If a summary cannot be built, the UI falls back to current detailed rendering rather than rendering an empty turn.
