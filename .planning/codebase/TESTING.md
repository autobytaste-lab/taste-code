# Codebase Testing

Live refreshed: 2026-05-09T17:06Z

## Primary Verification Commands

From root `Makefile`:

```bash
make check
make test
make build
make check-scripts
make check-go
make check-flutter
make check-landing
make build-go
make build-flutter-macos
make build-flutter-macos-dmg
```

Expanded commands:

- Shell syntax: `bash -n server.sh client.sh simulator.sh tui-install.sh`.
- Go: `cd go && go test ./... && go vet ./...`.
- Flutter: `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test && flutter analyze`.
- Landing: `cd /Users/dev/autobytaste/taste-code/landing/tastecode && npm run check` → `python3 scripts/check.py`.
- Go build: `cd go && go build ./cmd/tastecode`.
- Flutter macOS release build: `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter build macos --release`.

## CI Coverage

`.github/workflows/workspace-ci.yml` runs on pushes to `main`, `codex/**`, `gaebal/**`, `omx-issue-*`, PRs to `main`, and manual dispatch for relevant paths. Jobs:

- `scripts` — `make check-scripts`.
- `docs` — `.github/scripts/check_doc_source_of_truth.py`.
- `go` — `make check-go` and `make build-go`.
- `flutter` — `make check-flutter` and `make build-flutter-macos` on `macos-14`.
- `landing` — `make check-landing` with Node 22 and Python 3.x.

`.github/workflows/release.yml` builds tagged/manual Go release binaries for Linux x64 and macOS arm64.

## Go Tests

Live test inventory found broad `_test.go` coverage across:

- CLI/main: `go/cmd/tastecode/main_test.go`.
- Provider/API: `go/internal/api/*_test.go` including Anthropic, OpenAI-compatible, Codex OAuth, prompt cache, provider routing, SSE parser.
- Runtime: `conversation_test.go`, `tool_executor_test.go`, `automation_test.go`, `autonomous_test.go`, `knowledge_graph_tools_test.go`, permissions, plugin tools, teams, tasks, telemetry, voice, macOS, LSP, recovery.
- Gateway: auth, audit, project, repository, runtime bridge, sandbox, server files/runtime/superpower/tools, SQLite store, worker.
- MCP: bridge, client, lifecycle, OAuth, stdio, utilities.
- TUI: Bubble REPL, layout, status bar, session picker, themes, tool blocks, turn summary.
- Knowledge graph: `go/internal/knowledgegraph/knowledgegraph_test.go` and benchmark test.
- Supporting packages: config, cron, git, logger, lsp, monitor, oauth, policy, prompt, railway, registry, session, skills, tools, types, webui.

## Flutter Tests

Live Flutter tests:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.
- `mobile_runtime_models_test.dart`.
- `right_panel_tabs_test.dart`.
- `scrollbar_regression_test.dart`.
- `superpower_panel_test.dart`.
- `superpower_state_lifecycle_test.dart`.
- `widget_test.dart`.

These are especially important when changing API JSON contracts, tool summary rendering, superpower panel behavior, or runtime model transformations.

## Landing Tests

- `landing/tastecode/scripts/check.py` is the landing check behind `npm run check`.

## Docs/Metadata Tests

- `.github/scripts/check_doc_source_of_truth.py` enforces docs/metadata source-of-truth constraints in CI.

## Recommended Focused Commands

When touching a specific area:

- Runtime/tool changes: `cd go && go test ./internal/runtime ./internal/tools ./internal/types`.
- Provider routing/auth: `cd go && go test ./internal/api ./internal/runtime/modelrouting`.
- Web API/gateway: `cd go && go test ./internal/webui ./internal/gateway`.
- GSD/slash rendering: `cd go && go test ./internal/commands ./cmd/tastecode` plus inspect `go/plugins/gsd/tools/gsd.py` behavior.
- Flutter model/UI changes: `cd /Users/dev/autobytaste/taste-code/clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart` plus `flutter analyze`.

## Verification Gaps

- Live external LLM/MCP/Railway/mobile push integrations require credentials or mocks.
- Browser/macOS/video/voice tools depend on host capabilities and may need platform-specific smoke tests.
- Generated `.dart_tool` files appeared in static GSD scan; test inventories should exclude generated/build directories.
