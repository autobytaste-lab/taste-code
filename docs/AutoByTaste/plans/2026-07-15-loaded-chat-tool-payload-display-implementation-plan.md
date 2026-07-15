# Loaded Chat Tool Payload Display Implementation Plan

Spec: `docs/AutoByTaste/specs/2026-07-15-loaded-chat-tool-payload-display-design.md`

## Goal

Fix loaded Worked-tab chat history so raw assistant tool-call payload/protocol text does not render above the compact turn summary when the same loaded assistant turn already has structured tool/activity data. Preserve legitimate final assistant prose.

## Constraints

- Do not change backend history files or API responses.
- Do not change live streaming behavior except where live code already passes through loaded-history conversion.
- Keep conversation widgets mostly unchanged; normalize at the model/display boundary.
- Be conservative: if payload classification is ambiguous, leave text visible.
- Preserve existing chat ordering, compact summary, attached-context, and runtime model behavior.

## Files to change

1. `clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart`
   - Add pure helper(s) for classifying standalone raw tool payload text.
   - Apply helper inside `ProjectChatMessage.toChatMessage()` before assistant `ChatMessage` construction/backfill.

2. `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
   - Add focused unit tests for loaded assistant payload suppression and preservation cases.

Optional only if a model test is insufficient:

3. `clients/flutter/tastecode_ui/test/completed_tool_turn_summary_display_test.dart` or another existing conversation widget test
   - Add a widget-level regression that verifies raw payload text does not render above a turn summary for a loaded completed turn.

## Implementation steps

### 1. Add structured-activity detection

In `runtime_project_chat_models.dart`, add a private/pure helper near `ProjectChatMessage` or the existing project chat helpers:

```dart
bool _projectMessageHasStructuredToolActivity(ProjectChatMessage message) {
  return message.tools.isNotEmpty ||
      message.elements.any((element) => element.kind == ConversationElementKind.tool);
}
```

This keeps the suppression gate tied to loaded history messages that already have structured tool data available for the summary/activity UI.

### 2. Add conservative standalone-payload classifier

Add a pure string helper such as:

```dart
bool looksLikeStandaloneLoadedToolPayloadText(String text) { ... }
```

Recommended behavior:

- Trim input.
- Return false for empty text.
- Return true for obvious standalone XML/protocol payloads, including text that starts with known tool-call wrappers such as:
  - `<tool_call`
  - `<function=`
  - `<name>` plus `<arguments>`
  - `<arguments>`
- Try JSON decoding only when the trimmed text looks like a complete object (`{...}`) or array (`[...]`). Return true only when the decoded top-level object clearly represents a tool call, for example it has a tool/function/name field plus arguments/input/parameters.
- Return false for plain prose, markdown, mixed prose + payload, partial snippets, or any decode failure.

If the file already imports `dart:convert` through the `runtime_models.dart` library, use `jsonDecode`; otherwise add/import at the library root only if needed by existing project structure.

### 3. Add message-level suppression helper

Add a wrapper such as:

```dart
bool shouldSuppressLoadedAssistantToolPayloadText(ProjectChatMessage message) {
  if (message.role.trim().toLowerCase() != 'assistant') return false;
  if (!_projectMessageHasStructuredToolActivity(message)) return false;
  return looksLikeStandaloneLoadedToolPayloadText(message.text);
}
```

This helper is the main unit-testable contract.

### 4. Apply suppression in `ProjectChatMessage.toChatMessage()`

At the start of the assistant branch in `toChatMessage()`, compute:

```dart
final displayText = shouldSuppressLoadedAssistantToolPayloadText(this) ? '' : text;
```

Then replace assistant-visible uses of `text` with `displayText`:

- In the `elements.isEmpty` branch, construct `ChatMessage.assistant(displayText, ...)`.
- In the `elements.isNotEmpty` branch, keep replaying structured elements as-is, but change the fallback/backfill condition to:

```dart
if (assistant.text.trim().isEmpty && displayText.trim().isNotEmpty) {
  assistant.insertTextBeforeToolsWhenEmpty(displayText);
}
```

Keep reasoning, tools, asks, ids, seq, timestamps, and display mode behavior unchanged.

### 5. Add model tests

In `runtime_models_test.dart`, add a new group such as `loaded assistant tool payload suppression`.

Suggested tests:

1. Standalone XML payload with structured tool is suppressed:
   - Build `ProjectChatMessage(role: 'assistant', text: '<tool_call>...</tool_call>', tools: [RuntimeTool(...)])`.
   - Convert with `toChatMessage()`.
   - Expect `chatMessage.text.trim()` is empty.
   - Expect `chatMessage.tools` still contains the tool.

2. Standalone JSON payload with structured tool is suppressed:
   - Text example: `{"name":"bash","arguments":{"command":"echo ok"}}`.
   - Expect visible text empty and structured tool retained.

3. Final prose with structured tool is preserved:
   - Text: `I ran the command and updated the file.`
   - Expect same text after conversion.

4. Mixed prose plus payload remains visible:
   - Text: `I will run this: <tool_call>...</tool_call>`.
   - Expect text preserved.

5. Payload-looking text without structured tools is preserved:
   - Same XML/JSON text but `tools: const []` and no tool elements.
   - Expect text preserved, because there is no separate structured activity to render.

6. Tool element also counts as structured activity:
   - Put the `RuntimeTool` inside `elements: [ConversationElement.tool(tool)]` and no `tools` list.
   - Expect standalone payload text suppressed while tool is retained.

### 6. Run verification

From the Flutter package directory:

```sh
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test test/runtime_models_test.dart
```

If available/time permits, also run the specific existing tests around completed summaries and ordering:

```sh
flutter test test/completed_tool_turn_summary_display_test.dart test/chat_message_ordering_test.dart
```

If those are too slow or flaky, at minimum run `runtime_models_test.dart` and document any skipped broader verification.

## Acceptance criteria

- Loaded assistant turns with structured tool data no longer show standalone raw tool-call payload text above the compact summary.
- Final assistant prose remains visible.
- Mixed/ambiguous text remains visible.
- Structured tools and tool elements still render as activity/summary data.
- Existing runtime model tests pass.

## Risks and mitigations

- Risk: classifier hides real user-facing text. Mitigation: only suppress when structured activity exists and text is a standalone, obvious payload.
- Risk: JSON classifier is too broad. Mitigation: require tool/function/name plus arguments/input/parameters-like fields.
- Risk: duplicated tool data behavior changes. Mitigation: do not alter existing element/tool merge logic, only assistant visible text selection.
- Risk: import/library structure issues. Mitigation: place helper in existing `part of 'runtime_models.dart'` file and use existing imports from the runtime models library.
