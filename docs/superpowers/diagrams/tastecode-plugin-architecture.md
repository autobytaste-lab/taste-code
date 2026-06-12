# TasteCode Plugin Architecture

This diagram explains how TasteCode plugins work at runtime: where plugin metadata lives, how plugins are discovered, what they can expose, and how enabled plugin capabilities reach the UI, local tools, and MCP tool runtime.

## Big Picture

```mermaid
flowchart TB
    subgraph Sources[Plugin Sources]
        bundled[Bundled plugins<br/>go/plugins/*/plugin.json]
        installed[Installed external plugins<br/>config plugin install root]
        external[Configured external dirs<br/>settings/plugin config]
        mcpconnect[MCP Connect registry<br/>generated clients]
    end

    subgraph Loader[Go Plugin Loader]
        cfg[ManagerConfig<br/>roots + enabledPlugins]
        discover[PluginManager.DiscoverConfigured]
        manifest[read plugin.json<br/>PluginManifest]
        validateMcp[ValidatePluginMcpServers]
        registered[RegisteredPlugin<br/>metadata, tools, UI, MCP servers, state]
    end

    subgraph Runtime[Runtime Gates]
        enabled[Enabled / disabled state]
        health[PluginState<br/>validated, healthy, failed, stopped]
        runnable[Runnable plugin?<br/>enabled and not failed/stopped]
    end

    subgraph Capabilities[Plugin Capabilities]
        localTools[Manifest tools<br/>shell/Python/other command tools]
        rightPanel[UI manifest<br/>rightSidebarTabs + actions]
        hooks[Lifecycle hooks<br/>init, shutdown, pre/post tool use]
        mcpServers[Plugin-declared MCP servers<br/>stdio/http/sse/websocket]
    end

    subgraph Consumers[TasteCode Consumers]
        webapi[Go Web API<br/>plugin summaries + actions]
        flutter[Flutter UI<br/>Plugins page + right sidebar]
        executor[PluginTool.ExecuteJSONWithWorkspace]
        mcpRuntime[MCP manager/runtime<br/>server start, discovery, tools/call]
        model[Model-facing tools]
    end

    bundled --> discover
    installed --> discover
    external --> discover
    mcpconnect --> webapi

    cfg --> discover
    discover --> manifest
    manifest --> validateMcp
    validateMcp --> registered
    manifest --> registered

    registered --> enabled
    registered --> health
    enabled --> runnable
    health --> runnable

    runnable --> localTools
    runnable --> hooks
    runnable --> mcpServers
    registered --> rightPanel

    localTools --> executor
    rightPanel --> webapi --> flutter
    mcpServers --> mcpRuntime --> model
    mcpRuntime --> flutter
    executor --> model
```

## What A Plugin Is

A TasteCode plugin is a directory with a `plugin.json` manifest. The manifest is parsed into `PluginManifest` and then loaded as a `RegisteredPlugin`.

Important manifest sections:

| Manifest area | Purpose |
|---|---|
| `name`, `version`, `description`, `defaultEnabled` | Plugin identity and default activation behavior. |
| `tools` | Local plugin tools. Each tool maps to a command, args, JSON input schema, and required permission. |
| `ui.rightSidebarTabs` | Host-rendered right sidebar tabs and actions for the Flutter UI. |
| `hooks` | Pre/post tool-use hook commands aggregated from runnable plugins. |
| `lifecycle` | `init` and `shutdown` commands used to transition plugin health. |
| `mcpServers` | MCP server declarations packaged by the plugin. |

Bundled plugin manifests currently live under directories such as `go/plugins/github`, `go/plugins/video`, `go/plugins/voice`, `go/plugins/AutoByTaste`, `go/plugins/firecrawl`, and related plugin folders.

## Discovery And Loading Flow

```mermaid
sequenceDiagram
    participant App as TasteCode startup / refresh
    participant PM as PluginManager
    participant FS as Plugin roots on disk
    participant Manifest as plugin.json
    participant RP as RegisteredPlugin
    participant Config as Enabled plugin config

    App->>PM: DiscoverConfigured()
    PM->>FS: scan install root, bundled root, external dirs
    FS-->>PM: plugin directories

    loop each plugin directory
        PM->>Manifest: readPluginManifest(dir)
        Manifest-->>PM: PluginManifest
        PM->>PM: ValidatePluginMcpServers(pluginID, mcpServers)
        PM->>Config: check enabledPlugins override
        Config-->>PM: active flag or defaultEnabled
        PM->>RP: create RegisteredPlugin
        RP-->>PM: metadata + tools + UI + hooks + lifecycle + MCP servers
        PM->>PM: registerLocked(plugin)
    end

    PM-->>App: loaded plugins + load failures
```

