# Runtime-Backed Sidebar Workspace Registry Design

## Summary

Adding an existing folder as a new project/workspace currently creates a sidebar entry only for the current Flutter UI session. The entry appears immediately, but it is not durable, so it disappears after the app restarts. The new workspace can also fail to behave like a fully registered workspace for chat creation because the UI treats it as local in-memory sidebar state.

Fix this by adding a runtime-backed user workspace registry. The Go runtime will persist explicitly user-added workspace entries, and the Flutter UI will fetch and update that registry through API calls. The explicit sidebar New chat action will also always create a fresh empty chat in the active workspace.

## Goals

- Persist user-added existing-folder workspaces across app restarts.
- Support both folder picker and typed absolute-path add flows.
- Validate that a typed or selected path exists before saving it.
- Prevent duplicate sidebar rows for the same normalized workspace path.
- Select the existing workspace when the user adds the same folder again.
- Ensure New chat creates a fresh chat in the selected workspace.
- Keep the launched runtime/current workspace visible without automatically saving it as a user-added workspace.

## Non-goals

- Creating new filesystem folders or repositories.
- Importing every workspace that has chat history into the sidebar.
- Designing a full workspace management screen.
- Removing saved workspaces from the sidebar unless a remove UI already exists or is separately requested.
- Restoring previous chats automatically just because a workspace entry exists.

## Current context

The Flutter app currently keeps sidebar workspace entries in `_extraProjects` inside `clients/flutter/tastecode_ui/lib/main.dart`. `_openAddProjectDialog` inserts the selected `SidebarProject` into `_extraProjects` and selects it, but this list is not persisted. `_sidebarProjects` merges the runtime workspace row with `_extraProjects`, excluding duplicates of the runtime row.

Chat creation currently goes through `_createLocalChat`, which looks for a reusable empty chat for the active workspace before creating a new one. That behavior is useful as an internal fallback, but it conflicts with the explicit user expectation that clicking New chat creates another new chat.

The add-project dialog already supports two input paths: a native folder picker through `getDirectoryPath` and a typed folder path. It currently validates that typed paths are absolute, but it does not enforce that the directory exists before returning the project.

## Proposed design

### Architecture

Add a small runtime-owned workspace registry. The registry stores only workspaces that the user explicitly adds through the sidebar. Flutter will fetch this registry after connecting to the runtime and use it to populate `_extraProjects`. When the user adds an existing folder, Flutter will call a runtime endpoint that validates, normalizes, upserts, persists, and returns the saved entry.

The runtime remains the source of truth for durable sidebar workspaces. Flutter can still normalize paths locally for display and duplicate filtering, but it should not add a temporary sidebar row if the runtime save fails.

### Runtime data model

Add a focused workspace entry type:

```text
WorkspaceEntry
  name: display name shown in the sidebar
  path: normalized absolute folder path
```

The normalized path is the identity key. Adding the same folder again updates or reuses the existing entry rather than appending a duplicate.

### Runtime storage

Store the registry in a runtime-managed user/app settings location, not inside an individual project folder. The registry is about the app user's sidebar choices, not about any one selected workspace.

The first version should keep the file schema minimal:

```json
{
  "workspaces": [
    { "name": "taste-code", "path": "/Users/dev/autobytaste/taste-code" }
  ]
}
```

If the registry file does not exist, the runtime returns an empty list. If the file is malformed, the runtime should degrade safely rather than crashing. If saving fails, the add request returns an error.

### Runtime API

Add runtime endpoints for workspace registry operations:

- `GET /api/workspaces`
  - Returns saved user-added workspace entries.
- `POST /api/workspaces`
  - Accepts `{ "name": string, "path": string }`.
  - Requires an absolute existing directory path.
  - Normalizes the path.
  - Uses the path as an upsert key.
  - Returns the saved entry and the full current list if that fits existing API patterns.

A future `DELETE /api/workspaces` endpoint can remove entries, but it is not required for this fix unless a remove action is added at the same time.

