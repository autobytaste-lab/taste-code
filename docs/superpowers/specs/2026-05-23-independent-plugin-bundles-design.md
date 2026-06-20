# Independent Plugin Bundles Design

Date: 2026-05-23
Status: Approved design draft

## Context

TasteCode currently has plugin host code in `internal/plugin`, manifest-declared plugin tools, plugin-owned MCP server declarations, and bundled plugin directories under `go/plugins/*`. Recent refactoring moved reusable MCP server helpers from `internal/pluginmcp` into packages such as `internal/mcpserverutil`, `internal/mcpservers/*`, and `internal/plugintool`.

The next redesign should make plugins independent modules that separate teams can build, test, release, and install without linking plugin implementation code into the TasteCode Go runtime. The chosen approach is a contract-first host redesign: TasteCode consumes local plugin directory bundles through a manifest plus executable contract.

## Goals

- Let plugin teams develop plugins in independent repositories or modules.
- Integrate plugins into TasteCode through a local directory bundle only.
- Keep TasteCode runtime safe from plugin implementation failures by running plugin code out of process.
- Remove production plugin implementation code from the TasteCode Go runtime.
- Add a compatible v2 manifest while continuing to load v1 manifests when `manifestVersion` is missing.
- Provide TasteCode-owned plugin developer commands for validation, installation, and management.
- Fail closed per plugin when validation, startup, tool execution, or MCP startup fails.

## Non-goals for the first version

- Plugin registry or marketplace distribution.
- Archive bundle install from `.zip` or `.tar.gz`.
- Plugin scaffolding or template generation.
- Required Go SDK or shared plugin framework dependency.
- OS/container sandboxing, network restrictions, filesystem allowlists, CPU/memory quotas, or signing.
- Loading plugin UI code into the TasteCode runtime.

## Architecture and boundaries

TasteCode core is a plugin host, not a plugin implementation repository. A plugin is an opaque local directory bundle. TasteCode may read the plugin manifest, copy or remove bundle files, execute declared commands, start declared MCP servers, and render host-owned UI metadata. TasteCode must not import, link, or depend on plugin source code.

### Host-owned responsibilities

TasteCode core owns:

- plugin bundle model and manifest parsing
- v1/v2 manifest compatibility
- static bundle validation and diagnostics
- local directory installation, enablement, disablement, and uninstall
- plugin health state and summaries
- runtime exposure of enabled direct tools
- runtime exposure of enabled MCP server configs
- web/API plugin management surfaces
- CLI plugin developer and management commands

The main host implementation remains under `internal/plugin`, with integration points in runtime, web UI, MCP, and CLI packages.

### Plugin-owned responsibilities

Each plugin repository owns:

- source code and language/runtime choices
- build scripts and tests
- release process
- `plugin.json`
- executable direct tools
- executable MCP servers
- assets and documentation

Plugin implementations may be written in Go, Python, Node, Rust, shell, or another language. TasteCode only requires that declared commands exist and obey the executable contract.

### Removing current coupling

Production plugin implementation packages such as `internal/mcpservers/officeskills`, `internal/mcpservers/AutoByTaste`, and `internal/mcpservers/espressif` should move out of TasteCode core into independent plugin repositories. TasteCode may keep tiny fixture plugins for host tests, but not production plugin implementation code that imports `github.com/autobytaste-lab/tastecode-go/internal/...`.

## Plugin bundle contract

The first independent plugin package format is a local directory bundle.

Example layout:

```text
my-plugin/
├── plugin.json
├── bin/
│   ├── my-direct-tool
│   └── my-mcp-server
├── assets/
│   └── ...
└── README.md
```

Only `plugin.json` is structurally required. Executables and assets are required only when referenced by the manifest.

## Compatible manifest v2

TasteCode introduces a compatible v2 manifest. If `manifestVersion` is missing, TasteCode treats the manifest as v1 and keeps existing manifest fields loadable during migration.

Example v2 manifest:

