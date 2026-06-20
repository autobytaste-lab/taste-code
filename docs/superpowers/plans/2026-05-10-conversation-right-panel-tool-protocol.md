# Conversation and Right Panel Tool Protocol Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development for parallel implementation, or AutoByTaste:executing-plans for sequential implementation. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Refactor the Flutter UI so the conversation chat and right panel communicate through a common, typed protocol. The conversation remains the interface where users talk to the agent. The right panel becomes the tool surface the agent and user can operate: browser tabs, artifacts, settings, GSD, AutoByTaste, review, todos, plugin tabs, and future tools.

**Architecture:** Introduce a right-panel capability registry and command dispatcher between conversation events and right-panel features. The existing `ReviewPanelMode`, `_ReviewPanel`, `_showBrowserInRightPanel`, markdown link handling, plugin right-sidebar tabs, and runtime stream handling remain the starting point, but direct ad hoc callbacks should gradually move behind a shared bridge.

**Tech Stack:** Flutter/Dart, existing `TasteCodeApp` state model, existing runtime event stream, Flutter widget tests, pure Dart model tests.

---

## Current Context

The codebase already has several pieces of the desired model:

- Chat markdown URLs are normalized by `linkifyBareHttpUrlsForMarkdown()` in `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`.
- Clicking an HTTP markdown link calls `_handleMarkdownHref(...)`, which delegates to `onOpenBrowserTarget`.
- `TasteCodeApp._showBrowserInRightPanel()` in `clients/flutter/tastecode_ui/lib/main.dart` creates `_BrowserPanelTab` entries and selects `ReviewPanelMode.browser`.
- `_ReviewPanel` in `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart` builds tabs from `RightSidebarTabDescriptor<ReviewPanelMode>`.
- Built-in tabs already include Todos, Review, Settings, GSD, AutoByTaste, Markdown, Browser, and Plugin.
- Plugin manifests already expose `ui.rightSidebarTabs` through `PluginRightSidebarTabItem`.
- Runtime stream events are handled centrally by `TasteCodeApp._applyEventToChat(...)`.

The missing layer is a common right-panel protocol. Today, each feature is wired with direct callbacks and enum branches. That makes browser links work, but it does not give agents or conversation messages a stable way to discover, query, or control right-panel tools.

---

## Target Model

Conversation and right-panel tools communicate through four small concepts.

### 1. Capabilities

Each right-panel feature registers a capability:

```dart
class RightPanelCapability {
  const RightPanelCapability({
    required this.id,
    required this.title,
    required this.kind,
    required this.available,
    required this.open,
    required this.selected,
    required this.commands,
    required this.summary,
  });

  final String id;
  final String title;
  final RightPanelCapabilityKind kind;
  final bool available;
  final bool open;
  final bool selected;
  final List<RightPanelCommandSpec> commands;
  final RightPanelCapabilitySummary summary;
}
```

Examples:

- `browser`: can `open_url`, `focus_tab`, `close_tab`, `open_external`.
- `markdown`: can `open_artifact`, `focus_tab`, `close_tab`.
- `review`: can `show_file_diff`, `set_diff_scope`, `refresh`.
- `settings`: can `open`, `show_section`, `reload`.
- `AutoByTaste`: can `open`, `start_brainstorming`, `start_transformer`, `approve`.
- `plugin:<plugin-id>:<tab-id>`: can run actions declared by plugin manifest.

### 2. Commands

All user/chat/agent actions are represented as commands:

```dart
class RightPanelCommand {
  const RightPanelCommand({
    required this.id,
    required this.type,
    required this.source,
    required this.payload,
  });

  final String id;
  final RightPanelCommandType type;
  final RightPanelCommandSource source;
  final Map<String, Object?> payload;
}
```

Required first-version command types:

- `open_tab`
- `close_tab`
- `focus_tab`
- `open_url`
- `open_artifact`
- `open_markdown`
- `show_review_file`
- `show_settings_section`
- `run_plugin_action`
- `start_AutoByTaste`
- `refresh_panel`

### 3. Results

Every command returns a result:

