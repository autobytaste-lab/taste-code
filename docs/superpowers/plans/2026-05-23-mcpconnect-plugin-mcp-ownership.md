# MCP Connect Plugin MCP Ownership Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use AutoByTaste:subagent-driven-development (recommended) or AutoByTaste:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `mcpconnect` responsible for registering and managing TasteCode MCP servers declared in `plugin.json`, while removing `mcpservers` and `mcpserverutil` package ownership.

**Architecture:** `plugin.json` remains the descriptor file and still contains `mcpServers`. `internal/plugin` loads and validates descriptors only. `internal/mcpconnect` imports plugin-declared MCP servers into its registry and produces runtime MCP server configs. `internal/mcpprovider` presents provider state from MCP Connect instead of compiling plugin MCP servers directly.

**Tech Stack:** Go, TasteCode plugin descriptors, MCP runtime manager, MCP Connect registry, MCP provider API.

---

## File Structure

### Create

- `go/internal/mcpconnect/plugin_import.go` — Imports plugin-declared `mcpServers` into MCP Connect registry entries.
- `go/internal/mcpconnect/plugin_import_test.go` — Tests import, idempotency, source metadata, command preservation, disabled state metadata.
- `go/internal/mcpconnect/runtime_configs.go` — Converts active MCP Connect registry entries into runtime `mcp.ServerConfig`.
- `go/internal/mcpconnect/runtime_configs_test.go` — Tests runtime config generation and activation gating.
- `go/internal/repoassert/mcp_plugin_boundary_test.go` — Asserts removed package paths do not exist.

### Modify

- `go/internal/mcpconnect/registry.go` — Extend `ClientEntry` with plugin/module source metadata and activation fields.
- `go/internal/mcpconnect/service.go` — Reuse `ServerConfigFromEntry`; possibly move config conversion into `runtime_configs.go`.
- `go/internal/plugin/manager.go` — Stop treating `EnabledMCPServerConfigs()` as primary MCP activation path. Keep descriptor exposure.
- `go/internal/plugin/plugin.go` — Keep `PluginMcpServerSpec`; possibly add summary metadata needed by MCP Connect import.
- `go/internal/mcpprovider/provider.go` — Remove direct plugin MCP provider compilation path after MCP Connect import path exists.
- `go/internal/webui/plugin_mcp_handlers.go` — Update API handlers to use MCP Connect-owned status where applicable.
- `go/internal/webui/api_types.go` — Adjust response structs if plugin MCP status moves to MCP Connect fields.
- `go/README.md` — Update plugin/MCP documentation to describe `plugin.json` as a TasteCode MCP module descriptor, not an independent bundle boundary.

### Remove

- `go/plugins/mcpservers`
- `go/plugins/mcpserverutil`

Current uncertainty: runtime startup call sites for `PluginManager.EnabledMCPServerConfigs()` need one targeted search during implementation, because earlier evidence confirmed the method exists but did not preserve all call sites in compacted output.

---

## Task 1: Extend MCP Connect Registry for TasteCode MCP Module Entries

**Files:**
- Modify: `go/internal/mcpconnect/registry.go`
- Test: `go/internal/mcpconnect/plugin_import_test.go`

- [ ] Add `Origin`, `PluginID`, `PluginName`, `DeclaredName`, `ModuleRoot`, and `Active` fields to `ClientEntry`.
- [ ] Add `OriginTasteCodeMCPModule = "tastecode_mcp_module"`.
- [ ] Add a registry serialization test for new fields.
- [ ] Run `go test ./internal/mcpconnect -run TestRegistryPersistsTasteCodeModuleFields -v`.
- [ ] Commit `feat(mcpconnect): track tastecode mcp module entries`.

## Task 2: Import `plugin.json` `mcpServers` into MCP Connect

**Files:**
- Create: `go/internal/mcpconnect/plugin_import.go`
- Modify: `go/internal/mcpconnect/plugin_import_test.go`

- [ ] Define `PluginMCPImport`.
- [ ] Define `ImportPluginMCPServers(registry *Registry, imports []PluginMCPImport) ([]ClientEntry, error)`.
- [ ] Preserve status/test fields on re-import.
- [ ] Test entry creation.
- [ ] Test idempotency.
- [ ] Run `go test ./internal/mcpconnect -run 'TestImportPluginMCPServers' -v`.
- [ ] Commit `feat(mcpconnect): import plugin mcp server descriptors`.

## Task 3: Expose Plugin Descriptor Imports from Plugin Manager Without Runtime Activation

**Files:**
- Modify: `go/internal/plugin/manager.go`
- Test: `go/internal/plugin/plugin_test.go`

