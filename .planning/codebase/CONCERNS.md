# Codebase Concerns

Live refreshed: 2026-05-04T00:41Z

## Immediate Build Concern

Focused live tests surfaced a current compile failure in `go/internal/tui`:

```text
internal/tui/bubble_repl.go:359:6: m.applyTurnChangedFilesToSummary undefined
internal/tui/bubble_repl.go:387:8: m.applyTurnChangedFilesToSummary undefined
internal/tui/bubble_repl.go:403:6: m.applyTurnChangedFilesToSummary undefined
```

Impact: `go/internal/tui` fails to build, and `go/cmd/tastecode` fails as a dependent package. Resolve before trusting full Go verification or using TUI changes as a base.

## Dirty Workspace Risk

`git status --short` showed modified files:

- `go/cmd/tastecode/main.go`
- `go/cmd/tastecode/main_test.go`
- `go/internal/api/client.go`
- `go/internal/api/client_test.go`
- `go/internal/runtime/agent_runner.go`
- `go/internal/runtime/conversation.go`
- `go/internal/runtime/conversation_test.go`
- `go/internal/tui/bubble_repl.go`
- `go/internal/tui/bubble_repl_test.go`
- untracked `.planning/`

Any mapping or implementation phase should account for in-progress changes and avoid accidentally overwriting them.

## Integration Risks

- Provider behavior depends on env vars and OAuth files (`ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY`, `OPENAI_BASE_URL`, `XAI_API_KEY`, `DASHSCOPE_API_KEY`, Codex OAuth token paths).
- Current local config uses `permissionMode: "danger-full-access"`; autonomous changes must still respect explicit user intent and repository safety.
- GitHub MCP integration depends on Docker and `GITHUB_PERSONAL_ACCESS_TOKEN`/`GITHUB_TOOLSETS` env values.
- Knowledge graph indexes Go/Python only in this live refresh; Rust/Markdown are represented by deterministic scan/docs rather than graph symbols.

## Tooling And Verification Gaps

- Subagent/team mapper lanes were attempted but failed with provider empty-stream errors, so no subagent reports were incorporated.
- Inventory shell commands repeatedly hit timeouts when scanning broad trees; future deep mapping should scope scans or use `find` exclusions for `.git`, `.tastecode/graph`, and generated/session archives.
- Full `go test ./...` was not completed after the TUI compile failure.
- CI workflow files under `.github/workflows` were not deeply read in this pass.
- Python and Rust test commands were identified only by structure and docs, not executed.

## TODO/FIXME Signals

A broad TODO/FIXME/HACK search matched many files including docs and generated/plugin assets. The first-pass GSD statement of “none detected” is stale/shallow. Before planning risk-sensitive work, run a scoped search excluding `.planning`, `.tastecode`, bundled GSD assets, and historical Rust session artifacts to separate actionable code TODOs from documentation/reference noise.

Suggested command:

```sh
grep -RInE 'TODO|FIXME|HACK|XXX' go/internal go/cmd src tests rust/crates 2>/dev/null
```

## Recommended First Fix Before GSD Start

Fix or intentionally revert the missing `applyTurnChangedFilesToSummary` TUI method/reference, then run:

```sh
cd go && go test ./internal/tui ./cmd/tastecode ./internal/api ./internal/runtime
```

After that, run broader suites according to the phase scope.
