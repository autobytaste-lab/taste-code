# Chat History Load API Design

## Goal

Define the runtime API contract used by `tastecode_ui` to list project chat history and load a selected chat's saved messages on demand.

## API Shape

### List Project Chat History

```http
GET /api/chat-history?workspaceRoot=<absolute-project-path>
```

Returns lightweight sidebar summaries only:

```json
{
  "history": [
    {
      "chatId": "session-1778559094910-6",
      "title": "Build a project dashboard",
      "preview": "Add a review panel",
      "createdAt": "2026-05-12T10:00:00Z",
      "updated": "2026-05-12T10:05:00Z",
      "turnCount": 2,
      "userCount": 2,
      "assistantCount": 1,
      "messageCount": 3,
      "active": false,
      "running": false,
      "status": "saved"
    }
  ]
}
```

### Load One Chat Conversation

```http
GET /api/chat-history/{chatId}?workspaceRoot=<absolute-project-path>
```

Returns a hydrated conversation for the selected sidebar item:

```json
{
  "chatId": "session-1778559094910-6",
  "title": "Build a project dashboard",
  "loadedThrough": "2026-05-12T10:05:00Z",
  "messages": [
    {"role": "user", "text": "Build a project dashboard"},
    {"role": "assistant", "text": "ok"},
    {"role": "user", "text": "Add a review panel"}
  ]
}
```

## Semantics

- `chatId` is the only client-visible identity for a saved conversation. The API must not expose session file paths, raw session ids from metadata rows, or internal storage layout.
- `workspaceRoot` scopes both list and detail requests. A missing workspace returns an empty list for `GET /api/chat-history`; a missing chat detail returns `404`.
- Detail loading includes only user-visible chat transcript messages. Tool messages and internal rows are filtered out.
- `loadedThrough` is the best-known persistence timestamp for the hydrated data, normally the session file modification time.
- The list route may apply the configured `chatHistoryLimit`; the detail route loads the requested `chatId` regardless of list page position if the session exists in the workspace.
- The detail route treats the URL segment as a logical chat-history id, not as a general session reference or file path. A rotated-looking id such as `session-1.rot-1778559248735` is canonicalized to `session-1` before lookup.
- Once canonicalized, the backend matches the logical id against the workspace store's managed session summaries and loads that session family through the managed session loader. This merges canonical and `.rot-*` files and avoids loading one rotated backup as the whole conversation.

## UI Flow

1. Sidebar calls `GET /api/chat-history` for the active workspace and renders summaries.
2. Opening a history row creates a local loading placeholder keyed by `chatId`.
3. The UI calls `GET /api/chat-history/{chatId}` and stores the hydrated messages in the conversation cache.
4. Switching back to a hydrated chat reuses the cached detail without refetching.
5. Failed hydration marks only that `chatId` as failed and does not clear other cached chats.

## Safety And Compatibility

- Reject empty or malformed `chatId` values and path segments containing `/`.
- Resolve only logical ids that appear in the workspace's managed history list. Do not pass the raw URL segment into a generic "session reference" resolver because that resolver may intentionally support explicit file-path and rotated-file debugging workflows.
- Never accept client-provided paths for normal chat history hydration.
- Keep response fields additive and optional where possible so older Flutter clients can ignore new metadata.
- Use summary data for sidebar display and detail data for the conversation pane; do not force the sidebar to carry full transcripts.

## Acceptance Criteria

- The list endpoint returns one summary per visible project chat without leaking filesystem/session internals.
- The detail endpoint loads saved user and assistant messages for a selected `chatId`, including merged messages from any `.rot-*` backups in the logical session family.
- Requests are workspace-scoped and cannot traverse to another workspace through `chatId`.
- Flutter can hydrate, cache, and switch between saved chats without losing previously loaded messages.
