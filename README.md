# TasteCode

<p align="center">
  <a href="https://github.com/ultraworkers/tastecode">ultraworkers/tastecode</a>
  ·
  <a href="./USAGE.md">Usage</a>
  ·
  <a href="./rust/README.md">Rust workspace</a>
  ·
  <a href="./go/cmd/tastecode/doc.go">Go implementation</a>
  ·
  <a href="./PARITY.md">Parity</a>
  ·
  <a href="./ROADMAP.md">Roadmap</a>
  ·
  <a href="https://discord.gg/5TUQKqFWd">UltraWorkers Discord</a>
</p>

<p align="center">
  <img src="assets/tastecode-hero.jpeg" alt="TasteCode" width="300" />
</p>

**TasteCode is a CLI agent harness for autonomous coding workflows.** It provides an interactive REPL, one-shot prompts, session persistence, multi-provider support (Anthropic, OpenAI-compatible, xAI, DashScope), and a rich tool system — all designed to be both human-friendly and machine-consumable.

Available in **Rust** (stable) and **Go** (v0.1.0).

> [!TIP]
> Start with [`USAGE.md`](./USAGE.md) for build instructions, auth setup, CLI commands, session management, and provider configuration. Run `tastecode doctor` as your first health check after building. See [`rust/README.md`](./rust/README.md) for the Rust workspace layout or scroll down for the Go implementation.

## What it does

- **Interactive REPL and desktop UI** — full TUI plus a Flutter client backed by the same streamed runtime API
- **One-shot prompts** — run `tastecode prompt "explain this"` without entering the REPL
- **Session persistence** — resume conversations across restarts via `.tastecode/sessions/`
- **Multi-provider support** — Anthropic (direct), OpenAI-compatible, xAI, DashScope, Ollama, and any OpenAI wire-format endpoint
- **Rich tool system** — bash, file read/write/edit, grep, glob, web search/fetch, agents, todo tracking, notebook editing, MCP, skills, plugins, PDF extraction, LSP queries
- **Structured output** — `--output-format json` for scripting and automation across all CLI surfaces
- **Slash commands** — `/status`, `/cost`, `/compact`, `/commit`, `/mcp`, `/skills`, `/agents`, `/doctor`, `/plugin`, `/cron`, and more
- **Worker lifecycle management** — explicit state machine (`Spawning → TrustRequired → ReadyForPrompt → Running → Finished/Failed`) with auto-recovery
- **Lane events & task packets** — typed structured events for autonomous orchestration (clawhip integration)
- **Codebase scanning** — intelligent context building from project structure
- **Git-aware workflows** — automatic git context injection, commit helpers, and stale branch detection
- **Context compaction** — smart conversation summarization with configurable thresholds
- **Policy engine** — permission modes (safe/allow/deny) for tool execution control
- **Telemetry & tracing** — usage tracking, prompt cache telemetry, distributed tracing support
- **Cron scheduling** — recurring background tasks
- **Remote triggers** — webhook integration and remote action dispatching
- **OAuth authentication** — bearer token support alongside API keys

## Quick start (Rust)

```bash
# 1. Clone and build
git clone https://github.com/ultraworkers/tastecode
cd tastecode/rust
cargo build --workspace

# 2. Set your API key
export ANTHROPIC_API_KEY="sk-ant-..."

# 3. Verify everything is wired correctly
./target/debug/tastecode doctor

# 4. Run a prompt
./target/debug/tastecode prompt "say hello"
```

> [!NOTE]
> **Windows (PowerShell):** the binary is `tastecode.exe`. Use `.\target\debug\tastecode.exe` or run `cargo run -- prompt "say hello"` to skip path lookup.

### Interactive REPL

```bash
cd rust
./target/debug/tastecode
# then type commands like: /status, /cost, /compact, /doctor
```

### JSON output for automation

```bash
./target/debug/tastecode --output-format json prompt "summarize src/main.rs"
./target/debug/tastecode --output-format json status
./target/debug/tastecode --output-format json sandbox
```

## Quick start (Go) — v0.1.0

```bash
# 1. Clone and build
git clone https://github.com/ultraworkers/tastecode
cd tastecode/go
go build ./cmd/tastecode

# 2. Set your API key
export ANTHROPIC_API_KEY="sk-ant-..."

# 3. Run a prompt
./tastecode-go prompt "say hello"
```

