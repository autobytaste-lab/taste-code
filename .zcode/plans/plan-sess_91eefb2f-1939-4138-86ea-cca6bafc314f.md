# Fix: Chat conversation displays user messages out of chronological order

## Root cause
All message-ordering comparators (Go backend + Flutter) treat backend `seq` as the **primary** sort key and ignore the real send-time `createdAt`/`startedAt` whenever `seq > 0`. `seq` reflects **append/write order**, not the visible turn timeline — for vLLM/OpenAI-compatible sessions and rotated history, an assistant reply written before the user-prompt row gets a *lower* seq and renders *above* the prompt that produced it. The Go test `TestChatMessageDTOSeqChronologicalOrderBeatsCreatedAt` explicitly pins this inversion.

**The fix is safe:** investigation confirmed that in the current Go runtime a user message's `CreatedAt` is stamped at send time (in `NewUserText`, before streaming) while the assistant's is stamped post-stream (in `pushSessionMessage`). So `user.CreatedAt ≤ assistant.CreatedAt` always holds — a timestamp-first comparator correctly restores chronology, with `seq` retained as the deterministic tie-breaker (preserving the equal-seq insertion-order invariant that keeps assistant activity+final rows together).

## Change strategy
Flip priority from **seq-first → timestamp-first** in every comparator, with `seq` as the deterministic tie-breaker, and always preserve stable insertion order for full ties. Keep all existing equal-seq / stable-order invariants.

## Files to change

### 1. Go backend
**`go/internal/webui/chat_history_store.go`** — `chatMessageDTOLess` (lines 1223–1248):
- Parse both `CreatedAt`. If both parse and differ → order by `Before`.
- Else if both have non-zero `seq` that differ → order by seq.
- Else prefer the row that has a timestamp over one that doesn't; final tie returns false (stable).
- Update the surrounding sort comment (lines 1201–1206) to match the new behavior (the comment already *describes* timestamp-first; the code will now match it).

**`go/internal/webui/chat_message_dto_test.go`**:
- Update `TestChatMessageDTOSeqChronologicalOrderBeatsCreatedAt` (lines 81–113) to assert the new **chronological** order: `first prompt` → `first answer` → `second prompt` (rename to `...RespectsCreatedAtOverSeq`). Keep `TestChatMessageDTOSeqSortOrder` (lines 55–79) — it uses messages with no timestamps, so seq still wins there. Add a new test asserting timestamps beat seq when both are present.

### 2. Flutter data layer (live + display-state path)
**`clients/flutter/tastecode_ui/lib/src/data/runtime_chat_conversation.dart`**:
- `_chatMessageShouldComeBefore` (lines 525–536): compare by `startedAt` first when both have authoritative chronology, fall back to seq, else preserve order. (Determines whether a message is authoritative by its `seq`/id presence: live `seq=0` messages already use `startedAt`; persisted rows with `seq>0` should now also prefer `startedAt` since backend `startedAt` is now reliable.)
- `normalizeChatMessagesForStableDisplay` (lines 396–427): in the all-sequenced branch, sort by `startedAt` first, then `seq`, then insertion index. Keep the mixed-branch adjacent assistant↔user repair logic intact.
- `chatMessageOrderSummary` / `ChatMessageOrderSummary.inDisplayOrder` (lines 308–348): `inDisplayOrder` currently only counts `seqInversions`. Change it to also treat a `timeInversion` between adjacent authoritative-chronology messages as out-of-order, so the render-time guard in `taste_code_home_content.dart` re-sorts when needed.
- Update doc comments on `insertChatMessageInDisplayOrder` (lines 379–386) and the `seq` field doc in `runtime_chat_message.dart:222-226` to describe timestamp-first ordering.

### 3. Flutter data layer (loaded history path)
**`clients/flutter/tastecode_ui/lib/src/data/runtime_project_chat_models.dart`**:
- `orderProjectChatMessagesForDisplay` (lines 347–401): in the `allSequenced` branch, sort by `createdAt` first (when both have `hasChronologyTimestamp`), then `seq`, then index. Equal-seq preservation comment still applies within the same timestamp bucket.
- `_projectChatMessagesInPagedActivityDisplayOrder` (lines 114–150) in `runtime_chat_message.dart`: same change (already does seq-then-createdAt; flip to createdAt-then-seq when `allChronological`).

### 4. Flutter render layer
**`clients/flutter/tastecode_ui/lib/src/app/taste_code_home_content.dart`** — `_conversationMessagesInDisplayOrder` (lines 619–631): no code change needed beyond the `inDisplayOrder` fix above (it already calls `compareChatMessagesForDisplayOrder` when the summary says out-of-order, and that comparator now uses timestamp-first). Verify it triggers correctly.

### 5. Tests
**`clients/flutter/tastecode_ui/test/chat_message_ordering_test.dart`**:
- Update `orders by seq when both messages have non-zero seq` (lines 11–20) → now orders by `startedAt` when timestamps differ; keep a variant that confirms seq is the tie-breaker when timestamps are equal.
- Update `sorts by seq when all messages have non-zero seq` (lines 186–211) → since all rows also have chronology timestamps, now sorts chronologically. Adjust expected order or make timestamps equal to retain a seq-tiebreak assertion.
- `2 sorts rotated Badger segments by seq before display` (lines 948–963): rows share the same default `createdAt`, so seq remains the tie-breaker — verify it still passes (likely no change).
- Keep `preserves backend order for duplicate seq turn-boundary rows` (lines 67–85) and the `keeps retained tool activity above live streaming text` test — they rely on equal-seq/equal-timestamp stability which is preserved.
- Add a new test mirroring the Go fix: all messages have seq and real timestamps where seq disagrees with chronology → expect chronological order.

## Invariants preserved (no regressions)
- Equal-seq rows (assistant activity + final within a turn) keep insertion order — seq remains the tie-breaker within an equal-timestamp bucket.
- Same-timestamp rows fall back to seq, then insertion index (stable sort).
- Mixed/legacy (some seq=0) history path unchanged.
- Live optimistic messages (`seq=0`) already sort by `startedAt` — behavior unchanged.
- Backend DTO carries only one `createdAt` (no prompt-specific field needed); investigation confirmed it's send-time for user rows, so it's authoritative.

## Verification
- `cd go && go test ./internal/webui/... ./internal/runtime/...`
- `cd clients/flutter/tastecode_ui && flutter test test/chat_message_ordering_test.dart test/completed_history_worked_card_test.dart`
- Manually: open a saved multi-turn chat and confirm user prompts appear before their assistant replies in send-time order.