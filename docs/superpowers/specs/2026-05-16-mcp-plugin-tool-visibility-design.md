# MCP Plugin Tool Visibility Design

## Summary

TasteCode will let users enable or disable individual MCP tools from each plugin's marketplace detail panel. Disabled tools are enforced by the backend by hiding them from MCP tool discovery/listing for new turns. Tool state is global to the plugin installation, defaults to enabled, and takes effect immediately without restarting the MCP server or app.

This design is intentionally scoped to compact controls inside the existing plugin detail view. It does not add cross-plugin tool search, schema previews, or a generalized MCP policy engine.

## Goals

- Show all known MCP tools for a plugin in the plugin marketplace detail panel.
- Show compact metadata for each tool: name, description, and enabled state.
- Allow users to toggle each tool on or off.
- Persist tool state globally for the plugin installation.
- Default newly discovered tools to enabled.
- Hide disabled tools from MCP discovery/listing used by agents and clients for new turns.
- Apply changes immediately for subsequent discovery/listing calls without restarting MCP servers.

## Non-Goals

- Cross-plugin MCP tool search or filtering.
- Input schema preview in the marketplace UI.
- Per-workspace, per-chat, or per-user overrides.
- A broad policy engine for all tool types.
- Required direct-call rejection for disabled tools. The required enforcement is hiding disabled tools from discovery/listing.

## Architecture

The backend remains the source of truth for MCP tool visibility. It stores per-plugin, per-server, per-tool disabled state in settings and annotates existing plugin MCP summaries with each tool's effective `enabled` value.

The existing plugin summary API already returns MCP metadata through `GET /api/plugins`, including `plugin.mcp.tools`. The design extends that tool DTO with an `enabled` field. The Flutter marketplace renders this data directly in the selected plugin's detail panel.

Runtime enforcement happens at the MCP discovery/listing boundary. The MCP manager may still cache all raw discovered tools internally, but every user-facing or agent-facing tool listing must filter out disabled tools before returning results.

## Persistence Model

Settings should store disabled tools rather than enabled tools because the default is enabled. A conceptual shape is:

```json
{
  "plugins": {
    "disabledMcpTools": {
      "github@external": {
        "github": {
          "search_repositories": true
        }
      }
    }
  }
}
```

Keys:

- `pluginId`: the plugin installation ID, such as `github@external`.
- `serverName`: the declared MCP server name from the plugin manifest, not the generated runtime server name.
- `toolName`: the raw MCP tool name exposed by the MCP server.

Semantics:

- Missing entry means enabled.
- `true` means disabled.
- Re-enabling a tool removes the disabled entry or sets it to false and cleans empty maps when practical.

## Backend API

Add a plugin action endpoint in the existing plugin route family:

```text
POST /api/plugins/{pluginId}/mcp/{serverName}/tools/{toolName}/enabled
```

Request body:

```json
{ "enabled": false }
```

Response:

- On success, return the refreshed `pluginsResponse`, matching the existing plugin enable/disable endpoint pattern.
- On unknown plugin ID, return `404`.
- On unknown MCP server, return `404`.
- On empty tool name, return `400`.
- On unknown tool name for that plugin/server, return `404` or `400`; the implementation should reject unknown tools instead of creating stale future overrides.

## API DTO Changes

Extend `pluginMCPToolDTO` with:

```go
Enabled bool `json:"enabled"`
```

Existing fields stay unchanged:

- `name`
- `serverName`
- `description`

When assembling `pluginMCPSummaryDTO`, the server checks settings for each known tool and sets `enabled` to false only when the tool is explicitly disabled.

Flutter's `PluginMcpToolItem` gains a matching `enabled` field. The parser defaults missing `enabled` to `true` for backward compatibility with older servers or cached responses.

## Runtime Enforcement

Disabled tools must be hidden from MCP tool discovery/listing results used by agents and clients for new turns.

Filtering should use this identity:

- plugin ID
- declared MCP server name
- raw MCP tool name

