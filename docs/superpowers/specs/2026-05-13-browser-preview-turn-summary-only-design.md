# Browser Preview Actions Only in Turn Summary

Date: 2026-05-13

## Summary

The chat conversation should not auto-detect URLs inside individual tool call results to render an "Open Browser" action. Browser preview actions should appear only in the Turn Summary for the assistant turn. Tool outputs remain visible as plain result text; the change only removes the browser-open affordance from tool result rendering.

## Problem

The Flutter chat UI currently supports browser preview actions for URLs found in conversation/tool output. This is useful when summarized once per assistant turn, but it is noisy when the same URL is detected inside an individual tool call result. The user intent is: "open browser in conversation should be display only in Turn Summary" and "don't detect display URL in tool call result."

## Goals

- Keep URL-derived "Open Browser" actions visible in the Turn Summary.
- Stop individual tool result/detail rendering from scanning tool output and showing browser preview CTAs.
- Preserve raw tool output text exactly as received.
- Avoid changing backend event schemas or runtime tool payloads.
- Keep existing URL parsing utilities available for Turn Summary and existing unit tests.

## Non-goals

- Do not hide the tool call row itself.
- Do not remove URLs from displayed tool output text.
- Do not disable browser preview tabs, right-panel browser support, or artifact opening.
- Do not change behavior for image/file artifact previews unless they currently depend specifically on URL browser-preview CTAs in tool result details.

## Recommended approach

Limit browser URL preview detection to `_TurnActivitySummary`.

`_TurnActivitySummary` can continue to build a `previewSource` from assistant text and tool outputs, call `detectConversationHttpUrls(...)`, and render `_ToolBrowserPreviewActions` while collapsed. Individual tool rows and compact tool details should render command input/output, file links, images, and status information without invoking URL preview detection or rendering `_ToolBrowserPreviewActions`.

This keeps the browser-open action visible once per turn, in the UI location intended for summarized turn activity, instead of repeating it inside expanded tool-call details.

## Architecture

The model layer remains unchanged:

- `RuntimeTool.output` keeps the raw output.
- `ChatMessage.tools`, `ChatMessage.elements`, and `ConversationElement.tool` continue to represent tool activity.
- `detectConversationHttpUrls(...)` remains a utility in `domain/browser_preview.dart`.

The rendering policy changes:

- Turn-level rendering owns browser preview actions.
- Tool-detail rendering does not own browser preview actions.

This creates a clear boundary: URLs may be summarized into browser actions at the turn-summary level, but tool result views are faithful result displays and should not add extra browser UI.

## Components and data flow

1. A runtime event or final result adds/updates `RuntimeTool` values on the assistant message.
2. The assistant message renders tool activity via existing message/display element flow.
3. `_TurnActivitySummary` receives the relevant `TurnActivitySummaryDisplay` and assistant text.
4. `_TurnActivitySummary` builds its `previewSource` from assistant text and tool outputs and uses `detectConversationHttpUrls(...)` to display one browser preview action area for the turn.
5. `_ToolRow` / `_CompactToolDetail` render tool details without URL preview detection and without `_ToolBrowserPreviewActions`.

## Error handling

No new error paths are required. URL parsing already returns an empty list for invalid input. Because tool output remains visible as text, failed URL detection or unsupported URLs do not hide debugging information.

## Testing plan

Add or update Flutter tests to verify:

- A tool output containing `http://localhost:5173/` does not render `tool-open-browser-preview` inside an individual tool call result/detail.
- The same URL still renders the browser preview action in the Turn Summary.
- Existing URL detection tests remain valid because the detection utility is still used by Turn Summary.
- Tool output text containing URLs remains visible as plain text.

## Acceptance criteria

- Browser preview buttons generated from tool output appear only in the Turn Summary.
- Expanded tool call details no longer show an "Open Browser" CTA generated from detected URLs.
- Tool rows, tool output text, file links, image previews, and turn-summary browser actions continue to work.
- The implementation is covered by focused Flutter tests.
