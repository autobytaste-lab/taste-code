# TasteCode UI MCP Tool Manager Design

Date: 2026-05-10

## Summary

Add a first-class MCP Tool Manager to `tastecode_ui` so users can inspect configured MCP servers, see discovered MCP tools, understand startup/auth failures, and refresh/reconnect discovery without leaving the app. The first version should be operational and read-focused: list servers and tools reliably, surface health clearly, and route deeper configuration edits through existing Settings / Advanced JSON.

## Goals

- Show all configured MCP servers in TasteCode UI.
- List discovered tools per server, including qualified tool names.
- Show lifecycle status: configured, starting, ready, degraded, unsupported, auth required, and previous persisted state when available.
- Provide manual refresh/reconnect actions for server/tool discovery.
- Make MCP visibility available from the app shell, not only through CLI logs or `/doctor`.
- Preserve current MCP runtime behavior and degraded startup semantics.
- Keep advanced MCP config editing in Settings rather than building a full config editor in v1.

## Non-goals

- Do not redesign MCP protocol handling or tool invocation semantics.
- Do not replace the existing Settings JSON editor for MCP configuration.
- Do not add marketplace install flows for MCP servers in v1.
- Do not expose raw secrets, OAuth tokens, or full environment variables in the UI.
- Do not make tool invocation from the manager a primary v1 workflow; chat/tool execution remains the way tools run.

## Current Context

The Go runtime already owns MCP configuration and lifecycle:

- `go/internal/mcp/stdio_manager.go` defines `McpServerManager`, `ManagedMcpTool`, `McpServerStatusSnapshot`, discovery, cached tools, reset/restart behavior, unsupported server tracking, and status persistence.
- `go/cmd/tastecode/main.go` builds the MCP manager from settings via `mcpServerManagerFromConfig(...)`, passes it into runtime options, and stores status at `mcp-status.json`.
- `McpServerManager.StatusSnapshots()` provides stable server status.
- `McpServerManager.DiscoverToolsBestEffort(...)` returns tools plus failed and unsupported servers without failing the whole runtime.

The Flutter UI already has suitable surfaces:

- Settings is available as a right-panel tab and still supports Advanced JSON.
- Plugin management exists as a separate dialog with summary rows and enable/disable actions.
- The right-panel tab system supports operational side panels such as Todos, Review, Settings, GSD, AutoByTaste, Browser, Markdown, and Plugin.
- `TasteCodeApi` centralizes HTTP endpoints in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.

## User-Facing Behavior

The MCP Tool Manager appears as an app-management surface, similar in weight to Plugins and Settings.

Primary entry points:

- Project sidebar action: `MCP Tools`.
- Settings section shortcut: `Open MCP Tool Manager`.
- Optional right-panel tab: `MCP`, available when the runtime exposes MCP status.

The manager shows three zones:

1. Summary header.
2. Server list.
3. Tool list/details for the selected server.

The summary header includes:

- Configured server count.
- Ready server count.
- Discovered tool count.
- Degraded/failed count.
- Unsupported/auth-required count.
- Last refreshed timestamp.
- Refresh action.

Each server row shows:

- Server name.
- Transport.
- State.
- Phase.
- Tool count.
- Resource count.
- Last error or previous error when present.
- Auth-required / unsupported badges.
- Reconnect action when supported.

Selecting a server shows its tools:

- Raw tool name.
- Qualified tool name, for example `mcp__github__list_pull_requests`.
- Description when available.
- Input schema summary with expandable raw JSON.
- Server state and discovery cache age.

Empty states should be explicit:

- No MCP servers configured.
- Servers configured, no tools discovered yet.
- Server needs auth.
- Server degraded or unsupported.
- Runtime does not expose MCP manager endpoint yet.

## Information Architecture

MCP Tool Manager should not be folded into the existing Plugin Manager. Plugins and MCP servers are different operational concepts:

