# Implementation plan: Chat plugin attachments

Spec: `docs/superpowers/specs/2026-05-16-chat-plugin-attachments-design.md`

## Goal

Allow users to attach one or more installed plugins to a chat prompt from the composer. Plugin attachments should render as chips alongside file/image attachments, flow through the queued input and `/api/turn` request, and round-trip through persisted chat history so hydrated conversations still show the attached plugins.

## Constraints and current code map

- Flutter runtime models and API client live in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
  - `ChatAttachment` currently models only file/image attachments with `path`, `name`, `isImage`, and `temporary`.
  - `ChatMessage.user(...)` already carries `List<ChatAttachment> attachments`.
  - `QueuedChatInput` already carries `attachments`.
  - `RuntimeApi.streamTurn(...)` currently posts only `input`, `chatId`, `workspaceRoot`, `modelRoute`, `resume`, and `afterSeq` to `/api/turn`.
  - `ProjectChatConversation` / `ProjectChatMessage` and `ConversationDetail.fromProjectConversation(...)` are the hydration path for saved chat history.
- Composer/UI wiring is in `clients/flutter/tastecode_ui/lib/src/components/composer.dart`, `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`, and `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`.
  - `_TasteCodeHomeState` already owns `_plugins` and `_pendingAttachments`.
  - `_sendCurrentInput()` copies `_pendingAttachments` into a `QueuedChatInput` and clears pending attachments.
  - `_streamTurnWithConnectionRetry()` calls `_promptForRuntimeTurn(...)`, then `_api.streamTurn(...)`.
- User-message attachment rendering is in `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`.
- File attachment picker/removal helpers are in `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_projects_attachments.dart`.
- Go web API request/response structs are in `go/internal/webui/api_types.go`.
  - `turnRequest` is the `/api/turn` request body.
  - `pluginDTO` already exposes installed plugin summary data from `/api/plugins`.
- Go chat history hydration is in `go/internal/webui/chat_history_store.go`.
  - `loadChatHistoryConversation(...)` returns `chatConversationResponse{Messages: chatMessagesFromSession(...)}`.
  - Summary generation reads `types.ConversationMessage` from persisted sessions.

## Data contract

Use a typed attachment payload that is backward-compatible with existing file attachments.

Flutter JSON shape for each chat attachment:

```json
{
  "type": "plugin",
  "id": "plugin-id",
  "name": "Plugin name",
  "version": "1.2.3",
  "kind": "mcp",
  "description": "Optional short text",
  "icon": "extension",
  "enabled": true
}
```

Existing file/image attachment JSON should continue to parse if it has only `path`, `name`, `isImage`, and `temporary`; emit file/image attachments with `type: "file"` or `type: "image"` only when doing so does not break existing consumers.

Turn request addition:

```json
{
  "input": "...",
  "pluginAttachments": [
    {"id":"plugin-id","name":"Plugin name","version":"1.2.3","kind":"mcp"}
  ]
}
```

The prompt text remains the source of truth for LLM-visible instructions. `pluginAttachments` is structured metadata for runtime/history/UI. Keep it additive so older servers ignore it and older histories still hydrate.

## Phase 1 — Flutter model support

### Step 1.1: Add attachment typing without breaking existing file attachments

Files:
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

Implementation:
1. Add `enum ChatAttachmentType { file, image, plugin }` or equivalent string-backed helper.
2. Extend `ChatAttachment` with plugin fields:
   - `type` / `attachmentType`
   - `pluginId`
   - `version`
   - `pluginKind`
   - `description`
   - `icon`
   - `enabled`
3. Preserve current constructor compatibility for existing call sites, or add named factories while keeping `ChatAttachment(...)` usable for files.
4. Add factories:
   - `ChatAttachment.fromPath(String path)` remains file/image-only.
   - `ChatAttachment.plugin(PluginSummaryItem plugin)` creates a plugin attachment.
   - `ChatAttachment.fromJson(Map<String, dynamic> json)` parses both old file-only and new plugin forms.
5. Add `Map<String, dynamic> toJson()`.
6. Update `kind` so plugin attachments return `plugin`, while files/images keep existing behavior.
7. Add safe display getters such as `displayName`, `stableKey`, and `isPlugin` to avoid duplicated UI logic.

