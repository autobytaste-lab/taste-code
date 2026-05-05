# Codebase Concerns

Live refreshed: 2026-05-05T14:28Z
Workspace: `/Users/dev/autobytaste/taste-code`
Graph: refreshed 2026-05-05T14:11:39Z, 409 indexed Go/Python/JavaScript files, 8,565 nodes, 53,518 edges.


## Active Workspace Risks

- Current working tree is dirty across Go Web UI/config/TUI/CLI/docs and Flutter/macOS files. Any new GSD phase should account for uncommitted changes before broad refactors.
- The branch includes generated/native macOS and CocoaPods-related changes (`macos/Flutter/*`, Xcode project/workspace, Podfile). Verify whether generated files should be committed before release.
- Shell wrappers have occasionally reported timeouts after commands printed useful output. For verification, include explicit terminators or narrow command scope.

## Architectural Hotspots

- `go/cmd/tastecode/main.go` is very large and owns many CLI/setup flows; graph marks `runReplFrontend` as a high-degree hub.
- `go/internal/runtime/conversation.go` owns the core turn loop, tool execution, compaction, stream handling, and session mutation; regressions can affect all frontends.
- `go/internal/webui/server.go` is a large local API surface used by browser and Flutter; route/model changes require Go and Flutter test updates.
- `clients/flutter/tastecode_ui/lib/main.dart` is a large single-file app in the current workspace; UI/model changes can be hard to isolate.
- `go/plugins/gsd/tools/gsd.py` is a large Python driver for planning state and codebase map generation; changes can affect every `/gsd` action.

## Integration Risks

- Provider behavior depends on external services, OAuth tokens, model aliases, base URLs, streaming formats, and error semantics. Use mock provider tests for deterministic validation.
- Current MCP config depends on Docker and GitHub credentials; mapping/CI should not assume it is available.
- LSP, browser, macOS, Spotlight, screen recording, FFmpeg/TTS, and Flutter desktop workflows depend on host tooling and permissions.
- Knowledge graph config indexes Go/Python/JS, but not Dart/Swift/Rust; graph findings are partial for Flutter/macOS/Rust work.

## Test And CI Gaps

- Visible GitHub workflows cover Rust/docs release/CI; no Go or Flutter GitHub workflow was found in live scan.
- Full `go test ./...` and Flutter tests should be established in Phase 1 acceptance checks if Go/Flutter are primary for the next roadmap.
- Live focused `go test -list` output timed out due to volume; use narrower package lists for reliable command completion.

## TODO/FIXME Evidence

- Production TODO/FIXME/HACK matches were sparse in Go/Flutter/Rust source. Notable non-test/template hits:
  - `go/internal/config/jsonutil.go:291` contains a `panic` in JSON parse helper path.
  - `go/internal/runtime/tool_executor.go` and `go/internal/webui/server.go` depend on `TASTECODE_TODO_STORE` environment override.
  - `go/internal/commands/slash_commands.go:2461` contains a CLAUDE.md template with TODO placeholders, expected for generated guidance.
- Many TODO matches are in GSD reference/workflow docs and tests, not direct product code.

## Recommended Mitigations

- Before `/gsd start`, decide whether the current dirty UI/WebUI/config work is in scope and run targeted tests for touched packages.
- Add/confirm Go and Flutter CI if the current roadmap targets the active Go/Flutter implementation.
- Split very large integration files when making sustained changes, or at minimum add focused tests around touched routes/models/tool paths.
- Keep external-provider and host-tool smoke tests optional; default verification should be local and deterministic.
