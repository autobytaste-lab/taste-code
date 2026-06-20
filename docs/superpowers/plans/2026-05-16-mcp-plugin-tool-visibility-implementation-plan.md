# MCP Plugin Tool Visibility Implementation Plan

## Goal

Make MCP plugin tool visibility match the approved design: plugin enable/disable state must control which plugin MCP tools are exposed to the runtime model, the plugin marketplace must display discovered tools clearly, and backend/frontend tests must lock the behavior down without leaking secrets.

Approved design: `docs/AutoByTaste/specs/2026-05-16-mcp-plugin-tool-visibility-design.md`

## Current State Notes

- Backend plugin API lives in `go/internal/webui/server.go`.
  - `/api/plugins` is served by `handlePlugins()` and returns `s.pluginsResponse()`.
  - Plugin DTOs include `pluginDTO.Enabled`, `pluginDTO.MCP`, `pluginMCPSummaryDTO.Tools`, and `pluginMCPToolDTO`.
  - MCP status endpoint is routed by `handlePluginAction()` to `handlePluginMCPStatus()` for `/api/plugins/{id}/mcp`.
- Plugin enablement is persisted by `config.SetPluginStateInSettings(configDir, id, enabled)` in `go/internal/config/types.go` and held in memory by `RuntimePluginConfig.SetPluginState()` / `StateFor()`.
- Existing backend tests in `go/internal/webui/server_test.go` already cover plugin listing, toggle persistence, MCP summary fields, MCP Connect generated clients, and no-secret leakage.
- MCP discovered tool plumbing is in `go/internal/mcp/stdio_manager.go`.
  - `ManagedMcpTool` carries `ServerName`, `QualifiedName`, `RawName`, `Description`, and schema data.
  - `McpServerManager.DiscoverToolsBestEffort(ctx)` returns `McpToolDiscoveryReport` with discovered tools and failed/unsupported servers.
- Flutter plugin models live in `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`.
  - `PluginSummaryItem.fromJson()` parses `enabled`, `mcp`, and `mcpClient`.
  - `PluginMcpSummary` / `PluginMcpToolSummary` already parse `tools` and fall back to `toolNames` for older payloads.
- Flutter marketplace UI lives in:
  - `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_page.dart`
  - `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart`
- Existing Flutter parsing tests live in `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`.

## Implementation Steps

### 1. Add/adjust backend tests first

Edit `go/internal/webui/server_test.go`.

Add tests that prove the public plugin APIs include explicit plugin enablement and tool metadata:

1. Extend or add a test for `/api/plugins` with a manifest whose `defaultEnabled` is omitted or true:
   - create a temp plugin manifest with one MCP server and one smoke-test tool;
   - GET `/api/plugins`;
   - assert `body.Plugins[0].Enabled == true` by default;
   - assert `body.Plugins[0].MCP.Tools` includes the expected tool name/server/description fallback where available;
   - assert the JSON body does not contain secret values.

2. Add a test for `/api/plugins/{id}/mcp`:
   - create a temp plugin manifest with MCP server metadata;
   - call GET `/api/plugins/demo%40bundled/mcp`;
   - assert `pluginMCPStatusResponse.Summary.Tools` and `Summary.ToolNames` are populated consistently with `DeclaredCount`, `ToolCount`, and `Servers`;
   - assert no secret-looking values leak.

3. Add a toggle-effect test for tool visibility:
   - start with enabled plugin and assert plugin response/status reports MCP tools;
   - POST `/api/plugins/{id}/enabled` with `{"enabled":false}`;
   - assert plugin remains listed with `Enabled == false`;
   - assert disabled plugin no longer contributes visible/exposed MCP tools according to the implementation path chosen in step 2;
   - POST enabled true and assert tools return.

Keep tests narrowly scoped to API shape and visibility logic. Avoid spawning real MCP processes.

### 2. Gate exposed MCP tools by plugin enabled state

Edit `go/internal/webui/server.go` and the smallest necessary helper layer around plugin MCP summary creation.

1. Locate the function(s) that build `pluginsResponse()` and `pluginMCPStatusResponse`.
2. Ensure each plugin’s effective enabled state is computed once using:
   - manifest/default enabled value; and
   - `s.cfg.PluginConfig.StateFor(pluginID, defaultEnabled)`.
