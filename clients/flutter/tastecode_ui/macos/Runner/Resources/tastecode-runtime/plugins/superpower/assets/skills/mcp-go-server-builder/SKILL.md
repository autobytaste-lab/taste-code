---
name: mcp-go-server-builder
description: Use when creating, modifying, reviewing, or debugging Model Context Protocol servers written in Go with github.com/mark3labs/mcp-go. Guides agents through server shape, tool/resource/prompt contracts, transport selection, security, TasteCode MCP configuration, and verification.
---

# MCP Go Server Builder

Use this skill when the user asks to build an MCP server in Go, especially with [`github.com/mark3labs/mcp-go`](https://github.com/mark3labs/mcp-go), or when adapting an existing Go service to expose MCP tools, resources, or prompts.

This skill is implementation guidance for agents. It does not replace reading the current `mcp-go` documentation or the target repository. The MCP spec and `mcp-go` APIs change over time, so verify API names against the module version you add to `go.mod`.

## First Checks

Before writing code, inspect:

- The target repo's `go.mod`, `cmd/*`, existing service/client packages, config, auth, and tests.
- Any existing MCP code, JSON-RPC code, HTTP handlers, CLI entrypoints, or tool schemas.
- The user-visible operations the MCP server should expose: read-only resources, side-effecting tools, reusable prompts, or all three.
- The intended client: TasteCode, Claude Desktop, Claude Code, Cursor, custom HTTP clients, or multiple clients.
- Runtime constraints: local-only stdio, long-running HTTP service, Docker, cloud deployment, OAuth/token auth, file-system access, network access, and secrets.

If you need current upstream details, consult the source of truth:

- `https://github.com/mark3labs/mcp-go`
- `https://mcp-go.dev/`
- The installed module docs for the selected version: `go doc github.com/mark3labs/mcp-go/...`

Do not invent tool names, auth behavior, or transports from the project name. Define a concrete contract first.

## Output Contract First

Write this before implementation:

```markdown
## MCP Go Server Contract

**Server name:**
**Module/package:**
**Transport:** stdio | streamable-http | sse | both stdio and HTTP
**Client configuration target:** TasteCode | Claude Desktop | other

### Capabilities
- Tools:
- Resources:
- Prompts:
- Completion/session features:

### Security
- Auth model:
- Secrets/env vars:
- File/network access:
- Side effects:
- Rate limits/timeouts:

### Operations
- Binary/command:
- Arguments/flags:
- Config files/env:
- Logging destination:
- Health/readiness:

### Verification
- Unit tests:
- Protocol smoke tests:
- Client config smoke tests:
- Optional live checks:
```

Replace every placeholder with specific decisions. If a section does not apply, write `None` and explain why.

## mcp-go Implementation Pattern

Current `mcp-go` examples commonly use these imports:

```go
import (
    "context"
    "fmt"
    "log"

    "github.com/mark3labs/mcp-go/mcp"
    "github.com/mark3labs/mcp-go/server"
)
```

Create a server with explicit capabilities and panic recovery:

```go
s := server.NewMCPServer(
    "Example MCP Server",
    "0.1.0",
    server.WithToolCapabilities(false),
    server.WithResourceCapabilities(true, true),
    server.WithPromptCapabilities(true),
    server.WithRecovery(),
)
```

Only enable capabilities you actually implement. Keep server name and version stable because clients show them in discovery and logs.

### Tools

Use tools for operations, computations, searches, mutations, or API calls. Tool descriptions must be action-oriented and honest about side effects.

```go
tool := mcp.NewTool("hello_world",
    mcp.WithDescription("Say hello to a named person."),
    mcp.WithString("name",
        mcp.Required(),
        mcp.Description("Name of the person to greet."),
    ),
)

s.AddTool(tool, func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
    name, err := req.RequireString("name")
    if err != nil {
        return mcp.NewToolResultError(err.Error()), nil
    }
    return mcp.NewToolResultText(fmt.Sprintf("Hello, %s!", name)), nil
})
```

Rules:

- Use `RequireString`, `RequireFloat`, and other typed accessors where available for required arguments.
- Return `mcp.NewToolResultError(...)` for user/input/domain errors so the MCP call succeeds with a tool error payload.
- Return a Go `error` only for server/protocol/infrastructure failures that should be visible as execution failures.
- Prefer structured JSON text for machine-readable results if the client expects data; include a short human summary for LLM usability.
- Make destructive tools explicit in names and descriptions, e.g. `delete_workspace_file`, not `update`.
- Do not expose arbitrary shell, arbitrary HTTP, arbitrary file read, or unrestricted SQL tools unless the user explicitly requested a controlled admin server and you add strict allowlists.

### Resources

Use resources for read-only context that clients can fetch by URI.

```go
resource := mcp.NewResource(
    "docs://readme",
    "Project README",
    mcp.WithResourceDescription("The project's README file."),
    mcp.WithMIMEType("text/markdown"),
)

s.AddResource(resource, func(ctx context.Context, req mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
    data, err := os.ReadFile("README.md")
    if err != nil {
        return nil, err
    }
    return []mcp.ResourceContents{
        mcp.TextResourceContents{
            URI:      "docs://readme",
            MIMEType: "text/markdown",
            Text:     string(data),
        },
    }, nil
})
```

For dynamic resources, use `mcp.NewResourceTemplate(...)` and validate every path/id extracted from the URI. Never let a template become path traversal.

### Prompts

Use prompts for reusable interaction templates, not for executing side effects. Keep arguments explicit and return prompt content that is safe to display. Add prompt capabilities only when prompts are registered.

### Long-Running Work

For operations that may exceed normal MCP timeouts:

- Prefer a queued job with a `start_*` tool and a `get_*_status` tool, or use `mcp-go` task support if supported by the selected version and client.
- Preserve cancellation by checking `ctx.Done()` inside loops and external calls.
- Return partial progress and recovery steps in status results.
- Add maximum concurrency and input-size limits.

## Transport Selection

Choose the simplest transport that matches the deployment:

| Use case | Recommended transport | Notes |
| --- | --- | --- |
| Local CLI server launched by a client | `stdio` | Best for Claude Desktop/TasteCode local tools; no port management. |
| Local or remote long-running service | Streamable HTTP if supported by client/module | Best for browser/cloud/service deployments. |
| Legacy clients requiring SSE | SSE | Use only when needed. |
| Supporting multiple clients | Separate `--transport` flag | Keep the same server registration, swap serve method. |

### Stdio

Stdio is the default for local MCP servers:

```go
if err := server.ServeStdio(s); err != nil {
    log.Fatalf("MCP server error: %v", err)
}
```

Stdio rules:

- Never write logs, banners, prompts, or progress text to stdout. Stdout is reserved for MCP protocol frames.
- Send logs to stderr or a file.
- Avoid interactive prompts. Require env vars, flags, or config files instead.
- Ensure the command exits non-zero on startup configuration errors.

TasteCode stdio config example:

```json
{
  "mcpServers": {
    "example-go": {
      "type": "stdio",
      "command": "/absolute/path/to/example-mcp",
      "args": ["--transport", "stdio"],
      "env": {
        "EXAMPLE_API_BASE_URL": "https://api.example.com"
      }
    }
  }
}
```

### HTTP/SSE

When serving over HTTP or SSE, verify exact constructors and method names in the selected `mcp-go` version. Design requirements remain the same:

- Bind host/port from flags/env; default to `127.0.0.1` for local servers.
- Add explicit auth for non-localhost or remote deployment.
- Provide a normal HTTP health endpoint if the server supports a separate mux.
- Set read/write/server timeouts.
- Log request IDs and auth failures without logging tokens.
- Document the client URL exactly.

TasteCode HTTP config example:

```json
{
  "mcpServers": {
    "example-go": {
      "type": "http",
      "url": "http://127.0.0.1:8787/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$EXAMPLE_MCP_TOKEN\""
    }
  }
}
```

## Project Layout

Prefer a small, testable layout:

```text
cmd/example-mcp/main.go          # flags, config, transport startup
internal/mcpserver/server.go     # NewServer(config) registers tools/resources/prompts
internal/mcpserver/tools.go      # tool definitions and handlers
internal/mcpserver/resources.go  # resource definitions and handlers
internal/mcpserver/auth.go       # token/client/auth helpers if needed
internal/mcpserver/server_test.go
```

Keep business logic outside MCP handlers when possible:

- Handler: parse/validate MCP arguments, call service, format MCP result.
- Service/client package: API calls, file operations, database queries.
- Tests: unit test service logic separately from MCP handler behavior.

## CLI And Config Requirements

A production-ready Go MCP server should support:

- `--transport stdio|http|sse` when more than one transport is implemented.
- `--addr 127.0.0.1:8787` or `--host`/`--port` for HTTP modes.
- `--config path` when configuration is non-trivial.
- `--log-level` and logs to stderr by default.
- `--version` for support/debugging.
- Env vars for secrets, never CLI flags that leak in process lists unless unavoidable.
- Startup validation that reports missing env vars, invalid URLs, unwritable paths, and unsupported auth modes before serving.

## Security Rules

- Default to read-only tools/resources unless mutation is required.
- Put destructive actions behind explicit tool names and required confirmation arguments when practical.
- Validate all paths against an allowed root; reject `..`, symlinks that escape the root, and absolute paths unless explicitly allowed.
- Limit response size. Summarize or paginate large data.
- Redact tokens, auth headers, cookies, OAuth codes, private keys, and local session contents from logs and tool results.
- Add context timeouts for outbound HTTP/API calls.
- Treat LLM-provided arguments as untrusted input.
- Avoid implicit network calls in resources unless documented.

## TasteCode Integration Checklist

When adding this server for TasteCode:

1. Add an `mcpServers` settings snippet or a plugin-owned MCP declaration.
2. Prefer stdio for local binaries and HTTP for long-running services.
3. Keep secrets as env var names or `headers_helper`; do not commit secret values.
4. Validate tool discovery with:

   ```json
   {"server":"example-go","tool":"__list_tools"}
   ```

5. Validate resources with `list_mcp_resources` and `read_mcp_resource` when resources exist.
6. If wrapped by a TasteCode plugin, make the plugin responsible for setup/status/prompts and the MCP server responsible for live external actions.
7. Add mockable tests in TasteCode for config parsing, manifest MCP declarations, and failure messages. Do not require live credentials in default tests.

## Protocol Smoke Test

After building the binary, run a raw MCP smoke test before debugging client integration. For stdio, use a tiny harness that sends:

1. `initialize`
2. `notifications/initialized`
3. `tools/list`
4. Optional `resources/list`, `prompts/list`, and one safe `tools/call`

Important:

- Match the framing expected by the transport/client. Many stdio servers use `Content-Length` framing; some use newline-delimited JSON-RPC. Verify the selected server/client behavior instead of guessing.
- Capture stdout, stderr, exit code, and timeout separately.
- If the process starts but discovery times out, suspect framing, stdout logging contamination, missing initialized notification, or startup waiting for input/credentials.

## Verification

Run the smallest useful set:

```bash
go test ./...
go vet ./...
gofmt -w ./cmd ./internal
```

Add focused tests for:

- Server construction registers the expected tools/resources/prompts.
- Required arguments return tool-result errors, not panics.
- Handlers respect context cancellation/timeouts.
- Filesystem/network operations enforce allowlists.
- Secrets are redacted from errors and logs.
- CLI startup fails clearly when required config is missing.
- Stdio mode writes no non-protocol text to stdout.
- HTTP/SSE mode rejects unauthenticated remote requests when auth is required.

Optional live checks must be opt-in and skipped without credentials.

## Review Checklist

When reviewing a Go MCP server, rate each item as Pass, Needs work, Blocking, or Not applicable:

- Clear server contract and capability list.
- Correct `mcp-go` API usage for the pinned module version.
- Tool schemas match handler validation.
- Resources are read-only and path-safe.
- Prompts do not execute side effects.
- Transport startup does not corrupt stdout in stdio mode.
- HTTP/SSE modes have auth, timeouts, and health/readiness guidance.
- Tool errors are returned as MCP tool errors where appropriate.
- Secrets are never printed.
- Tests are mockable and do not require live external services by default.
- TasteCode/target-client config includes exact command/URL and discovery instructions.

Blocking issues include secret exposure, unrestricted shell/file/network access, destructive ambiguous tools, stdout protocol contamination, tests requiring live credentials by default, and handlers that can panic on normal user input.
