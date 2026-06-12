# Codebase Testing

Live refreshed: 2026-05-18T16:05Z

## Primary Verification Commands

From live `Makefile`:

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
make build-flutter-ios
make build-flutter-macos-dmg
```

Expanded commands:

- Shell syntax: `bash -n server.sh client.sh simulator.sh tui-install.sh scripts/start_monitor_stack.sh scripts/restart_monitor_infra.sh`.
- Go: `cd go && go test ./... && go vet ./...`.
- Flutter desktop: `cd clients/flutter/tastecode_ui && flutter test && flutter analyze`.
- Flutter iOS: `cd clients/flutter/tastecode_ios && flutter test && flutter analyze`.
- Landing: `cd landing/tastecode && npm run check`.
- Go build: `cd go && go build ./cmd/tastecode`.
- Flutter macOS release build: `cd clients/flutter/tastecode_ui && flutter build macos --release`.
- Flutter iOS build: `cd clients/flutter/tastecode_ios && flutter build ios --no-codesign`.

## CI Coverage

`.github/workflows/workspace-ci.yml` is the expected CI source for scripts, docs source-of-truth, Go test/vet/build, Flutter test/analyze/build, and landing checks. `.github/workflows/release.yml` builds tagged/manual Go release binaries.

## Go Tests

Live test inventory and package layout show broad `_test.go` coverage across:

- CLI/app/slash workflows: `go/cmd/tastecode/*_test.go`, `go/internal/commands/*_test.go`, `go/internal/tastecodeapp` tests where present.
- Provider/API/model routing: `go/internal/api/*_test.go`, `go/internal/runtime/modelrouting` tests.
- Runtime/tools: `go/internal/runtime/*_test.go`, `go/internal/tools/*_test.go`, knowledge graph tool tests, task/team/worker/automation tests.
- Web UI/API: `go/internal/webui/*_test.go`, including auth, pairing, Tailscale, providers, files, todos, plugins, MCP providers, terminals, workforce, settings, and turn handlers.
- Gateway: auth, audit, project, repository, runtime bridge, sandbox, server files/runtime/AutoByTaste/tools, SQLite store, worker, runtime auth sessions.
- MCP/provider marketplace: `go/internal/mcp`, `mcpprovider`, `mcpconnect`, `pluginmcp` tests.
- TUI: Bubble REPL, layout, status bar, session picker, themes, tool blocks, turn summary, workforce.
- Knowledge graph: `go/internal/knowledgegraph/knowledgegraph_test.go` and benchmark.
- Supporting packages: config, cron, git, logger, lsp, monitor, oauth, policy, prompt, railway, registry, session, skills, types, tailnet.

## Flutter Tests

Desktop test files observed/referenced:

- `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.
- `mobile_runtime_models_test.dart`.
- `right_panel_tabs_test.dart`.
- `scrollbar_regression_test.dart`.
- `AutoByTaste_panel_test.dart`.
- `AutoByTaste_state_lifecycle_test.dart`.
- `widget_test.dart`.

The Makefile also requires `clients/flutter/tastecode_ios` tests/analyze. Inspect iOS test inventory before changing iOS-specific models, pairing, chat, or right-panel behavior.

## Landing Tests

- `landing/tastecode/scripts/check.py` is the landing check behind `npm run check`.

## Docs/Metadata Tests

- `.github/scripts/check_doc_source_of_truth.py` is referenced by CI and should remain passing when docs/source-of-truth metadata change.

## Recommended Focused Commands

When touching a specific area:

- Runtime/tool changes: `cd go && go test ./internal/runtime ./internal/tools ./internal/types`.
- Provider routing/auth: `cd go && go test ./internal/api ./internal/runtime/modelrouting`.
- Web API/gateway: `cd go && go test ./internal/webui ./internal/gateway`.
- MCP/provider marketplace: `cd go && go test ./internal/mcp ./internal/mcpprovider ./internal/pluginmcp ./internal/mcpconnect`.
- GSD/slash/live mapping: `cd go && go test ./internal/commands ./internal/tastecodeapp ./cmd/tastecode` plus inspect/run `go/plugins/gsd/tools/gsd.py` behavior.
- Flutter desktop model/UI changes: `cd clients/flutter/tastecode_ui && flutter test test/runtime_models_test.dart && flutter analyze`.
- Flutter iOS changes: `cd clients/flutter/tastecode_ios && flutter test && flutter analyze`.
- Landing changes: `cd landing/tastecode && npm run check`.

## Verification Gaps

- Full `make check` requires Go, Flutter, Node/npm, Python, and platform support; Flutter macOS/iOS builds are OS/toolchain-sensitive.
- Live external LLM/MCP/Railway/GitHub/Tailscale/mobile push integrations require credentials or mocks.
- Browser/macOS/video/voice tools depend on host capabilities and permissions.
- Generated `.dart_tool`, `.tastecode/browser-profile-*`, and plugin-builder/service files appear in scans/graphs; test inventories should exclude generated/local paths unless explicitly targeted.
