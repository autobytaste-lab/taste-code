# 5ire-Inspired MCP Plugin Tool Management Plan

Date: 2026-05-16
Source reviewed:
- https://github.com/nanbingxyz/5ire
- https://github.com/nanbingxyz/mcpsvr
- Local TasteCode repo at `/Users/dev/autobytaste/taste-code`

## Goal

Learn from 5ire's MCP server manager, marketplace, install flow, and tool exposure model, then apply the useful parts to TasteCode without discarding TasteCode's existing plugin manifest, right-panel UX, provider-first builder, or Go MCP runtime.

The core direction is:

> Treat MCP servers as first-class providers of tools, prompts, and resources. Treat TasteCode plugins as optional packaging, setup guidance, workflow UI, and helper tools around those providers.

## What 5ire Does Well

5ire is server-centric. Its main installable unit is an MCP server record, not a plugin wrapper.

Useful patterns:

- **Server record as the source of truth**
  - 5ire persists MCP servers with label, description, transport, endpoint, config, project scope, active state, and approval policy.
  - Activation is a server-level toggle.
  - Tool availability follows active connected servers.

- **Live server and connection state**
  - A server manager streams all server rows.
  - A connection manager watches active servers, connects on activation, disconnects on deactivation/delete, and exposes connection status.
  - Separate managers discover tools, prompts, and resources per connected server.

- **Cached per-server discovery**
  - Tools are fetched after `server-connected`.
  - Tool-list change notifications trigger refresh when the server supports them.
  - The renderer can browse a server and inspect its tools/prompts without involving chat.

- **Marketplace install templates**
  - 5ire fetches `https://mcpsvr.com/servers.json`.
  - Each entry is a simple server template with `key`, `name`, `description`, `command`/`args` or `url`/`headers`, optional `env`, and `homepage`.
  - Parameter placeholders use `{{paramName@paramType::paramDescription}}`.
  - The installer extracts placeholders, renders a form, previews generated JSON, then creates an active server record.

- **Model-facing tool naming and approval**
  - Tools are exposed to model payloads only when the server is connected and tools are loaded.
  - Tool calls route back to the correct server/tool pair.
  - Server approval policy controls whether the user must confirm tool execution.

- **One-click install**
  - 5ire accepts deep links with base64 JSON server templates.
  - The same installer dialog handles marketplace entries and deep-link installs.

## Current TasteCode Shape

TasteCode already has several pieces that overlap with this:

- `go/internal/plugin/plugin.go` defines plugin manifests with `tools`, `ui`, and `mcpServers`.
- `go/internal/plugin/mcp_manifest.go` validates plugin MCP declarations, required secrets, and smoke tests.
- `go/internal/plugin/manager.go` discovers bundled/external plugins, tracks enablement, and already filters `EnabledMCPServerConfigs()` by runnable plugin state.
- `go/internal/mcp/stdio_manager.go` manages external MCP server configs, discovery, cached tools, tool routing, OAuth, and status snapshots.
- `go/internal/pluginmcp/coordinator.go` can start plugin-declared MCP servers, resolve secrets, discover tools, and run smoke tests.
- `go/internal/webui/server.go` exposes `/api/plugins`, `/api/plugins/{id}/mcp`, secret/OAuth routes, and the MCP guide endpoint.
- Flutter already parses plugin MCP summaries and renders plugin marketplace/server status details in `plugin_marketplace_widgets.dart`.
- The provider-first builder design already says native MCP repositories should produce provider reports first and plugin bundles only as optional wrappers.

The gap is not lack of MCP support. The gap is that server/provider management is still split across plugin summaries, MCP config, generated MCP Connect registry, and guide-generated external plugin bundles.

## Design Decision

Do not copy 5ire's implementation stack. 5ire is Electron, React, Drizzle, and TypeScript. TasteCode is Go plus Flutter and has an existing MCP manager.

Copy the operating model instead:

1. Add a single TasteCode MCP provider registry/view.
2. Compile plugin-declared `mcpServers`, generated MCP Connect clients, and user-installed marketplace templates into that provider view.
3. Make active provider state drive connection lifecycle, discovery, and model-facing tool exposure.
4. Keep plugin bundles for curated workflow UX, setup/status tools, and right-panel actions.

## Target Architecture

### 1. MCP Provider Record

Introduce a normalized provider DTO/model in Go, backed by existing settings where possible:

- `id`
- `displayName`
- `description`
- `origin`: `builtin`, `bundled_plugin`, `external_plugin`, `mcp_connect`, `marketplace`, `manual`
- `pluginId` and `declaredName` when the provider comes from a plugin manifest
- `sourceUrl` or `homepage`
- `transport`: `stdio`, `http`, `streamable_http`, `sse`, `websocket`
- `command`, `args`, `url`
- `envRefs` and `headerRefs`, never raw secret values
- `active`
- `approvalPolicy`: `always`, `once`, `never`
- `projectScope` or workspace scope
- `status`: configured, missing secret, connecting, connected, discovering, ready, failed, disabled
- `capabilities`: tools, prompts, resources
- `toolCount`, `promptCount`, `resourceCount`
- cached tool/prompt/resource metadata
- `lastError`, `lastTestResult`, `lastTransition`

This can start as a read model in `go/internal/mcpprovider` without replacing current config storage immediately.

### 2. Provider Compiler

Create a compiler that produces provider records from current sources:

- plugin manifests: `RegisteredPlugin.McpServers`
- existing top-level `mcpServers` config
- MCP Connect registry entries
- guide-generated external plugins
- future marketplace installs

The compiler should preserve stable runtime names:

- plugin provider runtime name stays `PluginMcpRuntimeServerName(pluginID, declaredName)`
- top-level MCP server names remain unchanged
- generated marketplace provider ids are sanitized and stable

### 3. Provider Lifecycle Manager

Wrap the existing `go/internal/mcp.McpServerManager` with a higher-level provider manager:

- watches active provider records
- starts active providers
- removes inactive providers via `RemoveManagedServer`
- discovers tools/prompts/resources per provider
- caches discovery
- exposes a status snapshot API for UI
- refreshes discovery on demand
- invalidates stale cache on activation, deactivation, config changes, or failed reconnects

This should be a thin layer over the current manager first. Avoid rewriting the protocol client until the behavior is locked down.

### 4. Unified Web API

Add provider-oriented endpoints beside existing plugin endpoints:

- `GET /api/mcp/providers`
- `GET /api/mcp/providers/{id}`
- `POST /api/mcp/providers/{id}/enabled`
- `POST /api/mcp/providers/{id}/secret`
- `POST /api/mcp/providers/{id}/oauth`
- `POST /api/mcp/providers/{id}/retry`
- `POST /api/mcp/providers/install-template`
- `POST /api/mcp/providers/install-deeplink`

Keep `/api/plugins` compatible. Plugin DTOs can include provider summaries, but the provider API should become the canonical server/tool surface.

### 5. Marketplace Template Import

Add support for MCPSvr-style templates:

- fetch remote catalog with a TTL cache
- parse local/remote templates
- support `{{name@type::description}}` placeholders
- render required argument/env/header inputs in Flutter
- preview redacted generated config
- write a user provider record or external plugin bundle, depending on the install mode

Initial supported template shape:

- `key`
- `name`
- `description`
- `command`
- `args`
- `env`
- `url`
- `headers`
- `homepage`

Validation rules:

- exactly one of `command` or `url`
- no shell operators in direct install commands unless the user explicitly enters advanced mode
- secrets become secret refs, not values in manifests
- active install starts disabled or prompts before enabling if secrets are missing

### 6. Flutter UX

Add a provider-first MCP Tools surface inspired by 5ire, while keeping TasteCode's plugin marketplace:

- Provider grid/list with status dot, active switch, capabilities, origin, and error summary.
- Provider detail panel with Tools, Prompts, Resources tabs.
- Marketplace drawer that searches MCPSvr-style templates.
- Install wizard that extracts placeholder fields and previews redacted JSON.
- Plugin detail panel continues to show related MCP providers and right-panel workflow actions.
- Disabled providers remain visible but tools are marked unavailable.

Do not make the plugin marketplace the only place to browse MCP tools. MCP tools should be inspectable by provider even when no plugin wrapper exists.

### 7. Chat Runtime Exposure

Make model-facing tools use the same provider state:

- only active, ready providers expose tools
- disabled plugin providers expose no tools
- unavailable/missing-secret providers expose no tools
- tool names remain stable and backward compatible
- tool calls validate that the tool is still loaded before invocation
- approval policy is enforced per provider before calling side-effecting tools

This closes the main risk in the current split model: hiding tools in UI while still exposing them to the model.

### 8. One-Click Install

Add a TasteCode deep link:

- `tastecode://install-mcp#<base64-json>`

The JSON should accept the same marketplace template shape. The handler should open the same install wizard rather than silently writing settings.

## Implementation Phases

### Phase 1: Provider Read Model

Files likely touched:

- `go/internal/mcpprovider/provider.go`
- `go/internal/mcpprovider/compiler.go`
- `go/internal/plugin/plugin.go`
- `go/internal/plugin/manager.go`
- `go/internal/webui/server.go`
- `go/internal/webui/server_test.go`

Tasks:

