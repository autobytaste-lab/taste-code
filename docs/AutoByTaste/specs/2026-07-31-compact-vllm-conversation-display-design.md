# Compact vLLM Conversation Display Design

## Goal

Improve the Flutter conversation display for provider output, especially vLLM-style responses where thinking text, tool calls, and the final assistant answer may arrive inside one assistant message instead of as separate messages.

The UI should render these semantic parts as separate vertical blocks:

1. thinking block
2. tool-call block or row
3. assistant answer block

This keeps compact conversations readable without changing backend runtime or session persistence behavior.

## Problem

Some provider output can combine multiple assistant-message phases into one visible markdown paragraph. When thinking, tool-call text, and answer text blend together, the user has to scan a dense block to understand what happened.

The first problem to solve is not hiding content. The desired behavior is to separate mixed assistant content into clear new-line blocks. If the provider does not create a new assistant message, the Flutter display should still create a new visual block for thinking, a new visual block for each tool call, and a new visual block for the final answer.

## Chosen approach

Use a lightweight display-segmentation step in the Flutter conversation UI.

Before rendering an assistant message, split its content into ordered display segments:

- `thinking`: reasoning or thought content
- `toolCall`: tool-call content or tool invocation summary
- `answer`: normal assistant response text

`ConversationMessage` will render these segments in order using existing conversation widgets where possible. The backend can continue preserving provider output as-is.

## Alternatives considered

### Option A: Fix spacing directly in Markdown rendering

The markdown or message widget could detect thinking and tool markers and inject line breaks during rendering.

This is the smallest change, but it tangles markdown rendering, assistant reveal behavior, tool rendering, and provider-specific quirks. It also raises the risk of splitting normal assistant markdown incorrectly.

### Option B: Segment assistant display content before rendering

A small helper turns one assistant message into ordered semantic display segments before widgets are built.

This matches the desired behavior, keeps rendering simple, and gives tests a clear boundary. This is the selected approach.

### Option C: Normalize earlier in backend or session data

Runtime/session code could emit separate messages for thinking, tools, and answers before Flutter receives them.

This may be a good long-term model, but it is larger in scope and could affect persistence, hydration, provider compatibility, and running-chat behavior. The current need is display-oriented, so this design keeps the change in the Flutter conversation layer.

## Architecture

Add a small display-normalization layer close to the Flutter conversation components. It should sit before markdown rendering and after `ConversationMessage` receives an assistant message.

The normalizer is responsible for turning one raw assistant message into a list of ordered display segments. It should be conservative:

- Prefer structured message/tool elements when they are available.
- Split plain text only on clear thinking or tool markers that the current UI already recognizes or displays.
- Leave unknown text as a normal `answer` segment.
- Preserve provider output; do not mutate persisted message data.

The rendered result should be stable whether the provider produced one mixed assistant message or several already-separated pieces.

## Components and rendering behavior

The existing conversation UI structure remains in place. Assistant-message rendering gets one extra step:

1. `ConversationMessage` receives an assistant message.
2. It asks a small helper to create display segments from message content and elements.
3. It renders those segments in order with compact vertical spacing.

Rendering rules:

- Thinking segments appear on their own line or block.
- Thinking uses the existing reasoning/thinking visual treatment when available.
- Existing blurry reveal or collapsible reasoning behavior should remain unchanged; only block separation changes.
- Tool-call segments appear on their own line or row.
- Existing tool element or tool row components should be reused where possible.
- Multiple tool calls inside one assistant message each render as their own row.
- Answer segments appear after thinking and tool segments as their own markdown-rendered block.
- Answer segments keep the existing `ConversationMarkdown` rendering and assistant reveal behavior.
- Normal assistant messages without thinking or tool content should look the same as they do today.

The visual change is semantic spacing, not a new style. Thinking, tools, and final answers become separate vertical children instead of one blended markdown paragraph.

## Data flow

1. A provider response may arrive as one assistant message containing mixed content.
2. The Flutter conversation layer reads the message content and any structured elements.
3. A display-segmentation helper emits ordered segments.
4. `ConversationMessage` maps those segments to existing render widgets.
5. The conversation renders separate thinking, tool-call, and answer blocks.

## Edge cases

- Only answer text: render exactly as today.
- Thinking followed by answer: render the thinking block first and the answer block second.
- Thinking followed by tool call followed by answer: render all three as separate vertical blocks.
- Multiple tool calls: render each tool call on its own row.
- Tool call with no final answer yet: show the tool-call row as the current block; render the later answer as its own block when it arrives.
- Streaming/reveal behavior: do not introduce a new animation model. Existing answer reveal behavior continues to apply to answer text.
- Unknown provider formatting: do not aggressively parse vague text. If markers are not clear, leave content as normal assistant markdown.

## Testing

Add or adjust Flutter widget tests around assistant-message rendering.

Required coverage:

- A regression case where one assistant message contains thinking, a tool call, and an answer, and the test verifies they render as separate vertical blocks.
- A thinking-then-answer case with no tool call.
- A multiple-tool-call case where each tool call gets its own row.
- A no-op case proving normal assistant markdown still renders unchanged.
- Existing blurry reveal tests continue passing, especially around assistant answer rendering.

## Non-goals

- Do not change backend runtime, session persistence, or provider message schemas for this feature.
- Do not hide or remove thinking/tool content as the primary behavior.
- Do not redesign the visual style of thinking or tool rows.
- Do not add a new animation model.
- Do not aggressively parse ambiguous provider text.

## Success criteria

- A single mixed vLLM assistant message renders as separate thinking, tool-call, and answer blocks.
- If no new assistant message exists between phases, the UI still creates new visual lines/blocks.
- Existing normal assistant markdown looks unchanged.
- Existing reveal behavior remains intact.
- The change is covered by focused Flutter widget tests.
