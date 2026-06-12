---
name: tastecode-plugin-mcp-builder
description: Use when building, modifying, or reviewing TasteCode Go plugins, MCP server integrations, plugin-provided tastecode_ui right-panel tabs, or the Flutter plugin manager. Guides agents through runtime contracts, MCP configuration, plugin manifests, UI/UX behavior, verification, and review output.
---

# TasteCode Plugin MCP Builder

Use this skill before creating, modifying, or reviewing TasteCode extensions:

- bundled plugins under `go/plugins/*`;
- plugin tools, manifests, slash-command flows, or workflow assets;
- MCP server presets or MCP client/runtime behavior;
- `tastecode_ui` right-panel tabs declared by plugin `ui.rightSidebarTabs`;
- the Flutter plugin manager and plugin marketplace page.

This skill is advisory. It does not add runtime gates by itself. It tells the agent what to inspect, design, implement, verify, and report.

## First Checks

Inspect the current code before deciding architecture:

- Plugin manifests and drivers: `go/plugins/*/plugin.json`, `go/plugins/*/tools/*`.
- Plugin loader/runtime: `go/internal/plugin`, `go/internal/runtime/plugin_tools.go`, `go/internal/webui/server.go`.
- MCP config/runtime: `go/internal/config/types.go`, `go/internal/mcp`, `go/internal/runtime/mcp_tool_bridge.go`, `go/internal/runtime/tool_executor.go`.
- Slash command routing: `go/internal/commands/slash_commands.go`, `go/cmd/tastecode/main.go`.
- Flutter API models and UI: `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart`, `clients/flutter/tastecode_ui/lib/main.dart`, `clients/flutter/tastecode_ui/lib/src/components/review_panel.dart`, `clients/flutter/tastecode_ui/lib/src/components/sidebar.dart`.
- Tests near the touched code: Go `_test.go` files, Flutter `test/*`.

If any required context is missing, stop and report the missing file, setting, credential, or user decision. Do not infer security or UI behavior from naming alone.

## Choose The Extension Shape

Use MCP when the extension connects TasteCode to an external system with tools, resources, OAuth, or live remote state.

Use a TasteCode plugin when the extension is a workflow, prompt pack, slash-command surface, bundled local driver, persistent planning state, or right-panel user experience.

Use both when a TasteCode workflow needs a curated UX around an external system. In that case, keep the MCP server responsible for external actions and make the plugin responsible for intent, state, instructions, and UI affordances.

Avoid duplicating existing built-in tools. Prefer existing runtime APIs over shelling out unless the external project only exposes a CLI.

When the user asks for a future MCP plugin similar to `go/plugins/tiktok-mcp`, classify the work as a bundled plugin-owned Go MCP server by default. Do this unless the user explicitly asks for an external package wrapper, a remote HTTP MCP preset, or prompt-only workflow guidance. Inspect `go/plugins/tiktok-mcp` before designing or implementing that shape.

Before editing, classify the target explicitly:

| User asks for | Build shape | Required visible outcome |
| --- | --- | --- |
| "add a GitHub/Jira/Linear/Notion plugin" | Plugin + MCP unless only prompt guidance is requested | Plugin appears in `/api/plugins`, the plugin manager, right-panel tabs if declared, and the conversation tool list; MCP setup/status explains credentials and discovery. |
| "add MCP server for X" | MCP-only unless a workflow UI is requested | Settings/preset and `mcp` discovery work; no plugin tab is expected unless a plugin manifest is added. |
| "add a workflow/mode/skill" | Plugin-only or AutoByTaste skill | Tool/action works from conversation and optional right-panel tab; no external MCP auth implied. |

Do not treat a plugin manifest as complete until the runtime can load it, the assistant can call its tool by the documented name, and the UI surfaces declared by `ui.rightSidebarTabs` are visible when enabled.

## Plugin MCP Builder Workflow

When the user asks to build a Plugin MCP integration from a GitHub or repository URL, use the real builder workflow before claiming the integration is complete. Prefer the `AutoByTaste` tool actions:

- `plugin_mcp_analyze_repo` to clone and classify the repository.
- `plugin_mcp_generate_bundle` to explicitly generate a bounded TasteCode setup/status plugin bundle from a saved `analysis.json`.
- `plugin_mcp_acceptance` to verify a generated or existing plugin bundle.
- `plugin_mcp_build` to run clone, analysis, provider-report or bundle generation, acceptance, and reporting in one workflow.
- `plugin_mcp_build` with `bundle=true` only when a native MCP provider also needs optional TasteCode setup/status plugin UX.
- `plugin_mcp_status` to inspect recent runs and artifact locations.

The analyzer classifies repositories as:

