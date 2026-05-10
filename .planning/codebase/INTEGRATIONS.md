# Codebase Integrations

Live refreshed: 2026-05-09T17:06Z

## LLM Providers And Auth

Evidence from docs/tests/config references:

- Anthropic via `ANTHROPIC_API_KEY`.
- OpenAI/OpenAI-compatible via `OPENAI_API_KEY`, `OPENAI_BASE_URL`, provider `baseURL`, and local OpenAI-compatible endpoints.
- Codex/ChatGPT OAuth via `OPENAI_AUTH_TOKEN`, `CODEX_HOME/auth.json`, `~/.codex/auth.json`, and `~/.config/codex/auth.json`.
- xAI and DashScope are supported provider families in docs/config tests.
- Model routing supports named providers/model entries and route preview/status tools.

## Local Web/API And Flutter

- Go web runtime command: `tastecode web` / `go run ./cmd/tastecode web --host 127.0.0.1 --port 8765`.
- Flutter client points at the API with `--dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765`.
- Web API routes include sessions, settings, providers, files, todos, plugins, chat history, git, logs, turn execution, workforce, ask-user, and terminal endpoints.

## MCP

- MCP package: `go/internal/mcp` with tests for bridge, client, lifecycle, OAuth, stdio, and utilities.
- README references GitHub MCP via Docker/stdio with `GITHUB_PERSONAL_ACCESS_TOKEN` and optional `GITHUB_TOOLSETS`.
- MCP OAuth tokens are documented under `$TASTECODE_HOME/mcp_oauth` or equivalent local config.

## Plugins

Bundled plugin manifests:

- `go/plugins/gsd/plugin.json` — GSD workflow assets and autonomous workflow state; workspace read/write.
- `go/plugins/superpower/plugin.json` — vendored Superpowers skills; version `5.1.0`; read/write.
- `go/plugins/video/plugin.json` — short-form video planning/reframe/demo workflows; read/write.
- `go/plugins/voice/plugin.json` — STT/TTS/translation/dubbing/audio workflows; read/write.

Plugin drivers are Python scripts invoked through plugin tool definitions.

## Gateway And Remote/Mobile

- Gateway examples use `TASTECODE_GATEWAY_TOKEN` bearer auth.
- Remote/mobile pairing docs reference `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, and `TASTECODE_REQUIRE_PAIRING_AUTH`.
- Web UI has pairing routes `/api/pairing` and `/api/pairing/verify`, mobile push routes, and gateway status/project routes.

## Railway And Deployment

- Railway docs reference TasteCode-managed `RAILWAY_API_TOKEN` and BYO OAuth/MCP paths.
- Built-in Railway client tests live under `go/internal/railway/client_test.go`.

## ACPX And External CLI

- ACPX command resolution prefers `TASTECODE_ACPX_BIN` or `ACPX_BIN`, then `acpx` on `PATH`, then `npx -y acpx@latest` according to `go/README.md` and `go/internal/acpx/runner_test.go`.

## Browser, macOS, Video, Voice

- Runtime exposes browser automation, macOS helpers, video, and voice tools via built-in/plugin paths.
- Video/voice plugins may shell out to local tools such as FFmpeg, Python packages, STT/TTS engines, or platform TTS depending on action.

## Storage Integrations

- SQLite through `modernc.org/sqlite` for gateway/runtime/knowledge graph style stores.
- Local `.tastecode` stores sessions, diagnostics, todos, graph DB, automation state, and agents.
- `TASTECODE_TODO_STORE` can override todo store location.

## Integration Verification Gaps

- Most external provider/MCP/Railway/mobile paths need mock or credential-gated verification; do not assume live secrets exist.
- Flutter/API compatibility should be tested whenever `go/internal/webui/server.go` response shapes or `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` models change.