Tests:
- `ChatAttachment.fromJson` parses legacy file attachment JSON.
- `ChatAttachment.fromJson` parses plugin attachment JSON.
- `ChatAttachment.plugin(...)` trims values and falls back to plugin ID/name correctly.
- `ChatAttachment.toJson()` omits empty optional fields and round-trips plugin attachments.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

### Step 1.2: Persist attachments on project chat messages during hydration

Files:
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

Implementation:
1. Extend `ProjectChatMessage` with `attachments: List<ChatAttachment>` if it does not already have it.
2. Parse `attachments` from project chat history JSON with `ChatAttachment.fromJson`.
3. When `ProjectChatConversation.toChatConversation(...)` constructs `ChatMessage.user(...)`, pass the parsed attachments.
4. Ensure assistant messages ignore attachments or default to an empty list.

Tests:
- A `ProjectChatConversation.fromJson(...)` payload with a user message containing `attachments: [{type: plugin, ...}]` hydrates into a `ChatConversation` whose first user message has a plugin attachment.
- A payload without `attachments` still hydrates unchanged.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart
```

## Phase 2 — Composer plugin picker and pending attachment state

### Step 2.1: Add plugin attachments to pending composer state

Files:
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_projects_attachments.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`

Implementation:
1. Add state methods on `_TasteCodeHomeState`:
   - `_addPluginAttachment(PluginSummaryItem plugin)`
   - `_removePluginAttachment(String pluginId)` if useful, or reuse `_removeAttachment(ChatAttachment attachment)` after adding stable equality/key support.
2. Deduplicate by plugin ID. If a plugin is already pending, do not add another chip.
3. Only allow enabled/available installed plugins to be added. Disabled plugins should either be hidden or rendered disabled in the picker.
4. Keep existing file attachment clearing semantics: `_queueInputForActiveChat(...)` clears `_pendingAttachments` after queueing, including plugin attachments.
5. Ensure `deleteTemporaryChatAttachments(...)` ignores plugin attachments because they have no temporary file path.

Tests:
- Add pure helper tests if helpers are extracted.
- Existing file attachment tests should continue to pass.

### Step 2.2: Build a compact plugin picker in the composer

Files:
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_adapters.dart`
- `clients/flutter/tastecode_ui/test/widget_test.dart` or a focused new widget test file such as `test/composer_plugin_attachment_test.dart`

Implementation:
1. Pass installed plugins (`_plugins`) from `_TasteCodeHomeState` into the composer state object in `taste_code_home_adapters.dart`.
2. Add a small button near the existing attachment controls, for example tooltip `Attach plugin`, icon `Icons.extension_outlined`.
3. On click, show a popover/menu/dialog listing enabled plugins:
   - icon: plugin icon when present, otherwise `Icons.extension_outlined`
   - title: plugin name, fallback to plugin ID
   - subtitle: description/kind/tool count when available
   - disabled state for plugins already attached
4. Selecting a plugin calls the new add callback and closes the picker.
5. If `_plugins` is empty, show a disabled/empty menu item such as `No plugins installed`.

Tests:
- Widget test renders the attach-plugin button when plugin data is provided.
- Opening the picker shows plugin names.
- Tapping a plugin results in a plugin chip in pending attachments.
- Empty plugin list shows the empty state and does not crash.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/composer_plugin_attachment_test.dart
```

## Phase 3 — Attachment chip rendering

### Step 3.1: Render plugin chips in pending/queued composer UI

Files:
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- `clients/flutter/tastecode_ui/test/composer_plugin_attachment_test.dart`

Implementation:
1. Update existing pending attachment chip widgets to branch on `attachment.isPlugin`.
2. Plugin chip content:
   - extension icon fallback
   - plugin name
   - optional kind/version in tooltip, not necessarily visible text
   - remove button, consistent with file attachment chips
3. Keep file/image chip behavior unchanged.
4. Queued inputs should show plugin attachments in the same attachment summary area as files/images, if queued attachment chips are currently rendered.

Tests:
- Pending plugin chip displays plugin name and fallback icon.
- Remove button removes only that plugin attachment.
- File/image attachment chip tests still pass.