```dart
class RightPanelCommandResult {
  const RightPanelCommandResult({
    required this.commandId,
    required this.ok,
    required this.message,
    this.selectedCapabilityId = '',
    this.openedTabId = '',
  });

  final String commandId;
  final bool ok;
  final String message;
  final String selectedCapabilityId;
  final String openedTabId;
}
```

The result gives the conversation or runtime event handler a stable way to report success, fallback, or validation failure.

### 4. Snapshots

Before each turn, and on explicit agent request later, the app can summarize current panel state:

```dart
class RightPanelSnapshot {
  const RightPanelSnapshot({
    required this.selectedCapabilityId,
    required this.capabilities,
  });

  final String selectedCapabilityId;
  final List<RightPanelCapability> capabilities;
}
```

The snapshot is what lets users ask in chat: "What can I do in the right panel?" or "Open the settings permissions section." It also lets agents choose valid panel commands without guessing UI internals.

---

## File Structure

- Add: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_protocol.dart`
  - Pure command, result, capability, snapshot, validation, and serialization models.

- Add: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_controller.dart`
  - Stateless or lightly stateful command dispatch helpers.
  - Pure command validation helpers.
  - URL/artifact normalization helpers that call existing `browserUriForTarget`, `isBrowserPreviewableTarget`, and artifact helpers.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
  - Keep tab chrome primitives.
  - Allow tab descriptors to carry stable capability ids and command metadata.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
  - Build tabs from capability descriptors where practical.
  - Keep the existing body switch during the first phase.
  - Expose built-in capability summaries and supported command specs.

- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
  - Replace separate `onShowArtifactInReview` and `onOpenBrowserTarget` branches with a single `onConversationIntent` or `onRightPanelCommand` bridge.
  - Keep link behavior unchanged for users.

- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
  - Add `RuntimeUICommand` parsing for runtime events such as `{"type":"ui_command","uiCommand":{...}}`.
  - Add tests for JSON parsing and invalid payloads.

- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
  - Own the concrete command executor because it owns panel state.
  - Route chat link clicks, artifact menu actions, plugin panel actions, and runtime UI command events through one executor.
  - Add a `rightPanelSnapshotForPrompt()` or equivalent when sending turn context is implemented.

- Modify: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`
  - Expand pure model coverage.

- Modify: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
  - Add protocol parsing, validation, snapshot, and command tests.

- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`
  - Add end-to-end widget coverage for chat links, runtime UI commands, plugin actions, and mobile right-panel behavior.

---

## Task 1: Introduce Pure Protocol Models

**Files:**
- Add: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_protocol.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] Add enums for capability kind, command source, and command type.
- [ ] Add `RightPanelCommand`, `RightPanelCommandResult`, `RightPanelCapability`, `RightPanelCommandSpec`, and `RightPanelSnapshot`.
- [ ] Add JSON parsing only where needed for runtime events. UI-internal commands can be strongly typed constructors.
- [ ] Add stable command constructors:
  - `RightPanelCommand.openUrl(...)`
  - `RightPanelCommand.openArtifact(...)`
  - `RightPanelCommand.openTab(...)`
  - `RightPanelCommand.showSettingsSection(...)`
  - `RightPanelCommand.runPluginAction(...)`
- [ ] Add validation helpers:
  - only `http` and `https` URLs for `open_url`
  - file/artifact commands must resolve inside the workspace unless explicitly external
  - plugin action ids must be present in the plugin manifest
  - unknown command types return a failed result, not an exception in the UI loop
- [ ] Add tests for valid command parsing, invalid command parsing, and result serialization.

**Acceptance Criteria:**

- Protocol models compile without changing current UI behavior.
- Tests cover valid and invalid command payloads.
- No tab rendering is refactored yet.

---

## Task 2: Add a Right Panel Command Executor Facade

