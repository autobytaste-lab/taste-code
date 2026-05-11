# TasteCode UI Editable Browser URL and Flutter Inspector Source Tracing Design

Date: 2026-05-11

## Summary

Extend the existing right-panel `Browser` tab so users can edit the current tab URL and inspect page elements with richer source tracing. The Browser tab should accept any HTTP/HTTPS URL, navigate the current tab in place, and keep the existing detected-preview URL flow intact. Inspect/select mode should continue to capture DOM context for all pages, then enrich that context with source-map and Flutter Inspector data when available. The final user request is sent directly to the active chat with DOM context, source trace status, and Flutter widget/source hints when tracing succeeds.

## Goals

- Add an editable URL/address field to each right-panel Browser tab.
- Allow any `http://` or `https://` URL in the address field.
- Normalize common bare host input such as `localhost:5173` to `http://localhost:5173`.
- Navigate the current Browser tab in place when the user presses Enter.
- Preserve the existing local-preview detection and **Open Browser** action behavior.
- Keep inspect/select mode explicit and per Browser tab.
- Capture DOM context for selected browser elements on all pages.
- Enrich selected-element context with source-map hints when available.
- Integrate with Flutter Inspector/VM Service data for Flutter web previews when possible.
- Discover Flutter Inspector targets from the paired TasteCode runtime when possible.
- Provide manual VM Service or DevTools URL configuration as fallback.
- Send the user's change request to chat with DOM and source tracing context attached.

## Non-goals

- Do not create a separate Debug Browser surface in v1.
- Do not create a new Browser tab for every typed URL; typed navigation stays in the current tab.
- Do not automatically open source files after chat submission in v1.
- Do not support non-HTTP schemes such as `file:`, `javascript:`, `data:`, or custom app schemes in v1.
- Do not guarantee exact DOM-to-Flutter-widget mapping for every Flutter web app; source tracing is best-effort and must report confidence/status.
- Do not replace Flutter DevTools. TasteCode uses available inspector/debug metadata to enrich chat context.

## Current Context

TasteCode UI already has a right-panel Browser tab model and an approved Browser preview design:

- `BrowserPanelTabData` and `_BrowserPanelTab` represent browser targets.
- `_showBrowserInRightPanel` opens/selects Browser tabs through the existing right-panel system.
- `ReviewPanelMode.browser` participates in tab selection/fallback behavior.
- `browser_preview.dart` contains local preview URL detection, `BrowserElementContext`, prompt formatting, and inspection script helpers.
- The previous built-in browser preview design intentionally excluded manual address entry and source mapping from v1.

This design builds on that existing architecture instead of adding a competing browser/debug panel.

## Selected Approach

Extend the existing Browser tab with an address bar and layered inspector enrichment.

The Browser tab remains useful for all HTTP/HTTPS pages through normal WebView navigation and DOM inspection. Source tracing is layered on top:

1. A universal browser layer captures DOM element context for any page.
2. A source-map layer adds generated-to-source file hints when available.
3. A Flutter tracing layer uses paired-runtime or manual VM Service/DevTools connections to attach Flutter widget/source context when the loaded page is a Flutter web app.
4. A fallback path sends DOM-only context when source tracing is unavailable.

This approach matches the existing right-panel model, avoids duplicated UI, and keeps Flutter-specific tracing best-effort rather than blocking core browser inspection.

## Browser URL Editing

Each Browser tab toolbar should include an editable address field showing the current page URL.

Behavior:

- The field accepts any `http://` or `https://` URL.
- Bare host input is normalized when safe:
  - `localhost:5173` becomes `http://localhost:5173`.
  - `127.0.0.1:3000/path` becomes `http://127.0.0.1:3000/path`.
  - `example.com` becomes `https://example.com`.
  - Bare non-local hosts default to `https://`; bare loopback hosts default to `http://`.
- Pressing Enter navigates the current tab in place.
- Tab identity remains stable across typed navigation.
- The WebView's current URL updates the address field after successful navigation or page-reported URL changes.
- Invalid input shows an inline address-bar error and does not navigate.
- Unsupported schemes are rejected before WebView navigation.
- Remote HTTP/HTTPS URLs are allowed.

Detected local preview URLs still use the existing **Open Browser** flow. Opening a detected URL can create/select a Browser tab as before. Once a Browser tab exists, manual address edits navigate that tab in place.