### Enablement rules

- Bundled/non-external plugins can start from `defaultEnabled`.
- External plugins are not auto-enabled only because their manifest says so; configured enablement controls them.
- `enabledPlugins` config can override manifest defaults by plugin id or name.
- A plugin is considered runnable only when it is active and not in a failed, shutting down, or stopped state.
- Disabled plugins can remain visible in UI summaries, but their local tools and MCP servers should not be model-facing.

## Local Plugin Tool Flow

Local plugin tools are command wrappers declared in the manifest. TasteCode passes JSON to the command on stdin and also exposes context through environment variables.

```mermaid
sequenceDiagram
    participant Model as Assistant/model tool call
    participant Host as TasteCode tool executor
    participant PM as PluginManager
    participant Tool as PluginTool
    participant Cmd as Plugin command process

    Model->>Host: call plugin tool with JSON args
    Host->>PM: EnabledTools()
    PM-->>Host: tools from runnable plugins only
    Host->>Tool: ExecuteJSONWithWorkspace(inputJSON, workspace)

    Tool->>Tool: validate JSON input
    Tool->>Cmd: exec command + args
    Tool->>Cmd: stdin = JSON input
    Tool->>Cmd: env = TASTECODE_PLUGIN_ID, TASTECODE_TOOL_NAME, TASTECODE_WORKSPACE, TASTECODE_PLUGIN_ROOT, ...
    Cmd-->>Tool: stdout or stderr
    Tool-->>Host: trimmed stdout or structured error
    Host-->>Model: tool result
```

Key behavior:

- Tool commands run with `cmd.Dir` set to the plugin root when available.
- Empty input becomes `{}`.
- Invalid JSON is rejected before command execution.
- Command failures include plugin id, tool name, command path, output, and duration in the error.

## UI / Right Sidebar Flow

Plugins can declare host-rendered right sidebar tabs. The plugin supplies metadata and action descriptions; the Flutter UI renders the surface consistently with TasteCode UI patterns.

```mermaid
flowchart LR
    manifest[plugin.json<br/>ui.rightSidebarTabs] --> summary[RegisteredPlugin.Summary<br/>includes UI manifest]
    summary --> api[Go Web API<br/>/api/plugins style summaries]
    api --> ui[Flutter Plugins page / right panel]

    ui --> tab[Right sidebar tab<br/>title, icon, renderer, input label]
    tab --> actions[Actions<br/>tool/action/execution/promptTemplate]
    actions --> runtime{Action type}
    runtime -->|plugin tool| localTool[Execute plugin tool]
    runtime -->|prompt action| chat[Send prompt to conversation]
    runtime -->|MCP/setup/status| provider[MCP/provider workflow]
```

UI notes:

- Right-panel UI is declarative; the host owns layout, selection, open/close behavior, loading, and error states.
- Plugin actions should clearly describe side effects such as file writes, network calls, deployments, OAuth, or shell execution.
- Disabled or unavailable plugins can still be shown as summaries, but action availability should reflect runtime state.

## Plugin-Declared MCP Server Flow

Plugins may package MCP server declarations so a plugin can provide setup guidance, UI, and a curated MCP provider in one bundle.

```mermaid
flowchart TB
    subgraph Manifest[MCP section in plugin.json]
        spec[mcpServers[name]<br/>transport, command/url, env/header secret specs,<br/>OAuth, smokeTests, toolsets]
    end

    subgraph Validation[Manifest validation]
        name[Non-empty server name]
        transport[Supported transport<br/>stdio/http/streamable_http/sse/websocket]
        required[Required command or URL]
        smoke[At least one smoke test<br/>with name + tool]
        secrets[Secrets are user-scoped<br/>and do not include raw values]
    end

    subgraph RuntimeName[Runtime config]
        stableName[PluginMcpRuntimeServerName<br/>pluginID__declaredName]
        cfg[mcp.ServerConfig<br/>ProviderID = pluginID:declaredName]
    end

    subgraph MCP[MCP runtime]
        start[Start enabled provider]
        discover[Discover tools/resources]
        expose[Expose ready tools to model]
        call[Route tools/call to server]
    end

    spec --> name --> transport --> required --> smoke --> secrets
    secrets --> stableName --> cfg
    cfg --> start --> discover --> expose --> call
```

