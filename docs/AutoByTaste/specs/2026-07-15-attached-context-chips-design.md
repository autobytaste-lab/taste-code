# Attached Context Chips in Chat History Design

## Goal

Show compact, non-interactive attached-context chips on Flutter user message bubbles when a prompt was sent with hidden/system/attached context, such as AutoByTaste workflow mode, MCP mode, or other workflow context. The UI should make it clear that extra context influenced the prompt while keeping raw hidden/system prompt text out of normal chat history.

## Current Context

The Flutter chat UI already separates visible user text from structured conversation elements:

- `ChatMessage.text` stores the visible user prompt.
- `ChatMessage.elements` stores structured display elements.
- `ConversationElementKind.steerPrompt` represents steering/attached context and is currently rendered inside user bubbles as a full **Steering** text block.
- User message rendering lives in `clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart` inside the user branch of `_MessageView`.
- Runtime/model tests already exist in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.

This feature should reuse existing message data where possible and avoid a new backend/API contract for v1.

## User-Facing Behavior

For user messages sent with hidden/system/attached context, chat history renders a compact chip row inside the user bubble.

Placement inside the user bubble:

1. Visible user prompt text.
2. Attached-context chip row.
3. Attachments preview, if any.

Chip behavior:

- Chips are informational only.
- Chips do not open, expand, show raw prompt text, or launch a details panel in v1.
- Known context types render with polished labels/icons:
  - **AutoByTaste**
  - **MCP**
  - **Workflow**
- Unknown or ambiguous attached context renders as **Context attached**.
- The full hidden/system/steering prompt text is not displayed in normal chat history for attached mode context.

Copy behavior:

- Copying a user prompt includes the visible prompt text plus a concise metadata line, for example:

```text
Build the MCP provider status view.

Attached modes: AutoByTaste, MCP
```

- Copying does not include raw hidden/system prompt text.
- User messages without attached-context chips keep their existing copy behavior.

## Data Model and Detection

The implementation should derive chips from data already present on each `ChatMessage`, rather than adding explicit backend fields for v1.

A small presentation/domain helper should inspect a user `ChatMessage` and return normalized attached-context chip models. The helper must not expose raw hidden/system text to widgets except as internal detection input.

Detection rules:

1. Only user messages are eligible for attached-context chips.
2. Look for existing structured elements that represent attached/steering/system context, especially `ConversationElementKind.steerPrompt`.
3. Inspect text from those attached-context elements only. Do not infer chips from ordinary visible prompt text.
4. Map known signals to stable labels:
   - AutoByTaste-related attached context -> **AutoByTaste**.
   - MCP-related attached context -> **MCP**.
   - Workflow/mode-related attached context -> **Workflow**.
5. Return unique chips in a stable order: AutoByTaste, MCP, Workflow, then generic/other labels if any are supported later.
6. If attached context exists but no known mode is confidently identified, return one **Context attached** chip.
7. If no attached context exists, return no chips.

The helper should live outside `conversation_message.dart` where it can be unit-tested without rendering widgets. A domain-level file is preferred if it matches existing presentation helpers; otherwise, a focused data/model helper is acceptable.

## Flutter UI Integration

The primary UI integration point is the user-message branch of `_MessageView` in:

`clients/flutter/tastecode_ui/lib/src/components/conversation/conversation_message.dart`

The current user bubble renders:

- `message.text`
- a full **Steering** block when steering text exists
- attachments below the prompt

The new rendering structure should be:

```dart
Column(
  crossAxisAlignment: CrossAxisAlignment.start,
  children: [
    if (message.text.trim().isNotEmpty)
      SelectableText(...),

    if (attachedContextChips.isNotEmpty)
      _AttachedContextChipRow(chips: attachedContextChips),

    if (message.attachments.isNotEmpty)
      _UserMessageAttachmentsPreview(...),
  ],
)
```

The compact chip row should use existing palette values and spacing so it reads as metadata, not message content:

- muted/subtle text color
- surface/subtle fill background
- low-alpha line border
- compact horizontal spacing
- small icon/label treatment for known chip types

The existing full **Steering** raw text block should not be shown for attached mode/system context in v1. If the codebase has steering text that is not hidden attached context and still must be visible, the helper should distinguish it before the UI suppresses the block. Otherwise, v1 can treat steering context as hidden attached context and show chips only.

## Live Send and History Restoration

Chips should appear consistently for:

1. Live user messages immediately after send.
2. Restored messages when saved chat history is hydrated.

To keep both paths consistent, chip derivation should happen from the `ChatMessage` at render/copy time, not from transient composer state.

Live path:

- When a prompt is sent with AutoByTaste/MCP/workflow context, the resulting user `ChatMessage` should contain the same attached-context/steering element already used for hidden prompt display.
- `_MessageView` derives chips from that message and renders them immediately.

History path:

- When chat history is hydrated, restored user `ChatMessage` objects should include attached-context/steering elements if the backend/history already stores them.
- The same helper derives the same chips for restored history.
- v1 will not parse visible prompt text in old history entries that lack structured attached-context elements.

Fallback:

- If structured attached context exists but the exact mode cannot be identified, show **Context attached**.
- If no structured attached context exists, show no chip.

## Error Handling and Safety

This is a display feature, so failures should degrade quietly:

- Malformed or unexpected attached-context text should produce **Context attached** rather than crashing.
- Empty attached-context text should produce no chips.
- Duplicate detected labels should be deduplicated.
- Raw hidden/system prompt text must not appear in normal message rendering or copy output.
- The helper should be deterministic so live rendering, restored history, and copy behavior agree.

## Testing and Verification

Unit/model tests should cover the derivation helper:

- User message with AutoByTaste attached context derives **AutoByTaste**.
- User message with MCP attached context derives **MCP**.
- User message with workflow/mode attached context derives **Workflow**.
- User message with multiple attached-context signals derives unique chips in stable order.
- User message with attached context but unknown content derives **Context attached**.
- User message with no attached context derives no chips.
- Visible prompt text mentioning `MCP` without attached context derives no chips.

Copy behavior tests should cover:

- User prompt copy text includes the visible prompt and `Attached modes: ...` when chips exist.
- Copy text does not include raw hidden/system/steering prompt text.
- Existing copy behavior remains unchanged when no chips exist.

Widget-level smoke coverage is optional but useful:

- `ConversationMessageTestHarness` renders chip labels for a user message with attached context.
- The raw hidden/steering text is not rendered in the user bubble.

Manual verification:

- Send a live prompt with AutoByTaste context and confirm the user bubble shows an **AutoByTaste** chip.
- Send a prompt with MCP/workflow context and confirm expected chips appear.
- Restore/select chat history and confirm chips remain visible.
- Copy a prompt with chips and confirm the metadata line appears without hidden/system prompt text.

## Out of Scope for v1

- New backend/API/history fields dedicated to attached context modes.
- Interactive chip details, expansion, or raw hidden prompt reveal.
- Parsing ordinary visible user prompt text to infer modes.
- Editing attached modes from chat history.
- Showing full hidden/system prompt text in normal chat history.
