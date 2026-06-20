# Browser Inspect Chat Display Design

## Summary

Browser inspect mode should send the full generated inspect prompt to the chat backend while showing only a compact user-facing conversation message such as `Inspect Submit button`. The selected pointer target is authoritative for element selection, especially when the DOM target is a broad rendered surface like a Flutter canvas or glass pane. Compact display names should prefer accessible and semantic labels before falling back to technical selectors.

## Goals

- Send enough context to the agent to identify and modify the correct selected element.
- Keep the visible chat conversation concise by displaying `Inspect label` rather than the full generated prompt.
- Preserve a clear separation between backend input and user-facing display text.
- Prefer exact pointer selection context over broad DOM wrappers for rendered surfaces.
- Cover the formatting, submission, persistence, and rendering contracts with tests.

## Non-Goals

- Introduce a new backend request type for inspect metadata.
- Replace the existing browser preview inspection architecture.
- Build a full visual element picker redesign.
- Display the full inspect prompt in conversation history by default.

## Architecture

The fix stays in the existing browser preview and chat submission boundary.

Inspect submissions carry two strings:

1. **Backend input:** the full generated inspect prompt. It includes the user request, element context, pointer coordinates, hit-test path, selector/text/style data, and instructions that the selected pointer is authoritative.
2. **Display text:** a compact visible message such as `Inspect Submit button`.

The browser preview domain remains responsible for extracting and formatting inspect context. The chat/composer path remains responsible for preserving the distinction between `input` and `displayText` when it sends, queues, persists, and renders the message. Conversation UI should render `displayText` when present for user messages. Runtime/backend work should use the full `input`.

This avoids a backend API migration and matches the existing queued input/display text pattern in the Flutter runtime models.

## Components

### Browser inspect extraction

Inspect mode captures both the selected DOM element and exact pointer event context. Captured context includes:

- selected DOM element,
- selector,
- accessible or semantic labels,
- visible text excerpt,
- element bounds,
- viewport dimensions,
- pointer coordinates,
- element-relative coordinates,
- hit-test path.

When the selected DOM node is a rendered surface, such as a canvas, Flutter glass pane, or scene host, the generated prompt must explicitly tell the assistant to use the selected viewport point, element-relative point, and hit-test path as the precise user target.

### Prompt formatter

`formatBrowserElementChatPrompt(...)` produces the full backend prompt. It should include pointer and hit-test context when available and mark incomplete context as partial.

`formatBrowserElementChatDisplayText(...)` produces compact display text. Its name selection order is:

1. accessible label, such as `aria-label`,
2. `title`,
3. role/name-like label,
4. meaningful visible text,
5. selector,
6. tag name,
7. generic `selected element` fallback.

The compact display text must not include the full generated prompt.

### Chat submission path

When browser inspect sends to chat, it uses the existing chat input flow with:

- `input` set to the full inspect prompt,
- `displayText` set to the compact `Inspect label` text.

The full prompt should not be rendered as the user message when display text exists.

### Conversation rendering and history

User messages, queued inputs, and chat history previews should prefer `displayText` when it is non-empty. Existing non-inspect user prompts continue to render from `input` when no display text is present.

## Data Flow

1. User enables inspect mode in the browser tab.
2. User clicks an element or point in the preview.
3. Browser inspection script extracts DOM, semantic, layout, pointer, and hit-test context.
4. Flutter parses the payload into `BrowserElementContext`.
5. Flutter builds the full private prompt via `formatBrowserElementChatPrompt(...)`.
6. Flutter builds compact display text via `formatBrowserElementChatDisplayText(...)`.
7. Chat submission sends both values through the existing runtime path.
8. Runtime/backend receives the full prompt as work input.
9. Conversation UI and history render compact display text for the user message.
10. The assistant response appears normally below the compact inspect message.

The invariant is: places that show the user's inspect request use display text when available; places that execute agent work use full input.

## Error Handling and Fallbacks

Inspect mode should degrade safely when context is incomplete.

If semantic labels are missing, display text falls back through visible text, selector, tag name, then `Inspect selected element`.

If pointer data is missing, the prompt still uses selector, text, style, and bounds context and marks extraction as partial. If selector or text is missing but pointer data exists, the prompt is still sendable because selected point and hit-test path can identify the target.

If no minimum context is available, the UI should not send a misleading inspect prompt. It should show an inspect failure using the existing error surface.

If `displayText` is unexpectedly empty at render time, conversation UI should fall back to the full input rather than rendering a blank message. This is defensive behavior, not the normal inspect-mode path.

## Testing

Testing should cover the contract across formatting, submission, and rendering.

### Prompt formatting tests

- Full inspect prompt includes pointer coordinates and hit-test path.
- Rendered-surface selections include an instruction that selected point and hit-test context are authoritative.
- Partial context is still sendable when pointer data exists.

### Display text tests

- Compact display text uses accessible labels first.
- Compact display text falls back to visible text, selector/tag, then selected element.
- Compact display text never contains the full generated prompt.

### Chat submission and model tests

- Inspect submission passes the full prompt as `input`.
- Inspect submission passes compact text as `displayText`.
- Queued input and persisted user messages preserve both fields.

### Conversation UI tests

- User inspect message renders compact `Inspect label`.
- The full prompt does not appear in the conversation body.
- Existing non-inspect user prompts still render normally.

## Acceptance Criteria

- Selecting an inspect target sends a full prompt to the backend and displays only compact inspect text in chat.
- Pointer context is preserved and described as authoritative for rendered surfaces.
- The compact inspect name prefers accessible and semantic labels.
- User-visible conversation and history surfaces do not show the full inspect prompt when display text is available.
- Tests cover formatting, fallback behavior, submission preservation, and conversation rendering.
