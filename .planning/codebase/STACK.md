# Codebase Stack

Live refreshed: 2026-05-04T00:41Z
Workspace: `/Users/dev/autobytaste/taste-code`

## Primary Product And Runtime

- **Product:** TasteCode, a CLI agent harness for autonomous coding workflows with REPL, one-shot prompts, session persistence, multi-provider LLM routing, tools, MCP, plugins, GSD workflows, telemetry, cron, and remote triggers (`README.md`).
- **Primary active implementation:** Go module `github.com/autobytaste-lab/tastecode-go` in `go/go.mod`; README marks Go as v0.1.0 while Rust remains stable/reference (`README.md`, `go/README.md`).
- **Legacy/reference implementation:** Rust workspace in `rust/Cargo.toml` with crates `api`, `commands`, `compat-harness`, `mock-anthropic-service`, `plugins`, `runtime`, `rusty-claude-cli`, `telemetry`, and `tools`.
- **Support/mapping Python:** Python source under `src/`, root tests in `tests/test_porting_workspace.py`, and the GSD plugin driver `go/plugins/gsd/tools/gsd.py`.

## Languages

Evidence from GSD first pass and graph update:

- Go: 313 files in the refreshed knowledge graph.
- Python: 71 files in the refreshed knowledge graph.
- Markdown: ~294 files from deterministic GSD scan and plugin assets/docs.
- Rust: 96 files from deterministic GSD scan and `rust/` workspace.

## Package And Build Manifests

- `go/go.mod` — Go 1.24.0 module.
- `rust/Cargo.toml` — Rust workspace, edition 2021, `unsafe_code = "forbid"`, workspace dependency `serde_json = "1"`.
- Rust crate manifests under `rust/crates/*/Cargo.toml`.
- No root `package.json` or Makefile was detected during live inventory.

## Important Go Dependencies

From `go/go.mod`:

- `github.com/charmbracelet/bubbletea` and `github.com/charmbracelet/lipgloss` for the terminal UI.
- `github.com/gorilla/websocket` for websocket MCP/client transports.
- `modernc.org/sqlite` for local knowledge graph storage.
- `github.com/bmatcuk/doublestar/v4` and `github.com/gobwas/glob` for file/glob matching.
- Indirect terminal support dependencies include `github.com/muesli/termenv`, `github.com/rivo/uniseg`, and `golang.org/x/sys`.

## Local Commands Observed

Documented or exercised live:

- Build Go CLI: `cd go && go build ./cmd/tastecode` (`README.md`).
- Run Go REPL: `cd go && go run ./cmd/tastecode` (`go/README.md`).
- One-shot Go prompt: `cd go && go run ./cmd/tastecode -- "summarize this repo"` (`go/README.md`).
- Go tests: `cd go && go test ./...` (`go/README.md`).
- Focused live verification attempted: `cd go && go test ./internal/api ./internal/runtime ./internal/tui ./cmd/tastecode`.

## Runtime Configuration Signals

- Workspace config lives at `.tastecode/settings.json`.
- Current local config sets `defaultProvider: "codex"`, `auth: "oauth"`, `baseURL: "https://chatgpt.com/backend-api/codex"`, `model: "gpt-5.5"`, `permissionMode: "danger-full-access"`, and a GitHub MCP stdio server launched through Docker.
- Knowledge graph is enabled in `.tastecode/settings.json`; live graph preflight rebuilt/refreshed `.tastecode/graph/graph.db` with 384 indexed Go/Python files, 7,450 nodes, and 47,065 edges.

## Stack Confidence

High for Go/Rust/Python manifests and runtime dependencies because the mapping read manifests and executed Go package/test commands. Medium for non-Go package scripts because no package script manifest was found, but shell inventory timeouts mean future scans should still verify CI workflow files.
