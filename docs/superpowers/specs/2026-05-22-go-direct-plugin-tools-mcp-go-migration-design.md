# Go Direct Plugin Tools and mcp-go Migration Design

## Context

TasteCode bundled plugins currently use two integration styles:

1. Direct TasteCode plugin tools declared in `go/plugins/*/plugin.json`, many of which run Python wrappers under `go/plugins/*/tools/*.py`.
2. Plugin-owned MCP stdio servers, some of which are already implemented in Go using `github.com/mark3labs/mcp-go`.

The migration goal is to replace Python plugin wrappers completely with Go direct plugin tool binaries plus mcp-go servers. The shared architecture should apply to all bundled plugins, but the first implementation template will be `officeskills` because it is small, already has a Go MCP server, and its wrapper behavior is straightforward.

## Goals

- Remove Python wrappers from migrated plugins instead of keeping shims.
- Introduce a reusable Go framework for direct plugin tool binaries.
- Keep mcp-go servers as the primary runtime/plugin capability surface.
- Preserve useful existing direct tool behavior, while allowing cleaner documented JSON response shapes.
- Use `officeskills` as the first complete migration template.
- Rename direct plugin tools to the `<plugin>_tool` convention.
- Build direct tool binaries as plugin-local binaries under each plugin's `bin/` directory.

## Non-goals

- Migrating every bundled plugin in the first implementation phase.
- Removing plugin-owned MCP servers.
- Replacing the existing TasteCode MCP coordinator or stdio manager.
- Changing the model-facing MCP tool names such as `office_skill_list` or `office_skill_run`.
- Keeping Python wrappers as compatibility shims for migrated plugins.

## Recommended approach

Create a shared Go direct-tool framework and migrate `officeskills` first.

The template shape is:

```text
go/internal/plugintool/
go/cmd/office-skill-tool/
go/plugins/officeskills/bin/office-skill-tool
go/plugins/officeskills/bin/tastecode-office-skills-mcp
```

The `officeskills` manifest changes its direct tool declaration from:

```json
{
  "name": "office_skill",
  "command": "./tools/office_skill.py"
}
```

to:

```json
{
  "name": "office_skill_tool",
  "command": "./bin/office-skill-tool"
}
```

The plugin-owned MCP server declaration remains:

```json
{
  "mcpServers": {
    "office-skills-mcp": {
      "transport": "stdio",
      "command": "./bin/tastecode-office-skills-mcp",
      "args": []
    }
  }
}
```

The direct tool is a full Go helper surface. It supports:

```text
guide
status
mcp_config
mcp_setup
list
search
load
run
```

The MCP server remains the canonical runtime capability surface once the server is started.

## Architecture

The migration uses three layers.

### 1. Shared direct-tool framework

`go/internal/plugintool` handles direct plugin tool plumbing that should be consistent across plugins:

- Read JSON input from stdin.
- Validate that input is a JSON object.
- Dispatch by `action`.
- Write JSON output to stdout.
- Return JSON error output with a non-zero exit code.
- Redact secret-like values from errors.
- Resolve plugin root from `TASTECODE_PLUGIN_ROOT` or executable location.
- Build standard `mcp_config` and `mcp_setup` payload helpers.
- Provide common status fields such as plugin root, MCP binary path, whether the binary exists, declared MCP server name, and known MCP tool names.

This package must not contain Office Skills-specific business logic.

### 2. Plugin-specific business logic

`go/internal/pluginmcp/officeskills` remains the source of Office Skills behavior. The direct Go tool and the MCP server both call this package.

The shared behavior includes:

- `Guide`
- `Status`
- `List`
- `Search`
- `Load`
- `Run`

If existing methods are too tied to MCP handlers, the implementation may lightly refactor them into clear store/package methods. The refactor should stay focused on the Office Skills template migration.

### 3. Plugin-local binaries declared by `plugin.json`

The direct tool binary is built into the plugin directory:

```text
go/plugins/officeskills/bin/office-skill-tool
```

The MCP server binary continues to live beside it:

```text
go/plugins/officeskills/bin/tastecode-office-skills-mcp
```

The manifest uses plugin-relative commands so TasteCode can resolve them from the plugin root.

## Direct tool behavior

When the UI or model calls:

```json
{
  "action": "search",
  "query": "documents"
}
```

TasteCode runs:

```text
go/plugins/officeskills/bin/office-skill-tool
```

with the JSON payload on stdin.

The binary:

1. Reads stdin.
2. Decodes the input as a JSON object.
3. Resolves the plugin root.
4. Dispatches by `action`.
5. Calls `officeskills.NewStore(root)` and store methods for skill actions.
6. Calls `plugintool` helpers for MCP config/setup/status fields.
7. Writes JSON to stdout.
8. Exits `0` on success or non-zero on error.

A successful response may use a cleaner documented envelope than the Python wrapper:

```json
{
  "ok": true,
  "action": "search",
  "plugin": "officeskills",
  "result": {
    "matches": []
  }
}
```

