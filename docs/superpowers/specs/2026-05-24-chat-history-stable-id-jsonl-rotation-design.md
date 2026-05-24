# Chat History Stable ID JSONL Rotation Deduplication Design

## Goal

Prevent duplicate chat-history rows when one logical chat is represented by multiple physical JSONL files created by rotation, backup, or future file-splitting behavior. The backend API must expose one stable canonical chat ID per logical chat, and Flutter must defensively use the same canonical identity for sidebar state.

## Scope

This design covers both backend and Flutter work:

- Go JSONL persistence/repository grouping for rotated chat families.
- Go WebUI chat history API canonicalization and response deduplication.
- Archive/delete/load compatibility for canonical and rotated IDs.
- Flutter defensive canonicalization for chat history display and state.

It does not introduce a new storage format or migrate existing chat files. Existing `.rot-<digits>` behavior remains supported, and `.r<digits>` support is added.

## Canonical Chat ID Rules

A canonical chat ID is the logical session ID after trimming whitespace and removing only terminal file/rotation suffixes.

Supported physical forms:

```text
<session_id>.jsonl
<session_id>.json
<session_id>.rot-<digits>.jsonl
<session_id>.rot-<digits>.json
<session_id>.r<digits>.jsonl
<session_id>.r<digits>.json
```

Examples:

| Input | Canonical ID |
| --- | --- |
| `chat-a.jsonl` | `chat-a` |
| `chat-a.json` | `chat-a` |
| `chat-a.rot-1778559248735.jsonl` | `chat-a` |
| `chat-a.rot-1778559248735` | `chat-a` |
| `chat-a.r0001.jsonl` | `chat-a` |
| `chat-a.r0001` | `chat-a` |
| `chat-a.r12.jsonl` | `chat-a` |

Suffix stripping must be terminal. For example, `chat.r0001.notes.jsonl` must not canonicalize to `chat` because `.r0001` is not the final stem suffix after extension removal.

## Architecture

Canonical chat identity is backend-owned. The JSONL persistence/repository layer should understand that files like `chat-a.jsonl`, `chat-a.rot-1778559248735.jsonl`, and `chat-a.r0001.jsonl` are one logical chat family. The WebUI API then exposes only canonical chat IDs to clients.

Flutter mirrors the canonicalization rule as a defensive UI/state layer. It should not be the source of truth, but it should prevent duplicate sidebar entries and mismatched state if a stale server, older API path, or edge-case payload returns rotated IDs.

## Backend Design

### Canonicalization helper

Extend the Go canonicalization helper used by chat history code so it:

1. Trims whitespace.
2. Strips a terminal `.jsonl` or `.json` extension.
3. Strips a terminal `.rot-<digits>` suffix.
4. Strips a terminal `.r<digits>` suffix.
5. Returns the trimmed canonical ID.

The helper should not strip non-terminal suffix-like text.

### JSONL repository/session family grouping

The JSONL repository should treat rotated files as a family keyed by canonical ID.

Expected behavior:

- `List` returns one logical session per canonical family, not one row per physical file.
- `Load` can resolve either a canonical ID like `chat-a` or a rotated reference like `chat-a.r0001` where the backing files exist.
- `Archive` applies to every file in the canonical family.
- `Delete` applies to every file in the canonical family.

A family may include any combination of:

```text
chat-a.jsonl
chat-a.json
chat-a.rot-1778559248735.jsonl
chat-a.r0001.jsonl
chat-a.r0002.jsonl
```

If the base file is missing but rotated files exist, the canonical family ID remains `chat-a`.

### WebUI chat history API

`/api/chat-history` should expose one item per canonical chat ID. Summary construction should coalesce records by canonical ID before conversion to API DTOs.

The response must expose:

```json
{ "chatId": "chat-a" }
```

It must not expose rotated IDs as separate entries:

```json
[
  { "chatId": "chat-a" },
  { "chatId": "chat-a.r0001" },
  { "chatId": "chat-a.rot-1778559248735" }
]
```

When multiple physical files produce candidate summaries for one family, the API should keep one canonical item using the newest or most complete available summary according to existing summary ordering semantics. The final DTO `chatId` must be canonical.

Mutation routes should accept canonical and rotated IDs but operate on the whole family. After archive/delete, invalidation should target the canonical family or invalidate the workspace history cache broadly enough that rotated files cannot reappear.

## Flutter Design

Flutter should add or extend a canonical chat ID helper matching the backend rules:

- Trim whitespace.
- Strip terminal `.jsonl` or `.json`.
- Strip terminal `.rot-<digits>`.
- Strip terminal `.r<digits>`.

Use canonical IDs for:

- Sidebar history dedupe.
- Archive/remove tracking.
- Active chat matching.
- Hydration/cache keys where chat IDs key stored UI state.

The displayed and opened `chatId` should remain the canonical ID returned by the API. If an API response still contains rotated variants, Flutter should collapse them to one visible item instead of rendering duplicates.

## Error Handling and Compatibility

Existing `.rot-<digits>` support remains backward-compatible. The `.r<digits>` form is added as another supported rotation suffix.

A corrupt rotated file should not break a valid canonical family. If one or more files in a family can be loaded or summarized, `/api/chat-history` should show one canonical row where existing behavior permits recovery from corrupt rotated files.

Archive/delete should be family-wide regardless of whether the request references `chat-a`, `chat-a.r0001`, or `chat-a.rot-1778559248735`. This prevents hidden rotated files from reappearing in the sidebar after mutation.

## Tests

### Backend tests

Add or extend tests for canonical ID rules:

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

Add API grouping coverage for a fixture family:

```text
chat-numbered-family.jsonl
chat-numbered-family.r0001.jsonl
chat-numbered-family.r0002.jsonl
```

Expected assertions:

- `/api/chat-history` returns exactly one `chat-numbered-family` item.
- It returns no `chat-numbered-family.r0001` or `chat-numbered-family.r0002` items.
- Archive/delete by canonical ID hides or removes the full family.
- Archive/delete by rotated ID also hides or removes the full family.
- Existing `.rot-<digits>` rotated-family tests keep passing.
- Existing corrupt rotated-file behavior keeps passing.
- Active chat behavior still appears once in history.

### Flutter tests

Add or extend tests for:

- Canonical ID helper cases matching backend rules.
- Sidebar dedupe when history contains canonical plus `.r<digits>` and `.rot-<digits>` variants.
- Archive/remove tracking by canonical ID when receiving rotated IDs.
- Active chat matching when active ID and history item ID differ only by rotation suffix.
- Hydration/cache key behavior where practical in the existing test structure.

## Verification

Run backend checks:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/webui -run 'ChatHistory|CanonicalChatHistoryID'
go test ./internal/session/persist/jsonl
```

Run Flutter checks:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui
flutter test
```

A narrower Flutter test target is acceptable if the implementation identifies focused tests covering the changed chat history code.

## Acceptance Criteria

- `/api/chat-history` returns one row per logical chat.
- Rotated JSONL files do not create duplicate sidebar items.
- Canonical `chatId` is stable across rotation.
- Archive/delete removes or hides every file in the rotated family.
- Loading a chat by canonical ID works.
- Loading or mutating by old rotated ID resolves to the canonical family where supported.
- Existing `.rot-<digits>` behavior remains backward-compatible.
- New `.r<digits>` rotation behavior is supported.
- Flutter defensively dedupes and tracks state by canonical ID.