**Files:**
- Add: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_controller.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] Add a command executor method in `TasteCodeApp`, initially named `_executeRightPanelCommand(RightPanelCommand command)`.
- [ ] Move existing browser behavior into command execution:
  - `open_url` calls the current `_showBrowserInRightPanel`.
  - `open_artifact` calls existing `_showArtifactInReview` or `_openArtifact` behavior based on target type.
  - `open_tab` and `focus_tab` set the existing `_reviewMode`, open flags, and `_rightPanelVisible`.
- [ ] Keep `_showBrowserInRightPanel`, `_showArtifactInReview`, and `_openArtifact` as private lower-level operations during the migration.
- [ ] Return `RightPanelCommandResult` from every branch.
- [ ] Add a small `_rightPanelSnapshot()` method that reads current state and built-in tab availability.
- [ ] Add pure tests for command normalization where possible.

**Acceptance Criteria:**

- Current browser/artifact behavior still works.
- The executor can open Browser, Markdown, Review, Settings, GSD, AutoByTaste, and Plugin tabs through commands.
- Failed commands report a useful `RightPanelCommandResult.message`.

---

## Task 3: Route Conversation Links Through the Protocol

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/conversation.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] Replace `onOpenBrowserTarget` with `onRightPanelCommand` or a typed `onConversationIntent` callback.
- [ ] Update `_handleMarkdownHref(...)`:
  - HTTP URLs emit `RightPanelCommand.openUrl(source: chatLink, url: value)`.
  - browser-previewable artifacts emit `RightPanelCommand.openArtifact(source: chatLink, path: artifactPath, preferredSurface: browser)`.
  - non-browser artifacts emit `RightPanelCommand.openArtifact(source: chatLink, path: artifactPath, preferredSurface: review)`.
  - unhandled links continue copying to clipboard.
- [ ] Keep `linkifyBareHttpUrlsForMarkdown()` unchanged except for tests if required.
- [ ] Update all `_MessageView` and artifact chip call sites.
- [ ] Add widget coverage: clicking `https://example.com/demo` in assistant markdown opens/selects a Browser tab in the right panel.
- [ ] Add widget coverage: clicking a local markdown artifact opens/selects a Markdown tab.

**Acceptance Criteria:**

- User-clicked chat links keep the same visible behavior.
- Link actions use the same command executor as future agent commands.
- Browser tab deduplication still works.

---

## Task 4: Support Runtime UI Command Events

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] Add `RuntimeUICommand` parsing:

```json
{
  "type": "ui_command",
  "uiCommand": {
    "id": "cmd-1",
    "type": "open_url",
    "source": "agent",
    "payload": {
      "url": "https://example.com"
    }
  }
}
```

- [ ] Add `RuntimeEvent.uiCommand`.
- [ ] Add a `case 'ui_command'` branch to `_applyEventToChat(...)`.
- [ ] Execute the command through `_executeRightPanelCommand(...)`.
- [ ] Append a compact assistant-visible status only when useful:
  - success can be silent or "Opened browser tab: example.com"
  - failure should be visible: "Could not open panel command: unsupported URL scheme"
- [ ] Do not allow runtime UI commands to bypass permission or confirmation gates.
- [ ] Add tests for `ui_command` event parsing and command failure behavior.

**Acceptance Criteria:**

- Agents can open a browser tab, focus a panel tab, or show a settings section through a typed runtime event.
- Invalid commands do not crash the app.
- The command executor remains the only mutating path.

---

