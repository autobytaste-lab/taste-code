# Merged Rotated Session History Design

## Goal

Fix chat history so the sidebar shows one chat per logical session, even when session rotation has produced backup files such as:

```text
session-1778559094910-6.jsonl
session-1778559094910-6.rot-1778559248735.jsonl
```

Opening that sidebar item should display one reconstructed chat containing the deduplicated union of messages from the active canonical session file and its rotated backups.

## Problem

Session persistence rotates large JSONL session files by renaming the current file with a `.rot-<timestamp>.jsonl` suffix, then writing a fresh canonical `.jsonl` snapshot. These rotated files belong to the same logical session as the canonical file. They should not appear as independent chat history entries.

The current user-facing failure is that chat history on the sidebar can display rotated files as separate sessions, which fragments one conversation across multiple visible entries.

## Chosen Approach

Implement logical-session grouping and merge behavior in the Go session store layer. Flutter should receive a clean session list from the backend and should not need to understand rotated file semantics for normal operation.

The relevant package is:

```text
go/internal/session/session_control.go
```

This layer will treat these as one session family:

1. Canonical active file: `session-1778559094910-6.jsonl`
2. Rotated backup files: `session-1778559094910-6.rot-<timestamp>.jsonl`
3. Logical session id: `session-1778559094910-6`

## Public Behavior

`ListSessions()` returns one `ManagedSessionSummary` per logical session id. Rotated files are not emitted as separate managed sessions.

`LoadSession("session-1778559094910-6")` loads the whole logical family and returns one merged session.

Saving future turns continues to write only to the canonical active `.jsonl` path.

Path-based loading of a specific rotated file may continue to work for debugging or import workflows, but managed listing and normal session-id loading should prefer the logical family.

## File Grouping

Session listing should scan session directories and classify files as:

- canonical active session file
- rotated backup file
- unrelated or invalid file

Rotated backup detection is based on the filename pattern:

```text
<base-session-id>.rot-<timestamp>.jsonl
```

The group key is the base session id before `.rot-<timestamp>`.

For example, both of these belong to group `session-1778559094910-6`:

```text
session-1778559094910-6.jsonl
session-1778559094910-6.rot-1778559248735.jsonl
```

## Load and Merge Behavior

When loading a logical session family, parse all valid files in oldest-to-newest order:

1. rotated backups sorted by `.rot-<timestamp>` ascending
2. canonical active file last

This order allows older rotated backups to contribute messages missing from the active file while allowing newer metadata to win.

The merged session uses:

- `SessionID`: base canonical id
- `CreatedAtMS`: earliest valid created timestamp across loaded family files
- `UpdatedAtMS`: latest valid updated timestamp across loaded family files
- `Title`: newest non-empty title
- `Model`: newest non-empty model
- `WorkspaceRoot`: canonical loaded workspace root
- `ForkInfo`: newest non-nil value
- `Compaction`: newest non-nil value
- `AutoByTaste`: newest non-nil value
- `PromptHistory`: deduplicated union, sorted by timestamp and text
- `persistencePath`: canonical active `.jsonl` path

## Message Deduplication

Rotated files are full snapshots, so direct concatenation would duplicate conversation messages. The merge should deduplicate messages using a stable practical key derived from:

```text
role + normalized content blocks JSON + tool call/result identifiers when present
```

If duplicate keys appear, keep the message that best preserves useful content:

1. prefer non-empty content over empty content
2. prefer assistant messages containing tool calls/results over copies missing them
3. otherwise keep the first seen message to preserve chronology

The goal is practical duplicate suppression for identical messages repeated across snapshots, not cryptographic uniqueness.

## Sidebar Behavior

Flutter should consume the cleaned backend/API session list and display one item per logical session.

The UI may remain defensive for compatibility with older servers or unexpected payloads:

- if duplicate session ids arrive, display one item
- if a path contains `.rot-`, do not prefer it as the canonical open target
- when opening a history item, request the base session id rather than a rotated filename

The main correctness rule belongs in the backend session store, so CLI, Web UI, and Flutter behavior remain consistent.

## Error Handling

The merge layer should tolerate bad backup files while preserving normal session loading.

Rules:

- If the active file is valid, corrupted rotated backups are skipped.
- If the active file is missing but rotated backups exist, load the valid rotated backup family as a recoverable session.
- If the active file exists but is corrupt and at least one rotated backup is valid, return merged valid backup data with the persistence path set to the canonical active file path, so future saves can repair it.
- If every file in the family is unreadable, return the existing session load/format error.

Skipped corrupt files may be logged for diagnostics, but they should not break sidebar history when at least one valid family file exists.

## Compatibility

No file migration is required. Existing files remain under:

```text
.tastecode/sessions/<workspace_hash>/
```

The behavior change is interpretive: `.rot-<timestamp>.jsonl` files are treated as backup snapshots for their base session id, not as standalone managed sessions.

## Scope

In scope:

- Go session-store grouping
- logical-family merge/load behavior
- sidebar history correctness through backend data
- tests for grouped listing and merged loading
- defensive UI deduplication only if existing Flutter paths can receive duplicate session ids directly

Out of scope:

- changing the rotation threshold
- replacing snapshot rotation with append-only segmented logs
- adding a UI to inspect rotated backups separately
- deleting or migrating old rotated files
- changing the chat sidebar visual design

## Test Plan

Add Go tests around the session package:

1. List groups rotated backups
   - create active and rotated files for the same base session
   - assert `ListSessions()` returns one summary

2. Load merges rotated and active
   - rotated file contains messages A and B
   - active file contains messages B and C
   - loaded session contains A, B, and C without duplicated B

3. Canonical path preserved
   - loaded merged session persistence path points to the active `.jsonl` file

4. Corrupt rotated backup skipped
   - active file loads successfully
   - corrupt rotated file does not break loading or listing

Add Flutter/domain tests only if the existing UI code can receive duplicate session ids from mocked data directly. Otherwise, Go coverage is enough for the root behavior.

## Success Criteria

The bug is fixed when:

1. sidebar history shows one chat for a session with rotated backups
2. opening that chat displays the deduplicated union of messages from active and rotated files
3. saving future turns continues to write to the active canonical `.jsonl`
4. corrupted rotated backups do not break normal chat history loading
5. tests cover listing, merge, canonical save path, and corrupt-backup tolerance
