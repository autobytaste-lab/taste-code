# Attach Enabled Plugins to Chat Messages Design

Date: 2026-05-16
Status: Approved design; pending implementation plan

## Summary

Add a combined chat attachment menu that lets users attach enabled plugins to the next chat message, the same way they attach images or files today. The UI shows selected plugins as removable chips with icon and name in the composer, sends them as structured per-turn metadata, clears them after submit, renders them on the sent user message, and persists them in chat history.

The feature is end-to-end: Flutter UI, chat data models, runtime/API metadata transport, and history persistence are all in scope. Runtime policy is advisory: the UI records which plugins the user selected, and the runtime decides how strongly to use that metadata for the turn.

## Goals

- Use one combined attach menu for files/images and enabled plugins.
- List all enabled plugins in the attach menu.
- Let users click multiple plugins quickly; each click attaches that plugin and keeps the menu open.
- Show attached plugins in the composer as icon + name chips with remove controls.
- Apply plugin attachments to the next message only, then clear them from the composer.
- Show plugin chips on the sent user message.
- Send plugin selections as structured metadata, not prompt text.
- Persist plugin attachments in chat history and hydrate them when reopening conversations.
- Avoid storing secrets, auth tokens, full MCP server configs, or transient plugin logs in history.

## Non-goals

- Do not make selected plugins conversation-wide active state.
- Do not append plugin-selection instructions to the visible prompt text.
- Do not require the runtime to limit tool availability to selected plugins.
- Do not add plugin marketplace management to the composer menu.
- Do not duplicate temporary file cleanup behavior for plugin attachments.

## Current project context

The Flutter chat UI already has a file/image attachment path:

- `_TasteCodeHomeState` stores pending file attachments in `_pendingAttachments`.
- `_Composer` receives `attachments`, renders `_AttachmentStrip`, and calls `onPickAttachments`.
- `_sendCurrentInput` copies pending attachments into `QueuedChatInput`.
- `_queueInputForActiveChat` clears `_pendingAttachments` after submit.
- `_runQueuedInputForChat` creates `ChatMessage.user(..., attachments: queued.attachments)`.
- `ChatMessage.user` retains attachments for display.

The plugin data already exists in Flutter:

- `_TasteCodeHomeState` has `_plugins: List<PluginSummaryItem>`.
- `PluginSummaryItem` includes `id`, `name`, `kind`, `enabled`, `toolCount`, `ui`, `mcp`, and `mcpClient`.
- Plugin UI manifests already support icon-like metadata for sidebar tabs and related plugin panels.

The design extends these existing paths rather than introducing a separate plugin-message subsystem.

## Recommended approach

Extend the existing attachment pipeline with a second attachment type: plugin attachments.

Add a small structured model such as `ChatPluginAttachment` and carry it next to file/image attachments through composer state, queued input, user messages, runtime request metadata, and history persistence.

This approach matches the chosen product behavior:

- next-message-only lifecycle,
- visible chips in composer and message history,
- one combined attach menu,
- structured metadata instead of prompt mutation,
- persistence with historical messages.

## Architecture

### Flutter composer state

Add pending plugin attachment state to the home screen state, for example:

```dart
List<ChatPluginAttachment> _pendingPluginAttachments = const [];
```

Pass this state into `_Composer` alongside existing file/image `attachments`. Add callbacks for adding/removing plugin attachments and opening the combined attach menu.

### Chat model state

Add `pluginAttachments` fields to `QueuedChatInput` and `ChatMessage.user`:

```dart
class QueuedChatInput {
  final List<ChatAttachment> attachments;
  final List<ChatPluginAttachment> pluginAttachments;
}

class ChatMessage {
  ChatMessage.user(
    String text, {
    List<ChatAttachment> attachments = const [],
    List<ChatPluginAttachment> pluginAttachments = const [],
  });
}
```

This keeps message-level metadata explicit and avoids overloading file attachments or active skills.

### Runtime/API contract

Forward plugin attachments as a structured field in the turn request. The exact enclosing request object should follow the existing runtime request shape, but the payload should include a field equivalent to:

```json
{
  "pluginAttachments": [
    {
      "id": "github",
      "name": "GitHub",
      "icon": "github",
      "kind": "mcp",
      "enabled": true,
      "toolCount": 12
    }
  ]
}
```

The runtime treats this as advisory metadata. It may use selected plugins for routing, prioritization, policy, or tool-enablement decisions, but the UI does not require any specific runtime interpretation.

### History persistence

Persist `pluginAttachments` next to each user message in chat history. Hydration rebuilds `ChatPluginAttachment` objects and renders chips on historical user messages.

Older records without the field hydrate as an empty plugin attachment list.

## Data model

Introduce `ChatPluginAttachment` with stable, safe fields:

- `id`: stable plugin id for runtime and history.
- `name`: display name captured when attached or sent; fallback to id.
- `icon`: manifest icon key or empty string for default fallback.
- `kind`: plugin kind from `PluginSummaryItem.kind`.
- `enabled`: snapshot at selection/send time.
- `toolCount`: optional capability count already present on `PluginSummaryItem`.

The model should support:

- construction from `PluginSummaryItem`,
- JSON serialization for history and runtime metadata,
- JSON parsing with defensive defaults,
- equality or id-based duplicate checks.

