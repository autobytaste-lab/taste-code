# Plan: Add message ID/timestamp/seq + comprehensive chat-display logging/tracing

## Goal
Make chat conversations display in a stable, correct order on the web UI by giving every message a durable `ID`, a real `CreatedAt`, and a monotonic `Seq` — threaded from the Go source-of-truth (`types.ConversationMessage`) through persistence, the wire DTO, into the Flutter `ChatMessage`. Replace today's fabricated/interpolated timestamps. Add structured logs/traces at every stage of the display pipeline on both Go and Flutter so message flow is observable end-to-end.

---

## Part A — Go: root-struct ID/timestamp/seq

### A1. Extend the source-of-truth struct
**`go/internal/types/message.go:106-110`** — add three fields to `ConversationMessage`:
```go
type ConversationMessage struct {
    ID        string         `json:"id,omitempty"`
    Seq       int64          `json:"seq,omitempty"`
    CreatedAt int64          `json:"createdAtMs,omitempty"` // unix millis, UTC
    Role      MessageRole    `json:"role"`
    Blocks    []ContentBlock `json:"blocks"`
    Usage     *TokenUsage    `json:"usage,omitempty"`
}
```
- Add `func NewMessageID() string` helper in this file using `crypto/rand` (mirroring `toolparser.MakeToolCallID` / gateway `randomToken`), returning e.g. `"msg-" + hex`. Keep it package-local to `types` (smallest blast radius; avoids a new shared package).
- Update constructors (`NewUserText`, `NewAssistant`, `NewAssistantWithUsage`, `NewToolResult*`, `NewSystem`) to mint `ID: NewMessageID()` and `CreatedAt: time.Now().UnixMilli()`. Do **not** set `Seq` here — it's position-derived (see A2).

### A2. Mint Seq centrally at the append funnel
**`go/internal/runtime/conversation.go:503-521`** (`pushSessionMessage`) — the single funnel for runtime appends. Before `r.session.PushMessage(msg)`, backfill identity if missing and assign Seq:
```go
func (r *ConversationRuntime) pushSessionMessage(ctx context.Context, msg types.ConversationMessage) error {
    if msg.ID == "" { msg.ID = types.NewMessageID() }
    if msg.CreatedAt == 0 { msg.CreatedAt = time.Now().UnixMilli() }
    msg.Seq = int64(len(r.session.Messages)) // matches SQLite `ordinal`
    logger.Default().Debug("runtime.message_pushed",
        "chat_id", r.chatID, "session_id", r.session.SessionID,
        "message_id", msg.ID, "seq", msg.Seq, "role", msg.Role,
        "blocks", len(msg.Blocks), "created_at_ms", msg.CreatedAt)
    ... // existing append + repo.AppendMessage
}
```
This is the authoritative mint point; constructors are a backstop for non-runtime sites.

### A3. Non-runtime append sites (backfill)
- **`go/internal/tastecodeapp/web_chat.go:214,224`** (workforce summary, direct struct literal) — mint ID/CreatedAt at construction.
- **`go/internal/runtime/compact.go:236-238`** — rebuilt messages after compaction: re-mint IDs for synthesized system messages, preserve original IDs where messages survive.
- Other append sites (truncation/compaction deletes, transient request copies in `turn_context.go:447`) need no change — they copy/trim existing messages.

### A4. Persistence backends

**JSONL (primary)** — `go/internal/session/session.go`:
- Encode (`renderJSONL:372-383`) and decode (`parseJSONL:451-460`) **auto-flow** via json tags. No code change. Old files load with zero-valued new fields → treated as "legacy" (see A5).
- **Merge key fix**: `go/internal/session/session_control.go:881` `conversationMessageKey` currently keys on `json.Marshal(msg)` (full content). Change to key on `msg.ID` when non-empty, falling back to a content hash for legacy empty-ID messages. Without this, rotated-family dedup breaks.
- **Optional backfill on load** (recommended): in `LoadFromPath` near `session.go:221` (next to `RepairMalformedMessages`), add `backfillLegacyMessageIDs(sess)` that assigns `ID`+`Seq` (by position) + `CreatedAt` (from session bounds) to messages missing them. This makes the whole store consistent after first load.

