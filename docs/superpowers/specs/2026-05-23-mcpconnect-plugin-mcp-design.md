# MCP Connect Ownership for TasteCode MCP Modules

Date: 2026-05-23
Status: Approved design for implementation planning

## Summary

TasteCode currently uses `plugin.json` files to describe plugin-like modules, including `mcpServers` declarations. The new design keeps `plugin.json` and keeps `mcpServers`, but changes the meaning of the plugin layer: these entries describe TasteCode-built MCP modules, not independent plugin bundles that own MCP lifecycle code.

`internal/mcpconnect` becomes responsible for registering, enabling, disabling, testing, and exposing both TasteCode-built MCP servers and remote MCP providers. `internal/plugin` remains a descriptor loader and metadata owner. Plugin-specific MCP implementation packages and plugin-specific MCP lifecycle helpers are removed.

## Goals

- Keep `go/plugins/<name>/plugin.json` as the descriptor filename.
- Keep `mcpServers` in `plugin.json`.
- Treat these descriptors as TasteCode MCP module descriptors, not independent bundle manifests.
- Make `internal/mcpconnect` the single owner of MCP lifecycle registration for TasteCode MCP modules and remote MCP providers.
- Remove plugin-specific MCP server packages and plugin-specific MCP coordinator/helper packages.
- Keep provider UI/API state unified through `internal/mcpprovider`.
- Avoid duplicate MCP lifecycle paths between plugin manager, MCP Connect, and provider compilation.

## Non-goals

- Do not rename `plugin.json`.
- Do not remove `mcpServers` from descriptors.
- Do not introduce a new external plugin packaging format in this change.
- Do not make `internal/plugin` responsible for starting or testing MCP servers.
- Do not keep `plugins/mcpservers` or `plugins/mcpserverutil` as architectural concepts.

## Current Context

The current codebase has these relevant paths:

- `go/internal/plugin`: plugin descriptor parsing, validation, registration, summaries, direct tools, and currently some MCP server config conversion.
- `go/internal/mcpconnect`: MCP Connect proposal and registry model for MCP clients/providers.
- `go/internal/mcpprovider`: visible provider projection for UI/API consumers.
- `go/plugins/<name>/plugin.json`: descriptors for bundled TasteCode modules such as AutoByTaste, Office Skills, TikTok, Video, Voice, GitHub, Firecrawl, Higgsfield, Text-to-CAD, GSD, and Espressif.
- `go/plugins/mcpservers`: plugin-owned MCP server implementation packages that should be removed.
- `go/plugins/mcpserverutil`: plugin-owned MCP result/coordinator/helper code that should be removed.

The desired direction is that a plugin is actually a TasteCode-built MCP server module. The descriptor stays as `plugin.json`, but MCP lifecycle ownership moves to MCP Connect.

## Architecture Boundary

`go/plugins/<name>/plugin.json` declares a TasteCode MCP module. It can include metadata, UI metadata, optional direct companion tools, and one or more `mcpServers` declarations.

`internal/plugin` owns descriptor loading only. It should:

- Discover `plugin.json` files.
- Parse and validate descriptor metadata.
- Preserve module root paths.
- Expose module summaries, UI metadata, direct tools, active state, and `mcpServers` declarations to other systems.
- Avoid starting, stopping, testing, smoke-testing, or directly registering MCP servers with the runtime.

`internal/mcpconnect` owns MCP lifecycle. It should:

- Import plugin-declared `mcpServers` from `internal/plugin` descriptors.
- Convert imported declarations into MCP Connect registry entries.
- Resolve runtime activation for local stdio servers and remote MCP providers through one path.
- Track status, credentials, auth, test results, discovered tool counts, and discovered resource counts.
- Produce runtime MCP server configs for active and ready providers.

`internal/mcpprovider` is the presentation/projection layer. It should:

- Compile visible provider state from MCP Connect entries, manual providers, marketplace providers, runtime snapshots, and load failures.
- Stop compiling plugin MCP servers directly from plugin manifests once MCP Connect import is available.
- Avoid duplicate provider entries for the same plugin-declared MCP server.

