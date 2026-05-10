# Plan: Move Go Runtime Hardcoded Values Into TasteCode UI Settings

## Goal

Move meaningful hardcoded Go runtime values into a canonical settings schema, expose them through runtime/gateway APIs, and make them editable from the TasteCode Flutter UI settings surface.

This plan focuses first on backend foundations and low-risk runtime values, then expands to broader UI coverage.

## Scope

### In scope

- Canonical settings schema in Go.
- Defaults for runtime, web UI, HTTP client, tools, performance, knowledge graph, monitor, MCP, and policy-like behavior.
- Settings validation.
- Settings API endpoints for get, save, validate, and reset.
- Replace selected hardcoded Go runtime values with settings lookups.
- Flutter data models/API client/controller and settings screen.
- Tests for config loading, validation, endpoints, and UI parsing.

### Out of scope for first pass

- Moving user secrets/API keys into secure keychain storage.
- Making every enum/event string configurable.
- Live-restarting server host/port without process restart.
- Full MCP server editor UX polish.

## Current findings

Existing config concepts:

1. `go/internal/config/manager.go`
   - Smaller `Config` struct.
   - Defaults include provider/model/max tokens/temperature/tools/MCP/git/policy.

2. `go/internal/config/types.go`
   - Larger `DefaultSettingsJSON` already includes:
     - `defaultProvider`
     - `model`
     - `baseURL`
     - `compaction`
     - `httpClient`
     - `webUI`
     - `monitor`
     - `performance`
     - `knowledgeGraph`
     - `mcpServers`
     - `planMode`
     - `lspServers`
     - `maxIterations`
     - `permissionMode`

Flutter currently has runtime-adjacent constants in `clients/flutter/tastecode_ui/lib/main.dart`, including `_defaultApiBaseUrl` and many UI constants.

## Phase 1: Inventory hardcoded runtime values

Search commands:

```bash
rg "const \\(|var \\(|Default|Timeout|Port|localhost|127\\.0\\.0\\.1|Max|Limit|Interval|Parallelism|\\.tastecode|permission|sandbox|token|retry|depth|threshold" go/internal go/cmd
```

Classify values into:

1. Model/provider settings.
2. Runtime limits.
3. Network/server settings.
4. Tool execution settings.
5. MCP settings.
6. Knowledge graph settings.
7. Monitor/telemetry settings.
8. Git/workflow settings.
9. UI-connected runtime settings.

Do not make internal protocol constants configurable unless there is user value.

## Phase 2: Canonical settings schema

Use `go/internal/config/types.go` as the canonical schema foundation because it already has richer `DefaultSettingsJSON`.

Add/confirm typed structs for:

- `Settings`
- `WebUISettings`
- `HTTPClientSettings`
- `PerformanceSettings`
- `KnowledgeGraphSettings`
- `KnowledgeGraphEmbeddingSettings`
- `MonitorSettings`
- `PlanModeSettings`
- `RuntimeSettings`
- `ToolSettings`
- `MCPServerSettings`

Keep backwards compatibility with existing smaller `Config` keys from `manager.go`.

## Phase 3: Centralize defaults

Avoid scattered fallback literals.

Create typed default builder:

```go
func DefaultSettings() Settings
```

Use this to generate or validate against `DefaultSettingsJSON`.

Recommended defaults include:

- `webUI.host`: `127.0.0.1`
- `webUI.port`: `8765`
- `webUI.readHeaderTimeoutMs`: `15000`
- `webUI.fileTreeDefaultDepth`: `2`
- `webUI.fileTreeMaxDepth`: `5`
- `webUI.chatHistoryLimit`: `80`
- `httpClient.timeoutMs`: `0` initially to preserve behavior unless runtime default is known.
- `performance.toolWriteParallelism`: `1`
- `knowledgeGraph.storageDir`: `.tastecode/graph`
- `knowledgeGraph.maxImpactDepth`: `2`
- `knowledgeGraph.maxContextFiles`: `20`
- `knowledgeGraph.maxContextTokens`: `4000`
- `monitor.snapshotIntervalMs`: `5000`
- `monitor.queueSize`: `128`
- `maxIterations`: `2147483647`
- `permissionMode`: `danger-full-access`

## Phase 4: Validation

Add validation in `go/internal/config/validate.go`.

Rules:

### Web UI

