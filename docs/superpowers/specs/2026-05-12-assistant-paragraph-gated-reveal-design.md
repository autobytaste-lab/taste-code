# Assistant Paragraph-Gated Reveal Design

Date: 2026-05-12

## Context

The Flutter conversation UI already has a message-level `AssistantBlurryReveal` wrapper for assistant text. Streaming assistant text is buffered by `_queueAssistantText` and `_flushPendingAssistantText`, appended to the active `ChatMessage`, and rendered by `_AssistantTextBlock` in `conversation_markdown.dart`.

The current reveal key is derived from the full text content/length. That means each streamed chunk can restart the reveal, even when the chunk is only part of an unfinished paragraph. The user wants assistant messages to reveal only when a full paragraph is available, not reveal arbitrary chunks.

## Goals

- During streaming, hold back incomplete assistant paragraph text from the visible message body.
- Reveal assistant text only when a complete paragraph is available.
- Keep incomplete text in chat state so copy/transcripts/summaries/internal context are not affected.
- Reveal the final assistant body when the turn completes, including a last paragraph that did not end with a blank line.
- Preserve existing runtime, stream buffering, chat models, tool rows, ask prompts, workforce blocks, and artifact behavior.
- Avoid reveal restarts caused by hidden incomplete chunks.

## Non-goals

- No backend/runtime protocol changes.
- No changes to `_queueAssistantText`, `_flushPendingAssistantText`, or Go session control.
- No redesign of the existing blurry reveal animation profile.
- No changes to copy transcript contents, stored chat text, or persistence semantics.
- No visual companion/mockup work for this change.

## Recommended approach

Use a presentation-layer paragraph gate in `conversation_markdown.dart`.

The runtime/chat data flow stays unchanged:

1. Runtime sends assistant text deltas.
2. `_queueAssistantText` buffers text.
3. `_flushPendingAssistantText` appends text to the active assistant `ChatMessage`.
4. Conversation UI rebuilds.
5. `_AssistantTextBlock` chooses the visible text body.
6. While streaming, `_AssistantTextBlock` renders only complete paragraphs and hides the incomplete tail.
7. `AssistantBlurryReveal` receives a reveal key based on the visible text, not the raw streaming text.
8. When the turn is final/selectable, `_AssistantTextBlock` renders the full text and performs the final reveal.

This keeps the feature local to presentation and avoids side effects in runtime events, chat mutation, summaries, ask handling, copy behavior, and persistence.

## Alternatives considered

### Stream-buffer paragraph gate in chat state

Append assistant text into `ChatMessage.text` only when a paragraph is complete.

This would make stored state match the visible message exactly, but it risks changing summaries, copy text, ask prompt context, scroll timing, persistence, and runtime assumptions. The added risk is not needed because the requested behavior is visual.

### Reveal-key paragraph gating only

Keep showing all streamed text immediately, but restart the reveal only at paragraph boundaries.

This is smaller, but it does not satisfy the requirement. Incomplete chunks would still be visible before a paragraph is complete.

## Components

### `assistantVisibleStreamingText`

Add a pure helper in `conversation_markdown.dart` that returns only the streaming text that is safe to display.

Responsibilities:

- Scan assistant text line by line.
- Track fenced code blocks opened with triple backticks or tildes.
- Find the last blank-line paragraph boundary outside a fenced code block.
- Return text up to and including that boundary.
- Return an empty string when no complete paragraph exists.
- Preserve original text content and whitespace for the visible prefix.

This helper should not mutate chat state. It should be public/exported consistently with the existing helper tests that import `package:tastecode_ui/main.dart`, so unit tests can exercise the paragraph boundary rules directly.

### `_AssistantTextBlock`

Adjust the assistant text renderer so it separates raw text from rendered text.

Behavior:

- If `selectable == false`, compute `visibleText = assistantVisibleStreamingText(text)`.
- If `visibleText.trim().isEmpty`, return `SizedBox.shrink()` for the assistant text body.
- If `selectable == true`, use the full raw `text`.
- Use `visibleText` for streaming markdown/plain-text selection and rendering.
- Use the full raw `text` for final/selectable markdown rendering.
- Keep artifact links tied to final/selectable rendering as they are today.

