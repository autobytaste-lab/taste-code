# Plugin MCP Guide Agent Design

Date: 2026-05-12

## Summary

Add Plugin MCP mode to TasteCode in two stages. Stage 1 lets plugins declare MCP servers directly in `plugin.json`; enabling the plugin automatically starts those MCP servers as plugin-owned runtime registrations. Stage 2 lets the guide agent create new user-scoped plugin bundles or update existing bundles so users can add fully working MCP integrations from install commands, local projects, or remote repositories.

The design uses an in-memory MCP settings overlay plus a focused plugin-MCP coordinator. Plugin-owned MCP servers do not mutate user or workspace MCP settings, are namespaced to avoid conflicts, require user-scoped secrets when needed, and must pass required smoke tests before TasteCode reports them as fully working.

## Goals

- Let `plugin.json` declare one or more MCP servers under a new `mcpServers` field.
- Automatically register and start plugin-declared MCP servers when a plugin is enabled.
- Stop and remove plugin-owned MCP servers when the plugin is disabled.
- Keep plugin-declared MCP servers runtime-only; do not write them into user/workspace MCP settings.
- Namespace plugin-owned MCP server names with plugin ID plus declared server name to avoid conflicts.
- Prompt for missing required secrets, store them user-scoped, and inject them at runtime without exposing values.
- Require at least one smoke test for every plugin-declared MCP server.
- Report an MCP server as fully working only after manifest validation, startup, initialization, discovery, and smoke tests pass.
- Let the guide agent create or update plugin MCP bundles in stage 2.

## Non-goals

- Do not replace the existing MCP runtime, lifecycle, discovery, or tool invocation system.
- Do not persist plugin-declared MCP servers into normal MCP settings.
- Do not support plugin MCP declarations outside `plugin.json` in the initial design.
- Do not allow secret values to appear in plugin manifests, UI status responses, logs, or tests.
- Do not mark a plugin MCP server as fully working without a passing smoke test.

## Current Context

TasteCode already has the core pieces this feature should reuse:

- `go/internal/plugin/plugin.go` defines plugin metadata, manifests, tools, UI declarations, lifecycle hooks, and enabled/health state.
- `go/internal/runtime/mcp.go` defines MCP config helpers, normalized tool names, server signatures, and config hash utilities.
- `go/internal/runtime/mcp_tool_bridge.go` tracks registered MCP server state, resources, tools, and MCP tool invocation naming.
- `go/internal/runtime/mcp_lifecycle_hardened.go` models lifecycle phases, recoverable errors, degraded reports, and phase-level failure surfaces.
- A previous UI MCP Tool Manager design already describes `/api/mcp` status concepts, safe DTOs, and Flutter-side MCP visibility.

This feature should integrate with those patterns rather than create a second MCP execution stack.

## Stage 1: Plugin-Declared MCP Servers

A plugin may declare MCP servers directly in `plugin.json` under `mcpServers`. Each object key is the plugin-local server name. Each value describes transport, command or URL configuration, required secrets, and smoke tests.

Example:

```json
{
  "name": "github-tools",
  "version": "1.0.0",
  "description": "GitHub MCP tools for TasteCode",
  "permissions": ["network", "workspace-read"],
  "defaultEnabled": false,
  "mcpServers": {
    "github": {
      "transport": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
      "env": {
        "GITHUB_PERSONAL_ACCESS_TOKEN": {
          "secret": true,
          "required": true,
          "scope": "user",
          "prompt": "GitHub personal access token"
        }
      },
      "smokeTests": [
        {
          "name": "list-self-or-rate-limit",
          "tool": "get_me",
          "input": {},
          "expect": {
            "success": true
          }
        }
      ]
    }
  }
}
```

Initial transport support should mirror the existing MCP runtime where safe:

- `stdio`
- `sse` or equivalent remote URL transport if already supported by the runtime
- `websocket` only if the existing runtime already supports it safely

The manifest parser should accept the new field without changing existing plugin behavior for plugins that omit it.

## Plugin Ownership and Namespacing

Plugin MCP servers are plugin-owned runtime registrations. Enabling a plugin creates the registrations. Disabling the plugin stops and removes them. TasteCode must not write these declarations into user or workspace MCP settings.

Runtime server names are generated from the plugin ID plus declared server name, for example:

```text
<pluginId>__<serverName>
```