- Plugins are local TasteCode extension bundles with manifests, UI declarations, and enabled state.
- MCP servers are external tool providers configured through runtime settings.

Settings can reference the manager, but MCP gets its own focused manager view because users need to debug server/tool availability quickly during chat.

## Backend API

Add a small web UI API under `/api/mcp`.

### `GET /api/mcp`

Returns the current manager snapshot without necessarily forcing rediscovery.

```json
{
  "available": true,
  "updatedAt": "2026-05-10T12:00:00Z",
  "summary": {
    "serverCount": 5,
    "readyCount": 3,
    "toolCount": 24,
    "degradedCount": 1,
    "unsupportedCount": 1,
    "authRequiredCount": 1
  },
  "servers": [
    {
      "name": "github",
      "transport": "stdio",
      "state": "ready",
      "phase": "list_tools",
      "initialized": true,
      "toolCount": 18,
      "resourceCount": 0,
      "restartCount": 0,
      "lastError": "",
      "unsupported": false,
      "authRequired": false
    }
  ],
  "tools": [
    {
      "server": "github",
      "name": "list_pull_requests",
      "qualifiedName": "mcp__github__list_pull_requests",
      "description": "List pull requests",
      "inputSchema": {}
    }
  ],
  "failures": [],
  "unsupported": []
}
```

If no MCP manager is configured:

```json
{
  "available": false,
  "updatedAt": "2026-05-10T12:00:00Z",
  "summary": {
    "serverCount": 0,
    "readyCount": 0,
    "toolCount": 0,
    "degradedCount": 0,
    "unsupportedCount": 0,
    "authRequiredCount": 0
  },
  "servers": [],
  "tools": [],
  "failures": [],
  "unsupported": []
}
```

### `POST /api/mcp/refresh`

Runs best-effort discovery and returns the same response shape as `GET /api/mcp`.

This should call `DiscoverToolsBestEffort(ctx)` with a short request timeout. It must not fail the whole response when one server fails.

### `POST /api/mcp/servers/{server}/reconnect`

Resets/reconnects one server when the manager supports it, then runs discovery for that server or returns the refreshed global snapshot.

If this requires exposing a new safe method on `McpServerManager`, prefer a narrow exported method such as `ReconnectServer(ctx, serverName string)` that wraps existing reset/discovery behavior.

## Backend Data Mapping

Add DTOs in `go/internal/webui/server.go`:

- `mcpResponse`
- `mcpSummaryDTO`
- `mcpServerDTO`
- `mcpToolDTO`
- `mcpFailureDTO`
- `mcpUnsupportedDTO`

Map from:

- `mcppkg.McpServerStatusSnapshot`
- `mcppkg.ManagedMcpTool`
- `mcppkg.McpDiscoveryFailure`
- `mcppkg.UnsupportedMcpServer`

The response should sort servers and tools by server/name for stable UI and test output.

Security rules:

- Do not include command args, environment variables, OAuth tokens, headers, or raw config secrets.
- Include transport and endpoint category only when safe.
- Include error text because users need diagnosis, but avoid attaching raw request headers or token paths beyond existing status fields.

## Flutter Data Model

