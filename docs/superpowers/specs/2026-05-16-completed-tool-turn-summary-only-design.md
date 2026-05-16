# Completed Tool Turn Summary-Only Conversation Display Design

Date: 2026-05-16

## Context

TasteCode's Flutter conversation UI currently renders assistant turns by walking the ordered `ConversationElement` list and showing text, reasoning, tool activity, and ask prompts in sequence. Tool activity is summarized by `_TurnActivitySummary`, but completed assistant turns can still display a full assistant message and tool-call/result details in the normal conversation body.

The desired behavior is clearer completed turn display: when an assistant turn includes tool calls, the conversation should show a compact turn summary instead of full assistant prose and tool-call result content.

Relevant existing files and boundaries:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - `ChatMessage` stores raw assistant text, ordered `elements`, tools, asks, `turnDone`, and optional `turnSummary`.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
  - `_MessageView` decides how each chat message renders.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - `_buildConversationElementWidgets` renders mixed conversation elements.
- `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - `_TurnActivitySummary` renders compact tool-turn activity summaries.

## Goals

- For every completed assistant turn with tool activity, render a compact turn summary as the normal conversation body.
- Hide the full assistant message and raw tool-call result/detail content from normal conversation UI for those completed tool turns.
- Keep running/streaming tool turns unchanged until they complete.
- Make `Copy response` copy the compact visible summary text for summary-only tool turns.
- Avoid changing runtime event ingestion or raw message storage.

## Non-goals

- Do not remove raw assistant/tool data from `ChatMessage`.
- Do not create a provider-specific behavior; this applies to all completed assistant turns with tools.
- Do not add an expand/click path that reveals the full assistant message or raw tool result in normal UI.
- Do not redesign non-tool assistant messages, user messages, ask prompts, artifacts, or changed-file summaries beyond what is needed for this behavior.

## User-visible behavior

For completed assistant turns that include one or more tool calls, the conversation body shows a compact turn summary instead of the full assistant message and tool-call result content.

The summary is the only normal conversation UI representation for that completed tool turn. It uses the existing turn activity summary style: status icon, concise collapsed label, changed-file/artifact hints when available, and a short assistant/result summary if one is available from existing summary/copy logic.

The full assistant message and raw tool result are not exposed through normal expand/click behavior. Expanded summary content, if retained for changed files/artifacts, must not reveal hidden full assistant text or raw tool-result payloads.

Streaming turns are unchanged while running. Users can still see live tool activity/progress. The summary-only replacement applies once the assistant turn is complete.

For summary-only tool turns, the `Copy response` button copies the visible compact summary text, not the hidden full assistant text or raw tool result.

## Architecture

Keep the change in the Flutter conversation rendering layer.

`ChatMessage` remains the source of raw message state. `_MessageView` adds an explicit branch for completed assistant tool turns before invoking the normal mixed element renderer.

Recommended helper boundaries:

- `shouldRenderCompletedToolTurnSummaryOnly(message, displayElements)`
  - Returns true when the message is an assistant turn, `turnDone` is true, and `displayElements` contains tool activity.
- `buildCompletedToolTurnSummaryDisplay(message, workspacePath)`
  - Builds a `TurnActivitySummaryDisplay` using existing tools and `turnSummary` logic.
  - Falls back to `buildTurnToolSummary(...)` when `message.turnSummary` is absent but tool data exists.
- `completedToolTurnSummaryCopyText(message, display)`
  - Produces the text copied by `Copy response` for summary-only tool turns.
  - Includes only visible compact summary content.

These helpers should live near existing conversation render/copy helpers. Runtime event ingestion and `ChatMessage.displayElements` should not be changed unless implementation reveals a narrower existing helper is the natural home.

## Data flow

1. `_MessageView` computes `displayElements`, `hasToolActivity`, `toolLoopCount`, and `turnSummary` as it does today.
2. For assistant messages where `message.turnDone == true` and `hasToolActivity == true`, `_MessageView` takes the summary-only render path.
3. The summary-only path builds a `TurnActivitySummaryDisplay` from existing tools plus `turnSummary`.
4. `_MessageView` renders only `_TurnActivitySummary` for the message body, plus existing message chrome such as status line/timestamp/copy button.
5. Normal `_AssistantTextBlock` rendering is skipped for that message.
6. Raw tool-result/detail rows are not rendered in normal UI for that message.

## Copy behavior

The regular `Copy response` button must align with what users see.

For summary-only completed tool turns, copy text should include:

- The visible collapsed summary label.
- Any short assistant/result preview visibly rendered in the summary.

It should not include:

- Hidden `message.text` when that text is not visible.
- Raw tool result payloads.
- Full expanded tool details that are not part of the visible compact summary.

For assistant turns without tools, existing copy behavior remains unchanged.

## Edge cases

- If `message.turnSummary` is missing for a completed tool turn, use existing fallback summary construction from the tool list.
- If summary display construction produces no activity despite tool data, render a concise fallback such as `Completed tool activity` instead of an empty message body.
- Running turns keep the current live mixed renderer and do not collapse until completion.
- Assistant turns without tool activity keep normal assistant text rendering.
- Active ask prompts should not be hidden; summary-only behavior applies only to completed turns.
- Existing artifact and changed-file summary affordances should continue to work when they are part of the compact summary.

## Testing plan

Add or update Flutter widget/helper tests for the conversation UI.

Rendering coverage:

- Completed assistant turn with tool activity renders `turn-activity-summary`.
- Completed assistant tool turn does not render the full assistant text block in the normal conversation body.
- Raw tool result/detail text is not visible in the normal conversation body for completed summary-only tool turns.
- Running assistant tool turn still shows live activity/progress and does not prematurely collapse into final summary-only behavior.
- Assistant message with no tools still renders normal assistant text.

Copy coverage:

- For a summary-only completed tool turn, `Copy response` uses the visible compact summary text rather than `message.text`.
- Existing copy behavior for non-tool assistant messages remains unchanged.

## Acceptance criteria

- All completed assistant turns with tools show a compact summary-only body.
- Normal expand/click behavior does not reveal full assistant text or raw tool results for summary-only tool turns.
- `Copy response` matches the visible compact summary for summary-only tool turns.
- Non-tool assistant messages, user messages, running tool turns, artifacts, and changed-file summaries do not regress.