- `native_mcp` when it finds clear MCP server evidence such as MCP SDK imports, FastMCP, JSON-RPC initialize handlers, `tools/list`, or documented MCP server commands.
- `wrapper_candidate` when it does not find native MCP but does find a clear API or CLI that can be wrapped safely.
- `unsupported` when there is not enough evidence to generate a Plugin MCP bundle.

For `native_mcp`, treat the source repository as the MCP tool provider by default. The builder should emit an MCP provider report and guide without a plugin bundle unless `bundle=true` is explicitly requested.

For `wrapper_candidate`, generate a TasteCode plugin bundle as a fallback artifact because there is no native MCP provider yet.

Do not treat generated files as finished. A provider report or generated bundle is complete only after a Layered Acceptance Report explains every applicable layer.

### Layered Acceptance Report

Every builder run must report `ready`, `blocked`, `degraded`, `failed`, or `skipped` for each layer. Native MCP provider-report runs use the provider report as the artifact; TasteCode plugin bundles are optional setup/status wrappers or wrapper-candidate fallbacks:

- static acceptance: manifest parses, relative commands exist, smoke tests are declared, setup/status actions return JSON, and secret values are not embedded.
- raw protocol acceptance: safe live MCP initialize, `tools/list`, and smoke calls pass when dependencies and secrets are available.
- TasteCode runtime acceptance: plugin discovery, `/api/plugins` MCP summary, runtime MCP discovery, and runtime smoke invocation pass when a live TasteCode app context is available.

If a layer cannot run because of a missing token, Docker, npm, Python, startup command, or live app context, report `blocked`, `degraded`, or `skipped` with exact recovery steps. Never print token values, OAuth codes, full auth headers, or generated secrets.

## Plugin Contract

For every plugin, define this contract before implementation and verify it before completion:

- Purpose: one narrow workflow family, not a grab bag.
- Inputs: explicit JSON schema, aliases only when they reduce user friction.
- Outputs: structured JSON with `ok`, useful fields, and actionable `error` text.
- Side effects: exact files, directories, network calls, subprocesses, generated artifacts, or deployment operations.
- Workspace behavior: use `TASTECODE_WORKSPACE` and `TASTECODE_CWD`; write project state under expected workspace paths such as `.planning/<plugin>` or `.tastecode/<plugin>`.
- Permissions: set the narrowest practical plugin permissions and `requiredPermission`; privileged behavior must be visible in action names, status, and output.
- Secrets: never print tokens, OAuth codes, private env values, full auth headers, or private local session contents.
- Long work: expose progress, reports, resumable state, or a plan instead of silently blocking.
- Failure handling: return structured errors; do not hide partial failures or crash with raw stack traces in normal paths.

### Runtime Registration Contract

A TasteCode plugin is not complete merely because `plugin.json` exists. Verify the full runtime registration chain:

1. **Discovery path**
   - Bundled plugins live under `go/plugins/<name>/plugin.json` and are found through `findBundledPluginsRoot` / `PluginManager.DiscoverConfigured`.
   - External plugins live under the configured install root or `plugins.externalDirectories` and are disabled by default unless explicitly enabled.
   - Project-local plugin directories must contain a direct `plugin.json` or `.claude-plugin/plugin.json` in a child directory of the scanned root.
2. **Plugin ID and enabled state**
   - Runtime IDs are `<manifest.name>@<kind>` such as `github@bundled` or `github@external`.
   - Settings keys may use the full ID or manifest name; verify both paths when debugging enable/disable failures.
   - `defaultEnabled: true` enables bundled plugins, but external plugins still require an explicit enable action.
3. **Tool advertisement**
   - Each enabled, healthy plugin tool must appear in `PluginManager.EnabledTools()` and then in `runtime.PluginToolsFromManifestsForWorkspace`.
   - Tool names must not collide with built-in runtime tool names from `mvpToolSpecsByName`; collisions are silently skipped from assistant advertisement.
   - If users naturally ask for a short alias such as `git`, either name the tool accordingly, add an explicit action/alias in the schema, or document that the callable tool is `github`. Do not let UI labels imply a non-existent runtime tool.
4. **Execution environment**
   - Drivers receive JSON on stdin and should return JSON on stdout.
   - Runtime injects `TASTECODE_PLUGIN_ID`, `TASTECODE_PLUGIN_NAME`, `TASTECODE_TOOL_NAME`, `TASTECODE_TOOL_INPUT`, `TASTECODE_PLUGIN_ROOT`, `TASTECODE_WORKSPACE`, and `TASTECODE_CWD` when available.
   - Relative `command` entries are resolved against the plugin root; scripts must exist and be executable where appropriate.
5. **Health states**
   - Init lifecycle failures keep the plugin registered but not runnable; surface `lastError` through `/api/plugins` and provide recovery.
   - Disabled, failed, shutting-down, and stopped plugins must not expose tools or active right-panel tabs.