**SQLite** — `go/internal/session/persist/sqlite/repository.go`:
- Bump `schemaVersion` 1 → 2 (`:25`).
- Add migration in `applySchema`/migrate path: `ALTER TABLE session_messages ADD COLUMN id TEXT DEFAULT ''` and `ADD COLUMN seq INTEGER DEFAULT 0`. (`created_at_ms` already exists.)
- `insertMessage` (`:820-836`): add `id`, `seq` columns/params.
- `loadMessages` (`:762-783`): `SELECT id, seq, role, blocks_json, usage_json, created_at_ms ... ORDER BY ordinal`, populate `ConversationMessage.ID/Seq/CreatedAt`.

**Postgres** — `go/internal/session/persist/postgres/repository.go`: mirror SQLite changes (`schemaVersion:23`, schema`:107`, `insertMessage:814`, `loadMessages:747`).

**Badger** — `go/internal/session/persist/badger/repository.go`: add `ID string` and `Seq int64` to the `messageRecord` DTO (`:83-88`); update construction (`:333,:370`) and decode (`:645,:671`). `CreatedAtMS` already present.

### A5. Wire DTO to the UI
**`go/internal/webui/api_types.go:679-688`** — add to `chatMessageDTO`:
```go
type chatMessageDTO struct {
    ID      string `json:"id,omitempty"`
    Seq     int64  `json:"seq,omitempty"`
    CreatedAt string `json:"createdAt,omitempty"`  // existing, now real
    ... // existing fields unchanged
}
```
**`go/internal/webui/chat_history_store.go`**:
- `chatMessageDTOFromConversationMessage` (`:1131`): populate `dto.ID = message.ID`, `dto.Seq = message.Seq`.
- `chatMessagesFromSessionWithBounds` (`:1050`): use `message.CreatedAt` (real, when non-zero) for `applyChatMessageTimestamp`; keep `syntheticChatMessageTimes` only as a fallback for legacy messages with zero `CreatedAt`. This replaces the fabricated interpolation with real timestamps.
- After building the `messages` slice, optionally sort by `Seq` ascending (stable) so windowed/rotated families are always in canonical order regardless of file load order. Keep current behavior as the tiebreak.

---

## Part B — Go: comprehensive logging/tracing

Use the existing `logger.Default()` / session-scoped `*logger.Logger` (`ForSession`) with dotted event names + slog KV args. Add structured logs at:

1. **Message creation** (`runtime/conversation.go:pushSessionMessage`) — `runtime.message_pushed` (drafted above).
2. **Persistence append** — each backend's `AppendMessage`: `persist.message_appended` with `backend`, `session_id`, `message_id`, `seq`, `ordinal`.
3. **DTO build / history load** — `webui/chat_history_store.go:chatMessagesFromSessionWithBounds`: `webui.chat_messages_built` with `chat_id`, `visible_count`, `returned_count`, `min_seq`, `max_seq`, `legacy_count` (how many had zero CreatedAt).
4. **History handler** — extend existing `webui.chat_history_handler_start`/`_list_success`/`_detail_success` (`chat_history_handlers.go`) with `min_seq`/`max_seq`/`message_count`.
5. **Stream publish** — `webui/turn_event_hub.go:Publish`: `webui.stream_event_published` with `chat_id`, `seq` (event seq), `type`, `turn_id`.
6. **Stream subscribe/emit** — `webui/turn_handlers.go:handleChatTurnStream` / `runChatTurn`: `webui.chat_turn_started` (already exists — extend with `after_seq`), `webui.stream_event_emitted` per flushed batch, `webui.chat_turn_completed` (extend with `final_message_id`, `final_message_seq`).
7. **Display-state projection** — `webui/chat_display_state.go`: `webui.display_state_projected` with `chat_id`, `tail_count`, `loaded_through_seq`.

All new logs use `Debug` level by default (high volume), with the existing `Info`-level turn lifecycle logs extended. Per-session logs go to `logs/sessions/<id>/tastecode.jsonl` via `ForSession` where a session context is available.

---

## Part C — Flutter: parse + propagate id/seq, seq-aware ordering

### C1. Extend `ChatMessage`
**`clients/flutter/tastecode_ui/lib/src/data/runtime_chat_message.dart`**:
- Add fields `final String id;` and `final int seq;` (plus keep `startedAt`).
- Add optional params `String? id` and `int? seq` to both `ChatMessage.user` and `ChatMessage.assistant` constructors, defaulting to `''` / `0` (so the ~25 transient status/error message call sites need no changes).
- Add a `markTurnDone`-adjacent helper or accept `seq` updates if the live turn learns its seq mid-stream (see C3).

