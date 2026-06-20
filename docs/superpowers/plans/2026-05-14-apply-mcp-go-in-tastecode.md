# Applying `mark3labs/mcp-go` in TasteCode

Date: 2026-05-14
Source reviewed: <https://github.com/mark3labs/mcp-go>

## Goal

Evaluate how TasteCode can use [`mark3labs/mcp-go`](https://github.com/mark3labs/mcp-go) to reduce custom MCP protocol maintenance, improve compatibility with newer MCP specs, and expose TasteCode itself as a stronger MCP server for external clients.

## Current TasteCode MCP shape

TasteCode already has a substantial custom MCP layer:

- `go/internal/mcp/server.go` implements a minimal stdio MCP server with JSON-RPC request/response types, `initialize`, `tools/list`, and `tools/call`.
- `go/internal/mcp/stdio_manager.go` manages multiple configured MCP servers, discovery, tool indexing, process lifecycle, timeouts, status snapshots, and tool invocation routing.
- `go/internal/mcp/http_client.go`, `sse_transport.go`, and `websocket_client.go` cover remote MCP transports in a TasteCode-specific way.
- `go/internal/mcp/bridge.go` and `go/internal/runtime/mcp_tool_bridge.go` maintain MCP server/tool/resource state and map remote MCP tools into the runtime tool registry.
- `go/internal/runtime/plugin_tools.go`, `go/internal/plugin/mcp_manifest.go`, and `go/internal/pluginmcp/coordinator.go` connect plugin-declared MCP servers into the managed MCP runtime, including user-secret resolution and smoke tests.
- `go/internal/config/types.go` ships default `mcpServers` for GitHub, Railway, and Cloudflare endpoints.

This means TasteCode is both:

1. an **MCP client/host**, consuming external MCP servers and exposing their tools to agents; and
2. a partial **MCP server**, exposing TasteCode tools through a minimal stdio protocol path.

The custom implementation is useful and already integrated, but it means TasteCode owns a lot of MCP surface area: JSON-RPC wire types, protocol version drift, transport behavior, tool/resource/prompt schema details, sessions, and server/client edge cases.

## What `mcp-go` brings

`mark3labs/mcp-go` is a Go SDK for the Model Context Protocol. The README highlights these relevant capabilities:

- High-level MCP server API: `server.NewMCPServer`, `server.ServeStdio`, `AddTool`, `AddResource`, `AddResourceTemplate`, prompt support, completions, hooks, and middleware.
- Typed MCP schema builders: `mcp.NewTool`, `mcp.WithString`, `mcp.WithNumber`, `mcp.Required`, `mcp.Description`, `mcp.Enum`, etc.
- Tool handlers with typed argument helpers such as `RequireString`, `RequireFloat`, `GetString`, and `GetStringSlice`.
- Resource and resource-template handlers for context data.
- Prompt support and prompt filtering.
- Transport support including stdio and HTTP/SSE style server usage.
- Session management, session-specific tools, and tool/prompt filtering by session.
- Request hooks and handler middleware, including recovery middleware.
- Task-augmented tools for long-running operations, with task creation, polling, cancellation, notifications, and concurrency limits.
- Completion support for prompt/resource arguments.
- Active compatibility with newer MCP specs. The README reports support for MCP spec `2025-11-25` with backward compatibility for `2025-06-18`, `2025-03-26`, and `2024-11-05`.

TasteCode currently advertises `ProtocolVersion = "2025-03-26"` in `go/internal/mcp/server.go`. Adopting `mcp-go` selectively could help avoid hand-maintaining protocol changes while preserving TasteCode-specific runtime semantics.

## Best-fit application areas

### 1. Use `mcp-go` for TasteCode-as-MCP-server first

The lowest-risk use is to replace or supplement `go/internal/mcp/server.go` with an `mcp-go` powered server adapter.

Current custom server scope is intentionally small:

- `initialize`
- `tools/list`
- `tools/call`
- line-delimited JSON-RPC over stdio

An `mcp-go` server adapter can expose TasteCode runtime tools through the official SDK-style API:

```go
s := server.NewMCPServer(
    "TasteCode",
    version,
    server.WithToolCapabilities(false),
    server.WithRecovery(),
)

for _, def := range runtimeTools {
    tool := mcp.NewTool(
        def.Name,
        mcp.WithDescription(descriptionOf(def)),
        // Convert TasteCode JSON schema into mcp-go tool schema options
    )
    s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
        return callTasteCodeTool(ctx, def.Name, req.GetArguments())
    })
}

return server.ServeStdio(s)
```

This gives immediate protocol and server lifecycle benefits without changing how TasteCode consumes external MCP servers.

Suggested package boundary:

- Keep existing `go/internal/mcp` public-ish types where runtime code depends on them.
- Add a new adapter file/package, for example:
  - `go/internal/mcp/sdk_server.go`, or
  - `go/internal/mcpgo/server_adapter.go`.
- Gate it with a config/CLI flag initially:
  - `mcp.serverImplementation = "custom" | "mcp-go"`, or
  - environment flag `TASTECODE_MCP_GO_SERVER=1`.

### 2. Convert runtime tool definitions to MCP schemas in one place

TasteCode already has runtime `ToolDefinition`/`InputSchema` structures. `mcp-go` has builder APIs for MCP schemas, but TasteCode often starts from JSON schema maps.

Create a single adapter layer:

```go
type RuntimeToolSource interface {
    ListToolDefinitions() []runtime.ToolDefinition
    ExecuteTool(ctx context.Context, name string, arguments map[string]any) (runtime.ToolResult, error)
}
```

Then implement:

- `runtime.ToolDefinition -> mcp.Tool`
- `mcp.CallToolRequest -> TasteCode tool input JSON`
- TasteCode tool result text/structured content -> `mcp.CallToolResult`
- permission errors -> MCP `isError` tool result instead of protocol failure

This adapter should support built-in tools, plugin tools, and MCP-proxied tools consistently.

### 3. Expose TasteCode resources through MCP resources

TasteCode has rich context artifacts that map naturally to MCP resources:

- workspace file-tree snapshots
- selected files or read-only file contents
- knowledge graph summaries and exports
- session transcripts
- task/team status
- planning docs under `.planning/` and `docs/AutoByTaste/plans/`
- tool registry/status information

`mcp-go` resources could expose these as read-only context:

- `tastecode://workspace/{name}/tree`
- `tastecode://workspace/{name}/file/{path}`
- `tastecode://session/{id}/transcript`
- `tastecode://knowledge-graph/architecture`
- `tastecode://mcp/status`
- `tastecode://tools/list`

This is safer than making everything a tool. External MCP clients can inspect TasteCode state without triggering side effects.

### 4. Map long-running TasteCode operations to mcp-go task tools

TasteCode already has long-running or asynchronous concepts:

- `agent`, `autonomous`, `automation`
- `team_create` / parallel lanes
- `task_create` / background tasks
- knowledge graph build/update/embed
- video/voice production workflows
- browser sessions and worker boot sessions

`mcp-go` task-augmented tools are a strong fit here. Rather than blocking an MCP tool call until an operation completes, TasteCode can expose task-backed tools:

- `tastecode.task_create`
- `tastecode.team_create`
- `tastecode.knowledge_graph_build`
- `tastecode.video_demo`
- `tastecode.voice_transcribe`

The MCP call can return quickly with a task ID, while clients poll for status/result or receive task notifications. TasteCode already has background task state, so the main work is adapting that state to mcp-go's task result model.

### 5. Use sessions and tool filtering for permission/privacy modes

TasteCode has permission modes, workspace boundaries, privacy hints, provider routing, and plugin secret handling. `mcp-go` session-aware tool filtering can map these into MCP exposure rules.

Examples:

- Local-only sessions see filesystem, shell, LSP, and knowledge graph tools.
- Cloud-preferred or untrusted sessions see read-only resources and safe tools only.
- Plugin-scoped sessions only see tools/resources for that plugin.
- Authenticated web UI sessions see user-specific secret-backed MCP tools.
- Admin sessions see status, diagnostics, and server management tools.

This could consolidate duplicate logic across runtime registry, web UI, and MCP bridge presentation.

### 6. Add request hooks/middleware for telemetry and recovery

TasteCode already records runtime events and tool execution diagnostics. `mcp-go` request hooks and middleware can feed the same telemetry pipeline:

- initialize events
- list tools/resources/prompts events
- tool call start/end/error
- panic recovery
- permission denial
- degraded MCP server errors
- per-session tool filtering decisions

This would improve observability for external clients using TasteCode over MCP.

## Areas to avoid replacing immediately

### Do not replace the external MCP client manager first

`go/internal/mcp/stdio_manager.go` is large and TasteCode-specific. It handles:

- configured server lifecycle
- local stdio process management
- remote HTTP/SSE/WebSocket variants
- discovery caching
- status persistence
- plugin overlay behavior
- secret/header helpers
- degraded startup reporting
- tool name qualification and routing

Replacing this first would be higher risk. It is better to first use `mcp-go` on the server side, then later evaluate whether the `mcp-go/client` package can replace parts of TasteCode's custom client protocol and transport code.

### Keep TasteCode tool names stable

TasteCode currently normalizes MCP tool names as `mcp__<server>__<tool>` in runtime-facing code, while `go/internal/mcp/bridge.go` also has a `server::tool` representation. Any migration must preserve model-facing and API-facing names, or provide compatibility aliases.

### Keep plugin MCP manifest semantics

`go/internal/plugin/mcp_manifest.go` and `go/internal/pluginmcp/coordinator.go` enforce TasteCode-specific plugin rules: smoke tests, user-scoped secrets, runtime server names, and safe sanitization. `mcp-go` should not replace those policies; it should only provide protocol/server/client mechanics underneath them.

## Proposed phased plan

### Phase 0: dependency and spike

1. Add `github.com/mark3labs/mcp-go` to the Go module in a small spike branch.
2. Build a tiny internal demo server that exposes one existing safe runtime tool, such as `tool_search` or `knowledge_graph_status`.
3. Verify stdio compatibility with an MCP client.
4. Compare wire output against current `go/internal/mcp/server.go` tests.

Acceptance criteria:

- No existing custom MCP behavior changes by default.
- Demo server starts through a hidden CLI/dev command.
- Tool list and tool call work with a standard MCP client.

### Phase 1: server adapter behind a feature flag

1. Create `MCPServerAdapter` that receives runtime tool definitions and an executor.
2. Convert TasteCode tool definitions to `mcp-go` tools.
3. Convert tool call requests/results both ways.
4. Add a feature flag to choose custom server vs `mcp-go` server.
5. Port existing server tests to run against both implementations where practical.

Acceptance criteria:

- Current custom MCP server remains default.
- `mcp-go` server passes equivalent initialize/list/call tests.
- Permission and tool execution errors are returned as MCP tool errors, not process crashes.

### Phase 2: resources and prompts

1. Add read-only MCP resources for workspace/session/status/knowledge graph context.
2. Add prompts for common TasteCode workflows:
   - `tastecode_plan_change`
   - `tastecode_review_diff`
   - `tastecode_debug_failure`
   - `tastecode_build_agent_team`
3. Add completions for resource arguments where useful, especially workspace names, session IDs, and file paths.

Acceptance criteria:

- External MCP clients can browse TasteCode context without invoking side-effect tools.
- Resource access respects workspace and permission boundaries.
- Prompt/resource completions are bounded and do not scan huge repos synchronously.

### Phase 3: task-backed tools

1. Map existing background task IDs to MCP task IDs or maintain a stable translation layer.
2. Expose long-running operations as task-required or task-optional MCP tools.
3. Add cancellation support where TasteCode already supports stopping tasks/workers/teams.
4. Add concurrency limits aligned with `performance.agentLaneParallelism` and related settings.

Acceptance criteria:

- Long-running MCP calls return quickly.
- Task status/result polling works.
- Cancellation maps to existing TasteCode stop mechanisms.

### Phase 4: evaluate mcp-go client replacement

After the server-side integration is stable, evaluate whether `mcp-go/client` can replace pieces of:

- `go/internal/mcp/client.go`
- `go/internal/mcp/stdio_manager.go`
- `go/internal/mcp/http_client.go`
- `go/internal/mcp/sse_transport.go`
- `go/internal/mcp/websocket_client.go`

Use an adapter-first approach:

```go
type MCPClientTransport interface {
    Initialize(ctx context.Context) error
    ListTools(ctx context.Context) ([]McpTool, error)
    ListResources(ctx context.Context) ([]McpResource, error)
    CallTool(ctx context.Context, name string, args map[string]any) (*McpToolCallResult, error)
    ReadResource(ctx context.Context, uri string) (*McpReadResourceResult, error)
    Close() error
}
```

Then implement both current and `mcp-go` clients under this interface to enable A/B tests.

## Concrete implementation notes

### Tool schema conversion

TasteCode stores schemas as `map[string]interface{}` or raw JSON in several places. `mcp-go` examples use builder functions. If mcp-go supports raw schema assignment directly, use that. If not, build a small converter for common JSON Schema primitives:

- `type: string` -> `mcp.WithString`
- `type: number` / `integer` -> `mcp.WithNumber`
- `type: boolean` -> boolean option if available
- `type: array` -> array option if available
- `enum` -> `mcp.Enum`
- `description` -> `mcp.Description`
- `required` -> `mcp.Required`

Do not try to cover every JSON Schema feature in the first pass. Preserve raw schema in tests and document unsupported conversion cases.

### Result conversion

TasteCode tools often return strings. Some newer paths expose structured content. MCP results should preserve both:

- text output -> `mcp.NewToolResultText(text)`
- structured output -> `structuredContent` when supported
- execution error -> `mcp.NewToolResultError(message)`
- protocol/server crash -> Go error only for real transport/internal failures

### Permissions

Do not let MCP SDK handlers bypass TasteCode's permission checks. The adapter should call the same runtime executor path used by normal chat/tool execution so that existing permission policy remains authoritative.

### Naming compatibility

Keep existing exported names stable:

- runtime-facing remote MCP tools: `mcp__<server>__<tool>`
- user-visible server names from config/plugin manifests
- current REST/web UI fields for MCP status

If `mcp-go` uses different internal names, hide that behind adapter mappings.

### Testing strategy

Add tests around:

- initialize/list/call parity for custom server and mcp-go server
- JSON schema conversion
- tool result/error conversion
- permission-denied conversion
- resource list/read boundaries
- session tool filtering
- task tool lifecycle
- plugin-declared MCP server smoke tests after adapter changes

Likely test files:

- `go/internal/mcp/server_test.go`
- new `go/internal/mcp/sdk_server_test.go`
- `go/internal/runtime/mcp_tool_bridge_test.go`
- `go/internal/pluginmcp/coordinator_test.go`
- `go/internal/webui/server_test.go` for status API stability if MCP status surfaces change

## Risks and mitigations

| Risk | Mitigation |
| --- | --- |
| mcp-go and MCP spec are both evolving | Pin a version, wrap it behind TasteCode interfaces, and keep current implementation as fallback until stable. |
| Tool schema conversion loses fidelity | Start with common schema subset; add raw-schema support or compatibility tests before defaulting on. |
| Different tool naming breaks model prompts/tests | Preserve TasteCode names at adapter boundary and add alias tests. |
| Permission bypass through new handlers | Route all calls through existing runtime tool executor. |
| Client manager replacement destabilizes plugin/remote MCP | Do server side first; only evaluate client replacement after stable adapter interface exists. |
| Task semantics mismatch TasteCode background tasks | Use a translation layer rather than replacing existing task registry. |

## Recommendation

Adopt `mcp-go` incrementally, starting with **TasteCode as an MCP server**. This gives the most protocol benefit with the least disruption:

1. Keep the existing MCP client/server manager as-is for external server consumption.
2. Add an `mcp-go`-powered server adapter behind a feature flag.
3. Use `mcp-go` resources, prompts, completions, middleware, and task tools to expose TasteCode capabilities more idiomatically to MCP clients.
4. Later, evaluate replacing custom MCP client transport/protocol code behind a small interface.

This path lets TasteCode benefit from the SDK's protocol compliance and high-level server features while protecting the custom runtime, plugin, permission, and model-routing behavior that makes TasteCode distinct.