Minimum runtime acceptance for every new plugin:

- `PluginManager.DiscoverConfigured()` loads it with no failures.
- `initializeRegisteredPlugins()` leaves it healthy or validated.
- `EnabledTools()` includes the intended tool when enabled.
- `PluginToolsFromManifestsForWorkspace()` advertises the same tool name and schema to the assistant.
- Executing the driver with `{}` and one representative action returns structured JSON.


Bundled plugin manifests should follow the existing pattern:

```json
{
  "name": "example",
  "version": "0.1.0",
  "description": "Short workflow description.",
  "defaultEnabled": true,
  "permissions": ["read", "write"],
  "ui": {
    "rightSidebarTabs": []
  },
  "tools": [
    {
      "name": "example",
      "description": "Tool contract.",
      "inputSchema": {
        "type": "object",
        "additionalProperties": false,
        "properties": {}
      },
      "command": "./tools/example.py",
      "requiredPermission": "workspace-write"
    }
  ]
}
```

## MCP Contract

Anchor MCP integration decisions in the official MCP specification. Start from `https://modelcontextprotocol.io/sitemap.xml`, then fetch the relevant markdown page with a `.md` suffix, for example `https://modelcontextprotocol.io/specification/draft/basic/transports/stdio.md`. Prefer the current draft pages for new work unless the target runtime explicitly pins an older MCP version.

Protocol baseline to preserve in every MCP design or review:

- MCP is JSON-RPC 2.0. Discovery and invocation must use protocol methods such as `tools/list`, `tools/call`, `resources/list`, `resources/read`, `prompts/list`, and `prompts/get`; do not invent plugin-tool facades for live MCP operations.
- Architecture has a host, clients, and servers. Servers provide focused capabilities, while the host/client boundary enforces user consent, security policy, protocol version metadata, and capability negotiation.
- Servers must advertise capabilities before clients rely on them. A server that exposes tools/resources/prompts must support the matching list/read/get/call methods and should emit list-changed notifications only when it actually supports dynamic changes.
- Stdio transport is subprocess-based newline-delimited JSON-RPC in the current draft. The server reads JSON-RPC requests/notifications from stdin and writes JSON-RPC responses/notifications to stdout; logging must go to stderr. In TasteCode manifests, set `stdio_framing` explicitly when known.
- Streamable HTTP sends each client JSON-RPC request/notification as an HTTP POST to the MCP endpoint. Responses may be plain JSON or SSE streams; clients must treat method/version/name metadata and HTTP headers consistently with the transport spec.
- Tool definitions require stable names, descriptions, and `inputSchema` JSON Schema. Tool calls should return structured content/results; dangerous, write, posting, or privileged tools require clear user-intent gates and redaction rules.
- Resource definitions expose URI-addressed context. If a provider supports resources, document both `resources/list` and `resources/read`, URI schemes, pagination/subscriptions if present, and safe handling for private file or remote content.
- Prompt definitions expose reusable prompt templates through `prompts/list` and `prompts/get`. If a provider supports prompts, document required arguments and avoid treating prompt retrieval as a side-effecting tool call.
- Security is part of the protocol contract: never log tokens, OAuth codes, full auth headers, generated secrets, private URLs, or sensitive resource contents beyond the task need.

For every MCP integration, define:

- Server name and aliases, if any.
- Transport: `stdio`, `http`, `sse`, or `ws`.
- Auth model: env token, `headers_helper`, OAuth through `mcp_auth`, CLI login, or unauthenticated.
- Tool/resource discovery path: call `mcp` with `{"server":"name","tool":"__list_tools"}` and use `list_mcp_resources`/`read_mcp_resource` when resources exist.
- Failure modes: missing binary, missing Docker, missing token, OAuth required, unreachable endpoint, degraded lifecycle, unsupported transport.
- User-visible recovery: exact env vars, login command, settings entry, or restart step.

Prefer settings-driven `mcpServers` entries over hardcoded server logic. Do not commit secrets to project settings. Use `headers_helper` for token injection when possible.

Example remote HTTP server:

```json
{
  "mcpServers": {
    "example-api": {
      "type": "http",
      "url": "https://example.com/mcp",
      "headers_helper": "printf '{\"Authorization\":\"Bearer %s\"}' \"$EXAMPLE_API_TOKEN\""
    }
  }
}
```

Example stdio server:

```json
{
  "mcpServers": {
    "example-local": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@example/mcp-server"],
      "env": {"EXAMPLE_MODE": "tastecode"}
    }
  }
}
```

When adding default MCP presets, update config defaults, docs, doctor/status behavior if applicable, and focused tests. MCP behavior must remain mockable; do not require live credentials in unit tests.

### Bundled Plugin-Owned Go MCP Server Pattern