### C2. Parse from backend DTO
**`runtime_project_chat_models.dart`**:
- `ProjectChatMessage` (`:148`): add `final String id;` and `final int seq;` fields.
- `fromJson` (`:163`): parse `id: _string(json['id'])`, `seq: _int(json['seq'])` alongside existing `createdAt` parsing.
- `toChatMessage` (`:207-278`): pass `id: id, seq: seq` into the three `ChatMessage.user`/`.assistant` call branches.

### C3. Live turn path
**`taste_code_home_turn_stream.dart:401-417`**: when creating the user+assistant pair, no backend seq is known yet — leave `seq: 0`, `id: ''` (the backend will assign; on history refresh the real values arrive). Optionally stamp the first `RuntimeEvent.seq` onto the assistant when the first event arrives, for live-order correlation.
**`taste_code_home_turn_text.dart:285`** (`_ensureAssistantForChat`) and **`runtime_chat_display_state.dart:199`** (`ChatDisplayTurnState.toChatMessage` — this DTO already carries `seq` at `:170`): propagate `seq` into the constructed `ChatMessage`.

### C4. Seq-aware ordering (the core fix)
**`runtime_chat_conversation.dart:113-126`** `insertChatMessageInDisplayOrder` — extend comparison:
- If both messages have `seq > 0`: compare by `seq` (ascending). Tiebreak on `startedAt`.
- If either has `seq == 0` (legacy/live): fall back to current `startedAt` comparison.
**`runtime_project_chat_models.dart:135-146`** `orderProjectChatMessagesForDisplay` — replace the no-op with a stable sort by `seq` when all messages have `seq > 0`; otherwise preserve backend order (current behavior). Update the comment.

### C5. Flutter logging — `message-trace`
Clone the existing `_recordToolTrace` template (`taste_code_home_turn_text.dart:395-437`) into a `_recordMessageTrace` helper that emits a `message-trace phase=... seq=... chat=... role=... id=...` line via `unawaited(_writeUiLog(...))`. Call it at:
- Stream open / first event received (`taste_code_home_turn_stream.dart`)
- User message appended, assistant message appended (`:428-430`)
- Each event applied to active assistant (`taste_code_home_turn_text.dart` apply functions)
- History hydration start/complete (`taste_code_home_chat_history.dart`)
- `insertChatMessageInDisplayOrder` / `replaceRefreshedActiveAssistantMessage` (reorder events)
- Render / display-state refresh

Each line carries `seq`, `chat`, `id`, `role`, `phase` — matching the existing `tool-trace` format so both are greppable in `~/.tastecode/ui/logs.log`.

---

## Part D — Tests

### Go
- Extend `go/internal/runtime/sqlite_store_test.go` and `storage_status_test.go`: assert `ID`/`Seq`/`CreatedAt` round-trip through SQLite; legacy `schemaVersion=1` DB upgrades cleanly.
- Add a JSONL test: load a legacy session file (no new fields) → backfill assigns IDs/seqs → round-trips.
- Add/extend a `chat_history_store` test asserting DTO `id`/`seq` populated and ordering by seq across a rotated family.

### Flutter
- `runtime_models_test.dart` group `'chat conversation restore ordering'` (`:50`): update `'ProjectChatConversation preserves backend/live message order'` and add a seq-based ordering case.
- `widget_test.dart`: update `'slower history hydration cannot replace newer active chat'` (`:1434`) and `'opening saved chat history renders saved messages'` (`:1391`) to account for seq; add an assertion that messages render in seq order when timestamps tie.
- Any fake `_StreamingTurnClient`/`_ChatHistoryClient` that builds `chatMessageDTO`/`ProjectChatMessage` JSON: add `id`/`seq` to fixtures.

---

## Execution order
1. **A1–A2** (struct + central mint) — unblocks everything.
2. **A4** persistence (JSONL merge-key fix + backfill; SQLite/Postgres/Badger schema) — protects data integrity.
3. **A5** wire DTO + real timestamps.
4. **C1–C4** Flutter model + ordering.
5. **B + C5** logging/tracing on both sides.
6. **D** tests throughout (write each test alongside its change).

## Risk notes
- **Merge-key change** (A4) is the highest-risk data-integrity change — covered by rotated-family tests.
- **Schema migration** (A4 SQLite/Postgres) is additive (`ALTER TABLE ... ADD COLUMN` with defaults) and reversible; old binaries reading new DBs ignore the columns.
- **New logs are Debug-level** to avoid flooding Info; turn lifecycle logs stay Info and only gain fields.
- Legacy sessions (no ID/seq/CreatedAt) keep working via fallbacks: synthesis for timestamps, position-based seq on load, content-hash merge key.