## Data Flow

### 1. Discovery

TasteCode scans `go/plugins/<name>/plugin.json`. `internal/plugin` parses descriptors and validates structure. It does not create model-facing runtime MCP server configs directly.

### 2. Import into MCP Connect

`internal/mcpconnect` receives discovered plugin descriptors or a descriptor summary from the plugin manager. For each `mcpServers` entry, it creates or updates an MCP Connect registry entry.

The imported entry records:

- module/plugin ID
- module/plugin display name
- source descriptor path or module root
- declared server key
- runtime server key/name
- transport
- command and args, or remote URL
- env/header/auth requirements
- origin/source metadata identifying a TasteCode-built MCP module
- active/disabled relationship to the plugin/module
- last connection/test status
- discovered tool/resource counts

Import should be stable and idempotent. Re-running discovery should update changed declarations without creating duplicate entries.

### 3. Runtime registration

MCP Connect converts registry entries into runtime `mcp.ServerConfig` values. It resolves command paths relative to the module root for local stdio servers. Remote MCP providers and TasteCode-built local MCP modules use the same lifecycle path.

Disabled modules, missing required credentials, and failed auth states should not be exposed to the model/runtime as active MCP server configs.

### 4. Provider projection

`internal/mcpprovider` displays plugin-declared MCP servers through MCP Connect provider entries. It should no longer have a separate primary path that reads plugin `mcpServers` and compiles provider rows directly.

Manual, marketplace, remote, and TasteCode-built MCP servers become one provider model.

### 5. Enable and disable

Plugin/module enablement controls MCP Connect activation. Disabling a module deactivates or removes its runtime registration. The descriptor may remain visible in UI, but its server is not exposed to the model while disabled.

### 6. Status

MCP Connect owns lifecycle status. Runtime snapshots may supply discovered tools, prompts, resources, phases, and errors, but MCP Connect is the source of lifecycle truth for imported TasteCode MCP modules.

## Remove, Keep, and Change

### Remove

Remove these package trees as architecture concepts:

```text
/Users/dev/autobytaste/taste-code/go/plugins/mcpservers
/Users/dev/autobytaste/taste-code/go/plugins/mcpserverutil
```

Also remove or replace these direct ownership paths:

- `PluginManager.EnabledMCPServerConfigs()` as the primary runtime activation path.
- `mcpserverutil.Coordinator` and related plugin-specific MCP lifecycle helpers.
- `mcpprovider.pluginProviders()` as a direct plugin-manifest provider compiler.
- Command entrypoints that import plugin MCP implementation packages.

Temporary compatibility shims are acceptable only during migration and should be removed once MCP Connect owns activation.

### Keep

Keep:

```text
/Users/dev/autobytaste/taste-code/go/plugins<name>/plugin.json
```

Keep `internal/plugin`, with a narrower role:

- Parse descriptors.
- Validate metadata and MCP declarations.
- Expose module state and summaries.
- Expose direct companion tools and UI metadata if needed.
- Preserve module root for command resolution by MCP Connect.

Keep `internal/plugintool` if direct helper tools remain useful for setup, status, guide, planning, or assistant-workflow helpers. These tools are companions around MCP modules, not the MCP lifecycle owner.

### Change

Move MCP lifecycle responsibility into:

```text
/Users/dev/autobytaste/taste-code/go/internal/mcpconnect
```

MCP Connect should own:

- importing `plugin.json` `mcpServers`
- registry entries for TasteCode-built MCP modules
- runtime MCP registration
- runtime MCP removal/deactivation
- credential/auth state
- test/connect state
- tool/resource count state

`internal/mcpprovider` should become mostly a presentation layer over MCP Connect entries, marketplace/manual provider settings, and runtime snapshots.

## Migration Strategy

1. Stop treating bundled MCP code as plugin packages.
   - Remove `plugins/mcpservers/*`.
   - Remove `plugins/mcpserverutil/*`.
   - Existing TasteCode MCP servers should be built as ordinary command binaries or normal TasteCode server packages referenced from `plugin.json`.