Use the `go/plugins/tiktok-mcp` implementation as the canonical reference shape when TasteCode should ship and own a local MCP server binary instead of wrapping an external `npx`, Docker, or remote HTTP provider. This is appropriate when the integration needs a curated, versioned tool surface, local token storage, OAuth helpers, mockable API clients, or Go tests in the TasteCode repo.

For this shape, inspect the TikTok implementation before writing a design or implementation plan. Treat the pattern as a required contract, not optional advice: the manifest, Go server, README, companion guide skill, focused tests, and bundled binary must describe the same server names, env vars, tools, scopes/toolsets, smoke tests, auth behavior, side effects, and safety rules.

When working in workflow mode, create or update the companion MCP guide skill/reference for the bundled server as part of the same implementation. The guide is the model-facing operational reference that tells agents how to use the finished MCP provider through the generic `mcp` tool. Treat `go/plugins/tiktok-mcp/assets/skills/tiktok-mcp/SKILL.md` as the canonical example: it documents the exact runtime server name, first auth/status check, granted/required scopes, safe tool-call examples, output redaction rules, and troubleshooting sequence derived from the real Go implementation.

For a new bundled MCP plugin, add an analogous guide under:

```text
go/plugins/<name>-mcp/assets/skills/<name>-mcp/SKILL.md
```

The guide must reference the implementation, not an imagined API surface:

- use the manifest-derived runtime server name such as `tastecode-plugin-<name>-mcp-<server>` when known;
- tell agents to discover with the generic `mcp` tool and `__list_tools` before guessing server or tool names;
- list only tools actually registered in `server.go` and present in the manifest toolsets;
- make the first check a safe status/introspection tool, for example `<name>_token_status`;
- document auth, scopes, permissions, side effects, and recovery using `config.go`, token storage code, README defaults, and manifest env descriptors;
- include copy-pasteable `mcp` JSON calls for safe read/status tools;
- clearly gate write, posting, research, destructive, or privileged tools behind the required scopes, permissions, and explicit user confirmation where appropriate;
- include output guidance that redacts tokens, OAuth codes, auth URLs with live codes, private IDs when not needed, full auth headers, signed media URLs, and generated secrets;
- include troubleshooting steps for missing/disabled plugin state, missing credentials, missing bundled binary, unresolved relative commands, MCP discovery failures, stdio framing mismatches, OAuth callback/state/PKCE failures, missing scopes, stale tokens, raw protocol failures, and TasteCode runtime discovery failures.

Do not mark the workflow complete until the manifest, Go server implementation, README, companion guide, tests, and bundled binary when applicable agree on server names, env vars, registered tools, scopes/toolsets, smoke tests, auth behavior, side effects, redaction rules, and safe-use gates.

Required repository shape:

```text
go/plugins/<name>-mcp/
  plugin.json          # manifestVersion 2, plugin-owned mcpServers declaration
  main.go              # creates runtime from env and serves stdio MCP
  server.go            # registers MCP tools/toolsets and handlers; source of truth for tool names
  config.go            # reads env, defaults, URLs, timeouts, token dir
  client.go            # external API client; injectable HTTP client for tests when an API is used
  token_store.go       # local credential/token persistence with safe permissions when OAuth/tokens are used
  response.go          # structured ok/error MCP response helpers
  server_test.go       # mock server/client tests; no live credentials
  README.md            # build, env, optional live verification
  assets/skills/<name>-mcp/SKILL.md  # model-facing guide derived from the implementation
  bin/<name>-mcp       # built binary when bundling a runnable local server
```

The manifest should declare MCP servers directly, not a plugin tool that pretends to be the MCP surface. A TikTok-style manifest uses:

- `manifestVersion: 2` and a stable plugin name such as `tiktok-mcp`;
- `defaultEnabled: false` for credentialed/social posting providers unless product requirements explicitly say otherwise;
- `permissions` that match the real behavior, commonly `read`, `write`, and `execute` for a local stdio binary that can post or mutate remote state;
- `mcpServers.<serverName>` with `transport`/`type: stdio`, relative `command: ./bin/<name>-mcp`, `args: []`, and explicit `stdio_framing` when known;
- env descriptors with `required`, `secret`, optional `scope`, safe non-secret defaults, and human prompts; secret values must be references or user-scoped fields, never literal tokens;
- `smokeTests` that call a safe status/introspection tool such as token status;
- `defaultToolsets` and `toolsets` that group tools by capability, for example `oauth`, `login`, `display`, `posting`, and `research`.

Minimal manifest pattern:

```json
{
  "manifestVersion": 2,
  "name": "example-mcp",
  "displayName": "Example MCP",
  "version": "0.1.0",
  "description": "Plugin-owned Go stdio MCP server for Example workflows.",
  "permissions": ["read", "write", "execute"],
  "defaultEnabled": false,
  "mcpServers": {
    "example": {
      "transport": "stdio",
      "command": "./bin/example-mcp",
      "args": [],
      "stdio_framing": "line",
      "env": {
        "EXAMPLE_CLIENT_ID": {
          "secret": false,
          "required": true,
          "value": "${EXAMPLE_CLIENT_ID}",
          "prompt": "Example developer client ID."
        },
        "EXAMPLE_CLIENT_SECRET": {
          "secret": true,
          "required": true,
          "scope": "user",
          "prompt": "Example developer client secret."
        }
      },
      "smokeTests": [
        {
          "name": "token-status",
          "tool": "example_token_status",
          "input": {},
          "expect": {"success": true, "nonEmpty": true}
        }
      ],
      "defaultToolsets": ["oauth", "read"],
      "toolsets": [
        {"name": "oauth", "description": "OAuth setup and token status.", "default": true},
        {"name": "read", "description": "Read-only Example API tools.", "default": true}
      ]
    }
  }
}
```

Go server implementation requirements:

- Use `github.com/mark3labs/mcp-go` for local Go MCP servers unless there is a stronger existing repo pattern.
- `main.go` should only construct runtime from environment and call `mcpserver.ServeStdio(runtime.NewServer())`; print config/start errors to stderr and exit non-zero.
- `NewRuntimeFromEnv(version)` should parse configuration, create an `http.Client` with a real timeout, and inject it into API clients so tests can use `httptest.Server`.
- `NewServer()` should register every tool explicitly with descriptions, required fields, enum constraints, min/max constraints, and handler functions.
- Keep OAuth/token flows safe: generate state/PKCE, persist verifier/token files outside the repo by default, use owner-only permissions, and return token status metadata rather than token values.
- Return structured results for both success and error paths. Errors should include stable codes such as `MISSING_CLIENT_KEY`, `INVALID_ARGUMENT`, or upstream API codes, without raw secrets.
- Split tool families into registration methods (`registerOAuthTools`, `registerReadTools`, etc.) so the manifest toolsets and source organization match.
- Preserve compatibility fields only when needed, and document ignored compatibility fields in descriptions.

Build and runtime acceptance for this pattern:

- Build from the Go module with `cd go && go build -o plugins/<name>-mcp/bin/<name>-mcp ./plugins/<name>-mcp`.
- Run unit tests for the plugin package with mocked HTTP and temporary token directories; default tests must not require live credentials or network.
- Verify the manifest loads and the relative MCP command resolves from the plugin root.
- Raw protocol smoke test the built binary with `initialize`, `notifications/initialized`, and `tools/list` using the configured stdio framing.
- Through TasteCode, verify `/api/plugins` shows the bundled plugin, enabled state, MCP server summary, env requirements, smoke tests, and any failure text.
- Use `mcp` discovery with `server=<serverName>` and `tool=__list_tools` before calling live tools.
- Optional live checks must be gated by env credentials and must never run in default CI/unit tests.

Do not add a right-panel tab solely to expose the MCP tools. Add plugin UI only when there is a real TasteCode setup/status workflow beyond normal MCP discovery. If UI is added, it should report credential/setup state and instruct MCP tool discovery; live external operations should remain MCP calls.

### MCP Debugging Lessons To Preserve

Remember fixes that required live debugging and encode them into the integration contract so the same mistakes do not recur:

1. **Verify stdio framing before blaming credentials or startup.**
   - MCP stdio servers are not all `Content-Length` framed. Some npm/FastMCP-style servers, including `firecrawl-mcp`, speak newline-delimited JSON-RPC over stdio.
   - Inspect the installed package or transport implementation when a server starts but never answers `initialize`.
   - Support or configure explicit framing (`content-length`, `line`, or `jsonl`) instead of hardcoding one protocol for every stdio server.
   - Add a regression test with a fake server that uses the discovered framing.
2. **Smoke test the raw protocol outside TasteCode.**
   - Send a direct `initialize`, `notifications/initialized`, then `tools/list` request to the exact configured command before changing runtime code.
   - Capture stdout, stderr, exit code, and startup time separately. Silent stdout with no stderr often indicates framing mismatch, not missing tools.
   - On macOS, do not rely on GNU `timeout`; use a small Python harness or background process with explicit deadlines.
3. **Carry timeout values into user-visible errors.**
   - If a manager wraps process errors, preserve the effective timeout in the annotated error. Avoid messages such as `timed out after 0 ms`.
   - Normalize zero timeout settings to documented defaults before creating contexts.
   - Test both configured timeout and default-timeout paths.