3. Include `Enabled` on every `pluginDTO`, including MCP Connect generated plugin entries, defaulting to true unless persisted false.
4. When a plugin is disabled:
   - keep the plugin in `/api/plugins` so users can re-enable it;
   - preserve enough MCP server metadata for UI diagnosis if already available;
   - do not include its MCP tools in any model-facing or “available tools” exposure path;
   - set visible plugin-level tool counts to zero where the count represents exposed/usable tools.
5. When a plugin is enabled:
   - include `pluginMCPSummaryDTO.Tools` from discovered/cached MCP data when available;
   - maintain `ToolNames` as a backward-compatible name list derived from `Tools`;
   - use stable ordering for deterministic tests, preferably by `ServerName`, then `Name`.
6. Do not include secret values. Only emit secret keys/prompts/scope through existing sanitized DTO fields.

If the current code has separate summary builders for plugin list and plugin MCP status, refactor into a small shared helper that accepts plugin ID, manifest MCP servers, enabled bool, and discovered tool data, then returns a consistent `pluginMCPSummaryDTO`.

### 3. Ensure runtime model tool exposure uses the same enabled filter

Find the code path that collects plugin MCP tools for the chat/tool runtime, likely near MCP manager setup or plugin initialization in the Go runtime.

Implement the same filter there:

1. Build the MCP server manager only from enabled plugin MCP server specs, or filter disabled plugin servers before registering their tools.
2. Preserve existing behavior for non-plugin MCP servers.
3. Ensure re-enabling a plugin causes the next discovery/response path to see tools again. If the manager caches results, clear or bypass stale disabled-plugin tool entries when toggling state.
4. If a direct registry from MCP server runtime name back to plugin ID already exists, use it. Otherwise derive it from plugin manifest loading in one place and avoid brittle string parsing.

Expected result: disabled plugin tools are absent from the actual runtime model tool list, not merely hidden in Flutter.

### 4. Update Flutter models only if needed

Edit `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` if the backend response shape changes.

Maintain these invariants:

- `PluginSummaryItem.enabled` parses `enabled` exactly.
- `PluginMcpSummary.tools` parses structured `tools`.
- Older payloads that only include `toolNames` still produce fallback `PluginMcpToolSummary` entries.
- Any new fields added to `pluginMCPToolDTO` are optional and do not break older runtimes.

Add/adjust tests in `clients/flutter/tastecode_ui/test/mcp_connect_plugin_ui_test.dart`:

- enabled defaults/explicit false parsing;
- structured MCP tools parse with server name and description;
- `toolNames` fallback continues to work.

### 5. Improve marketplace tool display

Edit `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart` and/or `plugin_marketplace_page.dart`.

1. In the plugin detail panel/card, show an MCP tools section when `plugin.mcp.tools.isNotEmpty`.
2. Render each tool as a compact row/chip with:
   - tool name;
   - server name when present;
   - description when present.
3. If the plugin is disabled, visually mark tools as unavailable/disabled and use copy like “Enable this plugin to expose these MCP tools.”
4. If no tools are discovered but servers exist, keep the existing connection/auth/status guidance.
5. Preserve existing MCP Connect client UI behavior.

Add a widget/model test if the project has nearby marketplace widget tests; otherwise keep coverage in model parsing tests and backend API tests.

### 6. Validation commands

Run these from the repository root:

```bash
go test ./go/internal/config ./go/internal/webui ./go/internal/mcp
cd clients/flutter/tastecode_ui && flutter test test/mcp_connect_plugin_ui_test.dart
```

If Flutter dependencies are unavailable in the environment, still run the Go tests and document the Flutter test limitation.

## Acceptance Criteria

- `/api/plugins` lists every plugin with a correct `enabled` boolean.
- `/api/plugins/{id}/mcp` and `/api/plugins` report consistent MCP tool summaries.
- Disabled plugin MCP tools are not exposed to the runtime model/tool list.
- Re-enabled plugin MCP tools become visible again without requiring settings file edits by hand.
- Plugin marketplace clearly displays discovered MCP tools and distinguishes disabled/unavailable tools.
- Backend tests cover default-enabled, disabled, re-enabled, MCP summary tools, and no-secret leakage.
- Flutter tests cover parsing structured tools and fallback `toolNames` payloads.

## Risk Notes

- The largest risk is hiding tools only in API/UI while leaving the actual model-facing MCP manager unchanged. Validate the runtime collection path explicitly.
- Avoid real MCP process startup in unit tests; use manifest/smoke-test metadata and cached/discovered-tool helpers where possible.
- Keep response fields backward compatible; Flutter already supports `toolNames` fallback, so do not remove it.