The generated name must be stable and compatible with existing MCP tool naming. The UI may show friendly labels such as `github-tools / github`, but runtime tool names should use the generated collision-free server name.

If the generated name somehow still conflicts with an existing server, TasteCode should fail that plugin server with a clear conflict error rather than overriding an unrelated MCP server.

## Secrets

Plugin manifests may declare required secret-backed environment variables or headers, but must never include secret values.

Secret handling rules:

- Required secrets are user-scoped.
- If a required secret is missing, plugin MCP setup enters `blocked_missing_secret`.
- The UI prompts the user for missing values.
- TasteCode stores values in secure user-scoped storage.
- After all required secrets are present, setup resumes automatically or through a retry action.
- Secrets are injected only into the in-memory runtime MCP config.
- Status APIs and logs never include secret values.

The first version should treat user scope as the only supported secret scope for plugin-declared MCP servers.

## Smoke Tests

Every plugin-declared MCP server must include at least one smoke test. A smoke test references a discovered MCP tool by name, supplies safe JSON input, and declares a simple expectation.

Supported initial expectations should be intentionally small:

- `success: true` means the tool call must complete without an MCP/tool error.
- `nonEmpty: true`, when declared, requires a non-empty result.
- Field matching is out of scope for the initial version unless the implementation plan explicitly adds a safe, bounded matcher.

A server is fully working only when all required setup steps pass:

1. plugin manifest parses,
2. MCP declaration validates,
3. required user-scoped secrets are present,
4. MCP server starts/connects,
5. MCP initialize succeeds,
6. tools/resources are discovered,
7. at least one required smoke test passes for each declared server.

If the declared smoke-test tool is missing, the server is not fully working. If the tool call fails, the status should include the smoke test name, tool name, and a sanitized failure message.

## Architecture

Use an in-memory MCP overlay plus a small plugin-MCP coordinator.

### Plugin manifest loader

Extend the existing plugin manifest model with an `McpServers` field. Validation should ensure:

- plugin-local MCP server names are unique and non-empty,
- transport is supported,
- command/URL fields match the selected transport,
- secret declarations do not contain values,
- required secret declarations use user scope,
- each server has at least one smoke test,
- smoke test names and tool names are non-empty.

### Plugin-MCP coordinator

The coordinator owns plugin-specific MCP rules and state. It should:

- react to plugin enable/disable lifecycle changes,
- convert enabled plugin declarations into namespaced in-memory MCP configs,
- track ownership metadata: plugin ID, declared server name, runtime server name,
- call the existing MCP manager/runtime to start and discover tools,
- run smoke tests after discovery,
- publish per-server setup state,
- stop/remove plugin-owned MCP registrations when the plugin is disabled,
- cancel in-flight setup if the plugin is disabled mid-start.

### Secret resolver

The secret resolver checks user-scoped storage before startup. It should report missing secrets as a blocked state and provide enough metadata for the UI prompt: plugin ID, server name, env/header key, prompt label, and whether the value is required. It must not return stored values through status APIs.

### Existing MCP manager/runtime

The existing MCP lifecycle and discovery paths should remain responsible for process/remote startup, initialize handshake, tool/resource discovery, and tool invocation. Plugin MCP support should add ownership metadata and overlay configuration rather than duplicate MCP protocol code.

### Web/UI status layer

The web API and UI should display plugin MCPs alongside regular MCPs while preserving ownership labels and edit boundaries.

## Data Flow

On plugin enable:

```text
plugin enabled
→ parse mcpServers
→ validate declarations
→ namespace server names
→ resolve required user secrets
→ build in-memory MCP overlay
→ start/connect MCP server
→ initialize + discover tools/resources
→ run required smoke tests
→ mark server fully working or failed/degraded/blocked
```

On plugin disable:

```text
plugin disabled
→ find plugin-owned runtime MCP servers
→ cancel in-flight setup
→ stop/remove those registrations
→ clear in-memory plugin-MCP state
→ keep user-scoped secrets unless user deletes them separately
```

## Backend API

Extend existing plugin and MCP web UI APIs rather than inventing a separate surface.

`GET /api/plugins` should include an MCP summary per plugin:

- declared server count,
- ready count,
- blocked count,
- failed count,
- smoke-test status.

`GET /api/plugins/{pluginId}/mcp` should return detailed plugin MCP status:

- plugin ID,
- declared server names,
- runtime server names,
- state,
- current lifecycle phase,
- required/missing secrets metadata without values,
- discovered tool/resource counts,
- smoke test results,
- sanitized errors.

`POST /api/plugins/{pluginId}/mcp/secrets` should store missing user-scoped secrets and trigger or allow retry. Request handling must avoid logging secret request bodies.

`POST /api/plugins/{pluginId}/mcp/retry` should rerun secret resolution, startup/discovery, and smoke tests for that plugin's MCP servers.

Existing or planned `/api/mcp` status should include plugin-owned servers with owner metadata:

```json
{
  "ownerType": "plugin",
  "ownerId": "github-tools",
  "declaredName": "github",
  "runtimeName": "github-tools__github"
}
```

Plugin-owned MCP servers should be visible but not editable through normal MCP settings UI.

## UI Behavior

In Plugin Manager:

- A plugin row shows an MCP badge when it declares MCP servers.
- Enabling the plugin automatically starts plugin MCP setup.
- If required secrets are missing, the plugin row enters a "Needs secrets" state and opens or links to a secure prompt.
- Once secrets are saved, setup resumes.
- Plugin detail shows per-server state: validating, missing secret, starting, discovering tools, running smoke tests, ready, failed.
- Retry is available for failed or blocked setup after user action.

In MCP Manager:

- Plugin-owned servers appear alongside settings-owned servers.
- Plugin-owned servers are clearly labeled with plugin owner and declared server name.
- Users cannot edit plugin-owned MCP config in Settings because it comes from `plugin.json`.
- Disabling the plugin is the removal path.

## Error Handling

Failures should be explicit and recoverable where possible:

- Invalid manifest: plugin loads as failed/unhealthy with a schema error.
- Missing secrets: setup is blocked until user provides them.
- Runtime name conflict: the affected plugin server fails with a conflict error.
- Startup or discovery failure: show existing MCP lifecycle phase and sanitized error.
- Smoke-test failure: show test name, tool name, and sanitized failure message.
- Secret storage failure: show a user-actionable storage error.
- Plugin disabled during setup: cancel setup and stop any started plugin-owned servers.

## Stage 2: Guide-Agent-Assisted MCP Creation

After stage 1 exists, the guide agent can help users add a fully working MCP by creating or updating plugin bundles.

The guide agent may:

- update an existing plugin by adding or modifying `mcpServers`,
- create a complete new user-scoped plugin bundle,
- support known MCP package/install commands,
- wrap an existing local MCP server project,
- inspect and build a remote repository URL,
- write plugin metadata, helper scripts, docs, MCP declarations, required secret declarations, and smoke tests,
- run install/build/validation commands automatically within TasteCode's normal tool permission system.

Guide-created plugin bundles should install to the user plugin directory by default so they are available across TasteCode workspaces.

The guide agent should consider creation successful only when the resulting plugin MCP reaches the same fully working definition as stage 1: manifest valid, secrets resolved, server initialized, tools discovered, and required smoke tests passing.

## Testing

Backend tests should cover:

- parsing `mcpServers` from `plugin.json`,
- validation accepts valid declarations,
- validation rejects missing smoke tests,
- validation rejects embedded secret values,
- validation rejects unsupported transports,
- generated runtime names are stable and collision-resistant,
- enabling a plugin creates plugin-owned overlay registrations,
- disabling a plugin removes plugin-owned registrations without mutating user/workspace MCP settings,
- missing secrets block startup,
- stored user-scoped secrets unblock startup,
- smoke-test pass/fail updates status correctly,
- plugin disable cancels in-flight setup,
- `/api/plugins` and `/api/mcp` include owner metadata without secret leakage.

Flutter/UI tests should cover:

- plugin MCP badge display,
- missing-secret prompt flow,
- retry flow,
- per-server status rendering,
- MCP Manager labels plugin-owned servers correctly,
- plugin-owned servers are not editable in Settings,
- secret values are not rendered after submission.

## Implementation Boundaries

This spec is focused enough for a single implementation plan if staged carefully:

1. manifest schema and validation,
2. plugin-MCP coordinator and overlay integration,
3. secret prompting/storage flow,
4. smoke-test execution/status,
5. web/UI visibility,
6. guide-agent creation flow.

The implementation plan should preserve this sequence and avoid starting with guide-agent automation before stage 1 plugin-owned MCPs work end-to-end.