## Browser Tab Controls

The Browser toolbar should remain lightweight and fit the existing right-panel style.

Controls:

- Editable address field.
- Navigate affordance through Enter and, if space allows, a small go/reload control.
- Reload current page.
- Open current URL in external browser.
- Inspect/select toggle.
- Inspector connection/status indicator when source tracing is configured or available.

The tab strip label may remain `Browser`. The toolbar and tooltip/subtitle can show the current host or full URL.

## Inspect/select Flow

Inspect/select remains opt-in per Browser tab.

Flow:

1. User navigates to a URL in the Browser tab.
2. User turns on **Inspect/select**.
3. TasteCode injects or activates the browser inspection script.
4. Hovered elements receive a temporary highlight.
5. Clicking an element selects it and prevents the page's normal click handler for that click.
6. TasteCode captures `BrowserElementContext` with:
   - page URL
   - CSS selector/path
   - tag name, id, classes, and safe attributes
   - visible text
   - nearby DOM snippet
   - viewport bounds and device pixel ratio
   - computed style subset useful for UI edits
7. TasteCode attempts source tracing enrichment.
8. An inline prompt appears near the selected element, or in a safe overlay area if the element is near a viewport edge.
9. User types the requested change.
10. `Send` submits the request directly to the active chat with captured context attached.

The user's request remains the primary message content. Captured context is structured below it for assistant readability and future parsing.

## Source Trace Context

Add a separate `BrowserSourceTraceContext` model so DOM context and source context remain distinct.

Fields should include:

- source file path when known
- source line and column when known
- component or widget name when known
- package/library when known
- widget tree snippet when available
- trace method, such as `source-map`, `flutter-inspector`, `manual-target`, or `runtime-discovered-target`
- confidence, such as `exact`, `high`, `medium`, `low`, or `unavailable`
- status message for partial or failed tracing

The chat formatter must clearly separate:

- selected browser element context
- source-map/source-file context
- Flutter Inspector source context
- trace confidence/status

If source tracing fails, the context should explicitly say that tracing was unavailable while still preserving DOM context.

## Flutter Inspector Integration

TasteCode should support both automatic target discovery and manual fallback.

### Automatic discovery

When a paired TasteCode runtime is available, the UI should ask the runtime/API for Flutter debug targets or related metadata. The discovered data may include:

- VM Service URI
- DevTools URL
- app/session identifier
- page URL or dev-server URL
- project/workspace path
- display label

If one discovered target clearly matches the current Browser URL, TasteCode can use it automatically. If multiple targets are plausible, the Browser inspector should ask the user to choose an inspector target instead of guessing.

### Manual fallback

If automatic discovery is unavailable or ambiguous, the user can paste a VM Service URI or DevTools/Inspector URL into settings or an inspector connection control. The selected manual target can be reused for future Browser inspection attempts.

### Trace behavior

DOM inspection is the anchor. Flutter tracing enriches the selected browser element when possible.

For Flutter web pages, TasteCode should attempt to associate the selected DOM/canvas/event location with Flutter Inspector data. Depending on what the VM Service and Flutter web debug metadata expose, the result may include:

- widget/component name
- source file
- line and column
- widget tree snippet
- relevant library/package
- trace method and confidence

If exact mapping from selected DOM element to widget is unavailable, TasteCode may attach nearest available Flutter app/session/source context and mark confidence as `low`. The UI and chat payload must not imply exactness when the trace is only approximate.

## Component Boundaries

The implementation should add focused helpers/controllers rather than concentrating all logic in `_ReviewPanel`.

Proposed units:

- `BrowserAddressController` or address helper functions: validates, normalizes, and formats address-bar input.
- `BrowserNavigationState`: tracks current URL, pending typed URL, load state, and navigation error per Browser tab.
- `BrowserInspectController`: tracks inspect mode, selected element state, injection status, inline prompt state, and tracing status per Browser tab.
- `BrowserElementContext`: existing DOM element payload.
- `BrowserSourceTraceContext`: source-map and Flutter Inspector trace payload.
- `FlutterInspectorTarget`: represents discovered or manually configured inspector targets.
- `FlutterInspectorConnection`: manages selected target, status, and connection metadata.
- `BrowserInspectionBridge`: owns WebView JavaScript injection and page-to-Flutter callbacks.
- `BrowserInspectorTraceService`: combines DOM context, source-map hints, and Flutter Inspector/VM Service data.
- `BrowserChatRequestFormatter`: converts user prompt plus DOM/source trace context into the chat message.