4. **Do not confuse endpoint reachability with a specific health path.**
   - A local API may be live even when `/serverHealthCheck` or another guessed path returns 404.
   - Verification should distinguish: port reachable, HTTP endpoint returns any response, documented health endpoint healthy, and MCP tool discovery successful.
   - Report `accepted_for_self_host_setup` separately from `ready_for_live_self_host_mcp` so setup can pass before the local service is fully running.
5. **Make self-host helpers conservative and reproducible.**
   - Prefer upstream prebuilt images when source builds are too heavy for common Docker Desktop VMs.
   - For low-resource local smoke tests, reduce worker counts/concurrency and increase startup timeouts rather than repeatedly restarting the same failing stack.
   - Keep helper overrides visible in generated files and environment-variable overrideable.
6. **Validate the full path, not only the external package.**
   - External command raw protocol success is necessary but not sufficient. Also verify settings parsing, config propagation, process spawn, initialize, tool discovery, and `mcp`/resource commands through TasteCode.
   - Add focused tests near every repaired layer so the remembered failure becomes executable knowledge.

### Firecrawl MCP Experience Snapshot

The Firecrawl integration exposed a concrete failure pattern:

- Symptom: local API was reachable and `npx -y firecrawl-mcp` started, but TasteCode MCP discovery timed out during `initialize`.
- Wrong assumption to avoid: all stdio MCP servers use `Content-Length` framing.
- Actual cause: `firecrawl-mcp` expected newline-delimited JSON-RPC.
- Durable fix: add/configure stdio framing support, default Firecrawl to line framing, test newline-framed fake servers, and run a raw `initialize` + `tools/list` smoke test.
- Secondary fix: propagate effective timeout values so diagnostics show real defaults instead of `0 ms`.
- Self-host lesson: treat any HTTP response from the configured local API URL as basic reachability unless upstream documents a health endpoint; tool discovery is the real MCP readiness check.

### GitHub Repo Self-Host MCP Workflow

When the user provides a GitHub repository and asks for a plugin MCP server, prefer a self-hostable bundle when the repo contains an MCP server, local API, Docker Compose stack, or runnable package.

Required workflow:

1. Inspect the repository source of truth first: `README`, self-host docs, package manifests, Docker Compose files, and any MCP/server entrypoints. Use the repo's current commands; do not invent start commands from the project name.
2. Generate or update a plugin bundle with `plugin.json` `mcpServers` declarations. Include `transport`, command/URL, args, safe non-secret env defaults such as localhost URLs, secret refs for tokens only, and at least one smoke test.
3. For self-hosted local APIs, provide a workspace-local helper under `.tastecode/<plugin>-local.sh` or an equivalent plugin setup action. The helper may clone/build/start the external repo when the user explicitly runs it, and it must keep the checkout outside the TasteCode source tree by default.
4. Wire localhost configuration into settings or the plugin-owned MCP declaration. Prefer `http://localhost:<port>` defaults only when the upstream docs identify the port. Keep secrets as env names or user-scoped plugin MCP secrets.
5. Add a status/setup/verify action that reports: helper path, repository URL, service directory, local API URL, dependency checks (`git`, `docker`, `node`/`npx` as relevant), MCP settings acceptance, endpoint reachability, and exact recovery steps. Do not print generated API keys.
6. If auto-start is requested, make it opt-in through a visible setting or script flag. Auto-start may start a local helper on TasteCode launch, but the helper must stay inspectable and overrideable by environment variables.

Acceptance for self-hosted MCP setup:

- Plugin discovery succeeds and `/api/plugins` shows the plugin enabled with MCP summary.
- The setup action writes the helper/settings without secrets in stdout, logs, manifests, or API responses.
- The verify action can distinguish `accepted_for_self_host_setup` from `ready_for_live_self_host_mcp`; accepted means the plugin/helper/settings are wired, live means the localhost service is reachable.
- The MCP config discovers tools with `mcp` server `<name>` tool `__list_tools` before any live operation.
- Focused tests cover manifest MCP declarations, local helper/settings generation, secret redaction, and localhost verification shape without requiring the third-party service to be running.

### MCP + Plugin Completion Checklist

When a plugin wraps an MCP server, implement both halves and make the boundary obvious:

- The plugin tool should expose `status` and `mcp_setup` or equivalent actions that return:
  - server name;
  - transport;
  - exact settings snippet;
  - auth method and env variable names without secret values;
  - dependency checks such as Docker, `npx`, CLI login, OAuth status, or endpoint reachability;
  - tool discovery instruction: `mcp` with `server=<name>` and `tool=__list_tools`;
  - resource discovery instruction when resources are expected;
  - recovery steps for missing credentials, unsupported transport, disabled server, and process startup failure.
