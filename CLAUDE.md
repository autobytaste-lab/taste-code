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

## Testing Strategy

- **Unit tests**: Inline `#[cfg(test)]` modules throughout all crates
- **Integration tests**: `rust/crates/*/tests/` directories
- **Mock services**: `mock-anthropic-service` for deterministic testing without real API calls
- Every module has comprehensive test coverage including session persistence, policy evaluation, MCP lifecycle, config merging, and slash command parsing

## Security Model

Three permission modes: `ReadOnly`, `WorkspaceWrite`, `DangerFullAccess`. Hooks can override permissions. Bash commands go through validation for dangerous patterns. Sandbox isolation available on Linux (falls back to filesystem mode on macOS).

---

*Updated: 2026-04-20*
