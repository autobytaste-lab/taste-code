# Codebase Integrations

Live refreshed: 2026-05-04T00:41Z

## LLM Providers And Auth

Evidence from `README.md`, `go/internal/api/provider_routing.go`, `go/internal/api/client.go`, `go/internal/api/anthropic.go`, `go/internal/api/openai_compat.go`, and `.tastecode/settings.json`:

- Anthropic direct API: `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `ANTHROPIC_BASE_URL`; Anthropic messages endpoint handled by `anthropic.go`.
- OpenAI-compatible providers: `OPENAI_API_KEY`, `OPENAI_BASE_URL`; supports OpenAI wire-format endpoints and local servers.
- xAI/Grok: `XAI_API_KEY`, `XAI_BASE_URL`.
- Alibaba DashScope/Qwen/Kimi: `DASHSCOPE_API_KEY`, `DASHSCOPE_BASE_URL`.
- Codex/ChatGPT backend: current local config uses OAuth (`oauthTokenPath: /Users/dev/.codex/auth.json`) and `https://chatgpt.com/backend-api/codex`.
- OAuth helpers exist in `go/internal/api/codex_oauth.go`, `oauth_bearer.go`, and `go/internal/oauth/oauth.go`.

## MCP Integrations

- `go/internal/mcp/` implements MCP clients, server, transports (`stdio`, SSE, websocket, HTTP), lifecycle, bootstrap, status, and tool bridging.
- Current `.tastecode/settings.json` defines a GitHub MCP server launched through Docker: `docker run -i --rm -e GITHUB_PERSONAL_ACCESS_TOKEN -e GITHUB_TOOLSETS ghcr.io/github/github-mcp-server stdio`.
- CLI setup functions in `go/cmd/tastecode/main.go` include `mcpServerManagerFromConfig`, `mcpServerConfigsFromConfig`, and default GitHub MCP config helpers.

## Plugin And GSD Integrations

- Plugin manager and descriptors live in `go/internal/plugin` and `go/internal/plugins`.
- GSD plugin lives under `go/plugins/gsd` and exposes a `gsd` plugin tool for listing/loading/searching assets and driving `.planning` state.
- `go/plugins/gsd/tools/gsd.py` writes/reads `.planning/*` and `.tastecode/gsd/*` metadata.

## Local Tooling Integrations

- Shell/file/search/glob/web/agent/task/LSP/skill/PDF/notebook/sandbox tools are implemented in `go/internal/tools` and registered through `go/internal/runtime/tool_registry.go` / `mvp_tool_specs.go`.
- LSP integration is in `go/internal/lsp` and CLI registration helpers in `go/cmd/tastecode/main.go`.
- Knowledge graph integration uses `go/internal/knowledgegraph` and runtime tool wrappers in `go/internal/runtime/knowledge_graph_tools.go`.
- Git integration exists in `go/internal/git` and runtime git/stale branch helpers.

## Runtime State And Storage

- Sessions are persisted under `.tastecode/sessions/` per `README.md` and `go/internal/session`.
- Knowledge graph stores SQLite data under `.tastecode/graph` using `modernc.org/sqlite`.
- GSD codebase map metadata is under `.tastecode/gsd/codebase-map.json`.
- Worker state is read from `.tastecode/worker-state.json` by `runWorkerState` in `go/cmd/tastecode/main.go`.

## External Service Risk

Integration behavior often depends on credentials, OAuth files, Docker, network access, local LSP binaries, and external provider semantics. Live mapping did not call external providers; verification should prefer mocks/unit tests before real API smoke tests.