A failed response is also structured:

```json
{
  "ok": false,
  "action": "load",
  "plugin": "officeskills",
  "error": "office skill not found: sheets"
}
```

The exact response fields should be stable after the template migration lands and documented in tests.

## MCP server behavior

The manifest continues to declare:

```text
office-skills-mcp -> ./bin/tastecode-office-skills-mcp
```

TasteCode's existing plugin/MCP coordinator remains responsible for:

1. Resolving the command under the plugin root.
2. Starting the stdio process.
3. Running MCP initialize/discovery.
4. Running smoke tests declared in the manifest.
5. Reporting ready, blocked, or failed status.

The direct tool's `mcp_setup` action does not start the MCP server. It reports configuration and readiness information: server name, transport, command path, binary existence, known tool names, and discovery guidance.

## Naming conventions

Migrated direct plugin tools use:

```text
<plugin>_tool
```

Examples:

```text
office_skill_tool
AutoByTaste_tool
espressif_docs_tool
```

Plugin-local direct tool binaries use kebab case:

```text
./bin/<plugin-kebab>-tool
```

Examples:

```text
./bin/office-skill-tool
./bin/AutoByTaste-tool
./bin/espressif-docs-tool
```

MCP tool names stay separate and do not change as part of this migration. For Office Skills they remain:

```text
office_skill_guide
office_skill_status
office_skill_list
office_skill_search
office_skill_load
office_skill_run
```

## Office Skills template migration

The first migration removes:

```text
go/plugins/officeskills/tools/office_skill.py
go/plugins/officeskills/tools/office_skill_test.py
```

It adds:

```text
go/internal/plugintool/
go/cmd/office-skill-tool/
go/plugins/officeskills/bin/office-skill-tool
```

It updates:

```text
go/plugins/officeskills/plugin.json
```

Required manifest changes:

- Direct tool name becomes `office_skill_tool`.
- Direct tool command becomes `./bin/office-skill-tool`.
- UI workflow panel `tool` becomes `office_skill_tool`.
- Direct tool action enum keeps `guide`, `status`, `mcp_config`, `mcp_setup`, `list`, `search`, `load`, and `run`.
- MCP server declaration remains valid and points to `./bin/tastecode-office-skills-mcp`.

## Error handling

The Go direct tool must return JSON even on failure.

Rules:

- Invalid JSON input exits non-zero with JSON error output.
- Non-object JSON input exits non-zero.
- Missing or unknown `action` exits non-zero and lists supported actions.
- Missing required fields return clear JSON errors.
- Secret-like values in errors are redacted before output.
- Panics are recovered where practical and converted into safe JSON errors.

The mcp-go server continues to use existing MCP tool error responses through `pluginmcp.ToolErrorResult`.

## Testing strategy

### Shared direct-tool package tests

Add tests under:

```text
go/internal/plugintool/*_test.go
```

Cover:

- JSON object decoding.
- Invalid JSON handling.
- Non-object JSON handling.
- Action dispatch.
- Unknown action errors.
- Plugin root resolution.
- MCP config/setup payload helpers.
- Secret redaction.

### Office Skills direct tool tests

Add tests under:

```text
go/cmd/office-skill-tool/*_test.go
```

Cover:

- `guide`
- `status`
- `mcp_config`
- `mcp_setup`
- `list`
- `search`
- `load`
- `run`
- invalid JSON
- unknown action
- missing required input
- secret redaction

### Existing MCP server tests

Keep and extend tests under:

```text
go/internal/pluginmcp/officeskills/*_test.go
```

These continue to verify the mcp-go server behavior and shared store logic.

### Manifest/plugin tests

Update affected manifest tests to assert:

- No Python command is declared for migrated Office Skills direct tool behavior.
- Direct tool name is `office_skill_tool`.
- Direct tool command is `./bin/office-skill-tool`.
- UI workflow panel points to `office_skill_tool`.
- MCP server declaration still points to `./bin/tastecode-office-skills-mcp`.
- Smoke tests still target MCP tool names.

Representative acceptance commands:

```bash
cd /Users/dev/autobytaste/taste-code/go
go test ./internal/plugintool ./internal/pluginmcp/officeskills ./cmd/office-skill-tool
```

Run additional affected manifest/plugin tests after the implementation plan identifies exact packages.

## Rollout path after Office Skills

After the Office Skills template passes, future plugins migrate by following the same pattern:

1. Identify shared plugin behavior that should move into Go package code.
2. Create or reuse the mcp-go server package.
3. Add a plugin-local direct tool binary.
4. Rename the direct tool to `<plugin>_tool`.
5. Remove the Python wrapper and Python tests.
6. Update manifest and UI workflow panel declarations.
7. Add direct tool, MCP, and manifest tests.

Plugins with existing Go MCP packages, such as AutoByTaste and Espressif, should be prioritized after Office Skills. More complex plugins should migrate after the direct-tool framework proves stable.
