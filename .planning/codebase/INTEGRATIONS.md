# Codebase Integrations

Live refreshed: 2026-05-18T16:05Z

## LLM Providers And Auth

Evidence from README, Go dependencies, config/API tests, and provider route surfaces:

- Anthropic via `ANTHROPIC_API_KEY`.
- OpenAI/OpenAI-compatible via `OPENAI_API_KEY`, `OPENAI_BASE_URL`, provider `baseURL`/`base_url`, and local OpenAI-compatible endpoints.
- Codex/ChatGPT OAuth via `OPENAI_AUTH_TOKEN`, `CODEX_HOME/auth.json`, `~/.codex/auth.json`, and `~/.config/codex/auth.json`.
- xAI and DashScope provider families are represented in docs/config/tests.
- Model routing supports named providers/model entries and route preview/status tools.

## Local Runtime API And Flutter Clients

- Runtime API command from README: `cd go && go run ./cmd/tastecode web --host 127.0.0.1 --port 8765`.
- Flutter macOS client command: `cd clients/flutter/tastecode_ui && flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765`.
- Flutter iOS client command: `cd clients/flutter/tastecode_ios && flutter run -d ios --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765`.
- Web API route families include sessions/settings/workspaces, auth/pairing, Tailscale, providers/model profiles, files/images/todos/logs, plugins, MCP providers, chat history/sessions, turn execution/stop, ask-user, workforce/events, git/review, and terminal endpoints.
- Flutter model compatibility depends on `clients/flutter/tastecode_ui/lib/src/data/runtime_models.dart` and iOS `clients/flutter/tastecode_ios/lib/src/data/runtime_models.dart` staying aligned with Go response DTOs.

## MCP And Provider Marketplace

- Core MCP package: `go/internal/mcp` with bridge/client/lifecycle/OAuth/stdio/plugin-overlay tests.
- MCP provider/package surfaces: `go/internal/mcpprovider`, `go/internal/pluginmcp`, `go/internal/mcpconnect`.
- Web UI exposes `/api/mcp/providers`, provider detail, enabled toggles, install-template, install-deeplink, and catalog endpoints.
- GitHub MCP docs reference `GITHUB_PERSONAL_ACCESS_TOKEN` and optional `GITHUB_TOOLSETS`.

## Bundled Plugins

Live plugin roots:

- `go/plugins/gsd` — GSD project/codebase/roadmap/autonomous workflow state.
- `go/plugins/AutoByTaste` — vendored AutoByTaste software-development skills.
- `go/plugins/video` — short-form video planning, reframing, demos.
- `go/plugins/voice` — STT/TTS/translation/dubbing/audio workflows.
- `go/plugins/officeskills` — Office document/presentation/spreadsheet/Gmail skills.
- `go/plugins/firecrawl`, `github`, `higgsfield`, `text-to-cad`, `espressif-docs` — MCP/setup/workflow integrations for web data, GitHub workflows, creative generation, CAD, and Espressif docs.

Plugin drivers are primarily Python scripts and may shell out to local tools or generated helper scripts depending on action.

## Gateway, Auth, Remote, And Mobile

- Gateway examples and protected routes use bearer auth with `TASTECODE_GATEWAY_TOKEN`.
- Runtime/mobile access references `TASTECODE_PUBLIC_BASE_URL`, `TASTECODE_CLOUDFLARE_URL`, and `TASTECODE_REQUIRE_PAIRING_AUTH`.
- Web UI routes include pairing (`/api/pairing`, `/api/pairing/verify`), runtime auth (`/api/auth/*`), gateway status/projects (`/api/gateway/*`), and Tailscale admin/status routes (`/api/tailscale/*`).
- Go dependencies include Tailscale client/runtime libraries and `hujson` for policy/admin flows.

## Railway, GitHub, Firecrawl, Higgsfield, CAD, Office, Espressif

- Railway helper code/tests live under `go/internal/railway`; docs/tool schemas reference TasteCode-managed `RAILWAY_API_TOKEN` and BYO OAuth/MCP paths.
- GitHub plugin prepares issue/PR/release workflows and hosted GitHub MCP setup.
- Firecrawl plugin prepares hosted/self-hosted MCP web-data workflows.
- Higgsfield plugin prepares hosted creative-generation workflows.
- Text-to-CAD plugin writes local helpers and upstream skill workflows.
- Office skills plugin exposes vendored skills/MCP setup.
- Espressif docs plugin synthesizes/searches a local SQLite/FTS document database.

## ACPX And External CLI

- ACPX command resolution prefers `TASTECODE_ACPX_BIN` or `ACPX_BIN`, then `acpx` on `PATH`, then `npx -y acpx@latest` according to README/tests.

## Browser, macOS, Video, Voice, And Host Capabilities

- Runtime exposes browser automation, macOS helpers, screen recording/screenshot, video, and voice tools via built-in/plugin paths.
- These integrations depend on host OS, installed binaries (for example Flutter, FFmpeg, Python tooling), permissions, or credentials and should be smoke-tested on the target machine.

## Storage Integrations

- `modernc.org/sqlite` backs local graph/runtime/gateway style stores.
- `github.com/jackc/pgx/v5` indicates PostgreSQL integration capability for gateway/storage contexts.
- Local `.tastecode` stores sessions, diagnostics, todos, graph DB, automation state, agents, browser artifacts, generated services, and auth/runtime state.
- `TASTECODE_TODO_STORE` can override todo store location.

## Integration Verification Gaps

- External provider/MCP/Railway/GitHub/mobile push/Tailscale admin paths need mocks, local helpers, or credential-gated verification; do not assume live secrets exist.
- API response-shape changes require Go web/gateway tests and Flutter model/widget tests together.
- Plugin actions that clone/install/download/run external tools need dry-run/setup verification before automated execution.
