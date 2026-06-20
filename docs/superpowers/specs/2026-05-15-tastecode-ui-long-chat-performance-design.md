# TasteCode UI Long Chat Performance Design

Date: 2026-05-15

## Summary

Improve `tastecode_ui` performance for very long conversations and multiple large chats without visibly redesigning the conversation UI. The first pass prioritizes Flutter desktop/macOS and Flutter web/browser.

The design uses a conservative adaptive performance layer. It keeps the familiar chat experience, but changes how much detail is kept hydrated, when rich rendering is allowed, and how aggressively the UI responds to streaming updates under pressure.

## Goals

- Keep long completed conversations scrollable and usable.
- Keep active streaming readable and responsive when retained chat text is large.
- Keep chat switching fast by avoiding unbounded full-detail hydration.
- Prevent memory and CPU pressure from growing without bounds as more chats are opened.
- Preserve existing rich rendering after turns complete, including markdown, Mermaid, tool details, artifacts, asks, context notices, and workforce updates.

## Non-goals

- Redesign the conversation UI around pages, chapters, or a new browsing model.
- Remove rich message rendering.
- Change runtime event semantics or persistence formats unless an implementation plan later proves a small compatibility change is necessary.
- Optimize mobile/iOS as the primary target in this first pass.

## Architecture

Add a conservative **Chat Performance Layer** around the existing `tastecode_ui` conversation architecture. The layer separates four concerns that currently interact during long chats:

1. **Conversation data retention**
   - Full message details are kept for active and recently used chats.
   - Inactive large completed chats can drop full detail data from memory while preserving summaries.
   - Reopening an evicted chat rehydrates detail from the existing persistence path.

2. **Visible rendering**
   - The conversation surface should build only visible or near-visible message widgets when possible.
   - Offscreen historical turns remain part of the conversation model but avoid expensive rebuilds during streaming or chat switching.

3. **Rich content rendering**
   - Markdown, Mermaid, tool details, artifact previews, and activity summaries are treated as expensive views.
   - During high-pressure active streaming, the latest assistant turn renders as lightweight plain/selectable text.
   - Once the turn finishes, the completed message upgrades through the existing rich rendering path.

4. **Pressure-based policy**
   - A pure policy helper computes pressure from existing diagnostics and conversation state.
   - The policy decides when to defer rich rendering, evict inactive hydrated details, slow flush cadence, and record pressure diagnostics.

## Components

### `ChatPerformancePolicy`

A pure Dart helper that classifies chat pressure. Suggested pressure classes:

- `normal`
- `longConversation`
- `streamingHighPressure`
- `multiChatPressure`

Inputs should come from existing or extended `ChatPerformanceSnapshot` fields:

- message count,
- retained text characters,
- active assistant text characters,
- pending stream text characters,
- hydrated conversation count,
- cached summary count,
- visible message estimate,
- markdown/rich block estimate,
- running/background chat count if available.

The policy does not mutate UI state. It answers questions such as:

- Should active streaming use cheap plain rendering?
- Should rich rendering be deferred?
- Should inactive details be evicted?
- Should stream text flush cadence be relaxed?

### Adaptive conversation detail cache

Extend the existing `ConversationStore` and detail cache behavior with an LRU-style budget.

Retention priority:

1. active chat,
2. running chats,
3. chats with queued inputs or pending asks,
4. recently viewed chats,
5. smaller chats.

Eviction candidates:

1. inactive,
2. completed,
3. large retained-text footprint,
4. least recently used.

Eviction removes full hydrated details from memory but leaves summaries intact. If persistence is unavailable or rehydration would be unsafe, the cache should keep details in memory and degrade performance safely rather than risking data loss.

### Cheap streaming renderer

For the active assistant turn, when policy detects high pressure:

- keep appending raw text to the assistant message model;
- render latest assistant text through a cheap plain/selectable text path;
- defer markdown parsing, Mermaid webviews, tool-rich widgets, and artifact previews for that streaming message;
- restore the existing rich rendering path after `turnDone`.

This mode is display-only. It must not drop text, reasoning, tool events, asks, notices, finish reasons, or workforce updates.

### Lazy/rich render boundaries

