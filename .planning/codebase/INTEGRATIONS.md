# Codebase Integrations

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph preflight: updated 2026-05-05T16:45Z.

## Model Providers And Auth

Evidence: `README.md`, `go/internal/api/client.go`, `go/internal/api/anthropic.go`, `go/internal/api/openai_compat.go`, `go/internal/config/types.go`.

- Anthropic direct API via API key/OAuth bearer token/base URL settings.
- OpenAI-compatible APIs including chat completions and Responses/Codex-style paths.
- xAI/Grok and DashScope are represented as provider enum values and provider-specific base URL env hooks.
- `go/internal/api/client.go::NewClient` resolves configured provider, named provider endpoint, base URL, auth settings, OpenAI API mode, model, HTTP timeout, and capability overrides.
- `go/internal/config/types.go::DefaultSettingsJSON` exposes default provider/model/baseURL/provider map/model routing/HTTP client config.

## MCP

- `go/internal/mcp` implements MCP client/server/transports/lifecycle/tool bridge.
- Default settings template includes a GitHub MCP server via Docker: `docker run -i --rm -e GITHUB_PERSONAL_ACCESS_TOKEN -e GITHUB_TOOLSETS ghcr.io/github/github-mcp-server stdio`.
- `tool_executor.go` dispatches `list_mcp_resources`, `read_mcp_resource`, `mcp_auth`, and `mcp` to the MCP manager when present, otherwise to builtin/deferred tool handling.
- MCP availability depends on Docker, server binaries/images, and credentials; keep it optional in core verification.

## Plugins And Bundled Workflows

- `go/internal/plugin/manager.go` discovers install, bundled, and external plugin roots and exposes summaries, enabled tools, aggregated hooks, and lifecycle firing.
- Bundled **GSD** plugin: `go/plugins/gsd/tools/gsd.py` manages planning state under `.planning` and `.tastecode/gsd`; assets define GSD commands/workflows/agents/references.
- Bundled **video** plugin: `go/plugins/video/tools/video.py` handles short-form planning, storyboards/render plans, demo generation, and local video reframe workflows.
- Slash-command bridge: `go/internal/commands/slash_commands.go` registers `/gsd` and `/video` and renders plugin-specific outputs.

## Local Tool And OS Integrations

- Runtime tool executor supports file read/write/edit, glob/grep, bash/powershell, web fetch/search, LSP, notebooks, sleep, config, structured output, REPL, model registry, knowledge graph, agent/autonomous/automation/video/task/team/cron/remote/worker tools, MCP, browser, and macOS tools.
- Browser tools include start/navigate/snapshot/screenshot/click/type/press/close through `go/internal/tools/browser` manager.
- macOS tools include system profiler, Spotlight search, app list/open, and screen recording.
- Video workflows may depend on local FFmpeg/TTS/desktop capture capabilities.

## Web UI / Flutter Integration

- `tastecode web` starts Go `webui.Serve`, defaulting to `127.0.0.1:8765`.
- Web routes include `/api/session`, `/api/settings`, `/api/files`, `/api/todos`, `/api/plugins`, `/api/plugins/`, `/api/chat-history`, `/api/sessions`, `/api/diff`, `/api/logs`, `/api/turn`, `/api/ask/`, `/api/terminals`, and terminal subroutes.
- Flutter app uses `http` to call the runtime API, `desktop_drop` and `file_selector` for local attachments/files, and `xterm` for embedded terminal display.
- Runtime API base is passed to Flutter with `--dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765` per README.

## State And Storage

- Sessions: `.tastecode/sessions/` via `go/internal/session`.
- Config: `.tastecode/settings.json` with home/workspace cascade through `go/internal/config`.
- Knowledge graph: `.tastecode/graph/graph.db`, SQLite-backed via `modernc.org/sqlite`.
- GSD metadata: `.tastecode/gsd/codebase-map.json` and planning docs under `.planning/`.
- Todo storage can be overridden by `TASTECODE_TODO_STORE`; references exist in runtime/Web UI code.
- Worker/task/team/cron metadata flows through registry/runtime tools and worker state surfaces.

## External Assumptions

- Provider tests should avoid live credentials; use mock services.
- MCP GitHub integration requires Docker and GitHub env vars.
- LSP tooling requires local language servers.
- Browser/macOS/video tools depend on host OS permissions and installed binaries.
- Flutter macOS file access depends on generated plugin registrants and entitlements.