- Define provider DTOs and compiler inputs.
- Compile providers from plugin manifests and MCP Connect registry entries.
- Add `GET /api/mcp/providers`.
- Keep all existing plugin endpoints unchanged.
- Add tests for plugin provider compilation, disabled plugin filtering, generated MCP Connect entries, and no secret leakage.

### Phase 2: Lifecycle Integration

Files likely touched:

- `go/internal/mcpprovider/manager.go`
- `go/internal/mcp/stdio_manager.go`
- `go/internal/tastecodeapp/repl_runtime.go`
- `go/internal/webui/server.go`

Tasks:

- Add provider activation/deactivation methods.
- Route active provider configs into existing `McpServerManager`.
- Clear cached tools when providers deactivate.
- Refresh discovery on retry.
- Surface provider status from cached MCP manager snapshots.
- Prove toggling a plugin/provider removes tools from the model-facing list.

### Phase 3: Flutter Provider UI

Files likely touched:

- `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`
- `clients/flutter/tastecode_ui/lib/src/components/plugin_marketplace_widgets.dart`
- new `clients/flutter/tastecode_ui/lib/src/components/mcp_provider_*`
- existing settings/plugins page composition files

Tasks:

- Add provider models.
- Add provider list/detail widgets.
- Show tools/prompts/resources from provider summaries.
- Link plugin detail cards to related providers.
- Add model tests for provider parsing and disabled tool fallback.

### Phase 4: Marketplace Install Templates

Files likely touched:

- `go/internal/mcpprovider/marketplace.go`
- `go/internal/pluginmcp/guide.go`
- `go/internal/webui/server.go`
- Flutter marketplace/install wizard files

Tasks:

- Add MCPSvr template parser and placeholder extraction.
- Add catalog fetch with TTL and safe fallback.
- Add install endpoint that creates a user provider or external plugin bundle.
- Add wizard UI with field validation and redacted preview.
- Add tests for local command templates, remote URL templates, env/header placeholders, and unsafe command rejection.

### Phase 5: Approval and Tool Call Policy

Files likely touched:

- `go/internal/runtime`
- `go/internal/mcp`
- `go/internal/webui/server.go`
- Flutter approval dialog components

Tasks:

- Add provider-level approval policy to provider records.
- Enforce approval before model/tool execution where TasteCode owns the call path.
- Record once-per-chat or once-per-provider grants.
- Keep non-interactive CLI/runtime behavior explicit and configurable.

### Phase 6: Deep Links

Files likely touched:

- macOS/Flutter app link handling
- `go/internal/webui/server.go`
- provider install endpoint

Tasks:

- Register `tastecode://install-mcp`.
- Decode base64 JSON safely.
- Open the same install wizard used by marketplace entries.
- Add tests for malformed links and accepted template shape.

## What Not To Copy

- Do not replace TasteCode's plugin model with a bare server table. TasteCode plugins provide useful curated workflow UI, setup/status tools, and bundled integrations.
- Do not move secrets into plain JSON config. 5ire templates are convenient, but TasteCode should keep secret refs and redacted previews.
- Do not switch to short hex tool ids if that would break existing `mcp__server__tool` routing. Add aliases if a compact display name is useful.
- Do not rewrite `go/internal/mcp/stdio_manager.go` first. It already contains transport support, OAuth, status snapshots, and routing that TasteCode depends on.

## Acceptance Criteria

- A user can see all MCP providers, whether they come from bundled plugins, external plugins, MCP Connect, marketplace install, or manual config.
- Provider active state controls both UI visibility and model-facing tool exposure.
- Provider tools/prompts/resources can be browsed without starting a chat turn.
- Installing a marketplace template prompts for required params/secrets and writes no secret values into plugin manifests.
- Plugin cards still show related MCP provider status and right-panel actions.
- Disabling a plugin disables its declared MCP providers and removes their tools from the runtime tool list.
- Re-enabling a plugin/provider starts discovery again and restores tools.
- Tests cover provider compilation, enable/disable filtering, marketplace template parsing, no-secret leakage, cached tool summaries, and Flutter model parsing.

## Main Risks

- **Split authority:** plugin enablement, top-level MCP config, and generated registry entries can disagree. The provider compiler must compute one effective state.
- **Tool leakage:** disabled providers must be removed from the actual model-facing tool list, not only hidden in Flutter.
- **Secret handling:** marketplace templates often place placeholder secrets inside env/header values. TasteCode must convert these to secret refs.
- **Compatibility:** existing MCP tool names and plugin DTOs should remain backward compatible while provider APIs are added.
- **Process churn:** activation/deactivation should avoid spawning duplicate MCP server processes for the same runtime name.

