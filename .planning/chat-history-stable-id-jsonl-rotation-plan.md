# Plan: Stable Chat History IDs and JSONL Rotation Deduplication

## Goal

Prevent duplicate sidebar chat-history rows when one logical chat has multiple JSONL files created by rotation, backup, or future file-splitting behavior.

A logical chat must have one stable identity regardless of how many physical JSONL files exist for it.

## Problem

The sidebar history API can see multiple physical files for the same conversation, for example:

```text
chat-123.jsonl
chat-123.rot-1778559248735.jsonl
chat-123.r0001.jsonl
chat-123.r0002.jsonl
```

If the API or frontend treats each filename stem as a separate `chatId`, the sidebar displays duplicate rows for the same conversation.

## Desired Behavior

All physical files in the same rotated family must resolve to one canonical chat id:

```text
chat-123
```

The API response for `/api/chat-history` should expose only one item:

```json
{
  "chatId": "chat-123",
  "title": "...",
  "preview": "...",
  "messageCount": 8
}
```

It must not expose these as separate sidebar items:

```json
[
  { "chatId": "chat-123" },
  { "chatId": "chat-123.r0001" },
  { "chatId": "chat-123.r0002" },
  { "chatId": "chat-123.rot-1778559248735" }
]
```

## Canonical ID Rules

The canonical chat id is the stable logical id. Filename rotation suffixes are implementation details.

Supported physical filename forms:

```text
<session_id>.jsonl
<session_id>.json
<session_id>.rot-<timestamp>.jsonl
<session_id>.rot-<timestamp>.json
<session_id>.r<digits>.jsonl
<session_id>.r<digits>.json
```

Examples:

| Input | Canonical ID |
|---|---|
| `chat-a.jsonl` | `chat-a` |
| `chat-a.json` | `chat-a` |
| `chat-a.rot-1778559248735.jsonl` | `chat-a` |
| `chat-a.rot-1778559248735` | `chat-a` |
| `chat-a.r0001.jsonl` | `chat-a` |
| `chat-a.r0001` | `chat-a` |
| `chat-a.r12.jsonl` | `chat-a` |

## Backend Implementation Plan

### 1. Extend API canonicalization

File:

```text
go/internal/webui/chat_history_store.go
```

Function:

```go
canonicalChatHistoryID(chatID string)
```

Current behavior strips:

```text
.jsonl
.json
.rot-<digits>
```

Add support for numbered rotation suffixes:

```text
.r<digits>
```

The function should:

1. trim whitespace
2. strip `.jsonl` or `.json`
3. strip `.rot-<digits>` if present
4. strip `.r<digits>` if present
5. return the trimmed canonical id

### 2. Extend JSONL repository family grouping

File:

```text
go/internal/session/persist/jsonl/repository.go
```

Relevant behavior:

- `List` must return logical sessions, not physical files.
- `Load` must load the canonical logical session.
- `Archive` and `Delete` must apply to the full rotated family.

Update the helper logic that currently groups `.rot-<timestamp>` files so it also groups `.rNNNN` files.

A family must include:

```text
chat-a.jsonl
chat-a.rot-1778559248735.jsonl
chat-a.r0001.jsonl
chat-a.r0002.jsonl
```

with logical id:

```text
chat-a
```

### 3. Keep API output stable

File:

```text
go/internal/webui/chat_history_store.go
```

Function:

```go
chatHistorySummaries(...)
```

Ensure summaries are coalesced by canonical id before conversion to `chatHistoryDTO`.

Expected item field:

```json
"chatId": "chat-a"
```

Never expose:

```json
"chatId": "chat-a.r0001"
```

or:

```json
"chatId": "chat-a.rot-1778559248735"
```

### 4. Preserve archive/delete semantics

File:

```text
go/internal/webui/chat_history_handlers.go
```

Routes:

```text
DELETE /api/chat-history/{chatId}
POST   /api/chat-history/{chatId}
```

Behavior:

- Archiving `chat-a` archives all family files.
- Archiving `chat-a.r0001` also archives all family files.
- Archiving `chat-a.rot-1778559248735` also archives all family files.

This prevents hidden rotated files from reappearing in the sidebar after archive/delete.

## Frontend Defensive Plan

The backend should be authoritative, but the Flutter UI should defensively dedupe by canonical chat id.

Relevant files:

```text
clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart
clients/flutter/tastecode_ui/lib/src/components/sidebar_history.dart
clients/flutter/tastecode_ui/lib/src/data/runtime_models_chat.dart
```

Ensure frontend canonicalization also strips:

```text
.jsonl
.json
.rot-<digits>
.r<digits>
```

Use canonical ids for:

- sidebar dedupe
- archive/remove tracking
- active chat matching
- hydration cache keys

The displayed/opened `chatId` should remain the canonical id returned by the API.

## Tests to Add or Keep

### 1. Canonical id unit test

Add or extend a test in:

```text
go/internal/webui/chat_history_latest_test.go
```

Test name:

```go
func TestCanonicalChatHistoryIDStripsRotatedSuffixes(t *testing.T)
```

Cases:

```go
map[string]string{
    "chat-a.jsonl": "chat-a",
    "chat-a.json": "chat-a",
    "chat-a.rot-1778559248735.jsonl": "chat-a",
    "chat-a.rot-1778559248735": "chat-a",
    "chat-a.r0001.jsonl": "chat-a",
    "chat-a.r0001": "chat-a",
    "chat-a.r12.jsonl": "chat-a",
}
```

### 2. Numbered rotation API grouping test

Add to:

```text
go/internal/webui/chat_history_rotated_family_test.go
```

Test name:

```go
func TestChatHistoryAPIGroupsNumberedRotatedSessionFamily(t *testing.T)
```

Fixture:

```text
chat-numbered-family.jsonl
chat-numbered-family.r0001.jsonl
chat-numbered-family.r0002.jsonl
```

Expected assertions:

```go
countHistoryID(body.History, "chat-numbered-family") == 1
countHistoryID(body.History, "chat-numbered-family.r0001") == 0
countHistoryID(body.History, "chat-numbered-family.r0002") == 0
item.ChatID == "chat-numbered-family"
```

### 3. Existing rotated-family tests

Keep and run existing tests in:

```text
go/internal/webui/chat_history_rotated_family_test.go
```

Existing covered behavior:

- `.rot-<timestamp>` family appears once
- corrupt rotated backup does not break valid canonical chat
- archive by rotated id hides the whole family
- active rotated family appears once

## Verification Commands

Run backend tests:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'ChatHistory|CanonicalChatHistoryID'
go test ./internal/session/persist/jsonl
```

If Flutter canonicalization is changed, run the relevant Flutter checks from:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

or the narrower test target if available.

## Acceptance Criteria

- `/api/chat-history` returns one row per logical chat.
- Rotated JSONL files do not create duplicate sidebar items.
- Canonical `chatId` is stable across rotation.
- Archive/delete removes or hides every file in the rotated family.
- Loading a chat by canonical id works.
- Loading a chat by old rotated id still resolves to the canonical conversation where supported.
- Existing `.rot-<timestamp>` behavior remains backward compatible.
- New `.rNNNN` rotation behavior is supported.

## Notes

The repository already contains partial support for rotated-family behavior and tests for `.rot-<timestamp>` files. The main remaining build work is to align all canonicalization and family-matching helpers with the final `.rNNNN` naming design while preserving backward compatibility.
