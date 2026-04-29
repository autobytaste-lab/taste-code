# CLAUDE.md — TasteCode (tastecode)

This file provides guidance to Claude Code when working with the **TasteCode** codebase.

## Project Overview

TasteCode is an AI-powered coding assistant CLI built in Rust. It provides:

1. **Interactive TUI** — real-time conversation streaming, professional layout rendering, theme support
2. **AI conversation runtime** — manages sessions, tool execution, LLM API calls across multiple providers (Anthropic, xAI, OpenAI, DashScope)
3. **MCP server management** — stdio lifecycle with hardened state machine and degraded mode reporting
4. **Git workflow automation** — lane-based task isolation, branch management, PR creation
5. **Policy engine** — permission control, lane governance, automated reconciliation

## Repository Structure

```
taste-code/
├── rust/                          # Rust workspace (active code)
│   ├── Cargo.toml                 # Workspace root
│   └── crates/
│       ├── rusty-claude-cli/      # CLI binary (`tastecode` / `claw`)
│       ├── runtime/               # Core engine — conversation, sessions, MCP, policy, Git
│       ├── api/                   # LLM provider abstraction (Anthropic, OpenAI compat)
│       ├── commands/              # Slash command definitions and handlers
│       ├── tools/                 # Utility tools (bash, file ops, web fetch, PDF extract)
│       ├── plugins/               # Plugin system with lifecycle hooks
│       ├── telemetry/             # Tracing and session telemetry (leaf crate)
│       ├── compat-harness/        # Compatibility test harness
│       └── mock-anthropic-service/# Mock Anthropic API for testing
├── docs/                          # Documentation
│   └── architecture.md            # Full architectural reference
├── .tastecode/                    # Project-local tastecode config & skills
├── CLAUDE.md                      # This file
└── .gitignore
```

**Key paths:**
- `rust/crates/runtime/src/` — core business logic (conversation loop, session mgmt, MCP, policy)
- `rust/crates/rusty-claude-cli/src/` — CLI frontend (thin, delegates to runtime)
- `rust/crates/api/src/` — LLM provider abstraction and routing
- `docs/architecture.md` — comprehensive architectural reference

## Verification Commands

Run from the workspace root or `rust/`:

```bash
cd rust/
cargo fmt                          # Format check
cargo clippy --workspace --all-targets -- -D warnings  # Lint
cargo test --workspace             # All tests
```

## Non-Negotiable Rules

1. **Never push to `main` directly.** Every change goes through a feature branch and PR.
2. **Branch from the latest `main`.** Never branch from another unmerged branch.
3. **Follow the roadmap.** Before starting any feature work, check `.planning/roadmap.md` if it exists. Only build what is scoped in the roadmap. Do not skip phases or implement out-of-order.

## Branch Naming

```
claude/<zone>/<short-description>
```

Examples:
```
claude/runtime/session-compaction-fix
claude/cli/improve-tui-streaming
claude/mcp/harden-lifecycle-state-machine
```

CI already runs on all `claude/**` branches.

## Early Branch Push — Signal Your Work In Progress

**Push your branch to GitHub as soon as you start working on a feature.** This prevents duplicate work across parallel agents or developers.

### How

```bash
# 1. Create and switch to your branch
git checkout -b claude/<zone>/<short-description>

# 2. Push immediately with a WIP marker commit
git commit --allow-empty -m "chore(<scope>): WIP — <short description>"
git push -u origin claude/<zone>/<short-description>
```

### Draft PR

Open a **Draft PR** as soon as you push:

```bash
gh pr create --draft --title "[WIP] feat(<scope>): <description>" \
  --body "Work in progress — do not review yet."
```

Convert to ready when you pass the pre-PR checklist.

## Parallel Development — Two Developer Roles

Two tastecode developer roles may contribute to the project simultaneously. To avoid conflicts when creating PRs, follow these coordination rules.

### Zone Ownership

Each developer should claim ownership of a **zone** (a logical area of the codebase) before starting work. Zones are defined by the `<zone>` segment in the branch naming convention (`claude/<zone>/<short-description>`).

**Common zones:**
- `runtime` — core engine, conversation loop, session management
- `cli` — CLI frontend, TUI, command dispatch
- `api` — LLM provider abstraction, provider routing
- `mcp` — MCP server lifecycle, stdio transport
- `tools` — utility tools (bash, file ops, web fetch)
- `plugins` — plugin system, lifecycle hooks
- `telemetry` — tracing, session telemetry
- `go` — Go migration work
- `infra` — CI, config, documentation

**Rules:**
1. **One zone, one owner at a time.** If Developer A is working in `runtime`, Developer B should pick a different zone (e.g., `cli`, `api`, `mcp`).
2. **Check for active work before claiming a zone.** Look for open Draft PRs or branches matching `claude/<zone>/*` before starting work in that zone.
3. **Cross-zone changes require coordination.** If a task requires touching files in another developer's zone, communicate and agree on the split before proceeding.

### Conflict Avoidance

1. **Rebase before pushing.** Always rebase your branch onto the latest `main` before pushing and before marking a PR as ready:
   ```bash
   git fetch origin
   git rebase origin/main
   git push --force-with-lease
   ```
2. **Rebase before merging.** When your PR is approved, rebase onto `main` one final time and merge with `--no-ff` to preserve the feature branch in history:
   ```bash
   git fetch origin
   git rebase origin/main
   git push --force-with-lease
   # Then merge via GitHub with "Create a merge commit"
   ```
