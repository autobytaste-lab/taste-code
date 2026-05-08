# Codebase Architecture

Live refreshed: 2026-05-07
Workspace: `/Users/dev/autobytaste/taste-code`
Verification snapshot: Go runtime suite passes with `go test ./...` from `/Users/dev/autobytaste/taste-code/go`. Flutter UI has active local edits and should be verified separately with `flutter test` before release.

## Architectural Shape

TasteCode is layered around a shared Go conversation runtime with multiple user surfaces. CLI commands, the Bubble Tea TUI, the local Web UI/API, and the Flutter client converge on the same runtime and session/tool/provider contracts rather than separate agent engines.

```text
cmd/tastecode
  ├─ internal/cli: argv parsing/help
  ├─ internal/commands: slash commands
  ├─ internal/tui: Bubble Tea REPL
  ├─ internal/webui: local HTTP/WebSocket runtime API ──> Flutter client
  └─ prompt/repl/web setup
        │
        v
internal/runtime.ConversationRuntime
  ├─ internal/api: provider clients/auth/SSE/wire formats
  ├─ internal/session: persistence/export/resume/compaction backups
  ├─ internal/tools: built-in bash/file/search/web/lsp/skill/task/sandbox tools
  ├─ internal/mcp: external MCP tools/resources/auth
  ├─ internal/plugin + go/plugins: bundled/external plugin tools
  ├─ internal/knowledgegraph: graph search/query/impact/context tools
  ├─ internal/runtime/modelrouting: agent model routing
  └─ policy/telemetry/tracing/remote/registry/hooks
```

## Main Runtime Flow

1. `go/cmd/tastecode/main.go::main` initializes logging, parses `os.Args` through `cli.ParseArgs`, and dispatches to command handlers.
2. REPL/web/prompt setup loads configuration, provider settings, sessions, permissions, MCP managers, plugin managers, LSP, telemetry, prompt context, and UI/web bridges.
3. `go/internal/api/client.go::NewClient` validates runtime config, resolves default/named provider, base URL, auth settings, OpenAI/Codex backend mode, model, HTTP timeout, and model capabilities.
4. `go/internal/runtime/conversation.go::ConversationRuntime` is the core engine. Its options configure permissions, tool executor, allowed tools, plugin tools, prompt context, hooks, parallelism, tracing, and logger.
5. `ConversationRuntime.RunTurn` orchestrates user message append, prompt/tool definition generation, streaming provider calls, tool-call iteration, usage tracking, retries, compaction, callbacks, and session mutation.
6. `go/internal/runtime/tool_executor.go::Execute` canonicalizes tool names and dispatches to built-in handlers, MCP, plugin/builtin tool bridge, browser/macOS/video helpers, agents, automation/autonomous teams, tasks, teams, cron, remote triggers, worker controls, and knowledge graph tools.
7. Frontends render or expose the same events: TUI displays Bubble Tea stream/tool/session state; Web UI exposes HTTP/WS routes; Flutter parses those API JSON models.

## Current Runtime Error And Tool Flow

- Bash and PowerShell tool calls now treat non-zero exits as failed tool results rather than normal completions.
- Failed tool results preserve stdout, stderr, return-code interpretation, and an explicit instruction for the assistant to diagnose and retry a corrected tool call where possible.
- The runtime pushes those failed results back into the next provider request with `is_error=true`, so model providers receive enough context to self-correct instead of leaving the UI at a terminal timeout/error state.
- Session repair normalizes legacy tool-result-only messages to the `tool` role and drops invalid unpaired tool calls/results before provider replay.

## Graph-Ranked Hubs And Risky Coupling

Knowledge graph ranked these high-degree nodes/packages:

- Package `runtime` — highest-degree integration point, 1,519 total degree.
- Package `api` — provider boundary, 702 total degree.
- `go/cmd/tastecode/main.go::runReplFrontend` — large frontend setup/orchestration hub.
- Packages `tools`, `mcp`, `tui`, `commands`, `cli`, `session`, `knowledgegraph`, `config`, and `types`.
- `go/internal/commands/slash_commands.go::renderGSDPluginOutput` and `renderVideoPluginOutput` — plugin output rendering hubs.
- `go/internal/tui/bubble_repl.go::bubbleREPLModel.Update` — central TUI update loop.
- `go/internal/webui/server.go` — large Web UI/API surface and Flutter boundary.

## Provider Routing And Auth

