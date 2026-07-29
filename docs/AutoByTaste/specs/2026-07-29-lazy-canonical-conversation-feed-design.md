# Lazy Canonical Conversation Feed Design

Date: 2026-07-29

## Summary

The conversation screen will use one canonical chronological feed for all rendered chat items. This feed will be used whether a conversation was opened normally, resumed from background execution, or is actively running. The screen will load the newest page first, attach to live updates, and lazily load older pages as the user scrolls upward. All paged data and live updates will pass through one merge path that deduplicates by stable item id and keeps display order deterministic.

## Goals

- A background-running conversation opened in the main chat must display the same way as a normal conversation.
- The newest and live content should appear quickly without loading the full conversation history.
- Older history should load lazily as the user scrolls near the top.
- All visible items should display in chronological order, oldest to newest.
- Flutter UI should have one canonical rendered feed state for a conversation.
- Reconnects, retries, finalization, and overlapping pages/live events must not create duplicate messages or tool events.
- Large conversations should avoid initial-load lag from fetching or rendering too much data at once.

## Non-goals

- Redesigning the visual appearance of chat bubbles, markdown, or tool cards beyond what is needed to render canonical feed items.
- Building a fully new backend conversation storage model before improving the Flutter behavior.
- Prefetching all conversation history on open.
- Adding global/background conversation notifications outside the current conversation screen.

## Recommended Approach

Use a Flutter-side canonical ordered feed now, backed by paged backend data plus live events. Shape the feed item and repository boundary so the backend can later expose one unified chronological feed endpoint without changing the conversation widgets again.

This approach gives the immediate behavior needed for background-running conversations while keeping the code ready for a cleaner backend contract later.

## Architecture

The conversation screen will treat every conversation as a single chronological feed. The same feed pipeline will be used for normal foreground chats, resumed background chats, and active running turns.

Flutter will own one canonical in-memory model for the visible conversation, such as `ConversationFeedState`. It will contain:

- ordered conversation items,
- paging cursors for older or newer data,
- loading state,
- live connection and running-turn state,
- a dedupe index keyed by stable item ids.

When a user opens a background-running conversation, Flutter will:

1. load the newest page first,
2. render it immediately,
3. subscribe or attach to live updates for that conversation,
4. merge live events into the same canonical feed,
5. lazily load older pages only when the user scrolls near the top.

Completed messages, assistant streaming or running activity, tool calls, tool results, status markers, and error markers will pass through the same merge path. That merge path is responsible for dedupe, chronological ordering, and replacing or updating temporary running items when finalized versions arrive.

There will be no separate background-chat rendering path. A background conversation is a conversation feed composed from persisted pages and live updates.

## Components and Boundaries

### Feed item model

Flutter will create or formalize one feed item abstraction for everything rendered in the conversation list:

- user message,
- assistant message,
- assistant streaming or running text,
- tool call,
- tool result,
- status or loading marker,
- error marker.

Each feed item will have:

- a stable id,
- a conversation id,
- a chronological ordering key,
- a type or kind,
- enough render data for the conversation UI.

The UI will not decide whether an item came from background mode, active mode, persisted history, or live events. It will render feed items.

### Feed controller and merger

A dedicated feed controller will own:

- loaded pages,
- live event merges,
- dedupe by id,
- chronological sorting,
- older-page cursors,
- loading and error state.

This prevents conversation widgets, markdown widgets, tool parsing, and page widgets from keeping independent partial message state.

### Repository and API boundary

The data layer will expose operations equivalent to:

- load newest conversation feed page,
- load older feed page before a cursor,
- subscribe or attach to active-turn/live updates.

If the backend does not yet provide a perfect unified feed endpoint, the repository will adapt existing message and activity endpoints into feed items. This keeps backend limitations out of the widget layer.

### Renderer widgets

The conversation list will mostly render canonical state:

- watch the canonical feed state,
- build list items in chronological order,
- trigger older-page loading near the top,
- keep the live bottom tail responsive.

Individual message widgets will render feed items. They will not maintain duplicate copies of conversation history.

## Data Flow

