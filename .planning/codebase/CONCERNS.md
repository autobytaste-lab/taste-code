# Codebase Concerns

Live refreshed: 2026-05-18T16:05Z

## High-Coupling / Large Surface Areas

Fresh graph and package evidence points to broad blast-radius packages:

- `go/internal/runtime` — 125 Go files; graph total degree 1,350, central conversation/tool/automation package.
- `go/internal/webui` — 38 Go files; graph total degree 806, combines routes/handlers/auth/pairing/Tailscale/terminal/provider/plugin/MCP/workforce surfaces.
- `go/internal/api` — graph total degree 556; provider and wire-format changes can affect all frontends.
- `go/internal/tastecodeapp` — 35 Go files; graph total degree 533, app composition and live workflow orchestration.
- `go/internal/tui`, `go/internal/commands`, `go/internal/mcp`, `go/internal/gateway`, `go/internal/session`, and `go/internal/tools` are also high-coupling integration points.
- `go/internal/commands/slash_commands.go::renderGSDPluginOutput` remains a graph-ranked plugin rendering hub.

## Generated/Local State Noise

- GSD first-pass scan surfaced generated Flutter `.dart_tool/flutter_build/...` stamp files as use cases. These are not product flows.
- Knowledge graph communities include `.tastecode/browser-profile-*`, `go/.tastecode/browser-profile-*`, plugin-builder repositories, and local service checkouts. These can skew search, hub, and entrypoint results.
- Mapping and code search should exclude `.git`, `.tastecode/browser-profile-*`, `go/.tastecode/browser-profile-*`, `.dart_tool`, `build`, `dist`, and generated service checkouts unless explicitly targeted.

## Current Workspace State Risk

Before this mapping pass rewrote docs, `git status --short` already showed tracked modifications in:

- Flutter UI/model files: `clients/flutter/tastecode_ui/lib/src/app/taste_code_home_turn_text.dart`, `conversation_markdown.dart`, `plugin_marketplace_page.dart`, `plugin_marketplace_widgets.dart`, `runtime_models.dart`, `test/runtime_models_test.dart`.
- Go plugin/web runtime files: `go/internal/plugin/manager.go`, `go/internal/tastecodeapp/repl.go`, `go/internal/tastecodeapp/repl_web.go`, `go/internal/webui/plugin_mcp_handlers.go`, `go/internal/webui/server.go`.

Do not overwrite or assume ownership of those changes without a focused diff/review.

## Verification Risks

- Full `make check` depends on Go, Flutter desktop+iOS toolchains, Node/npm, Python, and host platform support.
- External integrations (LLM providers, MCP servers, Railway, GitHub MCP, mobile pairing/push, Tailscale admin, browser/macOS automation, video/voice engines) need credentials, host permissions, or mocks.
- API shape changes require both Go web/gateway tests and Flutter desktop/iOS model tests; otherwise client/runtime contracts can drift.

## Architecture Risks

- Centralized tool execution is powerful but risky: new tools must preserve permission checks, sandbox behavior, diagnostics, result compaction, and provider tool-call pair validity.
- GSD live mapping depends on both deterministic Python scanning and assistant-led exploration; stale codebase docs can persist if only static scan output is preserved.
- Provider routing spans config, API client, OAuth, runtime model routing, and agent/team/worker tools; partial changes can break specific provider families.
- Web UI route growth and plugin/MCP marketplace growth make `webui` a key regression area.

## Security / Secrets Concerns

- Environment integrations include API keys and bearer tokens (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENAI_AUTH_TOKEN`, `RAILWAY_API_TOKEN`, `GITHUB_PERSONAL_ACCESS_TOKEN`, `TASTECODE_GATEWAY_TOKEN`, MCP/OAuth tokens). Never commit local secrets or `.tastecode` auth state.
- MCP and plugin tools can execute external processes; permission/sandbox pathways need regression coverage.
- Browser profile and generated service directories may contain local state; avoid broad commits from `.tastecode`.

## TODO/FIXME Evidence

Live source scan excluding generated/local/planning paths found no obvious active TODO/FIXME hotspot in core implementation logic. Matches were mostly:

- String/template/test fixtures or scanner logic, for example `go/internal/runtime/codebase_explore_tool.go` matching TODO/FIXME risk signals and `go/internal/tastecodeapp/gsd_live.go` requiring TODO/FIXME evidence in this map.
- `go/internal/commands/slash_commands.go` contains a `CLAUDE.md` template string with TODO placeholders for generated project guidance.
- `go/internal/session/todo_store.go` contains the word `TODO` as part of the `TASTECODE_TODO_STORE` environment variable, not a code TODO.
- AutoByTaste/GSD asset docs contain TODO examples and verifier prompts.

Keep scanning focused changed files for real TODO/FIXME/HACK/XXX markers before phase completion.

## Recommended Mitigations

- Add/maintain GSD scan exclusions for generated local state and browser profiles.
- For runtime/provider/tool changes, run focused package tests before broad suites.
- For web/API changes, run `go test ./internal/webui ./internal/gateway` and Flutter runtime model tests.
- For plugin/MCP changes, run plugin manager/MCP provider tests plus relevant Python driver dry-run/status tests where available.
- Refresh `.planning/codebase` after major architecture, command, plugin, or route changes.
