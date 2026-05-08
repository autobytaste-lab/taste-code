# Codebase Concerns

Live refreshed: 2026-05-05T16:45Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph preflight: graph updated from stale to current; graph does not deeply cover Dart/Rust/Swift.

## Active Workspace Risks

- Current working tree is dirty in Flutter only: `clients/flutter/tastecode_ui/lib/main.dart` and `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.
- The current Flutter changes are large enough to affect model formatting/log display/tool detail UX; keep focused Flutter tests/analyzer in the pre-commit path.
- Recent shell tool invocations sometimes report timeout after printing successful output. For release-quality verification, rerun commands directly or narrow command scope to capture clean exit status.

## Architectural Hotspots

- `go/cmd/tastecode/main.go` is a very large CLI/setup hub; graph ranks `runReplFrontend` as a high-degree node.
- `go/internal/runtime/conversation.go` owns the core turn loop, session mutation, tool-use iteration, compaction, callbacks, usage, and retries. Regressions affect all frontends.
- `go/internal/runtime/tool_executor.go` is the central dispatch for built-in/deferred/plugin/MCP/OS/browser/video/worker tools; tool-name changes can have broad effects.
- `go/internal/webui/server.go` is a large HTTP/WebSocket API surface consumed by browser and Flutter; route/model changes require Go and Flutter test updates.
- `clients/flutter/tastecode_ui/lib/main.dart` is a large single-file app and currently dirty; UI/model changes can be hard to isolate.
- `go/plugins/gsd/tools/gsd.py` is a large Python state driver for `.planning` and GSD workflows; changes can affect every `/gsd` action.

## Integration Risks

- Provider behavior depends on external APIs, OAuth tokens, model aliases, base URLs, streaming formats, and error semantics. Prefer mock-service coverage for deterministic tests.
- Default MCP example depends on Docker and GitHub credentials; do not make core tests require it.
- LSP, browser automation, macOS Spotlight/screen recording/app opening, video/FFmpeg/TTS, and Flutter desktop permissions depend on host capabilities.
- Knowledge graph findings are partial for Flutter/Rust/native areas; supplement with language-native tools (`flutter analyze/test`, `cargo test/clippy`, Swift/Xcode checks if relevant).

## Test And CI Gaps

- Go has many tests and documented local commands, but no Go GitHub workflow was confirmed during live scan.
- Flutter has focused tests but no confirmed CI workflow in the live scan.
- Full `go test ./...`, `go vet ./...`, Rust full CI gates, and Flutter full platform build were not run as part of this mapping.
- Integration tests requiring credentials/host tools must be separated from default local/CI verification.

## TODO/FIXME Evidence

- Focused source grep over `go`, `src`, `rust/crates`, Flutter `lib/test`, and `tests` found no direct `TODO|FIXME|HACK|XXX` matches after excluding build/target/local state with the chosen include filters.
- Broader grep without exclusions previously matched many generated/local `.tastecode`, build artifacts, docs, and test fixtures; avoid treating those as product TODO debt without narrowing paths.
- Known generated/template TODO placeholders may exist in docs or generated guidance assets and are not necessarily implementation debt.

## Recommended Mitigations

- Before `/gsd start`, decide whether current Flutter UI changes are accepted scope or should be committed/reverted separately.
- Add/confirm Go and Flutter CI if upcoming work targets the active Go/Flutter implementation.
- For changes to large hubs, require targeted tests around the touched route/model/tool path plus a smoke command from `README.md`.
- Keep external-provider/MCP/LSP/browser/macOS/video tests optional or mocked in default verification.
- Consider gradually extracting Flutter `lib/main.dart` helpers/widgets as the UI grows, while preserving test coverage in `runtime_models_test.dart`.
