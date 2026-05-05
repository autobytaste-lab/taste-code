# Codebase Integrations

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Model Providers And Auth

Evidence: `README.md`, `.tastecode/settings.json`, `go/internal/api/provider_routing.go`, `go/internal/api/client.go`, `go/internal/api/anthropic.go`, `go/internal/api/openai_compat.go`.

- Anthropic direct API via API key/token/base URL environment and Anthropic messages endpoint.
- OpenAI-compatible providers via OpenAI chat completions or Responses API wire formats.
- xAI/Grok and DashScope/Qwen/Kimi routing are represented in provider routing.
- Codex/ChatGPT backend is active in local settings: OAuth token path `/Users/dev/.codex/auth.json`, provider `codex`, base URL `https://chatgpt.com/backend-api/codex`, `openAIAPI: responses`.
- OAuth support appears in `go/internal/api/codex_oauth.go`, `go/internal/api/oauth_bearer.go`, and `go/internal/oauth/oauth.go`.

## MCP

- `go/internal/mcp` implements MCP client/server/transports (`stdio`, SSE, websocket, HTTP), lifecycle, bootstrap, status, and tool bridging.
- Current `.tastecode/settings.json` configures a GitHub MCP server through Docker: `docker run -i --rm -e GITHUB_PERSONAL_ACCESS_TOKEN -e GITHUB_TOOLSETS ghcr.io/github/github-mcp-server stdio`.
- Runtime and CLI setup register MCP tools so model tool calls can cross into external MCP servers.

## Plugins And Bundled Workflows

- Plugin infrastructure: `go/internal/plugin`, plugin-facing model in `go/internal/plugins`.
- Bundled GSD plugin: `go/plugins/gsd`, with Python driver `go/plugins/gsd/tools/gsd.py`; writes `.planning` and `.tastecode/gsd` metadata.
- Bundled video plugin: `go/plugins/video`, with Python driver `go/plugins/video/tools/video.py` and assets for short/video planning, demo, and reframe workflows.
- Slash/plugin output rendering is connected through `go/internal/commands/slash_commands.go`.

## Local Tools And OS Integrations

- Built-in tools live in `go/internal/tools` and are surfaced through runtime tool specs/registry/executor.
- Tool classes include bash/shell, file read/write/edit, grep/glob, web fetch/search, agents/tasks/teams/cron, LSP, skills, notebooks, PDF extraction, sandbox, structured output, browser, macOS, video, and knowledge graph operations.
- macOS-specific tool surfaces include app listing/opening, Spotlight, system profiler, and screen recording; Flutter macOS app entitlements in the dirty workspace include user-selected file read permissions for attachments.

## Web/Flutter Integration

- Go Web UI/API starts with `tastecode web` and is consumed by browser UI and Flutter client.
- Flutter uses `http`, `desktop_drop`, and `file_selector`; it expects `TASTECODE_API_BASE` to point to the local Go API, defaulting to `http://127.0.0.1:8765`.
- Web UI state spans runtime session metadata, files, diffs, terminal sessions, settings, todos, plugins, and chat history.

## State And Storage

- Sessions: `.tastecode/sessions/` via `go/internal/session`.
- Config: `.tastecode/settings.json` and home/workspace cascade via `go/internal/config`.
- Knowledge graph: `.tastecode/graph/graph.db` using SQLite (`modernc.org/sqlite`).
- GSD codebase metadata: `.tastecode/gsd/codebase-map.json`.
- Todo store override supported by `TASTECODE_TODO_STORE` in Go and Rust tool implementations.
- Worker/task/team/cron metadata: `go/internal/registry` and `.tastecode/worker-state.json` reader in CLI.

## External Assumptions And Credentials

- Provider tests should not assume live credentials; use mocks where possible.
- GitHub MCP requires Docker plus GitHub credentials/toolset env.
- LSP tooling requires local language servers.
- Browser/macOS/video tools depend on local host capabilities (Chrome/Chromium, macOS utilities, FFmpeg/TTS tools depending on workflow).