- The MCP server config should be settings-driven when possible. Hardcoded defaults are acceptable only for safe bundled presets and must still be overrideable by user/project settings.
- The plugin must not pretend MCP tools are plugin tools. It may generate prompts that instruct the assistant to call `mcp`, but live external actions should remain in MCP unless a local driver is intentionally implemented.
- Unit tests must not require live credentials or network. Test generated settings, status output with mocked env/path, and prompt/tool-discovery instructions.


## Right-Panel UI/UX Contract

Use plugin right-panel tabs for compact workflow controls and status, not landing pages. The right panel supports the chat; it should not replace the conversation.

For each `ui.rightSidebarTabs` entry, define:

- `id`: stable, lowercase, unique within the plugin.
- `title`: short label that fits a tab.
- `icon`: existing supported icon name when possible; add Flutter mapping only when needed.
- `description`: concrete purpose, not marketing copy.
- `renderer`: usually `workflowPanel` unless a dedicated renderer is intentionally implemented.
- `tool`: plugin tool name.
- `inputLabel` and `inputHint`: short, action-specific, no feature tutorial text.
- `defaultOpen`: true only when the workflow should appear by default.
- `actions`: small set of clear commands; one primary action at most.

Action labels must reveal meaningful work before it starts. Avoid vague labels for privileged operations. For example, prefer `Deploy Preview`, `Fetch Issues`, or `Generate Plan` over `Run`.

Right-panel states to design:

- Available: plugin enabled and tab metadata valid.
- Closed: tab can be restored without losing plugin state.
- Selected: tab content is visible and focused.
- Empty: no session/data yet.
- Loading: long action in progress with visible status.
- Success: latest result or artifact is visible.
- Error: actionable message with recovery.
- Disabled/unavailable: plugin disabled, missing credential, missing local dependency, or load failure.

Follow existing UI conventions:

- Keep density compact; no hero pages, decorative cards, or full-page marketing sections in the right panel.
- Use restrained panels, concise headers, small status chips, clear action hierarchy, and readable spacing.
- Do not nest cards inside cards.
- Do not put instructional prose in the UI when labels, controls, and state can communicate the workflow.
- Keep long text from overflowing buttons, tabs, chips, and right-panel rows.
- Preserve tab lifecycle helpers: `pluginRightSidebarTabs`, `pluginRightSidebarTabKey`, open/selected/close/restore behavior.
- Respect dedicated built-in tabs such as AutoByTaste, GSD, Todos, Review, Settings, Browser, and Markdown.

If the manifest needs a new icon string, update `pluginSidebarIcon` and add a focused Flutter test for the mapping.

Minimum UI acceptance for every plugin tab:

- `/api/plugins` includes the plugin summary with `enabled: true`, `state` not failed, and `ui.rightSidebarTabs` populated.
- `PluginSummaryItem.fromJson` preserves the tab fields, action list, enabled state, and failure text.
- `pluginRightSidebarTabs` filters out disabled plugins and creates stable keys using `pluginRightSidebarTabKey`.
- Opening the plugin from the sidebar selects the plugin tab and does not open the plugin marketplace instead.
- The generic `workflowPanel` can execute each declared action by sending the manifest `tool` plus action payload; if not, implement and test a dedicated renderer.
- Missing credentials or MCP setup should show an unavailable/error/status result inside the tab, not make the tab disappear.

If a user reports "configuration is not in the tab," inspect in order: manifest `ui.rightSidebarTabs`, `/api/plugins` payload, Flutter model parsing, `pluginRightSidebarTabs` filtering, open/selected tab state, and workflow-panel action execution.


## Plugin Manager Contract

The plugin manager is the place to discover, enable, disable, and inspect plugins. Do not move workflow execution into the plugin manager unless the existing marketplace pattern already supports it.

When changing plugin-manager behavior, verify:

- `/api/plugins` returns plugin metadata, failures, enabled state, UI metadata, and tool counts.
- `POST /api/plugins/{id}/enabled` persists state through settings without losing unrelated settings.
- The Flutter plugin page can refresh, filter, open details, toggle enabled state, and return to chat.
- Disabled plugins do not expose active right-panel tabs.
- Load failures are visible and actionable.
- Enabling a plugin does not imply external auth has succeeded.

Keep plugin-manager copy factual and short. It should explain origin, kind, permissions, available tabs/actions, failure state, and privacy implications without becoming a product page.

## Build Workflow

Use this order when implementing:

1. Define whether the work is plugin-only, MCP-only, or plugin plus MCP.
2. Write the runtime contract: purpose, inputs, outputs, side effects, auth, permissions, files, and failure modes.
3. For MCP, add or update settings/presets and mockable lifecycle/tool tests.
4. For plugins, add or update `plugin.json`, driver code, assets, slash command routing if needed, and plugin runtime tests.
5. Prove runtime registration: discovery, enabled state, lifecycle, tool advertisement, representative driver execution, and no built-in tool-name conflict.
6. For right-panel UI, update manifest metadata first; verify `/api/plugins` and Flutter model parsing before changing generic UI; change Flutter only when generic rendering cannot satisfy the workflow.
7. For plugin manager changes, update Web API tests and Flutter model/widget tests together.
8. Update docs only when behavior, setup, or user commands change.
9. Run focused tests before broad tests.