### Flutter data flow

#### Startup

1. Flutter loads the runtime session as it does today.
2. Once the runtime is reachable, Flutter calls `GET /api/workspaces`.
3. The returned entries populate `_extraProjects`.
4. The sidebar displays:
   - the runtime/current workspace row, and
   - saved user-added workspaces, excluding duplicates of the runtime row.
5. The selected workspace remains the runtime workspace unless existing startup logic chooses another workspace.

#### Add workspace

1. User opens Add project.
2. User chooses a folder or types an absolute path.
3. Flutter performs basic validation and can check local directory existence when available.
4. Flutter calls `POST /api/workspaces`.
5. Runtime validates that the directory exists, normalizes the path, upserts the entry, persists the registry, and returns the saved entry.
6. Flutter merges the returned entry into `_extraProjects`, selects it, clears workspace-specific panel state, refreshes workspace panels/history, and focuses the composer.

#### Duplicate add

If the user adds a folder already in the registry, the runtime returns the existing/upserted entry for that normalized path. Flutter selects that workspace and displays only one sidebar row for it.

#### New chat

The explicit sidebar New chat action should always create a fresh empty `ChatConversation` for the active workspace. Internal fallback behavior can remain available for cases where the app needs to ensure there is some active chat after startup or workspace switching, but user-triggered New chat should not reuse an existing empty chat.

## Error handling

- Runtime unavailable while loading workspaces: keep the app usable with the current runtime workspace; omit saved entries until a later refresh succeeds.
- Runtime unavailable while adding a workspace: show an error and do not add a temporary sidebar entry.
- Empty or relative typed path: reject with an input error.
- Non-existing folder: reject with an error such as `Project folder does not exist`.
- Duplicate path: upsert/select the existing entry; do not duplicate it.
- Registry read failure: return an empty list or a recoverable API error according to existing server conventions; do not crash the runtime.
- Registry write failure: return an API error; Flutter should keep the prior sidebar state.
- Saved path removed from disk later: keep the registry entry, but workspace refresh/file/history operations may show their normal workspace access errors. Do not silently delete the entry because removable or network drives may be temporarily unavailable.

## Testing plan

### Go/runtime tests

- Registry starts empty when no registry file exists.
- Adding a valid existing folder persists it.
- Reopening the registry after save returns the saved entry.
- Adding the same folder twice does not create duplicates.
- Adding the same folder with a trailing slash updates/selects the same entry.
- Adding a non-existing folder returns a validation error and leaves the registry unchanged.
- Malformed registry data degrades safely without a runtime crash.
- API tests cover `GET /api/workspaces` and `POST /api/workspaces` success and validation failures.

### Flutter tests

- `TasteCodeApi` parses workspace list responses.
- `TasteCodeApi` sends add-workspace requests with name and path.
- Sidebar project merging excludes a saved workspace that duplicates the runtime workspace.
- Adding an already-known workspace replaces/selects the existing row rather than duplicating it.
- Explicit New chat creates a fresh empty chat even when another empty chat exists for the active workspace.
- Internal active-chat fallback still ensures there is an active chat for the current workspace.

### Manual acceptance checks

1. Add an existing folder via Finder; it appears in the sidebar.
2. Create a new chat in that workspace; the chat uses that workspace path.
3. Restart the app; the user-added workspace is still in the sidebar.
4. Add the same folder again; the sidebar does not duplicate it and selects the existing row.
5. Add a typed non-existing path; the app shows an error and does not add it.

## Acceptance criteria

- User-added existing-folder workspaces persist across app restarts.
- Only explicitly user-added workspaces are restored as extra sidebar rows.
- The runtime/current workspace remains visible but is not automatically saved as a user-added workspace.
- Duplicate workspace adds are path-keyed and do not create duplicate sidebar entries.
- Typed and selected folders must exist before the runtime saves them.
- Clicking New chat creates a fresh chat in the selected workspace.