### Step 3.2: Render plugin attachments on sent user messages

Files:
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- `clients/flutter/tastecode_ui/test/assistant_blurry_reveal_test.dart` or new `test/conversation_plugin_attachment_test.dart`

Implementation:
1. Update user-message attachment rendering to support plugin attachments.
2. Plugin message chip should be compact and non-clicking initially unless there is an existing plugin detail action to reuse.
3. Tooltip should include name, ID, version, kind, and disabled/missing status if present.
4. If plugin metadata is incomplete, render a safe fallback: name = ID or `Plugin`, icon = `Icons.extension_outlined`.
5. Do not include hidden plugin metadata in the visible prompt text; the chip is the visible representation.

Tests:
- `ConversationMessageTestHarness` with `ChatMessage.user(..., attachments: [ChatAttachment.plugin(...)])` shows the plugin chip.
- Incomplete plugin attachment still renders fallback text/icon without throwing.
- Existing browser-element display hiding and file attachment behavior remain unchanged.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/conversation_plugin_attachment_test.dart test/assistant_blurry_reveal_test.dart
```

## Phase 4 — Turn request propagation

### Step 4.1: Include plugin attachments in runtime stream requests

Files:
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_stream.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

Implementation:
1. Add an optional `List<ChatAttachment> attachments = const []` parameter to `RuntimeApi.streamTurn(...)` or a narrower `pluginAttachments` parameter.
2. In `_streamTurnWithConnectionRetry(...)`, pass `queued.attachments` to `_api.streamTurn(...)`.
3. In `RuntimeApi.streamTurn(...)`, filter `attachments.where((a) => a.isPlugin)` and encode a `pluginAttachments` array in the POST body.
4. Do not send file/image attachments in `pluginAttachments`; file/image content remains handled by prompt composition and existing attachment flow.
5. Preserve retry/resume behavior: every retry should resend the same plugin metadata because it comes from `queued.attachments`.

Tests:
- Use a fake `http.Client`/request capture test to assert `streamTurn(... attachments: [plugin])` posts `pluginAttachments`.
- Assert no `pluginAttachments` key is emitted when only file/image attachments are present.
- Assert resume and afterSeq fields still encode with plugin attachments.

### Step 4.2: Accept plugin attachments on the Go `/api/turn` request

Files:
- `go/internal/webui/api_types.go`
- `go/internal/webui/turn_handlers.go`
- `go/internal/webui/server_test.go` or `go/internal/webui/*turn*_test.go`

Implementation:
1. Add DTOs:
   - `type pluginAttachmentDTO struct { ID, Name, Version, Kind, Description, Icon string; Enabled bool }`
   - `PluginAttachments []pluginAttachmentDTO` with struct tag `json:"pluginAttachments,omitempty"` on `turnRequest`.
2. Ensure request decoding tolerates missing/empty plugin attachments.
3. Decide runtime action for v1:
   - If the lower runtime already accepts metadata or has a session message metadata path, pass it through there.
   - Otherwise, keep metadata on the webui side for persistence/history and do not alter model execution beyond the prompt text already built in Flutter.
4. If needed, sanitize by trimming IDs/names and dropping entries with both empty ID and name.

Tests:
- Decode `/api/turn` request with `pluginAttachments` successfully.
- Existing turn request tests still pass with no attachments.
- Malformed/empty plugin attachment entries do not panic.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui
```

## Phase 5 — Persistence and chat history round-trip

### Step 5.1: Store plugin attachments with user messages

Files:
- `go/internal/webui/turn_handlers.go`
- `go/internal/webui/chat_history_store.go`
- likely `go/internal/session/session.go` and/or `go/internal/types/message.go` depending on existing session message metadata support
- relevant repository tests under `go/internal/session/persist/...`

Implementation:
1. Trace how `turnRequest.Input` becomes a persisted user message in `turn_handlers.go` and session persistence.
2. Add an attachment metadata field at the narrowest stable layer:
   - preferred: structured message metadata/attachments on `types.ConversationMessage` or session message records
   - fallback: webui-specific persisted metadata if session message records already support extension fields
3. Persist only plugin attachment metadata, not transient UI state.
4. Keep old session files readable by defaulting attachments to an empty list.
5. Avoid changing history summary title/preview generation: title and preview should still use text content only.

Tests:
- Persist a session containing a user message with plugin attachments, reload it, and assert attachments are preserved.
- Old session fixture with no attachments loads successfully.
- Summary title/preview tests remain unchanged.

### Step 5.2: Return attachments from chat history hydration API

Files:
- `go/internal/webui/api_types.go`
- `go/internal/webui/chat_history_store.go`
- `go/internal/webui/server_test.go`

Implementation:
1. Extend the chat history message response DTO to include `attachments,omitempty`.
2. Update `chatMessagesFromSession(...)` to populate attachments for user messages from persisted metadata.
3. Ensure assistant messages omit or return an empty attachments array.
4. Do not expose secrets or plugin runtime config in attachments. Only include safe summary fields.

Tests:
- `GET /api/chat-history/{id}` returns plugin attachments on user messages.
- Response omits `attachments` for messages without them.
- Existing chat history tests continue to pass.

Run:

```bash
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/session/...
```

## Phase 6 — End-to-end Flutter hydration and error handling

### Step 6.1: Connect hydration response to UI chips

Files:
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_chat_history.dart`
- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- `clients/flutter/tastecode_ui/test/conversation_plugin_attachment_test.dart`

Implementation:
1. Confirm `ProjectChatConversation.fromJson(...)` parses `attachments` from Go response.
2. Confirm `ConversationDetail.fromProjectConversation(...)` passes attachments into hydrated `ChatMessage.user(...)`.
3. Confirm `conversation_message.dart` renders hydrated plugin chips exactly like live-sent chips.
4. Add a test using a synthetic `ProjectChatConversation` JSON payload with plugin attachments and render the resulting user message.

Tests:
- Hydrated conversation displays plugin chips.
- Missing plugin metadata uses fallback chip display.

### Step 6.2: Edge cases and resilience

Files:
- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/composer.dart`
- `clients/flutter/tastecode_ui/lib/src/components/conversation_message.dart`
- `clients/flutter/tastecode_ui/test/composer_plugin_attachment_test.dart`
- `clients/flutter/tastecode_ui/test/conversation_plugin_attachment_test.dart`

Implementation:
1. Missing icon: use `Icons.extension_outlined`.
2. Missing name: use plugin ID, then `Plugin`.
3. Disabled plugin in pending list after plugin refresh: keep the chip but mark tooltip/status as unavailable/disabled; do not crash.
4. Duplicate plugin selection: leave one chip and keep status stable.
5. Empty prompt with only plugin attachments: allow send only if spec wants plugin-only prompts; otherwise show composer validation. Based on the current `_sendCurrentInput()` already allows attachment-only sends, preserve this behavior.

Tests:
- Each fallback case above.
- Plugin-only prompt queues and sends a turn with `pluginAttachments`.

## Phase 7 — Validation sweep

Run focused tests first:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/composer_plugin_attachment_test.dart test/conversation_plugin_attachment_test.dart
cd /Users/dev/autobytaste/taste-code/go && go test ./internal/webui ./internal/session/...
```

Then run broader impacted tests:

```bash
cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test
cd /Users/dev/autobytaste/taste-code/go && go test ./...
```

Manual smoke test:
1. Start the TasteCode web UI with at least one installed plugin.
2. Open the composer, click `Attach plugin`, select a plugin.
3. Verify the pending chip appears and can be removed.
4. Send `Use this plugin context to help with the next task.` with the plugin chip attached.
5. Verify the sent user message shows the plugin chip.
6. Stop/restart the app or open chat history, hydrate the saved conversation, and verify the same user message still shows the plugin chip.
7. Send a second prompt in the hydrated chat and verify no duplicate/stale plugin attachments are automatically added.

## Suggested implementation order

1. Phase 1 model/parser tests.
2. Phase 3 message chip rendering with direct model construction.
3. Phase 2 composer picker/pending state.
4. Phase 4 Flutter request propagation.
5. Phase 4 Go request acceptance.
6. Phase 5 persistence/history response.
7. Phase 6 hydration and fallback polish.
8. Phase 7 validation sweep.

This order keeps the UI render and model contract testable before touching persistence, then closes the loop through the Go history API.
