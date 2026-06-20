# Hide Browser Preview Actions for Search Tool Result URLs

Date: 2026-05-15

## Summary

Search tool results often contain many external URLs. Those URLs are evidence returned by the search tool, not explicit instructions to open a browser preview. The conversation UI should not render an "Open Browser preview" action for URLs that appear only inside search tool output. If the assistant explicitly mentions a URL in its response text, the existing assistant-text URL detection should still surface the browser preview action.

## Approved Behavior

- URLs found only in search tool input or output do not create `tool-open-browser-preview` buttons or menus.
- Search tool rows still render their normal compact row and expanded input/output details.
- URLs explicitly mentioned in assistant text continue to be detected by `detectConversationHttpUrls()` and may create browser preview actions.
- Existing non-search tool URL behavior remains unchanged.
- Local development URLs, MCP/browser-related tool URLs, and artifact links keep their current behavior unless they are part of a recognized search tool result.

## Recommended Approach

Filter at the tool-to-preview boundary. Keep generic URL detection unchanged, and update the conversation tool URL surfacing policy so search-result tools are excluded before calling `detectConversationHttpUrls()`.

This keeps responsibilities clear:

- `detectConversationHttpUrls()` remains a generic parser for conversation text.
- `_toolConversationPreviewUrls()` remains the policy layer that decides which tool content is eligible to produce browser preview actions.
- `_ToolBrowserPreviewActions` remains a pure rendering component for already-approved preview URLs.

## Components

### Search Tool Identification

Add a focused helper near the existing `_shouldSurfaceConversationUrlsForTool(RuntimeTool tool)` logic in `conversation_tool_rows.dart`.

The helper should recognize search-result tools using stable signals such as:

- tool names like `web_search`, `search`, or names containing search-oriented MCP operations;
- structured tool input that identifies a search action, if present;
- conservative matching that avoids classifying unrelated tools as search tools.

When a tool is recognized as search-related, URLs from that tool's input/output are not eligible for browser preview actions.

### Tool URL Surfacing

Update `_toolConversationPreviewUrls()` so the order of checks is:

1. Skip recognized search-result tools.
2. Apply the existing `_shouldSurfaceConversationUrlsForTool()` allowlist for tools whose URLs are intentionally surfaced.
3. Extract and merge URLs from eligible tool input/output.

This preserves current behavior for assistant text and existing eligible non-search tools.

### Rendering

No rendering component should need policy changes. `_ToolBrowserPreviewActions` should continue to render only the URLs it is given. If no approved URLs exist, it renders nothing.

## Error Handling and Edge Cases

- If a tool is clearly search-related, fail closed: do not surface browser preview actions from its URLs.
- If a tool is unknown or not recognized as search-related, use existing behavior.
- Duplicate URL merging remains unchanged.
- URL normalization remains unchanged.
- Assistant text can intentionally reintroduce a URL as an actionable browser preview target.

## Testing

Add or update Flutter tests in `clients/flutter/tastecode_ui/test/browser_preview_test.dart`.

Required coverage:

1. A search tool result containing an external URL does not render `tool-open-browser-preview` or `tool-open-browser-preview-menu`.
2. The same external URL in assistant text still renders the browser preview action.
3. A non-search eligible MCP/tool result with a URL still renders the preview action, preserving existing behavior.

These tests should exercise the existing `TurnActivitySummaryTestHarness` and/or conversation element harness so the behavior is validated at the UI boundary where the bug is visible.

## Out of Scope

- Changing URL parsing or normalization rules.
- Hiding URLs from expanded search tool details.
- Changing browser navigation behavior after a preview action is clicked.
- Refactoring unrelated tool-row or turn-summary rendering.