Older messages and expensive blocks should avoid unnecessary recomputation and widget construction. Existing render helpers can be adjusted so active streaming updates do not force old markdown, Mermaid, tool detail, or artifact widgets to rebuild when their underlying message data has not changed.

### Diagnostics and tests

Expand `ChatPerformanceProbe` and tests to verify bounded behavior. Diagnostics should include:

- active and inactive event counts,
- active conversation revision count,
- message build count,
- rich/markdown pressure samples,
- hydrated detail count,
- detail evictions and rehydrations,
- cheap streaming render activations,
- scroll throttling and skipped autoscroll counts.

## Data Flow

### Active streaming

Runtime events continue through `_streamTurnWithConnectionRetry` and `_applyEventToChat`.

Text events remain buffered in `_pendingAssistantText`. Before flushing, the UI computes a `ChatPerformanceSnapshot` and evaluates `ChatPerformancePolicy`.

Normal pressure:

- append text,
- notify active conversation revision,
- render using current rich behavior.

High streaming pressure:

- append text to the assistant message model,
- mark the active assistant display as cheap streaming render,
- notify only the active conversation surface as narrowly as current architecture allows,
- render latest assistant output as plain text,
- avoid rich rebuilds for the streaming text path,
- throttle scroll-to-bottom and only follow output if the user is near the bottom.

Turn completion:

- flush pending text,
- mark the turn done,
- clear cheap streaming mode,
- allow one rich render upgrade for the completed assistant message.

### Chat switching

Summaries remain immediately available. When a user switches chats:

- if detail is cached, show it immediately;
- if detail was evicted, show a lightweight loading state and rehydrate from persistence;
- after hydration, update recency and evict lower-priority details if over budget.

### Background chats

Inactive running chats update summaries and statuses without forcing full active conversation rebuilds. Running inactive chats remain protected from detail eviction. Completed inactive large chats become first-choice eviction candidates.

## Error Handling and Edge Cases

### Rehydration failures

If rehydration fails, keep the summary visible and show an inline retryable error in the conversation area. Do not remove the chat from the sidebar.

### Protected chats

Never evict details for:

- the active chat,
- a busy chat,
- a chat with queued inputs,
- a chat waiting for an ask or permission answer.

### Streaming correctness

Cheap streaming mode must preserve all underlying data. Rich rendering after completion must use the same data path as current completed assistant messages.

### Scroll behavior

Autoscroll follows output only when the user is near the bottom. If the user scrolls away, streaming must not force the viewport down. Repeated immediate scroll requests should be throttled under pressure.

### Cache fallback

If persistence or rehydration is not available, the cache must skip eviction for affected details and record diagnostics. Performance may degrade, but navigation and data integrity remain safe.

## Testing and Acceptance

### Unit/model tests

Cover `ChatPerformancePolicy` for:

- short normal chats,
- long retained text,
- high-pressure active streaming,
- too many hydrated chats,
- multiple running/background chats.

Cover adaptive detail cache behavior:

- active chat is never evicted,
- running and queued chats are never evicted,
- inactive large completed chats are evicted first,
- summaries remain available after detail eviction,
- switching back can request detail rehydration.

### Widget tests

Cover:

- high-pressure active streaming uses cheap/plain rendering,
- completed assistant turns upgrade back to rich rendering,
- inactive chat updates do not rebuild the active message list unnecessarily,
- long conversation rendering keeps visible message builds bounded where the framework allows,
- scroll-to-bottom requests are throttled during streaming.

### Acceptance criteria

For desktop/macOS and web/browser:

- typing remains responsive while a large active chat is visible;
- streaming text remains readable and avoids heavy stutter under retained-text pressure;
- scrolling a completed long conversation remains usable;
- switching among large chats does not keep every full detail hydrated forever;
- CPU and memory pressure are bounded by adaptive cache and deferred rich rendering;
- existing rich content still works after turns complete.

## Implementation Constraints

- Keep the first pass conservative and visually familiar.
- Prefer pure policy and model tests before widget integration.
- Use existing `ConversationStore`, `ChatConversation`, `ChatPerformanceProbe`, and stream event code paths where possible.
- Avoid unrelated refactors.
- Preserve current behavior under normal pressure.
