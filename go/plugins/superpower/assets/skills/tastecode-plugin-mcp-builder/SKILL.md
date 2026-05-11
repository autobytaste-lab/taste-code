---
name: tastecode-plugin-mcp-builder
description: Use when building, modifying, or reviewing TasteCode Go plugins, MCP server integrations, plugin-provided tastecode_ui right-panel tabs, or the Flutter plugin manager. Guides agents through runtime contracts, MCP configuration, plugin manifests, UI/UX behavior, verification, and review output.
---

# TasteCode Plugin MCP Builder

Use this skill before creating, modifying, or reviewing TasteCode extensions:

- bundled plugins under `go/plugins/*`;
- plugin tools, manifests, slash-command flows, or workflow assets;
- MCP server presets or MCP client/runtime behavior;
- `tastecode_ui` right-panel tabs declared by plugin `ui.rightSidebarTabs`;
- the Flutter plugin manager and plugin marketplace page.

This skill is advisory. It does not add runtime gates by itself. It tells the agent what to inspect, design, implement, verify, and report.

## First Checks

Inspect the current code before deciding architecture:

- Plugin manifests and drivers: `go/plugins/*/plugin.json`, `go/plugins/*/tools/*`.
- Plugin loader/runtime: `go/internal/plugin`, `go/internal/plugins`, `go/internal/runtime/plugin_tools.go`, `go/internal/webui/server.go`.
- MCP config/runtime: `go/internal/config/types.go`, `go/internal/mcp`, `go/internal/runtime/mcp_tool_bridge.go`, `go/internal/runtime/tool_executor.go`.
- Slash command routing: `go/internal/commands/slash_commands.go`, `go/cmd/tastecode/main.go`.
- Flutter API models and UI: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, `clients/flutter/tastecode_ui/lib/main.dart`, `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`.
- Tests near the touched code: Go `_test.go` files, Flutter `test/*`.

If any required context is missing, stop and report the missing file, setting, credential, or user decision. Do not infer security or UI behavior from naming alone.

## Choose The Extension Shape

Use MCP when the extension connects TasteCode to an external system with tools, resources, OAuth, or live remote state.

Use a TasteCode plugin when the extension is a workflow, prompt pack, slash-command surface, bundled local driver, persistent planning state, or right-panel user experience.

Use both when a TasteCode workflow needs a curated UX around an external system. In that case, keep the MCP server responsible for external actions and make the plugin responsible for intent, state, instructions, and UI affordances.

Avoid duplicating existing built-in tools. Prefer existing runtime APIs over shelling out unless the external project only exposes a CLI.

## Plugin Contract

For every plugin, define this contract before implementation and verify it before completion:

- Purpose: one narrow workflow family, not a grab bag.
- Inputs: explicit JSON schema, aliases only when they reduce user friction.
- Outputs: structured JSON with `ok`, useful fields, and actionable `error` text.
- Side effects: exact files, directories, network calls, subprocesses, generated artifacts, or deployment operations.
- Workspace behavior: use `TASTECODE_WORKSPACE` and `TASTECODE_CWD`; write project state under expected workspace paths such as `.planning/<plugin>` or `.tastecode/<plugin>`.
- Permissions: set the narrowest practical plugin permissions and `requiredPermission`; privileged behavior must be visible in action names, status, and output.
- Secrets: never print tokens, OAuth codes, private env values, full auth headers, or private local session contents.
- Long work: expose progress, reports, resumable state, or a plan instead of silently blocking.
- Failure handling: return structured errors; do not hide partial failures or crash with raw stack traces in normal paths.

Bundled plugin manifests should follow the existing pattern:

```json
{
  "name": "example",
  "version": "0.1.0",
  "description": "Short workflow description.",
  "defaultEnabled": true,
  "permissions": ["read", "write"],
  "ui": {
    "rightSidebarTabs": []
  },
  "tools": [
    {
      "name": "example",
      "description": "Tool contract.",
      "inputSchema": {
        "type": "object",
        "additionalProperties": false,
        "properties": {}
      },
      "command": "./tools/example.py",
      "requiredPermission": "workspace-write"
    }
  ]
}
```