3. **Small, focused PRs.** Keep each PR scoped to a single zone and a single logical change. Smaller PRs are easier to review and less likely to conflict.
4. **Merge frequently.** Don't let PRs sit open for long. The longer a branch diverges from `main`, the higher the chance of conflicts.

### PR Coordination

1. **Review each other's PRs.** When one developer opens a PR, the other should review it. This catches cross-zone issues early.
2. **No self-merge.** A PR requires approval from the other developer (or a maintainer) before merging.
3. **If a conflict arises during review**, the PR author resolves it — not the reviewer.
4. **If both developers need to merge at the same time**, merge the smaller/less risky PR first, then rebase the other.

### Example Parallel Workflow

```
Developer A                          Developer B
-----------                          -----------
1. Claims "runtime" zone             1. Claims "cli" zone
2. git checkout -b                   2. git checkout -b
   claude/runtime/fix-compaction         claude/cli/improve-streaming
3. Pushes WIP + Draft PR             3. Pushes WIP + Draft PR
4. Works on runtime changes          4. Works on CLI changes
5. Marks PR ready                    5. Reviews A's PR
6. Reviews B's PR                    6. Marks PR ready
7. Merges B's PR (no conflict)      7. Merges A's PR (no conflict)
```

## Working Agreement

- Prefer small, reviewable changes.
- Keep generated bootstrap files aligned with actual repo workflows.
- The CLI (`rusty-claude-cli`) is intentionally thin — all business logic lives in `runtime`. When changing behavior, update both the runtime and any corresponding CLI/commands layer.
- Session persistence uses JSONL format (append-only). Atomic writes via temp-file + rename prevent corruption.
- MCP servers use a hardened lifecycle state machine with degraded mode reporting — if some servers fail, working ones continue operating.

## Key Architecture Notes

### Conversation Loop
The `ConversationRuntime<C, T>` struct drives the main loop: user input → API call → tool execution (with permission checks + hooks) → auto-compaction check → return result. Parameterized over `ApiClient` and `ToolExecutor` traits for testability.

### Session Compaction
Sessions compact when cumulative input tokens exceed a configurable threshold (default 6K estimated). The compactor:
- Preserves the recent tail (8 messages by default)
- Merges summaries across multiple compactions (`Previously compacted context` + `Newly compacted context`)
- Avoids splitting assistant(ToolUse)/user(ToolResult) pairs at the boundary to prevent 400 errors on OpenAI-compat providers

### Provider Routing
Automatic based on model name prefix: Anthropic (native format), xAI/OpenAI/DashScope (OpenAI-compatible wire format). Model-specific handling is centralized in `api/providers/openai_compat.rs`.

### MCP Lifecycle
Servers are lazily spawned, cached between calls, and auto-recovered on transport errors. Uses JSON-RPC Content-Length framing over stdio.

## Go Migration — Rust to Go Porting Guide

TasteCode is being migrated from Rust to Go. The Go codebase lives in `go/internal/` and mirrors the Rust crate structure under `rust/crates/`.

### Source of Truth for Remaining Work

**Always read `go/MIGRATION_REMAINING.md` before starting any migration task.** This document tracks:
- All remaining Rust files that need porting (37 files across 4 priority tiers)
- Key types and functions to port with Go signatures
- Dependencies between modules and recommended porting order
- Priority classification: P0 (Core Runtime), P1 (MCP Stack), P2 (API Providers), P3/P4 (CLI/TUI + Utilities)

### Migration Rules

1. **Read the Rust source first.** Before writing any Go code, read the corresponding `rust/` file to understand the full API surface, edge cases, and error handling patterns.
2. **Adapt idioms, don't transcribe.** Use Go conventions: `encoding/json` over custom types where possible, interfaces over trait objects, channels for streaming, `(result, error)` tuples for errors.
3. **Update `go/MIGRATION_REMAINING.md` after completing any feature.** When a Rust file is fully ported to Go:
   - Mark the entry as completed (add `[DONE]` prefix or remove from remaining list)
   - Update the summary table counts (Go files, lines, delta)
   - Note any deviations from the original design if applicable
4. **Verify the build after each change.** Run `cd go/ && go build ./...` to ensure no compilation errors are introduced.
5. **Follow the dependency graph.** Port in order: MCP types → stdio transport → API providers → config/prompt builder → compaction → remaining modules.

### Directory Mapping

```
rust/crates/runtime/src/  →  go/internal/runtime/
rust/crates/api/src/      →  go/internal/api/
rust/crates/rusty-claude-cli/src/  →  go/internal/cli/
rust/crates/tools/src/    →  go/internal/tools/
```

### Verification Commands

Run from the workspace root:

```bash
cd go/
go build ./...             # Full build check
go vet ./...               # Static analysis
go test ./...              # All tests (as they are written)
```

## Testing Strategy

- **Unit tests**: Inline `#[cfg(test)]` modules throughout all crates
- **Integration tests**: `rust/crates/*/tests/` directories
- **Mock services**: `mock-anthropic-service` for deterministic testing without real API calls
- Every module has comprehensive test coverage including session persistence, policy evaluation, MCP lifecycle, config merging, and slash command parsing

## Security Model

Three permission modes: `ReadOnly`, `WorkspaceWrite`, `DangerFullAccess`. Hooks can override permissions. Bash commands go through validation for dangerous patterns. Sandbox isolation available on Linux (falls back to filesystem mode on macOS).

---

*Updated: 2026-04-20*