- Provider selection is normalized in `go/internal/api/client.go` and provider routing files. Supported provider families include Anthropic, OpenAI-compatible, xAI, DashScope, and Codex/OpenAI Responses-style backend.
- Authentication sources include API key env vars, provider-specific base URL env vars, OAuth bearer token support, and named provider config.
- Use mock-provider tests for deterministic verification because live provider behavior is external and streaming-sensitive.

## Tool And Plugin Architecture

- Tool execution is centralized in runtime executor and registry. Built-in tools include file ops, bash, search, web fetch/search, LSP, skills, notebooks, macOS, browser, video, model registry, knowledge graph, tasks/teams/cron, MCP, and worker lifecycle controls.
- `go/internal/plugin/manager.go` discovers configured plugin roots, manages lifecycle hooks (`session_start`, `message_before`, `tool_call`, `tool_result`, etc.), and exposes enabled plugin tools.
- `go/internal/runtime/plugin_tools.go` adapts plugin tools into runtime tool definitions/execution.
- GSD and video are bundled Python-driven plugins with markdown assets and slash-command renderers in `go/internal/commands/slash_commands.go`.
- `automation` and `autonomous` are separate runtime tool paths: automation discovers/continues roadmap phases, then launches autonomous teams; autonomous directly starts or inspects a team for a supplied objective.

## Sandbox And Permission Architecture

- Permission mode decides whether a tool can run; sandbox status decides how shell commands are isolated after permission is granted.
- Bash execution uses `go/internal/tools/sandbox.go` to resolve namespace support, network isolation, filesystem mode, allowed mounts, container markers, and fallback reasons.
- `tastecode sandbox` now reports that same resolved status instead of hard-coded disabled output.
- Sandbox config accepts both snake_case and camelCase keys, matching config files and UI conventions:
  - `namespace_restrictions` / `namespaceRestrictions`
  - `network_isolation` / `networkIsolation`
  - `filesystem_mode` / `filesystemMode`
  - `allowed_mounts` / `allowedMounts`

## Web UI / Flutter Architecture

- `go/internal/webui/server.go::Serve` builds the local runtime API server, defaults to `127.0.0.1:8765`, and registers API routes with CORS.
- The server manages pending ask prompts, terminal sessions/PTY state, plugin/settings/todos/session/file/diff/log/chat endpoints, and `/api/turn` for runtime interaction.
- Flutter is a thin API client: current tests focus on parsing/formatting runtime models, tool details, logs, todos, attachments, queued input, project chat history, and terminal helpers.
- Project sidebar history is scoped to the active workspace. Archived chat IDs are filtered locally so stale Web UI panel refreshes do not reinsert archived conversations.
- Add Project now activates a fresh local chat for the new workspace and resets workspace panels/history state before refocusing the composer.
- Chat input supports temporary file/image attachments. Files are copied into app-owned temp upload directories; assistant prompts expose only temporary paths and instruct the assistant not to infer or access original source paths. Temporary uploads are removed after processing, when detached, or on client disposal.

## GSD Mapping Architecture

- `/gsd map` is backed by `go/plugins/gsd/tools/gsd.py`. It scans files, infers use cases, writes `.planning/codebase/*.md`, and persists `.tastecode/gsd/codebase-map.json`.
- Live mapping went beyond deterministic scan: graph was refreshed, architecture and related-context queries were run, real files/manifests/tests were read, and a focused mapper team was launched (`team_69fa1ef2_1`) for stack/integrations, architecture/structure, and testing/risks.

## Boundary Risks

- Large integration files (`go/cmd/tastecode/main.go`, `go/internal/runtime/conversation.go`, `go/internal/runtime/tool_executor.go`, `go/internal/webui/server.go`, `clients/flutter/tastecode_ui/lib/main.dart`, `go/plugins/gsd/tools/gsd.py`) should receive focused tests for any change.
- The graph does not index Dart/Rust/Swift deeply, so architecture mapping for Flutter/Rust/native code relies on file reads/manifests rather than graph relationships.
- The Go codebase currently has duplicate sandbox status types in `internal/runtime/sandbox.go` and `internal/tools/sandbox.go`; bash execution and CLI status use `internal/tools`. Avoid extending both unless consolidating the boundary deliberately.
- Flutter has pending uncommitted local edits under `clients/flutter/tastecode_ui`; treat those as user work and avoid broad rewrites.