## MCP Contract

For every MCP integration, define:

- Server name and aliases, if any.
- Transport: `stdio`, `http`, `sse`, or `ws`.
- Auth model: env token, `headers_helper`, OAuth through `mcp_auth`, CLI login, or unauthenticated.
- Tool/resource discovery path: call `mcp` with `{"server":"name","tool":"__list_tools"}` and use `list_mcp_resources`/`read_mcp_resource` when resources exist.
- Failure modes: missing binary, missing Docker, missing token, OAuth required, unreachable endpoint, degraded lifecycle, unsupported transport.
- User-visible recovery: exact env vars, login command, settings entry, or restart step.

Prefer settings-driven `mcpServers` entries over hardcoded server logic. Do not commit secrets to project settings. Use `headers_helper` for token injection when possible.

Example remote HTTP server:

```json
{
  "mcpServers": {
    "example-api": {
      "type": "http",
      "url": "https://example.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$EXAMPLE_API_TOKEN\""
    }
  }
}
```

Example stdio server:

```json
{
  "mcpServers": {
    "example-local": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@example/mcp-server"],
      "env": {"EXAMPLE_MODE": "tastecode"}
    }
  }
}
```

When adding default MCP presets, update config defaults, docs, doctor/status behavior if applicable, and focused tests. MCP behavior must remain mockable; do not require live credentials in unit tests.

## Right-Panel UI/UX Contract

Use plugin right-panel tabs for compact workflow controls and status, not landing pages. The right panel supports the chat; it should not replace the conversation.

For each `ui.rightSidebarTabs` entry, define:

- `id`: stable, lowercase, unique within the plugin.
- `title`: short label that fits a tab.
- `icon`: existing supported icon name when possible; add Flutter mapping only when needed.
- `description`: concrete purpose, not marketing copy.
- `renderer`: usually `workflowPanel` unless a dedicated renderer is intentionally implemented.
- `tool`: plugin tool name.
- `inputLabel` and `inputHint`: short, action-specific, no feature tutorial text.
- `defaultOpen`: true only when the workflow should appear by default.
- `actions`: small set of clear commands; one primary action at most.

Action labels must reveal meaningful work before it starts. Avoid vague labels for privileged operations. For example, prefer `Deploy Preview`, `Fetch Issues`, or `Generate Plan` over `Run`.

Right-panel states to design:

- Available: plugin enabled and tab metadata valid.
- Closed: tab can be restored without losing plugin state.
- Selected: tab content is visible and focused.
- Empty: no session/data yet.
- Loading: long action in progress with visible status.
- Success: latest result or artifact is visible.
- Error: actionable message with recovery.
- Disabled/unavailable: plugin disabled, missing credential, missing local dependency, or load failure.

Follow existing UI conventions:

- Keep density compact; no hero pages, decorative cards, or full-page marketing sections in the right panel.
- Use restrained panels, concise headers, small status chips, clear action hierarchy, and readable spacing.
- Do not nest cards inside cards.
- Do not put instructional prose in the UI when labels, controls, and state can communicate the workflow.
- Keep long text from overflowing buttons, tabs, chips, and right-panel rows.
- Preserve tab lifecycle helpers: `pluginRightSidebarTabs`, `pluginRightSidebarTabKey`, open/selected/close/restore behavior.
- Respect dedicated built-in tabs such as Superpower, GSD, Todos, Review, Settings, Browser, and Markdown.

If the manifest needs a new icon string, update `pluginSidebarIcon` and add a focused Flutter test for the mapping.

## Plugin Manager Contract

The plugin manager is the place to discover, enable, disable, and inspect plugins. Do not move workflow execution into the plugin manager unless the existing marketplace pattern already supports it.

When changing plugin-manager behavior, verify:

- `/api/plugins` returns plugin metadata, failures, enabled state, UI metadata, and tool counts.
- `POST /api/plugins/{id}/enabled` persists state through settings without losing unrelated settings.
- The Flutter plugin page can refresh, filter, open details, toggle enabled state, and return to chat.
- Disabled plugins do not expose active right-panel tabs.
- Load failures are visible and actionable.
- Enabling a plugin does not imply external auth has succeeded.

Keep plugin-manager copy factual and short. It should explain origin, kind, permissions, available tabs/actions, failure state, and privacy implications without becoming a product page.

## Build Workflow

Use this order when implementing:

1. Define whether the work is plugin-only, MCP-only, or plugin plus MCP.
2. Write the runtime contract: purpose, inputs, outputs, side effects, auth, permissions, files, and failure modes.
3. For MCP, add or update settings/presets and mockable lifecycle/tool tests.
4. For plugins, add or update `plugin.json`, driver code, assets, slash command routing if needed, and plugin runtime tests.
5. For right-panel UI, update manifest metadata first; change Flutter only when generic rendering cannot satisfy the workflow.
6. For plugin manager changes, update Web API tests and Flutter model/widget tests together.
7. Update docs only when behavior, setup, or user commands change.
8. Run focused tests before broad tests.

Use existing patterns before creating new abstractions. Keep changes scoped to the extension surface requested by the user.

## Verification

Pick the smallest useful set:

- Plugin manifest/load: `cd go && go test ./internal/plugin ./internal/webui`.
- MCP config/runtime: `cd go && go test ./internal/config ./internal/mcp ./internal/runtime`.
- Slash commands: `cd go && go test ./internal/commands ./cmd/tastecode`.
- Flutter plugin/right-panel models: `cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/right_panel_tabs_test.dart`.
- Flutter UI changes: add or run the focused widget test that covers the visible behavior.
- Python plugin driver: run the driver with representative JSON payloads and failure payloads.

Do not use live third-party services in default tests. Gate live checks behind credentials and document them as optional.

## Output For Creation

When creating or modifying an extension, report:

```markdown
## TasteCode Extension Plan

**Mode:** Creation
**Shape:** Plugin | MCP | Plugin + MCP
**Name:** <name>

### Runtime Contract
- Purpose:
- Inputs:
- Outputs:
- Side effects:
- Auth and secrets:
- Permissions:
- Artifact locations:
- Failure modes:

### MCP Design
- Applies: Yes | No
- Server name:
- Transport:
- Auth:
- Tools/resources:
- Settings/docs/tests:

### Plugin Design
- Applies: Yes | No
- Manifest:
- Driver:
- Slash commands:
- State/artifacts:

### tastecode_ui UX
- Right-panel tab: Yes | No
- Plugin manager changes: Yes | No
- Title/icon/actions:
- States:
- Error and disabled behavior:

### Verification
- Tests to run:
- Optional live checks:
- Known risks:
```

Replace every placeholder with concrete information.

## Output For Review

When reviewing an extension, report:

```markdown
## TasteCode Extension Review

**Mode:** Review
**Shape:** Plugin | MCP | Plugin + MCP
**Name:** <name>

### Files Reviewed
- `<path>`

### Runtime Contract
**Rating:** Pass | Needs work | Blocking
- Finding:
- Risk:
- Required action:

### MCP Contract
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Plugin Contract
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### tastecode_ui UX
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Plugin Manager
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Recommendation
Proceed | Proceed with follow-up | Do not proceed until blocking issues are fixed
```

If a section has no findings, write `No issues found.` Do not leave template placeholders in the final response.

## Severity Rules

- `Pass`: the inspected surface satisfies the contract.
- `Needs work`: non-blocking gap that should be fixed or tracked.
- `Blocking`: secret exposure, hidden privileged behavior, destructive ambiguity, permission bypass, broken auth recovery, runtime crash, unmockable live dependency in tests, or UI that hides risky behavior.
- `Not applicable`: the surface does not exist for this extension.

Blocking issues stop the work until fixed or explicitly accepted by the user.