## Task 5: Expose Right Panel Capabilities to Conversation Context

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: runtime API request shape if needed after confirming backend support.
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`

- [ ] Build `RightPanelSnapshot` from current tab state, plugin manifest tabs, selected browser/markdown tabs, and workflow state.
- [ ] Create a compact textual summary for prompt context, for example:

```text
Right panel tools:
- browser: open_url, focus_tab, close_tab. Selected: false. Open tabs: example.com.
- settings: open, show_section. Open: false.
- AutoByTaste: start_brainstorming, start_transformer, approve. Active: inactive.
```

- [ ] Decide transport:
  - Phase A: prepend or append the panel summary to the user turn in the Flutter client under a clearly marked hidden/system-style prefix if the runtime API has no metadata field.
  - Phase B: add a structured `uiState` field to `/api/turn` and teach the Go runtime to include it in agent context.
- [ ] Keep summaries short and omit raw secrets/settings values.
- [ ] Include only command names and safe state summaries.
- [ ] Add tests that the snapshot omits unsafe raw settings and large browser URLs are trimmed.

**Acceptance Criteria:**

- The agent can answer "what tools are available in the right panel?" from current app state.
- The agent can infer valid command names without relying on UI enum names.
- Sensitive values are not leaked into prompt context.

---

## Task 6: Normalize Plugin Right-Panel Actions

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] Treat each plugin right-sidebar tab as a capability id:
  - `plugin:<plugin-id>:<tab-id>`
- [ ] Treat each `PluginRightSidebarActionItem` as a command spec.
- [ ] Route `_runPluginSidebarAction(...)` through `RightPanelCommand.runPluginAction(...)`.
- [ ] Keep existing `pluginSidebarActionPrompt(...)` behavior as the execution backend.
- [ ] Add command validation:
  - plugin must be enabled
  - tab id must exist
  - action id must exist
- [ ] Add tests for valid and invalid plugin commands.

**Acceptance Criteria:**

- Plugin tabs participate in the same snapshot and command system as built-in tabs.
- Agents can discover plugin tab actions from the panel snapshot.
- Invalid plugin command payloads fail safely.

---

## Task 7: Gradually Refactor Right Panel Rendering to Registry

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`
- Modify: `clients/flutter/tastecode_ui/lib/src/components/right_sidebar.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/right_panel_tabs_test.dart`

- [ ] Keep `ReviewPanelMode` until the command executor and tests are stable.
- [ ] Extract built-in tab descriptors into one helper that returns capability-backed descriptors.
- [ ] Replace repeated `if (mode == ReviewPanelMode.x)` open/close/restore blocks in `main.dart` with helper methods:
  - `_openRightPanelCapability(String id)`
  - `_closeRightPanelCapability(String id)`
  - `_focusRightPanelCapability(String id)`
- [ ] Keep body rendering switch in `_ReviewPanel` until all built-in features have capability ids.
- [ ] After behavior is covered, consider replacing `ReviewPanelMode` with `RightPanelSelection`:

```dart
class RightPanelSelection {
  const RightPanelSelection({required this.capabilityId, this.instanceId = ''});
  final String capabilityId;
  final String instanceId;
}
```

- [ ] Keep compatibility adapters for existing tests until migration is complete.

**Acceptance Criteria:**

- Adding a new right-panel tool no longer requires editing multiple enum branches in `main.dart`.
- Existing tab close/restore/fallback behavior is unchanged.
- Tests still cover fallback priority: Todos, Review, Settings, GSD, AutoByTaste, Plugin, Markdown, Browser.

---

