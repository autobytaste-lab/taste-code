# Flutter UI Large Context Performance Design

Date: 2026-07-27

## Summary

TasteCode UI can reach sustained high CPU when multiple background chats are running and accumulated session context becomes large. The problem is not a single very large assistant response. It is the repeated materialization, diffing, rendering, normalization, or rebuilding of large session data: transcript history, system/developer prompt content, tool events, runtime state, turn metadata, and related context-window data.

This design separates hot navigation state from hydrated active conversation detail. Inactive/background chats will expose only title, status, unread badge, and error badge. Full session details remain available, but they hydrate only for the active chat or visible turns.

## Goals

- Eliminate sustained 100% CPU during multiple background chats.
- Target less than roughly 50% CPU during heavy multi-chat streaming on the development machine.
- Keep chat switching under roughly 1 second.
- Ensure inactive chat sidebar/history entries display only title, status, unread badge, and error badge.
- Avoid rendering, normalizing, diffing, or rebuilding full inactive transcripts and tool/session payloads.
- Preserve full active-chat behavior when the user opens a conversation.

## Non-goals

- Do not remove or discard full transcript/session data from the runtime store.
- Do not redesign the chat UI visually beyond the compact inactive metadata behavior.
- Do not add a separate transcript viewer for large assistant messages; the issue is large accumulated context, not a single 100k-token response.
- Do not pause all background runtime work if doing so would break stream/session semantics.

## Architecture

The Flutter chat UI will be split into two performance zones.

### Hot lightweight conversation index

The hot index is used by sidebar, history, and background chat list surfaces. It contains only compact navigation metadata:

- conversation ID
- title
- status
- unread badge state
- error badge state
- minimal ordering metadata such as updated time or position

It explicitly excludes full transcript text, message arrays, turn event lists, tool payloads, system/developer prompt content, accumulated context windows, and provider output details.

### Hydrated active conversation state

The active conversation state is used only for the currently opened chat and visible turn detail. It owns or subscribes to full messages, turn events, stream text, tool events, provider detail views, and expensive display structures.

When a conversation becomes active, its rich details hydrate from the runtime/session store. When it becomes inactive, UI components detach from rich rendering subscriptions and fall back to compact index updates.

### Background update coalescer

Runtime events for inactive chats are reduced into compact metadata updates. High-frequency stream deltas collapse into status and badge changes rather than rebuilding conversation content. Error and unread changes remain visible through badges.

This coalescer is a performance boundary: inactive chats should not trigger full transcript rebuilds, Markdown/text normalization, display-element conversion, provider brain rendering, or large equality/diff checks.

## Components and Boundaries

### Conversation summary/index model

A compact summary model represents conversations in inactive/list contexts. It should include:

- `conversationId`
- `title`
- `status`
- `hasUnread`
- `hasError`
- ordering fields such as updated time or position

It must not expose transcript text, message arrays, full turn events, context payloads, or provider/tool output details.

### Conversation detail/session model

Existing rich runtime models remain responsible for full chat content. They should be subscribed to by the active chat content area, not by the whole app shell or sidebar. If the active chat changes, the UI detaches from the old detail model and hydrates the new one.

### Active conversation selector

A single active conversation selector decides which conversation is open. Widgets that render full content must check active conversation identity before processing rich messages or turn events. This prevents accidental background rendering in turn text, turn events, provider brain views, and completed history turns.

### Inactive event reducer/coalescer

The inactive reducer processes events for conversations that are not currently active:

- Assistant token deltas keep status as running and set unread when inactive.
- Tool start/finish events may update status or ordering, but do not render tool payloads.
- Error events set `hasError = true` and move status to failed/error.
- Completion events set status to completed and leave unread set if the chat was not opened.

### Rendering guards

Heavy widgets should short-circuit unless their conversation or turn is visible and active. Large text normalization and display-element conversion should be active-chat only.

## Data Flow