When opening a conversation that may have been running in the background, the screen will use this flow.

### 1. Open conversation

Initialize one canonical feed state for the conversation id. Clear any previous screen-local state for another conversation. Do not create separate background-message state.

### 2. Load newest page first

Request the newest page of feed data. Render it immediately. The newest page should include the latest completed messages and any persisted running-turn activity available from the backend.

### 3. Attach to live updates

If the conversation has an active turn, subscribe to live activity for that conversation id. Live updates enter the same merge function as paged data. If a live item already exists from persisted activity, update or replace it instead of adding a duplicate.

### 4. Lazy-load older data

When the user scrolls near the top, request the older page before the current oldest cursor. Merge that page into the same canonical feed. Keep items sorted oldest-to-newest for display. Avoid fetching the full history upfront.

### 5. Finalize active turn

When the backend sends final assistant message data, the feed merger reconciles it with the running assistant item. Temporary streaming or running content is either replaced by the final item or marked finalized under the same stable identity. Tool activity remains in chronological position without duplication.

## Ordering and Identity Rules

Every rendered item needs a stable identity. The id should be stable across initial page loads, older page loads, live replay, reconnects, and final persisted records.

The feed merger will apply these rules:

1. If an incoming item has the same stable id as an existing item, update the existing item instead of inserting a new one.
2. If a finalized assistant message corresponds to a running assistant item, prefer the finalized persisted message as canonical.
3. If timestamps or sequence values tie, use deterministic secondary ordering such as type priority and stable id.
4. Keep display order oldest-to-newest after every merge.
5. Keep dedupe and ordering in the feed controller, not in renderer widgets.

## Error Handling and Edge Cases

### Loading errors

If loading the newest page fails, show a retry state in the conversation area instead of an empty broken chat. If loading an older page fails, keep the visible feed intact and show a small inline retry marker near the top. Older-page errors must not interrupt the live bottom tail.

### Live reconnects

If live updates disconnect while a turn is running, the UI should show a subtle reconnecting or syncing state, then reload the newest page after reconnect. Replayed live events and refetched page items must go through the same dedupe path, so reconnects cannot create duplicates.

### Ordering conflicts

If two items arrive with the same timestamp or sequence, ordering must be deterministic using a secondary key such as item type priority and stable id. This prevents visual jumping between rebuilds.

### Finalization conflicts

If a running assistant item and a final assistant message both appear, the merger should prefer the finalized persisted message as canonical. The running item should be updated or replaced, not shown alongside the final response.

### Memory limits

The initial implementation should avoid unbounded UI growth. It can keep loaded pages for the current screen session, but it must not prefetch all history. If needed later, list virtualization or page eviction can be added behind the same feed controller boundary.

## Testing Plan

### Flutter unit and model tests

Add tests around the feed merger or controller:

- newest page loads into an empty feed,
- older page prepends without incorrect reordering,
- live event merges into an existing paged item by stable id,
- replayed live event does not duplicate,
- final assistant message replaces or finalizes a running assistant item,
- mixed completed messages, tool activity, and live assistant text remain chronological.

### Flutter widget tests

Add conversation screen tests for:

- opening a background-running conversation shows newest and live messages first,
- scrolling near the top triggers older-page loading,
- older-page loading error shows inline retry without clearing visible messages,
- live updates continue to appear while older history is loading,
- duplicate backend and live data is rendered once.

### Backend and API tests

If backend changes are needed, add tests for:

- newest-page endpoint returns latest items with stable ids and cursors,
- older-page endpoint returns deterministic chronological slices,
- active-turn activity can be fetched after background execution,
- repeated or reconnected requests do not produce duplicate logical items.

## Acceptance Criteria

The work is complete when:

- a background-running conversation opened in the main chat looks like a normal conversation,
- newest and live content appears quickly without loading all history,
- older history loads lazily as the user scrolls upward,
- all visible items render oldest-to-newest,
- Flutter has one canonical rendered feed state for the conversation,
- duplicate messages and tool events do not appear after reconnects, refreshes, or finalization,
- large conversations avoid initial-load lag from fetching or rendering too much at once.
