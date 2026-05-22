# Chat History Rotated Family API Design

## Goal

Make `/api/chat-history` backend-correct so it never returns duplicate rows for the same logical chat/session family, including rotated session files. The Flutter sidebar may keep defensive dedupe logic, but saved chat history correctness should originate from the Go API.

## User-facing behavior

When a user archives a non-running saved/history chat while another chat is actively running:

- The archived item disappears from the project chat history sidebar.
- The active running chat stays selected and visible.
- Other sidebar items do not rotate into duplicate entries.
- Rotated session snapshots do not appear as separate chats.
- Saved/local duplicate rows for the same logical chat collapse to one visible row.

A currently running chat remains non-archivable; the existing `chat is running` behavior should stay unchanged.

## Scope

In scope:

- Guarantee that `GET /api/chat-history` returns at most one row per logical session family.
- Treat canonical and rotated files as one family, for example:
  - `abc123.jsonl`
  - `abc123.rot-1778559248735.jsonl`
  - `abc123.rot-1778559250000.jsonl`
- Return the canonical logical chat ID for the family, such as `abc123`.
- Make single-chat archive requests canonicalize rotated IDs before resolving them.
- Ensure archive-by-canonical or archive-by-rotated-ID hides the whole family from later history lists.
- Keep Flutter dedupe/archive filtering as a safety net for local live-chat merge behavior.

Out of scope:

- Redesigning the sidebar UI.
- Adding new archive UX.
- Changing archive storage format unless existing storage cannot hide whole families.
- Reworking unrelated session persistence APIs.
- Changing active streaming behavior for running chats.

## Architecture

The fix belongs in the Go chat-history/session persistence path before data reaches Flutter.

`/api/chat-history` reaches `Server.chatHistorySummaries(...)`, which uses:

- `s.chatHistoryRepository(...)`
- `repo.List(...)`
- optional `repo.Load(...)`
- `chatHistoryDTOFromSummary(...)` / `chatHistoryDTOFromSession(...)`

The API should group session summaries by logical ID either at the repository listing boundary or immediately after repository listing. This keeps backend API output stable for every client while allowing Flutter to retain defensive local merge logic.

### Logical ID canonicalization

Add or reuse a Go helper that maps persisted session identifiers to a logical chat ID:

- `chat-id.jsonl` -> `chat-id`
- `chat-id.json` -> `chat-id`
- `chat-id.rot-123.jsonl` -> `chat-id`
- `chat-id.rot-123` -> `chat-id`

The helper must trim whitespace and ignore malformed rotation suffixes that do not match `.rot-<digits>`.

### Family grouping

After listing persisted sessions, group summaries by canonical logical ID. Each group represents one logical session family. Sorting should happen after grouping so rotated snapshots cannot place the same logical chat in multiple sidebar positions.

### Representative selection

For each family, choose one representative summary:

1. Prefer the active summary for the family when present.
2. Prefer a usable canonical summary over a rotated summary when it carries current active/status identity.
3. Otherwise pick the newest usable summary by modified/updated timestamp.
4. Use message count and non-empty title/preview as tie-breakers.
5. Use logical ID as a final deterministic tie-breaker.

The returned `chatHistoryDTO.ChatID` should be the logical canonical ID, not the rotated filename ID. Title, preview, counts, timestamps, model route, and status can come from the selected best representative.

### Load fallback

If the selected summary does not have enough data for a good sidebar row, loading should be family-aware:

- Load the selected best handle when available.
- If that fails and another member of the family is usable, fall back to that member.
- Return one DTO for the family.
- Do not fail the entire history response because one rotated backup is corrupt.

## Data flow

### Normal history load

1. Flutter calls `GET /api/chat-history?cwd=<workspace>`.
2. Go resolves the workspace and opens the chat history repository.
3. The repository/listing path finds persisted session summaries.
4. The API groups summaries by logical family ID.
5. The API selects one representative per family.
6. The API returns a sorted list with no duplicate logical families.
7. Flutter receives clean saved history and merges it with local live-chat summaries.

### Single-chat archive

1. Flutter sends the selected chat ID to `POST` or `DELETE /api/chat-history/{id}`.
2. Go canonicalizes the incoming ID before resolving it.
3. If the ID belongs to a rotated family, the archive applies to the whole logical family.
4. A later `GET /api/chat-history` does not return any member of the archived family.
5. If another chat is actively running, Flutter keeps that active chat selected.

### Archive all

1. Go archives all visible saved history for the workspace.
2. Running/live local chats remain managed by Flutter and stay visible if they are not persisted/archived.
3. Later `/api/chat-history` calls return an empty saved list unless new saved chats appear.

### Sorting

Sort grouped families after representative selection:

1. Active session first when applicable.
2. Newest modified/updated logical family first.
3. Stable logical ID tie-breaker.

## Error handling and edge cases

### Corrupt rotated files

If a rotated file is corrupt but the canonical file is valid, `/api/chat-history` still returns the canonical logical session. The corrupt rotated file must not create an extra row or fail the whole request.

If every file in a family is unreadable, omit that family from `/api/chat-history`, consistent with existing behavior that skips unusable history entries.

### Canonical missing, rotated files present

If only rotated files exist, return one logical row using the canonical logical ID. Select the newest usable rotated file as the representative.

### Active session and rotated snapshots

If the active session has rotated snapshots, the active logical family appears once. The active/canonical summary is preferred when it has current status. A newer rotated snapshot must not create a duplicate row or steal the active identity.

### Archive request with rotated ID

If the client sends `/api/chat-history/chat-a.rot-123`, the server treats it as `chat-a`. The archive hides the whole family, and future list results do not show `chat-a` or `chat-a.rot-*`.

### Flutter safety net

Flutter should keep existing canonical/dedupe helpers because it also merges local active chats with saved server history. Backend correctness means Flutter should no longer need to compensate for duplicate saved rows from `/api/chat-history`.

## Testing strategy

### Go tests

Add backend regression tests for the API or `chatHistorySummaries` path:

1. **Grouped rotated family listing**: create one canonical session and one or more `.rot-<timestamp>.jsonl` files, then assert the listing returns one row for the logical ID.
2. **Canonical ID returned**: assert the returned `ChatID` is `chat-a`, not `chat-a.rot-123`.
3. **Newest/best representative chosen**: if canonical is missing and multiple rotated files exist, return the newest usable rotated file's title, preview, counts, and timestamps while preserving canonical logical ID.
4. **Corrupt rotated file tolerated**: a corrupt rotated backup does not fail the response and does not create a duplicate row.
5. **Archive hides whole family**: archive by canonical ID or rotated ID, then assert no family member appears in later listing.
6. **Active running selection not duplicated**: when `ActiveSessionID` points to the family, listing still returns one row and marks the logical family active.

### Flutter tests

Keep or add defensive Flutter tests for:

- Saved history with duplicate logical IDs collapsing to one item.
- Archive filtering hiding rotated IDs when the base ID is archived.
- Running local chat remaining visible when saved history is archived.

### Manual verification

After implementation:

1. Start one chat and leave it running.
2. Archive another saved history item.
3. Confirm the sidebar does not show duplicates or rotated entries.
4. Confirm the running chat stays active and visible.
5. Confirm only the archived chat disappears.

## Acceptance criteria

- `GET /api/chat-history` returns no duplicate logical families when canonical and rotated session files coexist.
- Returned history rows use canonical logical chat IDs.
- Archive by canonical ID hides the full family.
- Archive by rotated ID hides the full family.
- Corrupt rotated backups do not break history listing when another family member is usable.
- Active running chats remain selected in the Flutter sidebar when a different saved history item is archived.