2. Keep existing `plugin.json` manifests.
   - Do not rename `plugin.json`.
   - Do not remove `mcpServers`.
   - Existing manifests such as `plugins/AutoByTaste/plugin.json`, `plugins/officeskills/plugin.json`, and `plugins/tiktok/plugin.json` continue to declare MCP servers.

3. Add an MCP Connect import path.
   - Add a function such as `mcpconnect.ImportPluginMCPServers(...)`.
   - It reads registered plugin descriptors and upserts MCP Connect registry entries for each `mcpServers` declaration.
   - Each imported entry should include origin/source metadata for TasteCode-built MCP modules.

4. Unify provider display.
   - Update `mcpprovider.Compile` so plugin-declared MCP servers appear through MCP Connect entries.
   - Remove the separate plugin MCP provider path once MCP Connect import is in place.

5. Unify runtime activation.
   - Runtime startup should ask MCP Connect for active server configs.
   - Plugin manager should not expose `EnabledMCPServerConfigs()` as the primary activation path.
   - Plugin enabled/disabled state should feed MCP Connect activation decisions.

6. Use a short compatibility phase if needed.
   - Old functions may remain temporarily for tests or incremental migration.
   - The target design marks them deprecated and removes them once MCP Connect owns activation.

7. Add removal and ownership tests.
   - Assert no internal or plugin package trees remain for MCP server implementation helpers.
   - Assert plugin `mcpServers` are imported into MCP Connect.
   - Assert provider display happens through MCP Connect.

## Error Handling

MCP Connect is the single owner of MCP lifecycle errors.

Expected cases:

- Descriptor parse error: owned by `internal/plugin`, reported as module load failure.
- Invalid `mcpServers` declaration: detected during descriptor validation before runtime activation.
- Missing secret: represented in MCP Connect registry/provider status; server does not start.
- Auth required: represented as `needs_auth`; server is not exposed to the model until ready.
- Command not found: represented as `failed`; sanitized error stored in MCP Connect registry.
- Connect or smoke test failure: represented as `failed`; sanitized result stored in registry.
- Disabled module: represented as disabled/inactive; runtime config is not exposed.

No plugin-specific MCP coordinator should own these states.

## Testing Plan

### Descriptor tests

- `plugin.json` still accepts `mcpServers`.
- Invalid MCP declarations fail validation.
- Plugin/module root is preserved for command path resolution.

### MCP Connect import tests

- Importing a descriptor with one `mcpServers` entry creates one MCP Connect registry entry.
- Import preserves display name, server key, command, args, transport, env/header specs, auth specs, and source metadata.
- Import is idempotent.
- Updating a descriptor updates the existing entry instead of duplicating it.

### Provider tests

- `mcpprovider.Compile` shows plugin-declared MCP servers through MCP Connect.
- No duplicate provider appears from both plugin manager and MCP Connect.
- TasteCode-owned hidden providers remain filtered when appropriate.

### Runtime activation tests

- Active module produces an MCP runtime config through MCP Connect.
- Disabled module does not produce a runtime config.
- Missing secret prevents runtime exposure.
- Remote MCP provider and TasteCode-built MCP module share the same activation path.

### Removal tests

Assert the repository has no packages at:

```text
go/internal/mcpservers
go/internal/mcpserverutil
/Users/dev/autobytaste/taste-code/go/plugins/mcpservers
/Users/dev/autobytaste/taste-code/go/plugins/mcpserverutil
```

Also assert command entrypoints do not import plugin MCP implementation packages, and README/docs no longer describe plugins as independent bundles.

## Success Criteria

The implementation is complete when:

- `plugin.json` remains the descriptor file and still supports `mcpServers`.
- `internal/plugin` no longer directly owns MCP runtime activation.
- MCP Connect imports TasteCode MCP module declarations and owns lifecycle state.
- `mcpprovider` displays plugin-declared MCP servers through MCP Connect without duplicates.
- Plugin-specific MCP implementation/helper package trees are removed.
- Tests cover import, provider projection, activation gating, missing credentials, disabled modules, and removal of old package paths.