Important MCP gates:

- `ValidatePluginMcpServers` rejects invalid transports, missing commands/URLs, missing smoke tests, and unsafe secret specs.
- `EnabledMCPServerConfigs()` returns MCP configs only for runnable plugins.
- Runtime server names are stable and sanitized: `pluginID__declaredName`.
- Disabled plugin providers should not be started or exposed to the model.


## Bundled Plugin Binary And MCP Packaging

Recent bundled plugins use the same manifest contract but package Go-built command shims instead of invoking source-language scripts directly. The host still only reads `plugin.json`; installation/build steps are responsible for placing executables under each plugin's `bin/` directory.

```mermaid
flowchart TB
    manifest[plugin.json] --> localTool[tools[].command
./bin/*-tool]
    manifest --> mcpDecl[mcpServers[name]
stdio command ./bin/*-mcp]
    install[install.sh / release packaging] --> bin[plugin bin/ directory]
    bin --> localTool
    bin --> mcpDecl
    localTool --> executor[PluginTool executor
JSON stdin + env context]
    mcpDecl --> mcpRuntime[MCP runtime
content-length stdio framing]
    mcpRuntime --> smoke[manifest smoke tests
status/list/search/load/run]
```

Current bundled examples:

| Plugin | Local tool command | Plugin-declared MCP server | Notes |
|---|---|---|---|
| `gsd` | `./bin/gsd-tool` | `gsd-mcp` via `./bin/tastecode-gsd-mcp` | Workflow asset tools: status/list/search/load/run. |
| `voice` | `./bin/voice-tool` | `voice-mcp` via `./bin/tastecode-voice-mcp` | Voice asset tools: status/list/search/load/plan. |
| `AutoByTaste` | `./bin/AutoByTaste-tool` | Existing AutoByTaste MCP declarations remain manifest-driven | Includes Plugin MCP Builder analysis/generation/acceptance flows. |
| `officeskills` | Manifest tool surface plus MCP helpers | `office-skills` via `./bin/tastecode-office-skills-mcp` | Uses content-length stdio framing and direct setup/status helper guidance. |

Architectural implications:

- The plugin manager does not need to know whether a tool is implemented in Go, Python, Node, or another runtime; it launches the manifest command from the plugin root.
- Plugin-declared MCP servers should include explicit framing, smoke tests, and safe secret specs so provider startup and validation remain deterministic.
- Native MCP repositories discovered by the AutoByTaste Plugin MCP Builder are represented as MCP providers in generated plugin manifests. Generated local plugin tools are setup/status wrappers; model-callable domain tools come from MCP discovery after the provider starts.
- Store/server packages for bundled MCP servers expose stable server names, commands, and tool-name lists so status payloads, manifests, and smoke tests can stay aligned.

## End-To-End Capability Matrix

```mermaid
flowchart LR
    plugin[Plugin directory] --> manifest[plugin.json]
    manifest --> loaded[RegisteredPlugin]

    loaded --> A{Active + runnable?}
    A -->|No| summaryOnly[Visible as disabled/unavailable summary]
    A -->|Yes| B[Capabilities enabled]

    B --> tools[Local tools]
    B --> hooks[Hooks]
    B --> mcp[MCP servers]
    loaded --> ui[UI metadata]

    tools --> modelTools[Model-callable local tools]
    hooks --> lifecycle[Runtime hook execution]
    mcp --> mcpTools[Model-callable MCP tools after server ready]
    ui --> flutter[Flutter plugin/right-panel UX]

    summaryOnly --> flutter
```

## Mental Model

Think of a TasteCode plugin as a **package of capabilities**, not just a tool:

1. **Manifest** describes the plugin.
2. **PluginManager** discovers, validates, registers, enables, disables, and summarizes it.
3. **Runnable gate** controls whether side-effecting capabilities become available.
4. **Local tools** execute plugin commands with JSON stdin and TasteCode environment context.
5. **UI manifest** lets Flutter render plugin-specific right-panel support without each plugin owning global UI.
6. **MCP declarations** let plugins package provider setup while the MCP runtime still owns connection, discovery, and tool invocation.

In short: `plugin.json` is the contract, `RegisteredPlugin` is the loaded runtime object, `Runnable()` is the safety gate, and the host decides how plugin tools, UI, hooks, and MCP providers are exposed.