### Reveal key

Derive `assistantRevealKey` from the rendered visible text and the selectable/final state.

This ensures:

- Hidden incomplete chunks do not restart the reveal.
- A newly completed paragraph restarts the reveal.
- The final selectable render gets a distinct final reveal.
- Replacement or shrink behavior still changes the reveal key when the visible rendered text changes.

### Existing reveal animation

Keep the `AssistantBlurryReveal` widget and the `assistantRevealProfileForTextLength` thresholds structurally unchanged. The caller should pass the visible text length for streaming renders and the full raw text length for final/selectable renders.

## Paragraph boundary rules

For streaming text, a complete paragraph is the text before the last safe boundary:

- A blank line outside a fenced code block completes the preceding paragraph.
- A blank line can contain whitespace only.
- Fenced code blocks opened with ``` or ~~~ should not be split internally.
- Text inside a fenced code block remains hidden until a safe boundary occurs after the fence is closed.
- If the text ends with a blank line outside a fence, all text up to that point is visible.
- If there is no safe boundary, streaming visible text is empty.
- When the turn is final/selectable, the full text is visible regardless of paragraph boundaries.

## Edge cases

- **Long first paragraph:** hidden while streaming until a paragraph boundary or final turn; existing status/cursor continues to show progress.
- **Short final response without blank line:** hidden while streaming, then revealed when final/selectable.
- **Markdown lists:** list content remains hidden until the list block reaches a blank line or final turn.
- **Code fences:** partial fenced code does not display as a completed paragraph.
- **Tool and ask elements:** unaffected because only assistant text elements are gated.
- **Artifacts:** artifact link rendering remains final/selectable-only as in the current code.
- **Copy/transcript/persistence:** unchanged because raw `ChatMessage.text` still accumulates immediately.

## Error handling and safeguards

No new runtime errors are expected because the change is presentational.

- Empty visible streaming text should render nothing for the assistant text block.
- The streaming cursor/status line should continue to indicate activity while text is hidden.
- Malformed or unclosed fences should be treated conservatively: do not expose partial fenced content until final render or a safe boundary after closure.
- The helper should tolerate empty strings, whitespace-only strings, and text without trailing newlines.

## Testing and acceptance criteria

### Helper tests

Add tests for `assistantVisibleStreamingText`:

- Streaming text with no blank line returns empty.
- One complete paragraph plus an incomplete tail returns only the complete paragraph.
- Multiple complete paragraphs return all complete paragraphs up to the last safe boundary.
- Whitespace-only blank lines count as paragraph boundaries.
- Text inside an unclosed fenced code block is not shown as complete.
- A closed fenced block followed by a blank line is visible.
- Empty or whitespace-only text returns empty.

### Reveal key/profile tests

- Hidden incomplete streaming text changes do not change the reveal key because the rendered visible text is unchanged.
- Adding a paragraph boundary changes the visible text and reveal key.
- Final/selectable rendering uses a different reveal key from streaming.
- Streaming reveal profile length is based on visible text length.

### Widget or integration tests

Test `_AssistantTextBlock` behavior through exported helpers and conversation rendering:

- Streaming assistant text without a completed paragraph does not show the partial text.
- Streaming assistant text with a completed paragraph shows and reveals only that paragraph.
- Final selectable assistant text shows the full response even without a trailing blank line.
- Tool rows, asks, and artifacts remain outside the paragraph gate.

## Acceptance criteria

- Assistant streaming text is not visibly revealed as arbitrary chunks.
- A completed paragraph appears with the blurry reveal animation.
- Incomplete paragraph text remains hidden until a paragraph boundary or final turn.
- The final assistant message reveals the full text.
- Existing stream buffering, chat state, copy, persistence, tool rows, asks, workforce blocks, artifacts, and Go runtime/session code are unchanged.
