# Loaded Chat Tool Payload Display Design

## Purpose

Fix loaded Worked-tab chat history so completed assistant turns do not display raw tool-call payload text above the turn summary. The expected display is the final assistant response, when present, plus the compact turn summary/activity. Raw tool protocol text should be hidden when structured tool/activity data is already available for the same loaded turn.

## Context

Flutter chat history is loaded from backend JSON into `ProjectChatConversation` and `ProjectChatMessage`, then converted to UI messages through `ProjectChatMessage.toChatMessage()`. The conversation surface already receives `ChatMessage` objects and renders assistant text, tools, and compact activity summaries.

The issue appears when a loaded history message contains both structured tool/activity data and assistant `text` that is actually a raw tool-call payload. In non-compact loaded history views, that raw payload can render as assistant prose above the turn summary.

## Selected approach

Normalize loaded assistant history at the Flutter display-model boundary.

`ProjectChatMessage` continues to represent the backend history payload without mutating persisted history. `ProjectChatMessage.toChatMessage()` becomes responsible for preventing standalone raw assistant tool-call payload text from becoming visible `ChatMessage` prose when the same loaded turn already has structured tools or tool elements.

This keeps conversation widgets focused on rendering normalized UI messages and avoids changing backend history format.

## Desired behavior

For loaded assistant turns:

1. Show normal final assistant response text.
2. Show compact turn summary/activity when structured tool data exists.
3. Hide assistant `text` when it is only raw tool-call protocol/payload text and structured tool/activity data exists for the same turn.
4. Leave mixed or ambiguous assistant text visible rather than risk deleting real final prose.
5. Do not mutate stored history files or backend API responses.

## Data flow

The relevant path is:

```text
history JSON -> ProjectChatMessage.fromJson() -> ProjectChatMessage.toChatMessage() -> _TasteCodeConversationSurface
```

The normalization should happen in `ProjectChatMessage.toChatMessage()`, where backend-shaped history becomes UI-shaped chat data.

## Detection rules

Suppress assistant text only when all conditions are true:

1. The message role is assistant.
2. The loaded message has structured activity context, such as `tools.isNotEmpty` or at least one `ConversationElementKind.tool` element.
3. The assistant `text` looks like a standalone raw tool-call protocol/payload rather than user-facing prose.

Examples of suppressible standalone payloads include:

- XML-ish tool calls such as `<tool_call>...`, `<function=...>`, `<name>bash</name>`, or `<arguments>{...}</arguments>`.
- Compact JSON tool-call objects where the top-level content clearly represents a tool invocation, such as tool/function/name plus arguments/input.
- Provider protocol snippets that are not intended as final prose.

Examples that must stay visible include:

- `I ran the command and updated the file.`
- `The tool call failed because...`
- Markdown summary text.
- Final prose that includes a small quoted JSON example.

If text contains both final prose and raw tool payload, the first implementation should preserve the whole text unless an existing safe parser can remove only the raw provider block without deleting prose.

## Component boundaries

### Pure classification helper

Add or reuse a pure helper near runtime chat model parsing/display helpers, for example:

- `shouldSuppressLoadedAssistantToolPayloadText(ProjectChatMessage message)`, or
- `looksLikeStandaloneToolPayloadText(String text)` plus a wrapper that checks role and structured activity.

The helper should be unit-testable and should not depend on widgets.

### `ProjectChatMessage.toChatMessage()`

Before constructing an assistant `ChatMessage`, compute a display text value:

```text
displayText = text
if assistant + structured tool activity + standalone raw tool payload text:
    displayText = ''
```

Use `displayText` wherever `toChatMessage()` currently initializes or backfills assistant visible text. Continue to convert structured tools and elements normally so the compact activity summary remains available.

### Conversation UI

Leave `_TasteCodeConversationSurface`, assistant message bubbles, and turn summary widgets mostly unchanged. They should render the normalized `ChatMessage` they receive:

- final assistant text if present
- compact turn summary/activity when present
- no raw tool-call payload text above the summary

## Error handling and compatibility

The helper should be conservative and fail-safe. If it cannot confidently classify text as standalone raw tool payload, it should return false and leave the text visible.

The fix should support:

- new history records with sequence numbers, tools, and/or structured elements
- existing histories where raw tool-call text was persisted in assistant `text`
- compact and non-compact history load paths that pass through `ProjectChatMessage.toChatMessage()`

The fix should not:

- change stored history files
- change backend API behavior
- hide legitimate final assistant answers
- change live streaming behavior unless live turns also use the loaded-history conversion path

## Testing plan

Add focused Flutter model tests, likely in `runtime_models_test.dart`, covering:

1. Loaded assistant message with standalone raw tool payload text plus structured tool data suppresses the raw payload from `ChatMessage.text`.
2. Loaded assistant message with final prose plus structured tool data preserves the prose.
3. Mixed prose plus payload remains visible unless an existing safe parser handles only the payload block.
4. Message without structured tools keeps text even if it resembles JSON or XML.
5. Existing ordering and compact summary tests continue to pass.

If practical during implementation, add or update a widget test confirming the conversation surface does not render the raw payload text above the turn summary for a loaded completed turn.

## Definition of done

A loaded Worked-tab chat with a completed assistant turn displays final assistant response text when present and the compact turn summary/activity, while raw tool-call payload text no longer appears above the summary.