### Go CLI commands

| Command | Description |
|---|---|
| `help` / `--help` | Show available commands and options |
| `version` | Print the current version (`0.1.0`) |
| `status [model] [mode]` | Display model, permission mode, provider status |
| `sandbox` | Show sandbox availability |
| `doctor` | Run diagnostics and health checks |
| `acp` | ACP/Zed integration discoverability status |
| `state` | Read `.tastecode/worker-state.json` |
| `init [path]` | Initialize a new config directory |
| `repl [model] [theme]` | Start the interactive REPL with optional model and theme overrides |
| `web [--host HOST] [--port PORT] [--open]` | Start the local runtime API and browser UI used by the Flutter client |
| `prompt "message"` | Run a single-prompt turn (non-interactive) |
| `resume <session-path>` | Resume an existing session from `.tastecode/sessions/` |
| `export <ref> [output]` | Export a conversation to JSON or text |
| `help <topic>` | Show detailed help for a specific topic (e.g. `config`, `sessions`) |

### Go architecture

The Go implementation is organized into focused internal packages:

```
go/
├── cmd/tastecode/          # CLI entry point, arg parsing, dispatch
├── internal/
│   ├── api/                # LLM provider clients (Anthropic, OpenAI-compatible)
│   ├── cli/                # Argument parsing and help rendering
│   ├── commands/           # Slash-command handlers (/status, /cost, etc.)
│   ├── compact/            # Context compaction with threshold-based summarization
│   ├── config/             # Configuration loading, validation, JSON utilities
│   ├── cron/               # Recurring scheduled tasks
│   ├── git/                # Git context injection and commit helpers
│   ├── lsp/                # Language Server Protocol integration
│   ├── mcp/                # Model Context Protocol client lifecycle
│   ├── oauth/              # OAuth/bearer token authentication
│   ├── plugin/ & plugins/  # Plugin system with registry
│   ├── policy/             # Permission mode enforcement (safe/allow/deny)
│   ├── prompt/             # Prompt building and template management
│   ├── recovery/           # Error recipes and auto-recovery strategies
│   ├── registry/           # Centralized component registration
│   ├── remote/             # Remote triggers and webhook dispatching
│   ├── runtime/            # Conversation orchestration, tool execution, trust gates
│   ├── session/            # Session persistence and resumption
│   ├── telemetry/          # Usage tracking and metrics collection
│   ├── tools/              # Built-in tool implementations (bash, file ops, web search/fetch,
│   │                        # agents, skills, LSP, notebook editing, PDF extraction)
│   ├── tracing/            # Distributed tracing support
│   ├── tui/                # Terminal UI — REPL, streaming renderer, diff viewer,
│   │                        # session picker, status bar, theme system
│   ├── webui/              # Local HTTP runtime API and browser UI bridge
│   └── types/              # Core type definitions (events, messages, usage, cache)
└── go.mod
```

### Go TUI features