```json
{
  "manifestVersion": 2,
  "name": "my-plugin",
  "displayName": "My Plugin",
  "version": "1.0.0",
  "description": "Adds custom TasteCode workflows.",
  "tastecode": {
    "minVersion": "2026.05.0"
  },
  "permissions": ["read"],
  "defaultEnabled": false,
  "tools": [],
  "mcpServers": {},
  "ui": {}
}
```

### v2 manifest rules

- `manifestVersion` must be `2` for v2 manifests.
- `name`, `version`, and `description` are required.
- `name` is the stable package identity and must be safe for plugin IDs and filesystem paths.
- `displayName` is optional and user-facing.
- Executable paths in `tools[].command`, `mcpServers.*.command`, and helper fields must be relative paths inside the plugin bundle unless explicitly allowed as system commands.
- Relative commands resolve against the installed plugin root.
- `tools` declare input schema and required permission.
- `mcpServers` declare transport, command or URL, env/header specs, and smoke tests.
- `ui` is host-rendered metadata only. Plugin UI code is not loaded into TasteCode core.
- Unknown fields may be ignored for forward compatibility, but validation should report warnings for likely mistakes.

## Executable contract

There is no required Go SDK. Direct tools and MCP servers are launched as executables declared by the manifest.

For direct tools:

- stdin receives JSON input.
- stdout returns the tool result.
- stderr may contain diagnostics.
- exit code `0` means success.
- non-zero exit means that invocation failed.
- TasteCode captures stdout, stderr, and exit code and redacts sensitive values in diagnostics.

For stdio MCP servers:

- TasteCode starts the declared command as a child process.
- MCP protocol negotiation and tool discovery happen through the existing MCP runtime path.
- Startup or discovery failure affects only that plugin/server.

## Developer workflow

Plugin teams work outside the TasteCode repository and use TasteCode commands for host-side contract checks.

Example workflow:

```sh
cd my-plugin-repo
./build-plugin-bundle.sh ./dist/my-plugin
tastecode plugin validate ./dist/my-plugin
tastecode plugin install ./dist/my-plugin
```

The plugin repository owns build and test commands. TasteCode validates and installs only the finished directory bundle.

## CLI commands

The first version should provide:

```sh
tastecode plugin list
tastecode plugin validate <dir>
tastecode plugin install <dir>
tastecode plugin enable <id>
tastecode plugin disable <id>
tastecode plugin uninstall <id>
```

A later or optional command can run manifest-declared smoke tests:

```sh
tastecode plugin smoke-test <id>
```

Smoke tests may execute plugin code, so they should stay separate from static validation and basic install.

## Static validation

`tastecode plugin validate <dir>` checks a bundle without installing or executing plugin code.

Validation checks:

1. `plugin.json` exists and is valid JSON.
2. Manifest version is missing/v1 or `2`.
3. Required fields are present.
4. Plugin `name` is safe and stable.
5. Referenced executable files exist.
6. Relative executable paths stay inside the bundle root.
7. Direct tool names do not conflict inside the bundle.
8. MCP server declarations are valid for their transport.
9. Secret declarations do not contain secret values.
10. UI declarations reference existing tool names when applicable.
11. v1 manifests produce useful migration warnings.

Validation returns structured diagnostics with these severities:

- `error`: install or load must fail for this plugin.
- `warning`: plugin can load, but the author should fix the issue.
- `info`: helpful metadata.

## Installation

`tastecode plugin install <dir>`:

1. Runs static validation.
2. Rejects installation if validation has errors.
3. Copies the directory into the configured plugin install root, such as `~/.tastecode/plugins/installed/<safe-name>/`.
4. Registers the plugin as installed.
5. Uses `defaultEnabled` or explicit CLI flags to decide enabled state.
6. Does not execute plugin code during basic install.

## Runtime execution and isolation

The first isolation level is process isolation only.

When an enabled direct tool is invoked, TasteCode:

1. Validates the input against the declared schema when possible.
2. Starts the declared executable as a subprocess.
3. Sends JSON input on stdin.
4. Sets environment metadata such as `TASTECODE_PLUGIN_ID`, `TASTECODE_PLUGIN_NAME`, `TASTECODE_TOOL_NAME`, `TASTECODE_PLUGIN_ROOT`, and workspace-related variables when available.
5. Captures stdout, stderr, and exit code.
6. Treats exit code `0` as success.
7. Treats a non-zero exit as a failed invocation, not a host failure.

When an enabled plugin declares an MCP server, TasteCode converts the declaration into a runtime MCP server config. For stdio servers, command paths resolve inside the installed plugin root, and startup/discovery failure marks only that plugin/server unhealthy.

## Health and failure behavior

Plugin health is tracked per plugin, not globally. States include:

- `validated`
- `healthy`
- `failed`
- `disabled`
- `stopped`

A failed plugin records:

- failed stage: validation, install, direct tool execution, MCP startup, or MCP smoke test
- error summary
- redacted detail
- last transition timestamp

Default behavior is fail closed per plugin:

- Invalid bundle: reject installation of that plugin only.
- Invalid installed plugin at startup: mark that plugin failed or disabled and keep TasteCode running.
- Tool failure: return a tool error, record plugin diagnostics, and keep TasteCode running.
- MCP server failure: mark that plugin server failed and keep TasteCode running.
- Other plugins are unaffected.

## Testing plan

TasteCode core should test the plugin host contract with fixture bundles, not production plugin code.

Example fixtures:

```text
go/internal/plugin/testdata/plugins/
├── valid-v2-direct-tool/
├── valid-v2-mcp-server/
├── invalid-missing-command/
├── invalid-path-escape/
├── legacy-v1-plugin/
└── failing-tool/
```

Core test coverage should include:

- v1 manifests load when `manifestVersion` is missing.
- v2 manifests validate required fields.
- invalid executable paths are rejected.
- path traversal outside plugin root is rejected.
- install copies a valid bundle into the install root.
- install rejects invalid bundles.
- enable and disable affect exposed tools and MCP servers.
- direct tool subprocess failure is reported without panicking.
- MCP config generation resolves relative paths inside the plugin root.
- plugin failures do not affect other plugins.

CLI tests should cover `validate`, `install`, `list`, `enable`, `disable`, and `uninstall` using structured output where possible.

## Migration plan

1. Define the v2 contract.
   - Add `manifestVersion` parsing.
   - Treat missing version as v1.
   - Add static validation and diagnostics.

2. Add plugin CLI commands.
   - Implement `validate`, `install`, `list`, `enable`, `disable`, and `uninstall`.
   - Keep current runtime behavior working during migration.

3. Decouple bundled plugin implementations.
   - Stop importing production plugin implementation packages from TasteCode core.
   - Move `AutoByTaste`, `officeskills`, `espressif`, and similar plugins into external plugin repositories.
   - Build them into local directory bundles.

4. Replace bundled source with opaque bundles if TasteCode still ships defaults.
   - Default plugins may be included as opaque bundles.
   - They must not be imported into the Go runtime.

5. Remove obsolete internal coupling.
   - Remove production plugin server packages from `internal/mcpservers/*`.
   - Keep only host-side utilities that do not implement specific plugin behavior.

## Compatibility

Existing v1 manifests keep loading when `manifestVersion` is missing. v1 support is compatibility behavior, not the target for new plugin development. New independent plugins should use manifest v2.

## Success criteria

The redesign succeeds when:

- a plugin can be developed in a separate repository
- the plugin produces a local directory bundle
- TasteCode validates and installs that bundle
- TasteCode exposes its tools and MCP servers from the manifest
- no production plugin source imports `github.com/autobytaste-lab/tastecode-go/internal/...`
- a plugin crash or failure never crashes TasteCode
- current bundled plugin implementations are no longer part of the TasteCode Go runtime