Add models in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`:

- `McpManagerSnapshot`
- `McpManagerSummary`
- `McpServerStatus`
- `McpToolSummary`
- `McpDiscoveryFailure`
- `UnsupportedMcpServerSummary`

Add API methods:

- `TasteCodeApi.fetchMcpTools()`
- `TasteCodeApi.refreshMcpTools()`
- `TasteCodeApi.reconnectMcpServer(String serverName)`

The models should tolerate older runtimes by treating `404` as unavailable and showing a compatibility message instead of crashing the panel.

## Flutter UI

Add `clients/flutter/tastecode_ui/lib/src/components/mcp_tool_manager.dart` as a `part` of `main.dart`.

Primary widgets:

- `_McpToolManagerPanel`
- `_McpSummaryBar`
- `_McpServerList`
- `_McpServerRow`
- `_McpToolList`
- `_McpToolDetail`
- `_McpStatusBadge`
- `_McpEmptyState`

The UI should use existing app colors, text weights, compact rows, and right-panel density. Avoid card-heavy marketing layout. The manager is an operational diagnostic surface, so it should be dense, scan-friendly, and quiet.

Suggested layout:

- Desktop/right-panel width: vertical split with summary, server list, and selected server tools.
- Wider panel: two columns, servers left and tools/details right.
- Mobile: single-column list with server expansion sections.

Actions:

- Refresh all.
- Reconnect selected server.
- Copy qualified tool name.
- Open Settings / Advanced JSON.
- Open Doctor MCP guidance if a command or route exists later.

## Shell Integration

Add `ReviewPanelMode.mcp`.

Right-panel tab behavior:

- `MCP` tab is available when the runtime endpoint exists or when a snapshot has ever loaded.
- Clicking the sidebar MCP action opens the right panel and selects `ReviewPanelMode.mcp`.
- Closing the MCP tab does not affect running MCP servers.
- Refreshing the right panel should refresh MCP state when MCP tab is selected.

State in `TasteCodeApp`:

- `_mcpSnapshot`
- `_mcpLoading`
- `_mcpError`
- `_mcpTabOpen`
- `_selectedMcpServerName`

Startup behavior:

- Do not block initial chat load on MCP discovery.
- Load MCP snapshot in the background after session/settings load.
- Refresh on demand from the panel.

## Relationship To Settings

MCP configuration remains in Settings / Advanced JSON in v1.

The MCP manager can offer:

- Open Settings action.
- Open MCP settings section when a friendly section exists.
- Inline hint showing the relevant JSON root, such as `mcp` or `mcpServers`.

It should not attempt to edit server command, args, headers, OAuth, or environment variables directly in v1.

## Error Handling

- Runtime endpoint unavailable: show an older-runtime compatibility empty state.
- MCP manager unavailable: show no-manager state and link to Settings.
- Server discovery failure: keep other servers and tools visible, mark failed server as degraded.
- Unsupported transport: show unsupported badge with reason.
- Auth required: show auth-required badge and reason. Future OAuth actions can attach here.
- Reconnect failure: show inline error on the selected server and leave the previous snapshot visible.

## Testing Plan

Backend tests in `go/internal/webui/server_test.go`:

- `GET /api/mcp` returns unavailable snapshot when no manager is configured.
- `GET /api/mcp` returns sorted server status snapshots.
- `POST /api/mcp/refresh` returns tools and failures from best-effort discovery.
- Response omits command args, env, headers, and token data.
- Method validation returns `405` for unsupported methods.

Flutter model tests in `clients/flutter/tastecode_ui/test/runtime_models_test.dart`:

- Parse available MCP snapshot with servers/tools.
- Parse unavailable MCP snapshot.
- Parse failures and unsupported/auth-required servers.
- `TasteCodeApi` treats `404` as unavailable if using a helper path.

Flutter widget tests:

- Opening MCP action selects right-panel MCP tab.
- Summary counts render correctly.
- Server list renders ready/degraded/unsupported/auth-required states.
- Selecting a server filters tools.
- Refresh action calls the refresh callback and preserves previous data while loading.
- Reconnect action targets the selected server.

## Acceptance Criteria

- Users can open an MCP Tool Manager from `tastecode_ui`.
- Users can see configured MCP servers and discovered MCP tools.
- Users can tell why a server is unavailable, unsupported, or auth-blocked.
- Users can refresh MCP discovery from the UI.
- Users can reconnect one server from the UI when supported.
- Users can copy qualified tool names.
- No secrets or raw environment data are exposed in the manager.
- Older runtimes fail gracefully with a compatibility message.
- Existing chat, plugin manager, settings, and MCP runtime behavior continue to work.
