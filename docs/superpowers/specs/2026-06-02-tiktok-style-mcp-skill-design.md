# TikTok-Style MCP Skill Documentation Design

Date: 2026-06-02

## Summary

Update the AutoByTaste skill documentation in `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md` so future TasteCode-owned MCP plugins can follow the same bundled Go MCP server pattern as `go/plugins/tiktok-mcp`.

This is a documentation-only change. It does not add runtime code, a generator, a scaffold command, or a new plugin implementation.

## Goals

- Make `go/plugins/tiktok-mcp` the canonical implementation reference for future bundled plugin-owned Go MCP servers.
- Prevent agents from choosing an external MCP wrapper when the user asked for a TikTok-style bundled Go MCP plugin.
- Require a companion operational MCP guide skill for every TikTok-style bundled MCP plugin.
- Require implementation artifacts to agree before completion: manifest, Go server, README, guide skill, tests, and bundled binary when applicable.
- Preserve the existing plugin/MCP boundary: the manifest declares MCP servers directly, and live external actions remain MCP tools rather than fake plugin tools.

## Non-Goals

- No new code generation or scaffold command.
- No runtime enforcement in the plugin loader or MCP runtime.
- No changes to `go/plugins/tiktok-mcp` itself unless future implementation planning identifies doc inconsistencies that must be fixed.
- No right-panel UI requirement for MCP-only operation.

## Target File

The implementation should update:

- `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md`

The design does not require changes outside that file.

## Context From Existing Code

`go/plugins/tiktok-mcp` currently provides the reference shape:

- `plugin.json` declares `manifestVersion: 2`, plugin name `tiktok-mcp`, `defaultEnabled: false`, and an `mcpServers.tiktok` stdio server using `./bin/tiktok-mcp` with line framing.
- `main.go` creates runtime from environment and serves stdio MCP.
- `server.go` registers explicit MCP tool families for OAuth, Login Kit, Display API, Content Posting API, and Research API.
- `config.go` defines env vars, defaults, API/auth URLs, redirect URI, token dir, and timeout.
- `token_store.go` persists OAuth and PKCE state under a local config directory with restricted permissions.
- `server_test.go` uses mocked HTTP and temporary token directories; it checks safe OAuth/status behavior and token redaction.
- `assets/skills/tiktok-mcp/SKILL.md` is the model-facing operational guide for using the finished MCP provider through the generic `mcp` tool.

The existing builder skill already contains a `Bundled Plugin-Owned Go MCP Server Pattern` section. The update should strengthen and clarify that section rather than introduce a separate workflow.

## Proposed Documentation Changes

### 1. Early Routing Rule

Add a short rule near `Choose The Extension Shape`:

When the user asks for a future MCP plugin similar to `go/plugins/tiktok-mcp`, classify the work as a **bundled plugin-owned Go MCP server** unless the user explicitly asks for an external package wrapper, a remote HTTP MCP preset, or prompt-only workflow guidance.

This rule should direct agents to inspect `go/plugins/tiktok-mcp` before designing or implementing.

### 2. Strengthen the TikTok-Style MCP Contract

Revise the existing TikTok-style section so it is a required contract for bundled Go MCP servers, not optional advice. It should require alignment across:

- `plugin.json`
- `main.go`
- `server.go`
- `config.go`
- API client helpers, token store, and response helpers when applicable
- `README.md`
- `assets/skills/<name>-mcp/SKILL.md`
- focused tests
- built `bin/<name>-mcp` when bundling a runnable server binary

The section should state that agents must not mark the work complete until these artifacts agree on server names, env vars, tools, scopes/toolsets, smoke tests, auth behavior, and safety rules.

### 3. Companion Operational Skill Requirement

The updated documentation should require every TikTok-style bundled MCP plugin to include or update a companion operational guide at:

```text
go/plugins/<name>-mcp/assets/skills/<name>-mcp/SKILL.md
```

The guide must be derived from the real implementation. It must not invent tool names, server names, scopes, auth flows, or recovery steps.

The guide should include:

- the manifest-derived runtime server name, such as `tastecode-plugin-<name>-mcp-<server>` when known;
- instructions to discover tools with the generic `mcp` tool before guessing names;
- the first safe status/introspection call, such as `<name>_token_status`;
- copy-pasteable safe read/status `mcp` calls;
- clear gates for write, posting, destructive, or privileged tools;
- token, OAuth code, auth header, and private identifier redaction guidance;
- troubleshooting for disabled plugin state, missing credentials, MCP discovery failures, stale tokens, OAuth callback/state errors, missing scopes, and raw protocol issues.

### 4. Verification and Testing Guidance

The skill should require future implementations to verify:

- manifest validation and plugin discovery;
- MCP server declaration shape and relative command resolution from the plugin root;
- Go package tests with mocked HTTP and temporary token or state directories;
- no live credentials or live network in default tests;
- raw MCP protocol smoke with `initialize`, `notifications/initialized`, `tools/list`, and one safe smoke tool;
- TasteCode runtime discovery through the generic `mcp` tool using the manifest-derived server name;
- `/api/plugins` visibility of enabled state, MCP server summary, env requirements, smoke tests, and failure text when a live app context is available.

### 5. Error and Recovery Coverage

The documentation should instruct agents to cover recovery for:

- disabled or missing plugin state;
- missing env vars or secrets;
- missing bundled binary or unresolved relative command;
- stdio framing mismatch;
- OAuth state, PKCE, callback, or token exchange failure when applicable;
- missing scopes or stale tokens;
- raw MCP protocol discovery failure;
- TasteCode runtime discovery failure.

## Acceptance Criteria

The design is implemented when `tastecode-plugin-mcp-builder/SKILL.md` clearly states that:

1. A request for an MCP plugin like `go/plugins/tiktok-mcp` routes to the bundled plugin-owned Go MCP server pattern by default.
2. `go/plugins/tiktok-mcp` is the canonical reference implementation for that pattern.
3. The companion operational skill under `go/plugins/<name>-mcp/assets/skills/<name>-mcp/SKILL.md` is required for workflow-mode guidance.
4. Manifest, Go server, README, guide skill, tests, and bundled binary must agree before completion.
5. Verification covers mocked Go tests, manifest/runtime discovery, raw MCP protocol smoke, and live TasteCode discovery when available.
6. The update remains documentation-only and does not require runtime or generator changes.

## Implementation Notes

Keep the wording concise and integrated into the existing skill. Prefer strengthening existing sections over adding duplicate checklists. Avoid broad refactoring of the skill document unless it directly improves the TikTok-style MCP guidance.