`_BrowserPanelView` can continue to own the WebView controller, but address validation, tracing, source context models, and chat formatting should remain delegated.

## Data Flow

URL navigation:

1. User edits address field.
2. Address helper validates and normalizes input.
3. Browser tab navigates the current WebView in place.
4. Navigation state records loading/success/error.
5. Address field updates from the WebView's current URL.

Inspection and source tracing:

1. User enables inspect/select.
2. Inspection bridge captures DOM context from selected element.
3. Trace service checks source-map hints and selected Flutter Inspector target.
4. Trace service returns DOM context plus optional `BrowserSourceTraceContext`.
5. Inline prompt collects the user's requested change.
6. Chat formatter sends the prompt and context through the existing chat submission path.

## Chat Message Format

The formatted chat message should be readable and structured. Example shape:

```text
Update the selected browser preview element:

User request:
<user prompt>

Selected browser element context:
- URL: <page url>
- Selector: <selector>
- Element: <tag#id.class>
- Text: <visible text>
- Bounds: <x,y,width,height> in viewport <width,height>, DPR <value>
- Key styles: <style summary>

DOM snippet:
<nearby snippet>

Source trace context:
- Status: <available|partial|unavailable>
- Method: <source-map|flutter-inspector|manual-target|runtime-discovered-target>
- Confidence: <exact|high|medium|low|unavailable>
- Source: <file:line:column>
- Component/widget: <name>
- Package/library: <name>

Flutter widget context:
<widget tree snippet if available>
```

Absent source fields should be omitted or marked unavailable without producing noisy warnings.

## Error Handling

- Invalid URL input shows an inline address-bar error and does not navigate.
- Unsupported schemes are rejected before WebView navigation.
- WebView load failures are displayed inside the Browser tab with retry and external-open options.
- Inspection injection failures disable inspect mode for that page load and show a recoverable status.
- If page inspection is blocked or context extraction is incomplete, the user can still send a request when at least selector, text, or location context exists.
- If source-map tracing fails, chat submission falls back to DOM-only context with trace status `source trace unavailable`.
- If Flutter Inspector tracing fails, chat submission falls back to DOM-only context with trace status `Flutter source trace unavailable`.
- If multiple Flutter Inspector targets are discovered, TasteCode asks the user to select one.
- If the runtime connection disappears, tracing falls back to DOM-only inspection and offers reconnect/manual target configuration.

## Testing

Unit tests:

- URL normalization and validation:
  - full HTTP/HTTPS URL
  - bare localhost host and port
  - bare remote host
  - invalid text
  - unsupported schemes
  - remote HTTP/HTTPS acceptance
- Browser tab/navigation state:
  - typed navigation preserves tab identity
  - current URL updates after navigation
  - invalid address errors do not replace current URL
- Existing preview URL behavior:
  - detected local preview URLs still open/select Browser tabs
  - manual navigation in a tab does not break later detected-preview tab opening
- Chat formatting:
  - DOM-only context
  - DOM plus source-map context
  - DOM plus Flutter Inspector context
  - partial/unavailable trace status
- Flutter Inspector target models:
  - runtime-discovered target selection
  - manual fallback target parsing
  - ambiguous multiple-target state

Widget tests:

- Browser toolbar displays current URL.
- Editing URL and pressing Enter triggers in-place navigation.
- Invalid URL displays inline error.
- Inspect/select toggle displays injection/tracing status.
- Selected-element prompt sends a formatted request where practical with mocked inspection context.

Service-level tests with mocks:

- Source trace service combines DOM context with source-map hints.
- Source trace service combines DOM context with Flutter Inspector target data.
- Source trace service reports low confidence or unavailable status when exact mapping fails.

## Implementation Notes

- Keep the existing `detectLocalPreviewUrls` scope focused on local/dev-server detection for terminal/tool output. General remote browsing is introduced through manual address entry, not through automatic detection of arbitrary remote URLs.
- Avoid probing ports or guessing Flutter debug targets from network scans.
- Prefer explicit target metadata from the paired runtime and explicit manual configuration from the user.
- Keep source tracing best-effort and transparent about confidence.
- Stage and commit only the design document during brainstorming; implementation planning happens after user review.