1. A runtime event arrives with a conversation/session ID.
2. The app checks whether that conversation is active.
3. If inactive, the event routes through the inactive reducer/coalescer.
4. The reducer updates only compact index fields: title, status, unread flag, error flag, and ordering metadata.
5. The inactive path does not append large text into sidebar-visible state, rebuild completed history turn text, or compute Markdown/display/tool render models.
6. If active, the rich detail/session model receives the full event and visible turn widgets process streamed text and tool events using existing batching and revision optimizations.
7. When switching chats, the old active conversation detaches from rich rendering subscriptions and the new active conversation hydrates detail state from the session/runtime store.
8. Opening a chat clears its unread badge. Error state remains until the underlying session recovers, retries successfully, or otherwise clears the error.

If hydration is slow or data is large, the UI should show a lightweight loading state rather than blocking the app shell.

## Error Handling and Edge Cases

### Background errors

An inactive chat receiving an error sets `hasError = true` and status to failed/error in the compact index. The sidebar shows only an error badge. Full stack traces or event payloads hydrate only when the user opens the chat.

### Unread behavior

Meaningful inactive events set `hasUnread = true`. Opening a chat clears unread for that conversation. Error state is not automatically cleared by opening; it clears only when the runtime/session state indicates recovery or a successful retry.

### Rapid chat switching

Hydration should be cancelable or revision-gated so stale hydration cannot overwrite the newly active chat. Widgets should verify active conversation identity before applying expensive text or render updates.

### Very large accumulated context

Large system/developer prompts, tool logs, transcript history, and session metadata remain outside hot UI state. The UI never computes inactive previews from full accumulated context. If a title is missing, it should use a cheap fallback such as "Untitled chat" instead of scanning transcript text.

### Missing or stale summary data

If compact index data is missing, the UI should show safe defaults: title fallback, neutral status, no unread badge, and no error badge. Stale but cheap summary data is preferable to blocking on full hydration.

### Backpressure and coalescing

High-frequency background events should be batched into periodic summary updates. Error transitions should bypass or flush the batch so the error badge appears quickly.

### Memory safety

Detaching from an active conversation should release UI-only render caches and listeners for that conversation where practical. Persistent transcript/session data can remain in the runtime store, but not in widgets or providers that rebuild frequently.

## Testing and Verification

### Unit tests for compact summaries

- Verify inactive event reduction updates only title, status, unread flag, error flag, and ordering fields.
- Verify assistant stream deltas do not append or expose full text through the sidebar/index model.
- Verify errors set error badge state without hydrating full error payloads.

### Widget/provider tests for inactive rendering

- Build multiple conversations where only one is active.
- Send large or repeated stream events to inactive conversations.
- Assert sidebar/list widgets rebuild from summary metadata only.
- Assert heavy render paths are not invoked for inactive conversations.

### Hydration and switching tests

- Switch from chat A to chat B while both have pending updates.
- Verify old active listeners detach.
- Verify stale updates cannot overwrite the new active chat.
- Verify opening a chat clears unread but preserves error state until actual recovery.

### Performance smoke test

- Simulate several background chats receiving high-frequency events and one active chat streaming.
- Confirm background events are coalesced and do not cause full transcript normalization or rendering.
- Manual acceptance target: no sustained 100% CPU, roughly under 50% CPU during heavy multi-chat streaming, and chat switches under 1 second.

### Regression checks

- Active-chat streaming behavior remains intact.
- Completed history turns display when the chat is active.
- Provider/tool brain views show full details only in active hydrated contexts.

## Implementation Notes

The implementation should focus on the existing Flutter chat/runtime files involved in conversation state, turn streams, turn text, turn events, completed history turns, provider brain views, and runtime chat message/conversation data models. Current batching and revision optimizations should be preserved. The key change is ensuring rich data structures and expensive rendering paths are not part of inactive conversation UI state.

## Approval Status

The design sections for architecture, components and boundaries, data flow, error handling, and testing were reviewed and approved in the brainstorming session.
