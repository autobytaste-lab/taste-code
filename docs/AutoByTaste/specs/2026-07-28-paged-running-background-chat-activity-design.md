# Paged Running Background Chat Activity Design

## Summary

Running background assistant responses should load and display activity in small pages instead of hydrating the full activity history on reopen. The initial conversation load returns only the newest 8 assistant/tool-activity messages for each running assistant response. When the user scrolls upward inside that response's activity stream, the client requests the next older 8-message page and prepends it without disrupting live updates.

This design keeps normal chat messages in the regular conversation flow while treating running assistant/tool activity as a paged stream attached to a stable response/run id.

## Goals

- Reopen or reload a long-running background chat without fetching or rendering the full activity history.
- Show the newest 8 activity messages first for each running assistant response.
- Reveal older activity in 8-message chunks when the user scrolls upward.
- Preserve live newest activity behavior while older pages are available.
- Keep failures in older-page loading local, retryable, and non-fatal to the chat.

## Non-goals

- Redesign the entire chat UI.
- Add global virtualization for every conversation message.
- Summarize or compress old activity.
- Change provider/runtime execution behavior.
- Change completed historical chat storage beyond what is necessary to retrieve older activity pages.
- Add visual styling changes beyond minimal loading and retry affordances.

## User Experience

For each running assistant response, the conversation treats assistant/tool-activity messages as a paged activity stream. On reopen or reload, the UI displays only the newest 8 assistant/tool-activity messages for that running response. User messages and final assistant answer text remain in the regular chat flow and are not part of this paging behavior.

When the user scrolls upward near the top of the currently loaded activity, the app requests one older 8-message page and prepends it. The app does not load or show the full activity history at once. Repeated upward scrolling can reveal older activity one page at a time.

While the assistant is still running, if the user is at or near the newest activity, new assistant/tool-activity messages appear automatically and the view stays pinned to the newest activity. If the user has scrolled upward to inspect older activity, new live activity is appended to state but does not yank the scroll position downward.

## Architecture

The feature adds an explicit paging boundary between runtime API data and the conversation UI.

### Backend/API

Running assistant responses expose activity as a paged activity window:

- initial conversation load includes the newest 8 activity messages for each running assistant response;
- each running response includes paging metadata;
- a dedicated older-activity request fetches the next older page for one assistant response/run.

The paging metadata should include:

- `hasOlderActivity`: whether older activity exists;
- `olderActivityCursor`: cursor for the next older page, or `null` when unavailable;
- `activityPageSize`: default `8`.

The API should return activity pages in oldest-to-newest display order, including the initial newest window. This keeps client prepend and append logic simple and testable.

### Flutter Runtime Model

The Flutter runtime conversation model should represent running activity separately from normal chat text. A running assistant response should include:

- stable assistant response id or run id;
- loaded activity messages in oldest-to-newest order;
- `hasOlderActivity`;
- `olderActivityCursor`;
- older-page loading state;
- older-page retryable error state.

### Flutter UI Components

The conversation UI continues to render normal messages as usual. Running assistant activity is rendered through a focused paged-activity component that owns:

- detecting upward scroll near the oldest loaded activity;
- requesting older pages;
- prepending older activity without duplicates;
- preserving scroll position after prepend;
- keeping live newest activity pinned only when the user is already near the newest end;
- showing a minimal retry affordance for older-page failures.

This isolates responsibilities: API/client models carry paging metadata, runtime state merges pages and live updates, and UI components display and request activity pages for one running response.

## Data Flow

### Initial Load

1. User opens or reloads a project chat.
2. Flutter calls the existing project/chat runtime endpoint.
3. Backend returns the conversation plus, for each running assistant response, only the newest 8 activity messages.
4. Flutter builds conversation state with those newest activity messages already loaded.
5. The UI renders the running assistant response with newest activity visible.

### Older Page Load

1. User scrolls upward near the oldest loaded activity item in a running assistant response.
2. Flutter checks that `hasOlderActivity` is true, no older-page request is already in flight for that response, and `olderActivityCursor` is available.
3. Flutter calls the older-activity endpoint with the response/run id and cursor.
4. Backend returns the next older 8 activity messages plus updated paging metadata.
5. Flutter prepends those older messages to the loaded activity list, deduping by stable message id.
6. Flutter preserves scroll position so the user's viewport does not jump after older content is inserted.

### Live Updates

1. Background runtime polling or streaming receives new activity for the running response.
2. Flutter appends new activity to the newest end of that response's loaded activity.
3. If the user is already near the newest end, the UI stays pinned to newest activity.
4. If the user is reading older activity, the view remains stable while new activity is appended in state.

## Error Handling and Edge Cases

Older activity loading fails softly. If an older-page request fails, the running response keeps showing already loaded activity and exposes a small retry affordance near the top of the stream. The whole conversation is not marked failed.

Paging is idempotent and duplicate-safe. Backend and Flutter treat activity messages as stable-id records. If a live update and an older-page response contain the same activity item, Flutter keeps one copy and preserves chronological order.

Cursor semantics are explicit:

- `olderActivityCursor == null` means there is no request that can currently fetch older activity;
- `hasOlderActivity == false` means the UI should stop trying to load older pages;
- if the backend cannot find the requested response/run, the client stops paging that stream and shows a non-blocking error;
- if a run completes while older paging is in progress, the client merges the result safely and then treats the response as no longer live-appending.

## Testing Plan

### Backend/API Tests

Verify that:

- initial conversation load returns only the newest 8 activity messages for a running assistant response;
- returned activity is in oldest-to-newest display order;
- paging metadata correctly reports whether older activity exists;
- requesting an older page returns the next older 8 without overlapping the newest window;
- cursor exhaustion returns `hasOlderActivity: false`;
- missing or expired run ids fail with a non-fatal client-safe error shape.

### Flutter Model and State Tests

Verify that:

- initial JSON parses into a running response with 8 loaded activity items and paging metadata;
- older pages prepend in chronological order;
- duplicate activity ids are deduped;
- live updates append to the newest end;
- completion of a run preserves loaded activity and stops live paging behavior;
- older-page failures are represented as local retryable state, not whole-conversation failure.

### Flutter Widget and Interaction Tests

Verify that:

- reopening a chat initially shows only newest activity for the running response;
- scrolling upward triggers exactly one older-page request at a time;
- prepending older activity preserves scroll position;
- new live activity auto-scrolls only when the user is already near the newest end;
- if the user is reading older activity, live updates do not yank the scroll position.

## Acceptance Criteria

- A running chat with many activity messages reloads into the newest 8-message activity window.
- The user can reveal older activity in 8-message chunks by scrolling upward.
- The UI never renders the full activity history unless the user has incrementally paged through it.
- Live background activity continues to appear correctly while older pages are available.
- Errors while loading older activity are retryable and do not break the chat.

## Implementation Boundaries

Included scope:

- API/model support for returning only the newest 8 activity messages for running assistant responses;
- cursor-based older-page fetching for one response/run at a time;
- Flutter runtime/client parsing for paged activity metadata;
- Flutter conversation state support for prepending older pages and appending live updates;
- UI behavior for upward-scroll loading, retry, dedupe, and scroll preservation;
- tests for backend paging, Flutter models/state, and relevant widget behavior.

Out of scope:

- broad chat UI redesign;
- completed-history behavior changes unrelated to older activity retrieval;
- global conversation virtualization;
- old-activity summarization or compression;
- provider/runtime execution changes.