The model must not contain credentials, auth tokens, full MCP server configs, secret environment variables, or transient logs.

## UI behavior

### Combined attach menu

The existing attach control becomes a combined attach menu.

Menu contents:

1. Primary file/image action that invokes the existing file picker.
2. Separator or label for enabled plugins.
3. One row per enabled plugin from `_plugins.where((plugin) => plugin.enabled)`.
4. If no enabled plugins exist, show a muted `No enabled plugins` row while keeping the file/image action available.

Plugin rows show:

- manifest icon when available,
- default plugin icon fallback,
- plugin name with id fallback,
- optional compact metadata such as kind or tool count if it fits existing menu style,
- selected/check state when already pending.

### Plugin selection behavior

When the user clicks a plugin row:

- add that plugin to `_pendingPluginAttachments`,
- ignore duplicate clicks rather than adding duplicate chips,
- keep the menu open so the user can add more plugins,
- update the selected/check state immediately.

Removal happens via the chip remove button, not by toggling the menu row. This avoids accidental removals while users click several plugins quickly.

### Composer chips

Render plugin chips in the same composer attachment area used by file/image chips. Plugin chips show icon, plugin name, and remove affordance. They should share spacing, wrapping, and compact behavior with existing attachment chips while using enough visual distinction to separate plugins from files.

On mobile, plugin chips appear in the compact strip above the text input, matching file/image attachment behavior.

### Sent message chips

When a message is sent, move pending plugin attachments onto the sent `ChatMessage.user`. Render them on the user message in history, similar to file/image attachments.

If a turn is busy and the user queues another message, the queued input retains its own plugin attachment list. Removing queued input removes only that queued message's metadata.

## Submit flow

On submit:

1. Read trimmed input text.
2. Copy `_pendingAttachments` and `_pendingPluginAttachments`.
3. Allow sending if text, file attachments, or plugin attachments are present.
4. Build the normal prompt text without appending plugin names.
5. Queue the input with both attachment lists.
6. Clear `_pendingAttachments`, `_pendingPluginAttachments`, and attachment drop state.
7. Run or queue the turn using existing busy-message behavior.
8. Forward plugin attachments in runtime request metadata.

A plugin-only message is allowed. If the user sends only plugin chips and no text/files, the visible user message should show plugin chips and an empty or compact display text, similar to attachment-only messages.

## Runtime behavior

The runtime should accept `pluginAttachments` in the chat turn request. It should not fail the turn if a selected plugin is missing, disabled, unavailable, or unknown at execution time. Runtime interpretation is intentionally flexible:

- use selected plugins as routing hints,
- prefer selected plugin tools,
- add policy context,
- ignore unknown selections,
- continue the turn if metadata is not actionable.

The runtime should not depend on hidden prompt text to learn about selected plugins.

## Persistence and hydration

Persist plugin attachments on user messages. Hydrate safely:

- Missing `pluginAttachments` means empty list.
- Invalid entries are skipped or normalized with defaults.
- Missing name falls back to id.
- Missing icon uses default plugin icon.

Older UI and runtimes should remain compatible with the new field. New runtime/API code should accept missing plugin metadata. New UI should continue to display chips locally even if an older runtime ignores the field.

## Error handling and edge cases

- No enabled plugins: combined menu still supports file/image attachment and shows a muted empty state for plugins.
- Missing icon: use default plugin icon.
- Missing name: show plugin id.
- Duplicate click: do not add duplicate chips.
- Plugin list refresh while menu is open: rebuild menu from latest enabled list, but do not remove already pending chips automatically.
- Plugin disabled before submit: send captured metadata as advisory; runtime decides how to handle it.
- Send failure: preserve message/queue behavior consistent with existing attachment flow.
- Temporary file cleanup: applies only to file/image attachments, not plugin metadata.

## Testing strategy

### Flutter model tests

- `ChatPluginAttachment` can be created from `PluginSummaryItem`.
- `ChatPluginAttachment` serializes and parses JSON with defensive defaults.
- `QueuedChatInput` retains plugin attachments.
- `ChatMessage.user` retains plugin attachments.
- History records without `pluginAttachments` hydrate cleanly.

### Flutter widget tests

- Attach button opens combined menu with file/image action and enabled plugins.
- Disabled plugins do not appear.
- No enabled plugins shows empty-state row.
- Clicking multiple plugin rows adds multiple chips while keeping menu available.
- Duplicate plugin clicks do not create duplicates.
- Chip remove removes only the selected plugin attachment.
- Sending clears pending plugin chips.
- Sent user message displays plugin chips.
- Queued messages retain their own plugin attachments.
- Mobile composer renders plugin chips compactly.

### Go/runtime and persistence tests

- Runtime request decoding accepts `pluginAttachments`.
- Turn request construction forwards metadata without modifying prompt text.
- Chat history persistence stores plugin attachments on user messages.
- Chat history hydration returns plugin attachments for historical messages.
- Missing/unknown `pluginAttachments` fields remain backward-compatible.

## Open implementation details for planning

The implementation plan should identify the exact runtime request structs and chat history structs to extend. It should also inspect the plugin UI manifest fields to choose the best source for the icon key, with a default icon fallback when no manifest icon exists.

These are implementation details, not product/design ambiguities.
