# Assistant Markdown Block-Gated Streaming Reveal Design

## Goal

Assistant streaming text should be hidden until a complete Markdown block is safe to reveal. While raw text is streaming but no complete block is available, the message body should show a subtle writing placeholder/cursor instead of partial assistant text. Completed assistant turns still render the full raw response.

## Context

Recent work added assistant reveal animation and a paragraph-gated streaming helper in the Flutter conversation renderer. The current uncommitted state includes an adjustment that reveals the first in-progress paragraph immediately. This design intentionally restores stricter behavior: no user-visible assistant prose appears until a complete block boundary is reached.

The change belongs in the Flutter presentation layer. Runtime streaming, Go session storage, message models, copy behavior, and transcript data should remain unchanged.

## Chosen Approach

Use a Markdown-aware presentation gate in Flutter.

The existing `assistantVisibleStreamingText(String text)` helper should become a conservative Markdown block scanner. During streaming, it returns the longest prefix that ends at a complete Markdown block boundary. If no complete block is ready, it returns an empty string. When the assistant turn is final/selectable, `_AssistantTextBlock` bypasses the gate and renders the full raw text.

This approach avoids changing backend/session semantics, keeps raw assistant data intact, and allows focused unit tests for block-boundary behavior.

## Components and Boundaries

### Markdown visibility helper

`assistantVisibleStreamingText(String text)` is a pure helper with no widget dependency. It scans raw streaming assistant text and returns only the safe visible prefix. It does not mutate, normalize, or rewrite the original text except by truncating after the last safe block boundary.

### Streaming placeholder

A small UI path should render only when all of these are true:

- the assistant text is still streaming;
- the raw assistant text is non-empty;
- `assistantVisibleStreamingText(rawText)` returns an empty string.

The placeholder should be subtle, such as a writing indicator or cursor. It is not assistant response text, is not selectable, and is not included in copied/final response content.

### Assistant text render decision

`_AssistantTextBlock` should decide what to render:

- if `selectable == false`, compute `renderText = assistantVisibleStreamingText(text)`;
- if `selectable == true`, use full raw `text`;
- if streaming `renderText` is empty while raw text exists, render the placeholder;
- otherwise render Markdown using `renderText` through the existing Markdown path.

Reveal keys and reveal profiles should be based on the visible rendered text during streaming, not the hidden raw tail.

## Markdown Block Rules

The helper should reveal only a prefix ending at a safe completed Markdown block boundary.

- **Paragraphs:** a paragraph is complete when followed by a blank or whitespace-only line. The visible prefix may include that blank line.
- **Headings:** a Markdown heading line such as `# Title` is complete once the heading line has a newline.
- **Fenced code blocks:** triple-backtick and triple-tilde fenced code stays hidden until the closing fence appears. The fenced block becomes visible only after the closing fence line and a following blank line or an end-of-text boundary.
- **Lists:** consecutive bullet or numbered list lines are treated as one list block. The list becomes visible after a blank line ends the group.
- **Blockquotes:** consecutive `>` lines are treated as one quote block and become visible after a blank line.
- **Tables:** table-looking lines are treated as a table block and become visible after a blank line. At minimum, a table needs a header row and separator row before it can be considered eligible for reveal.
- **Thematic breaks:** lines like `---`, `***`, or `___` can be revealed once their line has a newline.
- **Incomplete tail:** trailing text after the last complete block remains hidden until it reaches one of the safe boundaries.
- **Final assistant text:** when the turn is done/selectable, all raw text is visible even if it has no trailing blank line.

The scanner should be conservative. If a Markdown structure is ambiguous or might still be changing, it should hold the text back rather than reveal unstable partial content.

## Data Flow and State Behavior

1. Runtime streaming continues appending raw assistant chunks to the existing assistant message text.
2. The conversation renderer receives the latest raw text.
3. `_AssistantTextBlock` checks whether the message is still streaming (`selectable == false`).
4. Streaming text is passed to `assistantVisibleStreamingText(text)`.
5. A non-empty visible prefix is rendered as Markdown and used for reveal metadata.
6. Empty visible text with non-empty raw streaming text renders the subtle writing placeholder.
7. Hidden raw tail text remains in state but is not shown.
8. When the turn completes and the message becomes selectable, `_AssistantTextBlock` renders the full raw text.

Animation behavior:

- hidden raw chunk growth does not change the reveal key;
- a newly completed block changes the visible prefix and triggers the blur reveal;
- finalization changes the selectable/final-state part of the reveal key, so previously hidden tail content appears with final content;
- the placeholder does not restart the text reveal animation on every raw chunk.

Copy and transcript behavior remain based on final assistant text. The placeholder is not treated as assistant text.

## Error Handling and Edge Cases

The helper should fail safely by hiding uncertain streaming text rather than exposing partial or malformed content.

Cases to cover:

- whitespace-only input returns an empty visible prefix;
- a single paragraph with no blank line is hidden during streaming and visible when final;
- multiple paragraphs reveal through the last blank-line boundary;
- an unclosed code fence hides that fenced block, while completed text before the fence may remain visible;
- a closed code fence without a safe boundary remains hidden until a following blank line, end-of-text boundary, or finalization;
- mixed Markdown reveals only through the last completed block;
- newline variants `\n`, `\r\n`, and `\r` are handled consistently;
- malformed Markdown is treated conservatively;
- long responses are scanned in linear time and avoid expensive parsing on each chunk.

## Testing

### Unit tests

Add or update tests for `assistantVisibleStreamingText` covering:

- empty and whitespace-only input returns empty;
- first incomplete paragraph returns empty during streaming;
- one completed paragraph followed by incomplete tail returns only the completed paragraph;
- multiple completed paragraphs return through the last safe boundary;
- heading line with newline can reveal;
- thematic break line with newline can reveal;
- unclosed fenced code hides that block;
- closed fenced code reveals only after a following blank line, end-of-text boundary, or finalization;
- bullet and numbered list groups reveal after blank-line boundary;
- blockquote groups reveal after blank-line boundary;
- table groups require at least header plus separator and reveal after blank-line boundary;
- CRLF and CR newline handling;
- hidden incomplete tails keep `assistantRevealKey` stable;
- newly completed blocks change `assistantRevealKey`;
- final/selectable key differs from streaming key when final content reveals hidden tail.

### Widget tests

Add or adjust widget tests proving:

- raw streaming text with no complete block shows the placeholder and does not show partial text;
- completed blocks render as assistant Markdown using the visible prefix;
- hidden tail growth does not restart the reveal animation key;
- finalization renders full raw assistant text.

No Go/session tests are required for this feature because runtime/session behavior should not change.

## Non-Goals

- Do not change Go session streaming, event schemas, or persistence.
- Do not change final assistant message rendering or copy behavior.
- Do not add a full Markdown parser unless later implementation proves the lightweight scanner is insufficient.
- Do not reveal completed sentences as a fallback; the selected behavior is strict block-gated reveal.
