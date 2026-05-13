# LM Studio Conversation Chat UI Deduplication and Compact Tools Design

## Summary

Design the LM Studio/local-provider conversation UI so assistant text streams live, tool activity appears inline as one compact row at the point where tools run, and repeated final assistant output is hidden. The user should never see the same assistant answer twice in one turn.

This design is limited to the Flutter conversation display path for LM Studio/local-provider turns. It does not change provider routing, runtime APIs, session persistence, or non-LM Studio chat behavior except where shared fixes are explicitly safe.

## Goals

- Show assistant text live while it streams.
- Render tool activity inline where the tool loop occurs.
- Collapse each consecutive tool loop into one compact one-line row by default.
- Preserve expansion for detailed tool output, artifacts, errors, and file changes.
- Silently deduplicate final assistant output when it repeats text already streamed.
- Ensure copy/export text matches visible assistant content and does not duplicate hidden text.
- Keep Codex/OpenAI-style provider behavior unchanged unless a shared bug fix is safe.

## Non-goals

- Redesign the full conversation UI for all providers.
- Move LM Studio duplicate handling into the Go runtime/provider layer.
- Remove access to detailed tool output.
- Change browser preview URL detection rules beyond respecting the existing summary-only behavior.
- Change provider settings, model selection, or session persistence.

## User-visible behavior

For LM Studio/local provider chats, an assistant turn should read like a single continuous live conversation:

```text
Assistant
Here is what I’ll do first...

[ Tools: bash, read_file · running/done · 2 tools ]

Now the result is ready...
```

The UI rules are:

1. Assistant text streams immediately as it arrives.
2. When tools run, one compact inline tool row appears at that position in the turn.
3. Assistant text after the tool row continues below it.
4. If the runtime later sends final output that repeats streamed assistant text, the UI ignores that repeated text.
5. The same assistant answer must not appear twice in one turn.

## Architecture

The design uses the existing Flutter chat boundaries:

- `ChatMessage` remains the source of assistant turn state.
- `ConversationElement`s remain the ordered representation of text, tools, and asks.
- `ConversationDisplayMode.lmstudio` remains the switch for local-provider-specific presentation behavior.
- `_buildConversationElementWidgets(...)` remains the renderer that turns ordered elements into widgets.

Add or clarify a small LM Studio presentation normalization layer in the chat UI path:

```text
Runtime events
  → ChatMessage ordered elements
  → LM Studio display normalization
  → conversation widgets
```

This layer decides presentation-only questions:

- Whether a text block should be shown.
- Whether a text block duplicates previously streamed text.
- Whether a final result output should be inserted.
- How consecutive tool elements collapse into one inline activity row.

It must not change backend event semantics or provider configuration.

## Data flow

The intended LM Studio turn flow is:

1. User sends a message.
2. UI creates one assistant `ChatMessage` in LM Studio display mode.
3. Text events append to `ChatMessage.text` and ordered text elements.
4. Tool events append or update ordered tool elements.
5. Later text events append after the tool element.
6. Done event marks the turn complete.
7. Done result output is inserted only when no streamed assistant text exists, or when it is clearly not a duplicate and must be preserved for an error/compatibility path.

Example ordered elements:

```text
text("I’ll inspect the files.")
tool(bash)
tool(read_file)
text("I found the duplicate source.")
```

Expected rendering:

```text
I’ll inspect the files.
[ Tools: bash, read_file · done · 2 tools ]
I found the duplicate source.
```

## Duplicate handling

For LM Studio/local-provider turns:

- Streamed text is the primary visible source.
- Final output should not be appended when streamed assistant text already exists and the final output repeats it.
- Exact duplicate final output is ignored.
- Confident prefix/suffix repeats are ignored.
- If no streamed assistant text exists, final output still appears.
- Error text and compatibility messages still appear when they are the only meaningful final output.
- Reasoning text is separate and is not deduplicated as assistant-visible text.

Copy response/export behavior should use the same visible-text semantics. A copied LM Studio response should contain the answer once.

## Tool row behavior

Consecutive tool elements form a tool loop. The renderer should display each tool loop as one compact inline row by default.

Collapsed examples:

```text
[ running ] bash · 12s
[ done ] bash · read_file · 2 tools · 4s
[ failed ] bash · exit 1
```

Rules:

- The row appears inline at the point where the tools occur in the turn.
- The row should fit on one visual line when possible.
- Long tool names or metadata should truncate or elide rather than expanding the row vertically by default.
- The row remains expandable.
- Expanded mode continues to show existing details: inputs, outputs, errors, artifacts, diffs, and file changes.
- Running tool rows update in place as events merge.

## Assistant text behavior

LM Studio assistant text should render as normal assistant markdown/text while streaming and when complete.

The current behavior that suppresses text before later tool or ask actions should not hide live assistant text for this design. If duplicate suppression is needed, it should remove repeated blocks, not the first streamed instance the user already saw.

## Browser preview/actions

Browser preview behavior should stay aligned with the existing browser-preview summary-only design:

- Tool output URLs should not create duplicate browser preview action chips inside expanded tool details.
- Assistant text may still produce preview links/actions where existing rules allow.
- Compact tool rows should not scan tool output for browser preview actions.

## Error handling and edge cases

### Tool failures

A failed tool loop remains compact but shows failure clearly:

```text
[ failed ] bash · exit 1
```

Expanded details expose the full error/output.

### Long-running tools

Running tools show live status and elapsed time:

```text
[ running ] bash · 12s
```

The row updates as tool events merge.

### No streamed text

If LM Studio does not stream assistant-visible text and only sends final output in the done result, the final output is displayed normally.

### Repeated text around tools

If the same assistant text appears before and after a tool loop, the UI keeps the first streamed instance and hides the repeated block when confidently detected.

### Reasoning

Reasoning remains in the existing LM Studio reasoning block. The deduplication rules apply to assistant-visible text only.

## Testing plan

### Model/data tests

Add or update tests for:

- LM Studio streamed text + tools + later text preserving ordered display elements.
- Final repeated output not creating a second visible assistant answer.
- Copy text for LM Studio excluding duplicate/repeated blocks.
- No behavior regression for non-LM Studio display modes.

### Widget tests

Add or update tests for:

- Assistant text before a tool remains visible during streaming.
- Consecutive tools render as one compact inline row.
- Expanding the compact row exposes tool details.
- A completed LM Studio turn does not show duplicate assistant text.
- Tool failure appears as one compact failed row with details available on expansion.

### Manual acceptance

With LM Studio/local provider selected, a turn involving tool use should look like:

```text
Assistant
I’ll inspect the project first.

[ done ] bash · read_file · 2 tools

The issue is caused by repeated final output...
```

The UI must not show a second copy of “I’ll inspect the project first” or a second copy of the final answer later in the same turn.

## Implementation scope

Likely implementation areas:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - LM Studio visible/copy text deduplication helpers.
  - Final-output insertion rules if they belong near `ChatMessage` behavior.

- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_events.dart`
  - Done/error result handling so repeated final output is not inserted for LM Studio turns.

- `clients/flutter/tastecode_ui/lib/src/components/conversation_markdown.dart`
  - LM Studio display normalization while building widgets.
  - Preserve live text before tools.

- `clients/flutter/tastecode_ui/lib/src/components/conversation_activity.dart`
  - Compact one-line inline tool loop presentation, with expansion preserved.

- Existing Flutter tests under `clients/flutter/tastecode_ui/test/`.

The implementation plan should keep changes targeted and avoid unrelated refactors.