- host must be non-empty.
- port must be `1..65535`.
- read header timeout must be `>= 1000` ms.
- file tree depths must be positive.
- max depth must be greater than or equal to default depth.
- chat history limit must be `1..1000`.

### HTTP client

- timeout must be `>= 0`.
- `0` means runtime/provider default.

### Runtime

- max iterations must be positive.
- permission mode must parse as a known permission mode.

### Performance

- parallelism values must be `>= 0`.
- `0` means auto.

### Knowledge graph

- max impact depth should be bounded, e.g. `1..5`.
- max context files must be positive.
- max context tokens must be positive.
- embedding dimensions must be within supported range.

### MCP

- server names cannot be empty.
- stdio command cannot be empty.
- HTTP/SSE URLs must be valid.

## Phase 5: Settings manager/API

Add a settings manager that can:

- load from disk,
- merge with defaults,
- validate,
- save,
- reset,
- emit change hooks.

API endpoints:

```text
GET    /api/settings
PUT    /api/settings
POST   /api/settings/validate
POST   /api/settings/reset
```

Response shape:

```json
{
  "settings": {},
  "source": {
    "path": "/path/to/.tastecode/settings.json"
  },
  "validationErrors": []
}
```

## Phase 6: Replace hardcoded runtime values

Start with low-risk values:

1. Web UI host/port/read-header timeout.
2. File tree default/max depth.
3. Chat history limit.
4. HTTP client timeout.
5. Knowledge graph defaults.
6. Performance parallelism defaults.
7. Permission mode and max iterations.

Example replacement:

```go
web := settings.WebUI
server := &http.Server{
    Addr: fmt.Sprintf("%s:%d", web.Host, web.Port),
    ReadHeaderTimeout: time.Duration(web.ReadHeaderTimeoutMs) * time.Millisecond,
}
```

## Phase 7: Flutter UI settings implementation

Add:

- `clients/flutter/tastecode_ui/lib/src/data/settings_models.dart`
- `clients/flutter/tastecode_ui/lib/src/data/settings_api.dart`
- settings controller/state object.
- settings screen reachable from sidebar or app menu.

Sections:

1. AI Provider.
2. Runtime.
3. Tools.
4. Web UI.
5. Performance.
6. Knowledge Graph.
7. MCP Servers.
8. Monitor.
9. Advanced raw JSON.

Keep `_defaultApiBaseUrl` as bootstrap fallback, but allow local preference override via `SharedPreferences`.

## Phase 8: Restart-required metadata

Return metadata describing whether a setting is live-updatable or restart-required.

Examples:

- `webUI.host`: restart required.
- `webUI.port`: restart required.
- `model`: live.
- `baseURL`: live.
- `permissionMode`: live or next-turn.
- `mcpServers`: restart or reconnect required.

## Phase 9: Tests

Go tests:

- default settings load correctly.
- missing fields merge from defaults.
- invalid settings are rejected.
- settings API endpoints work.
- reset restores defaults.
- selected runtime components use settings.

Flutter tests:

- settings JSON parsing.
- validation error parsing.
- controller load/save/reset behavior.
- UI validation states.

## Phase 10: Migration

Support legacy keys:

| Old key | New key |
|---|---|
| `provider` | `defaultProvider` |
| `base_url` | `baseURL` |
| `max_tokens` | provider/model config or compaction max tokens |
| `tools.bash_enabled` | `tools.bashEnabled` |
| `tools.file_ops_enabled` | `tools.fileOpsEnabled` |
| `tools.web_fetch_enabled` | `tools.webFetchEnabled` |
| `policy.max_tool_calls_per_turn` | runtime/policy max tool calls |

Do not print saved secrets back to UI unmasked.

## Implementation order

1. Write this plan.
2. Inspect backend server/config integration points.
3. Add canonical settings structs/defaults where missing.
4. Add validation.
5. Add backend settings API endpoints.
6. Replace first batch of hardcoded backend values.
7. Add focused Go tests.
8. Add Flutter settings data models/API client.
9. Add basic settings UI.
10. Expand coverage to remaining runtime hardcoded values.

## Acceptance criteria

- A markdown implementation plan exists in the repo.
- Backend has a canonical settings model and validation.
- Settings can be fetched, saved, validated, and reset through API.
- At least the first batch of Go runtime hardcoded values is settings-backed.
- Flutter can consume settings through typed models/client.
- Tests cover default load, validation, and endpoint behavior.