The Go REPL includes a full terminal UI built with [Bubble Tea](https://github.com/charmbracelet/bubbletea):

- **Streaming text output** — real-time token-by-token display with animated bullet indicators
- **Tool call rendering** — collapsible tool blocks showing name, input, and output
- **Diff viewer** — side-by-side diff visualization for file edits
- **Session picker** — navigate between active sessions in the REPL
- **Status bar** — persistent footer with model info, token usage, and permission mode
- **Gradient header** — branded header with configurable themes
- **Search & pager** — full-screen text search with scrollable results
- **Thinking indicator** — visual feedback during tool execution delays
- **Short stream mode** — optimized rendering for brief responses

### Flutter desktop UI

The Flutter client lives in `clients/flutter/tastecode_ui` and connects to the
Go runtime started by `tastecode web`.

```bash
# terminal 1
cd go
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765

# terminal 2
cd clients/flutter/tastecode_ui
flutter pub get
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

The same client source can target macOS, Windows, Linux, Chrome, Android, and
iOS once Flutter platform folders are generated.

## Authentication

TasteCode uses API keys — no subscription login required.

| Credential | Env var | Provider |
|---|---|---|
| Anthropic API key (`sk-ant-*`) | `ANTHROPIC_API_KEY` | Anthropic (direct) |
| OAuth bearer token | `ANTHROPIC_AUTH_TOKEN` | Anthropic (bearer) |
| OpenAI / OpenRouter key | `OPENAI_API_KEY` + `OPENAI_BASE_URL` | OpenAI-compatible |
| xAI key | `XAI_API_KEY` | xAI |
| DashScope key | `DASHSCOPE_API_KEY` | Alibaba DashScope |

**Model-name prefix routing:** Prefix your model name with the provider to select it regardless of which env vars are set:
- `--model openai/gpt-4.1-mini` → OpenAI-compatible (OpenRouter, Ollama, etc.)
- `--model grok-3` → xAI
- `--model qwen-plus` → DashScope

## Providers & Models

| Provider | Protocol | Auth env var(s) | Default base URL |
|---|---|---|---|
| **Anthropic** | Messages API | `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN` | `https://api.anthropic.com` |
| **xAI** | OpenAI-compatible | `XAI_API_KEY` | `https://api.x.ai/v1` |
| **OpenAI-compatible** | Chat Completions | `OPENAI_API_KEY` | `https://api.openai.com/v1` |
| **DashScope** (Alibaba) | OpenAI-compatible | `DASHSCOPE_API_KEY` | `dashscope.aliyuncs.com/compatible-mode/v1` |

### Built-in model aliases

| Alias | Resolves to | Provider |
|---|---|---|
| `opus` | `claude-opus-4-6` | Anthropic |
| `sonnet` | `claude-sonnet-4-6` | Anthropic |
| `haiku` | `claude-haiku-4-5-20251213` | Anthropic |
| `grok` / `grok-3` | `grok-3` | xAI |
| `grok-mini` / `grok-3-mini` | `grok-3-mini` | xAI |

Any model name not matching an alias is passed through verbatim — use this for OpenRouter slugs (`openai/gpt-4.1-mini`), Ollama tags (`llama3.2`), or full Anthropic IDs (`claude-sonnet-4-20250514`).

## Documentation

| File | Purpose |
|---|---|
| [`USAGE.md`](./USAGE.md) | Build, auth, CLI commands, sessions, config, providers, mock harness |
| [`rust/README.md`](./rust/README.md) | Crate map, features, workspace layout, model aliases |
| [`go/cmd/tastecode/doc.go`](./go/cmd/tastecode/doc.go) | Go implementation entry point documentation |
| [`PARITY.md`](./PARITY.md) | Rust-port parity status and migration notes |
| [`ROADMAP.md`](./ROADMAP.md) | Active roadmap, clawability goals, immediate backlog |
| [`PHILOSOPHY.md`](./PHILOSOPHY.md) | Project intent — autonomous development via coordinated agents |
| [`docs/architecture.md`](./docs/architecture.md) | System architecture overview |
| [`docs/PERFORMANCE.md`](./docs/PERFORMANCE.md) | Context window growth, compaction, and performance tuning |
| [`docs/container.md`](./docs/container.md) | Docker/Podman container workflow |

## Ecosystem

TasteCode is part of the UltraWorkers toolchain:

- **[clawhip](https://github.com/Yeachan-Heo/clawhip)** — event and notification router for agent coordination
- **[oh-my-codex (OmX)](https://github.com/Yeachan-Heo/oh-my-codex)** — workflow layer: planning modes, parallel multi-agent execution, verification loops
- **[oh-my-openagent (OmO)](https://github.com/code-yeongyu/oh-my-openagent)** — multi-agent coordination: planning, handoffs, disagreement resolution

## Verification

### Rust
```bash
cd rust
cargo test --workspace
cargo fmt --all --check
cargo clippy --workspace --all-targets -- -D warnings
```

### Go
```bash
cd go
go test ./...
go vet ./...
gofmt -w .
```

## Versions

| Implementation | Version | Status |
|---|---|---|
| **Rust** | latest (main) | Stable — production-ready |
| **Go** | `v0.1.0` ([tag](https://github.com/ultraworkers/tastecode/releases/tag/v0.1.0)) | Alpha — initial release, feature-complete core with TUI REPL |

## Ownership / affiliation disclaimer

- This repository does **not** claim ownership of the original Claude Code source material.
- This repository is **not affiliated with, endorsed by, or maintained by Anthropic**.