## Task 8: Add Safety and Permission Rules

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/src/domain/right_panel_protocol.dart`
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Test: `clients/flutter/tastecode_ui/test/runtime_models_test.dart`
- Test: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] Allow `open_url` only for `http` and `https`.
- [ ] Open `file:` targets only through artifact/file commands that resolve against workspace paths.
- [ ] Require confirmation for commands that can mutate state or trigger external effects:
  - persistent settings save
  - AutoByTaste approval
  - external browser open, if source is agent
  - plugin action marked dangerous in a future manifest field
- [ ] Record source in each command result:
  - `chatLink`
  - `userPanel`
  - `agent`
  - `plugin`
  - `system`
- [ ] For agent-origin commands, prefer in-app right-panel actions over external OS actions.
- [ ] Add tests for blocked schemes such as `javascript:`, `file:`, and empty URLs.

**Acceptance Criteria:**

- Runtime or agent commands cannot perform arbitrary external opens.
- The user gets a clear failure message for blocked commands.
- Existing user-click behavior still works for normal HTTP URLs and workspace artifacts.

---

## Task 9: Mobile Behavior

**Files:**
- Modify: `clients/flutter/tastecode_ui/lib/main.dart`
- Modify: `clients/flutter/tastecode_ui/test/widget_test.dart`

- [ ] Ensure every command that opens/selects a right-panel capability also opens the end drawer on mobile.
- [ ] Keep command execution independent from whether the panel is visible at desktop width.
- [ ] Add mobile widget tests:
  - chat HTTP link opens browser tab inside the right drawer
  - agent `ui_command.open_url` opens browser tab inside the right drawer
  - `open_tab` for Settings opens the full-screen/mobile settings experience if that refactor is active
- [ ] Avoid duplicating mobile-specific command logic in conversation widgets.

**Acceptance Criteria:**

- Conversation-to-panel commands work the same on mobile and desktop.
- Mobile-specific drawer/full-screen behavior is handled at the executor boundary.

---

## Task 10: Backend Follow-Up for Agent-Controlled UI

**Files:**
- Modify after API design is agreed:
  - `go/internal/runtime/...`
  - `go/cmd/tastecode/...`
  - Flutter `TasteCodeApi.streamTurn(...)`

- [ ] Add a structured UI state field to turn requests if prompt-prefix transport is not sufficient:

```json
{
  "input": "...",
  "chatId": "...",
  "workspaceRoot": "...",
  "uiState": {
    "rightPanel": {
      "selectedCapabilityId": "browser",
      "capabilities": []
    }
  }
}
```

- [ ] Add an agent-visible instruction that UI manipulation must use `ui_command` events or an equivalent tool result.
- [ ] Decide whether UI commands are emitted:
  - directly as runtime stream events, or
  - through a dedicated built-in tool such as `ui.right_panel.open_url`.
- [ ] Prefer a tool-based model for agent-origin commands once available, because it makes permission checks and audit trails clearer.
- [ ] Add Go tests for serialization and stream emission.

**Acceptance Criteria:**

- The runtime can emit a typed UI command event.
- Flutter executes supported commands and rejects unsupported commands safely.
- Agent UI actions are auditable in stream/tool history.

---

## Recommended Implementation Order

1. Add pure protocol models and tests.
2. Add the `TasteCodeApp` executor facade while preserving current behavior.
3. Route conversation link clicks through the executor.
4. Add runtime `ui_command` event parsing and execution.
5. Add right-panel snapshot summaries.
6. Normalize plugin actions into capabilities.
7. Refactor tab state/open/close/focus helpers away from repeated enum branches.
8. Add backend support for structured `uiState` and agent-origin UI commands.

This order keeps the user-visible URL/browser behavior working from the first behavioral step while creating a stable internal protocol before touching runtime/backend agent control.

---

## Testing Matrix

- Pure protocol tests:
  - parse valid `open_url`
  - reject invalid scheme
  - reject missing payload
  - serialize result
  - snapshot includes built-in capabilities

- Existing tab tests:
  - selected mode remains selected when available/open
  - closed selected tab falls back correctly
  - dynamic Browser/Markdown/Plugin tabs still win when selected

- Conversation widget tests:
  - assistant markdown bare URL is linkified
  - clicking HTTP markdown link opens Browser right-panel tab
  - clicking browser-previewable artifact opens Browser tab
  - clicking markdown artifact opens Markdown tab

- Runtime event tests:
  - `ui_command.open_url` opens Browser tab
  - invalid `ui_command` appends a visible failure
  - command event does not mark the turn failed by itself

- Mobile tests:
  - command opens the right drawer
  - selected tab is visible in drawer

- Plugin tests:
  - plugin right-sidebar tab appears as capability
  - plugin action command generates existing plugin prompt
  - unknown plugin/action id fails safely

---

## Acceptance Criteria

- The conversation can open right-panel browser tabs through the same command path used by agents.
- The right panel exposes a stable capability snapshot that can be included in conversation context.
- Runtime/agent UI commands can open or focus safe right-panel tools without direct widget coupling.
- Browser URL clicks, artifact links, Settings, GSD, AutoByTaste, Review, Todos, Markdown, and Plugin tabs keep their current user-visible behavior.
- Invalid or unsafe commands fail safely and visibly.
- Adding a new right-panel tool requires adding a capability and executor branch, not scattered conversation callbacks and enum conditionals.