Use existing patterns before creating new abstractions. Keep changes scoped to the extension surface requested by the user.

### GitHub Plugin Acceptance Example

For a GitHub plugin, do not stop at a prompt or MCP snippet. The completed implementation should satisfy all of these without live GitHub credentials:

- `go/plugins/github/plugin.json` exists, uses a stable manifest name (`github`), declares a non-conflicting callable tool (usually `github`), and includes right-panel tab metadata for status/setup/workflows.
- `go/plugins/github/tools/github.py` or equivalent supports at least `guide`, `status`, `mcp_config`, `mcp_setup`, and representative safe workflow actions such as `issue_plan`, `pr_review`, and `release_notes`.
- `status` detects Docker/CLI availability and token presence without printing token values.
- `mcp_setup` returns a complete `mcpServers.github` config and tells the assistant to discover live tools through `mcp` server `github` tool `__list_tools`.
- The plugin manager lists `github@bundled` enabled by default unless user settings disable it.
- The right panel shows a GitHub tab when the plugin is enabled and its actions invoke the `github` plugin tool, not an unregistered `git` tool.
- Conversation/runtime tool advertisement includes `github`; if the UI or docs mention `git`, implement that alias explicitly or rename the label.
- Tests cover manifest load, driver actions, MCP config generation, runtime advertisement, and Flutter parsing/filtering of the tab metadata.


## Verification

Pick the smallest useful set:

- Plugin manifest/load: `cd go && go test ./internal/plugin ./internal/webui`.
- Runtime tool advertisement: `cd go && go test ./internal/runtime -run PluginToolsFromManifests`.
- MCP config/runtime: `cd go && go test ./internal/config ./internal/mcp ./internal/runtime`.
- Slash commands: `cd go && go test ./internal/commands ./cmd/tastecode`.
- Flutter plugin/right-panel models: `cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart test/right_panel_tabs_test.dart`.
- Flutter UI changes: add or run the focused widget test that covers the visible behavior.
- Python plugin driver: run the driver with `{}`, `status`, setup/config, one success action, and one unknown action payload.
- API/UI smoke: confirm `/api/plugins` contains the plugin summary, enabled state, failure state, UI tabs, and tool count expected by the feature.

Do not use live third-party services in default tests. Gate live checks behind credentials and document them as optional.

## Output For Creation

When creating or modifying an extension, report:

```markdown
## TasteCode Extension Plan

**Mode:** Creation
**Shape:** Plugin | MCP | Plugin + MCP
**Name:** <name>

### Runtime Contract
- Purpose:
- Inputs:
- Outputs:
- Side effects:
- Auth and secrets:
- Permissions:
- Artifact locations:
- Failure modes:

### MCP Design
- Applies: Yes | No
- Server name:
- Transport:
- Auth:
- Tools/resources:
- Settings/docs/tests:

### Plugin Design
- Applies: Yes | No
- Manifest:
- Driver:
- Slash commands:
- State/artifacts:

### tastecode_ui UX
- Right-panel tab: Yes | No
- Plugin manager changes: Yes | No
- Title/icon/actions:
- States:
- Error and disabled behavior:

### Verification
- Tests to run:
- Optional live checks:
- Known risks:
```

Replace every placeholder with concrete information.

## Output For Review

When reviewing an extension, report:

```markdown
## TasteCode Extension Review

**Mode:** Review
**Shape:** Plugin | MCP | Plugin + MCP
**Name:** <name>

### Files Reviewed
- `<path>`

### Runtime Contract
**Rating:** Pass | Needs work | Blocking
- Finding:
- Risk:
- Required action:

### MCP Contract
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Plugin Contract
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### tastecode_ui UX
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Plugin Manager
**Rating:** Pass | Needs work | Blocking | Not applicable
- Finding:
- Risk:
- Required action:

### Recommendation
Proceed | Proceed with follow-up | Do not proceed until blocking issues are fixed
```

If a section has no findings, write `No issues found.` Do not leave template placeholders in the final response.

## Severity Rules

- `Pass`: the inspected surface satisfies the contract.
- `Needs work`: non-blocking gap that should be fixed or tracked.
- `Blocking`: secret exposure, hidden privileged behavior, destructive ambiguity, permission bypass, broken auth recovery, runtime crash, unmockable live dependency in tests, or UI that hides risky behavior.
- `Not applicable`: the surface does not exist for this extension.

Blocking issues stop the work until fixed or explicitly accepted by the user.