The current runtime can refer to plugin MCP servers by generated runtime names. The implementation should include a helper that maps generated runtime server names back to plugin ID and declared server name when filtering cached MCP tools. Where code already has plugin context, it should use declared server names directly.

No MCP process restart is required. A toggle updates settings, and subsequent discovery/listing calls consult the latest disabled-tool state.

Direct calls to disabled tools are not part of the required enforcement behavior. A future safety backstop may reject direct calls, but this design only requires hiding disabled tools from discovery/listing.

## Flutter Marketplace UI

The existing plugin marketplace remains organized around plugin cards and a selected plugin detail panel.

Add an **MCP tools** section to the selected plugin detail panel. Each compact row shows:

- Tool name.
- Tool description when available.
- Enabled/disabled switch.

Behavior:

- Show the MCP tools section only when the plugin has known MCP tools.
- If the plugin declares MCP servers but has no known tools, optionally show a muted message such as "No MCP tools discovered yet.".
- For plugins with multiple MCP servers, group rows by server label so duplicate tool names remain understandable.
- Disable the switch while its toggle request is in flight.
- On success, replace the marketplace plugin list with the returned `pluginsResponse`.
- On failure, keep the previous visible state and show the existing marketplace error surface or toast style.

## Data Flow

1. Plugin MCP server is enabled or already running.
2. MCP manager discovers and caches tools as it does today.
3. Server summary assembly reads cached tools and smoke-test fallback metadata.
4. For each known tool, the server checks disabled-tool settings.
5. Marketplace receives tool name, description, server name, and enabled state.
6. User toggles a tool.
7. Backend updates settings and returns a refreshed plugin list.
8. Future MCP discovery/listing results hide disabled tools.
9. New agent turns no longer see disabled tools as available.

## Edge Cases

- **No MCP tools:** hide the section or show a muted empty message only if the plugin declares MCP servers.
- **Missing secrets or OAuth:** keep existing MCP server status behavior. Tool toggles appear only for known tools.
- **Tool disappears after server update:** keep disabled settings harmlessly; do not render missing tools until discovered again.
- **Duplicate tool names across servers:** state is keyed by server and tool, so disabling one does not disable the other.
- **Toggle races:** backend settings are authoritative; frontend uses the latest returned plugin list.
- **Discovery cache unavailable:** UI may fall back to existing smoke-test metadata, but runtime enforcement applies to actual discovery/listing output.

## Testing Plan

Backend tests:

- Plugin MCP summaries include `enabled: true` by default for known MCP tools.
- A disabled tool appears in summaries as `enabled: false`.
- The toggle endpoint persists disabled/enabled state and returns a refreshed plugin list.
- Unknown plugin, unknown server, empty tool, and unknown tool validation return expected errors.
- Disabled tools are filtered from MCP discovery/listing results used by new turns.
- Duplicate tool names on different MCP servers are treated independently.

Flutter tests:

- `PluginMcpToolItem.fromJson` parses `enabled` and defaults missing values to true.
- Plugin detail panel renders compact MCP tool rows.
- Toggle calls the API and updates the local plugin list from the response.
- Toggle failure leaves previous state visible and shows an error.

Manual acceptance:

1. Add or enable an MCP plugin with discovered tools.
2. Open plugin detail panel and see tool name, description, and switch.
3. Turn one tool off.
4. Start a new turn and verify that tool is no longer listed or available to the agent.
5. Turn the tool back on and verify it appears again for new turns without restart.

## Implementation Boundaries

The implementation should focus on existing files and patterns:

- Go web UI DTOs and plugin handlers in `go/internal/webui/server.go` or extracted web UI plugin handler files if refactoring is needed.
- Plugin settings helpers in `go/internal/config` and plugin-related structures in `go/internal/plugin` as needed.
- MCP tool discovery/list filtering in the MCP manager/runtime path.
- Flutter API client/model updates in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
- Plugin marketplace detail widgets in `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart` and `plugin_marketplace_widgets.dart`.

Avoid unrelated refactoring. If a large file must be touched, keep changes focused around the feature and follow existing test patterns.
