## Fix: Chat conversation displays wrong order/format/incomplete when switching via sidebar

### Root cause
`_chatIsActive` (`taste_code_home_turn_events.dart:5`) compares chat identity with **raw** `chat.id == _activeChatId`, but every other id comparison in the codebase uses `canonicalChatHistoryId(...)`. `canonicalChatHistoryId` strips `.jsonl`/`.json` and `.rot-N`/`.rN` rotation suffixes (e.g. `sess_abc.jsonl` → `sess_abc`). When a chat object's stored id carries a suffix that `_activeChatId` doesn't (or vice versa), `_chatIsActive` returns the wrong answer.

When `_chatIsActive(chat)` wrongly returns `false`, `_applyEventToChat` (line 631-633) routes ALL live events through `_applyInactiveEventToSummary`, which reconstructs the conversation from the summary store instead of the live message stream — producing **wrong format** (summary rendering), **missing messages** (only status/preview kept), and **wrong order** (rebuilt via `_ensureAssistantForChat` appends).

The same raw-`==` bug exists in `_shouldBufferHydrationEvent` (line 8) and `_scrollToBottomIfActive` (`taste_code_home_turn_text.dart:318`), so hydration buffering and scroll tracking also misidentify the active chat.

### Changes

**1. `taste_code_home_turn_events.dart` — fix `_chatIsActive` and `_shouldBufferHydrationEvent` (PRIMARY FIX)**
- Line 5: `_chatIsActive` → compare via `canonicalChatHistoryId(chat.id) == canonicalChatHistoryId(_activeChatId)`.
- Line 8: `_shouldBufferHydrationEvent` → compare via `canonicalChatHistoryId(chat.id)` membership in `_hydratingChatIds` (which already stores canonical ids from `_hydrateProjectChat`).

These two one-line changes fix the core routing bug. All 11 call sites of `_chatIsActive` (lines 43, 129, 166, 174, 196, 208, 213, 625, 631, 929, 942) and the buffer gating at line 614 immediately become correct.

**2. `taste_code_home_turn_text.dart:318` — fix `_scrollToBottomIfActive`**
- Line 318: `chat.id == _activeChatId` → use the `_chatIsActive(chat)` helper (already imported via the `part of` extension) instead of raw `==`, so scroll-to-bottom tracks the correct chat.

**3. `taste_code_home_conversation_state.dart:18-24` — guard the `_activeChat` silent-reassign fallback**
- The fallback loop silently reassigns `_activeChatId` to an arbitrary workspace chat when the active id isn't found, without `setState`. This can cause the UI to render the wrong conversation's messages after a switch.
- Fix: when the canonical active id is non-empty but not found, return `_ensureLocalChat(activate: false)` (or the first workspace chat **without** mutating `_activeChatId`) instead of silently rewriting active state. This preserves the user's intended selection and avoids displaying the wrong chat.

### Why this is sufficient
- Symptom "wrong format" → caused by events hitting `_applyInactiveEventToSummary` instead of the live path; fixed by change #1.
- Symptom "wrong order" → caused by `_ensureAssistantForChat` appending to a chat whose live events were misrouted; fixed by change #1.
- Symptom "not displaying full conversation" → caused by events being dropped/misrouted during hydration replay (`_shouldBufferHydrationEvent` returning false, so events weren't buffered) and the silent active-chat reassignment; fixed by changes #1 and #3.

### Verification
- `cd clients/flutter/tastecode_ui && flutter analyze` — no new warnings.
- `flutter test` — existing widget tests pass (especially `test/vllm_conversation_model_test.dart` and any chat-state tests).
- Manual check: the canonical comparison is consistent with all 20+ existing `canonicalChatHistoryId` call sites, so no behavior changes for chats where raw and canonical ids already match.

### Out of scope (not changing)
- The `_refreshChatDisplayState` race with `_hydrateProjectChat` — lower priority; the cached-path downgrade guard at line 389-409 already protects chats with messages, and this race doesn't explain the wrong-format symptom.
- Backend `chatHistoryVisibleMessages` supersede logic and `tool_result` block serialization — separate concerns; the Flutter-side routing bug is the active source of the reported symptom.
- The debug `debugPrint` statements added in the current uncommitted diff — leave as-is (the user added them for debugging).