- [ ] Add plugin-side DTO such as `MCPDescriptorImport`.
- [ ] Add `MCPDescriptorImports()` on `PluginManager`.
- [ ] Deprecate `EnabledMCPServerConfigs()` in comments.
- [ ] Test descriptor export.
- [ ] Run `go test ./internal/plugin -run 'Test.*MCPDescriptor' -v`.
- [ ] Commit `feat(plugin): expose mcp descriptors for mcpconnect import`.

## Task 4: Convert MCP Connect Entries to Runtime Server Configs

**Files:**
- Create: `go/internal/mcpconnect/runtime_configs.go`
- Test: `go/internal/mcpconnect/runtime_configs_test.go`

- [ ] Add `ActiveServerConfigs(entries []ClientEntry) []mcp.ServerConfig`.
- [ ] Resolve TasteCode module-relative commands.
- [ ] Test active config command resolution.
- [ ] Test disabled/missing credentials skip.
- [ ] Run `go test ./internal/mcpconnect -run 'TestActiveServerConfigs' -v`.
- [ ] Commit `feat(mcpconnect): produce runtime configs from active entries`.

## Task 5: Wire Runtime Startup Through MCP Connect

**Files:**
- Modify runtime/startup call sites discovered by search.

- [ ] Locate startup call sites with `rg "EnabledMCPServerConfigs|SetMCPConnectRegistry|NewService\(|NewRegistry\(" internal`.
- [ ] Import plugin descriptors into MCP Connect after plugin discovery.
- [ ] Use MCP Connect active configs for runtime MCP registration.
- [ ] Preserve manual and marketplace provider flow.
- [ ] Run `go test ./internal/tastecodeapp ./internal/runtime ./internal/mcpconnect -run 'MCP|Plugin|Connect' -v`.
- [ ] Commit `feat(runtime): activate plugin mcp servers through mcpconnect`.

## Task 6: Update MCP Provider Projection to Use MCP Connect Only for Plugin MCP

**Files:**
- Modify: `go/internal/mcpprovider/provider.go`
- Test: `go/internal/mcpprovider/provider_test.go`

- [ ] Stop adding direct plugin providers in `Compile`.
- [ ] Ensure MCP Connect provider maps module metadata.
- [ ] Add duplicate prevention test.
- [ ] Add disabled test.
- [ ] Run `go test ./internal/mcpprovider -run 'Plugin|MCPConnect|Provider' -v`.
- [ ] Commit `refactor(mcpprovider): show plugin mcp via mcpconnect`.

## Task 7: Remove Plugin MCP Server Implementation Packages

**Files:**
- Remove: `go/plugins/mcpservers`, `go/plugins/mcpserverutil`
- Modify command packages as needed.

- [ ] Move server implementation code to neutral package such as `go/internal/tastecodemcp/<server>` or remove if replaced.
- [ ] Inline or neutralize helper utilities without creating `mcpserverutil`.
- [ ] Update command imports.
- [ ] Run `go test ./internal/tastecodemcp/... ./cmd/office-skill-tool ./cmd/tastecode-espressif-docs-mcp ./cmd/tastecode-office-skills-mcp ./cmd/tastecode-AutoByTaste-skills-mcp`.
- [ ] Commit `refactor(mcp): remove plugin-owned mcp server packages`.

## Task 8: Add Boundary Tests

**Files:**
- Create: `go/internal/repoassert/mcp_plugin_boundary_test.go`

- [ ] Create path absence test.
- [ ] Create import absence test.
- [ ] Run `go test ./internal/repoassert -v`.
- [ ] Commit `test(mcp): enforce plugin mcp ownership boundary`.

## Task 9: Update Documentation

**Files:**
- Modify: `go/README.md`

- [ ] Replace independent bundle wording.
- [ ] Document package boundary.
- [ ] Run doc grep for stale claims.
- [ ] Commit `docs(plugin): describe mcpconnect-owned mcp modules`.

## Task 10: Final Verification

- [ ] Run `go test ./internal/mcpconnect ./internal/plugin ./internal/mcpprovider ./internal/webui ./internal/tastecodeapp ./internal/tastecodemcp/... ./cmd/...`.
- [ ] Verify removed paths do not exist.
- [ ] Verify `plugin.json` still has `mcpServers`.
- [ ] Run final `git status --short` and `git log --oneline -8`.
- [ ] Final commit if needed.

## Self-Review

This plan covers descriptor retention, MCP Connect import, runtime config ownership, provider projection, old package removal, boundary tests, and docs. It intentionally leaves exact startup call sites to Task 5's required search because those call sites must be verified against current code before editing.
