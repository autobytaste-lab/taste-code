# TasteCode UI Built-In Browser Preview Design

Date: 2026-05-10

## Summary

Add a built-in right-panel Browser preview workflow for local/dev-server URLs. TasteCode should detect local preview URLs from terminal/tool output, show an **Open Browser** action on the relevant message, and open each selected URL as its own existing-style right-panel `Browser` tab. Browser tabs should support an explicit Inspect/select mode that lets users click an HTML element, type an inline change request near that element, and immediately send the request to the active chat conversation with rich element context.

## Goals

- Detect local/dev-server preview URLs from terminal/tool output messages.
- Show a non-intrusive **Open Browser** action on messages that contain supported local preview URLs.
- Open each preview URL as its own right-panel `Browser` tab using the existing browser tab architecture.
- Keep normal browsing as the default behavior.
- Add an explicit Inspect/select toggle for selecting page elements.
- Show an inline prompt near the selected element.
- Immediately send the user's prompt plus rich selected-element context to the active chat conversation.
- Limit v1 to local/dev-server URLs only.
- Design the element-context protocol so source-file mapping can be added later without changing the basic chat flow.

## Non-goals

- Do not build a general-purpose arbitrary web browser in v1.
- Do not add manual address-bar entry in v1.
- Do not blindly probe localhost ports.
- Do not support arbitrary remote URLs in v1.
- Do not implement source-map, source-file, line, or component mapping in v1.
- Do not replace the existing right-panel browser tab model with a separate preview panel system.

## Current Context

The Flutter UI already has a right-panel browser tab model:

- `_BrowserPanelTab` represents one browser target with `id`, `uri`, and `title`.
- `ReviewPanelMode.browser` participates in the existing right-panel selection/fallback model.
- `_ReviewPanel` renders browser tabs alongside Todos, Review, Settings, GSD, AutoByTaste, plugin, and markdown tabs.
- `_BrowserPanelView` loads a tab URL with `WebViewController` and `WebViewWidget`.
- Browser tabs are closable and selected through the existing right-sidebar tab strip.

This feature should extend that architecture. It should add focused detection, inspection, and chat-message helpers rather than turning `_ReviewPanel` or `_BrowserPanelView` into large mixed-responsibility classes.

## Selected Approach

Reuse the existing right-panel `Browser` tab system and add local-preview inspection capabilities to it.

Terminal/tool output that contains a supported local preview URL gets an **Open Browser** action. Clicking that action opens or selects a right-panel `Browser` tab for the URL. Inside the Browser tab, the page loads normally. Users explicitly enable Inspect/select mode when they want to select an HTML element for an agent change request.

This approach fits the existing architecture, keeps each URL as its own tab, and avoids a new competing preview panel. To keep the implementation maintainable, preview URL detection, element-context payloads, inspection state, and chat-message formatting should live in focused helpers or small model classes.

## User Flow

1. A terminal/tool output message appears in the conversation.
2. TasteCode parses the message text for supported local/dev-server preview URLs.
3. If at least one URL is detected, the message shows **Open Browser**.
4. If one URL is present, clicking **Open Browser** opens/selects that URL's Browser tab.
5. If multiple URLs are present, clicking **Open Browser** shows a compact chooser for the detected URLs.
6. The selected URL opens as a right-panel tab labeled `Browser`.
7. The preview behaves as a normal WebView by default.
8. The user enables **Inspect/select** in the Browser tab controls.
9. Hovered elements are highlighted and clicks select elements rather than triggering page handlers.
10. After an element is selected, an inline prompt appears near that element.
11. The user types the desired change and clicks `Send`.
12. TasteCode immediately sends the prompt plus rich element context to the active chat conversation.

## URL Detection

Preview URL detection is based on terminal/tool output text only in v1.

Supported URLs include local/dev-server URLs such as:

- `http://localhost:<port>`
- `https://localhost:<port>`
- `http://127.0.0.1:<port>`
- `https://127.0.0.1:<port>`
- equivalent loopback host variants that are clearly local

The detector should recognize common dev-server output patterns from tools such as Vite, Next.js, and Flutter web, but it should not depend on a specific framework to detect a local URL.

The detector should:

- Ignore remote/public URLs.
- Normalize duplicates so one URL maps to one Browser tab.
- Preserve enough display metadata for UI labels.
- Preserve a detection reason when known, such as `vite`, `next`, `flutter-web`, or generic `localhost`.
- Avoid probing ports or reading project settings in v1.

## Right-Panel Browser Tabs

Each selected preview URL opens as its own right-panel `Browser` tab, matching existing browser artifact tab behavior.

Behavior:

- Opening a URL that is already open selects the existing tab instead of creating a duplicate.
- Opening a URL that is not open creates a new Browser tab.
- Browser tabs remain closable.
- Closing a Browser tab uses existing right-panel fallback selection behavior.
- Browser tabs continue to use the label `Browser` in the right-panel UI.
- The tab content may show the current host/URL in the Browser tab header or toolbar area.

Detected URLs should not automatically open or steal focus. They become available through the **Open Browser** action on the terminal/tool output message where they were detected.

## Browser Tab Controls

Each Browser preview tab should include lightweight controls near the existing browser header/content area:

- Current URL or host label.
- **Inspect/select** toggle.
- Reload action when feasible.
- **Open in external browser** action.

Normal browsing is the default. Inspect/select mode is opt-in and local to the Browser tab.

## Inspect/select Mode

When Inspect/select mode is disabled:

- The WebView behaves normally.
- Page clicks and interactions are handled by the page.
- No hover or selection outlines are shown.

When Inspect/select mode is enabled:

- TasteCode injects or activates page-side inspection JavaScript.
- Hovered elements receive a temporary outline.
- Clicking an element selects it and prevents the page's normal click handler for that click.
- The selected element remains outlined.
- An inline prompt appears near the selected element.
- If the element is near a viewport edge, the prompt repositions inside the visible viewport.
- `Cancel` clears the selection and leaves Inspect/select mode enabled.
- Turning Inspect/select off removes outlines, clears any inline prompt, and restores normal page interaction.

## Inline Prompt and Chat Submission

The inline prompt is the user's place to describe the requested UI/code change for the selected element.

Prompt behavior:

- The prompt appears after a successful element selection.
- It contains a text field, `Send`, and `Cancel`.
- `Send` immediately submits to the active chat conversation.
- The message should include the user's request and structured selected-element context.
- The selected-element context should be readable by the assistant and stable enough for future machine parsing.
- If chat submission fails, the prompt should keep the typed text and show an inline failure or use the existing send-error path.

The design intentionally does not insert a draft into the composer first. The approved behavior is immediate send.

## Element Context Payload

`BrowserElementContext` should capture rich DOM, layout, and style context for v1.

Required fields:

- Page URL.
- CSS selector or selector path.
- Visible text for the selected element.
- Tag name.
- `id`, classes, and a safe subset of attributes.
- Nearby DOM snippet around the selected element.
- Bounding rectangle and viewport metadata.
- Screenshot-related coordinates or device-pixel-ratio metadata.
- Computed styles subset useful for UI edits, such as display, position, size, spacing, color, background, font, border, and layout-related properties.

Future-compatible optional fields:

- Source file path.
- Source line/column.
- Framework/component name.
- Source-map confidence or mapping method.

The optional source fields remain empty in v1. The formatter should handle absent source hints without warnings.

## Chat Message Format

The chat message should clearly separate the user's request from the captured element context. A concise format is preferred, for example:

```text
Update the selected browser preview element:

User request:
<user prompt>

Selected element context:
- URL: <page url>
- Selector: <selector>
- Element: <tag#id.class>
- Text: <visible text>
- Bounds: <x,y,width,height> in viewport <width,height>, DPR <value>
- Key styles: <style summary>

DOM snippet:
<nearby snippet>
```

The exact formatting can be adjusted during implementation, but it must preserve the same information and remain readable in the active conversation.

## Component Boundaries

The implementation should add or expand focused units rather than concentrating all logic in `_ReviewPanel`.

Proposed units:

- `DetectedPreviewUrl`: normalized URI, display label, source message/turn identifier when available, and detection reason.
- Preview URL detector helper: parses terminal/tool output text and returns supported local preview URLs.
- Message action helper/widget: renders **Open Browser** actions for messages with detected previews.
- Browser inspect state/controller: tracks inspect mode, selected element, inline prompt state, injection status, and injection errors for each Browser tab.
- `BrowserElementContext`: structured selected-element payload.
- Browser chat request formatter: converts a user prompt plus `BrowserElementContext` into the message submitted to chat.
- Browser inspection script bridge: owns JavaScript injection, callbacks, and serialization between WebView and Flutter.

`_BrowserPanelView` may continue to own the WebView controller, but inspection-specific JavaScript, context serialization, and chat formatting should be delegated.

## Error Handling

- Unsupported or remote URLs are ignored by the detector in v1.
- Multiple detected local URLs in one message are presented in a chooser.
- Duplicate detected URLs normalize to one Browser tab.
- WebView load errors display inside the Browser tab without closing the tab.
- Inspection injection errors disable Inspect/select mode and show an **Open in external browser** fallback.
- If inspection is blocked or unreliable, the page should remain usable as a normal preview when possible.
- If selected-element extraction is partial, sending can proceed when at least a selector or visible text is available; the message should note that context extraction was partial.
- If no selector and no visible text can be captured, block send and show a clear inline error.
- If chat sending fails, keep the inline prompt text so the user can retry.

## Security and Scope

The feature is limited to local/dev-server URLs in v1. This keeps the inspection bridge focused on trusted local preview workflows and avoids introducing a general remote browsing feature.

The inspection script should collect only UI-relevant element context. It should avoid capturing secrets from forms where possible. Attribute capture should use a safe subset and avoid values from password fields or sensitive input types.

JavaScript mode is already used for Browser WebViews. This design adds structured communication between the page and Flutter for local preview inspection; it should not broaden support to arbitrary remote pages in v1.

## Mobile Behavior

The existing right-panel/mobile drawer path should continue to render Browser tabs. Inspect/select can be available on mobile if WebView selection and inline prompt placement are feasible, but v1 success should focus on desktop/tablet workflows where mouse selection is the primary use case.

On narrow panels, Browser controls should wrap or collapse without blocking the WebView. The inline prompt should remain within the viewport.

## Testing Plan

Add or update tests for the following areas.

### URL detection unit tests

- Detects `localhost` and `127.0.0.1` URLs from Vite-style output.
- Detects local URLs from Next.js-style output.
- Detects local URLs from Flutter web-style output.
- Ignores remote/public URLs.
- Normalizes duplicate URLs.
- Handles multiple local URLs in one output.

### Message action widget tests

- Terminal/tool output with a supported local URL shows **Open Browser**.
- Output without a supported local URL does not show **Open Browser**.
- A single detected URL opens/selects a Browser tab directly.
- Multiple detected URLs show a chooser before opening.

### Right-panel browser tab tests

- Opening the same local URL twice selects the existing Browser tab rather than duplicating it.
- Browser tabs remain closable.
- Closing a Browser tab falls back to the next open right-panel tab using existing behavior.
- Existing markdown, plugin, Settings, GSD, AutoByTaste, Todos, and Review tab behavior is not regressed.

### Inspect and formatter tests

- Inspect/select toggle updates tab state and status UI.
- A selected element context formats into a clear chat message.
- Missing optional source-hint fields do not break formatting.
- Partial extraction includes a partial-context note.
- Injection failure shows the external-browser fallback.

WebView JavaScript integration may need targeted integration or manual verification where Flutter widget tests cannot exercise platform WebView behavior.

## Acceptance Criteria

- Local/dev-server preview URLs in terminal/tool output show an **Open Browser** action.
- Remote URLs do not show the v1 preview action.
- Clicking **Open Browser** opens or selects a right-panel tab labeled `Browser` for the selected local URL.
- Each preview URL uses its own Browser tab.
- Browser tabs browse normally by default.
- Inspect/select mode is explicit and can be toggled per Browser tab.
- Selecting an element shows an inline prompt near the selection.
- Sending the prompt immediately submits a chat message with rich element context.
- Inspection failures offer **Open in external browser** and do not break normal preview loading.
- Source mapping is not implemented in v1, but the payload/formatter tolerate absent future source-hint fields.
- Tests cover URL detection, message action rendering, tab deduplication/fallback, context formatting, and inspection failure UI where feasible.
