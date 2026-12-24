<div align="center">

# TasteCode

**An AI-powered coding assistant workspace built around a fast Go runtime, interactive TUI, and cross-platform Flutter client.**

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](./LICENSE)
[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](./go/go.mod)
[![Flutter](https://img.shields.io/badge/Flutter-3.x-02569B?logo=flutter&logoColor=white)](./clients/flutter/tastecode_ui/pubspec.yaml)
[![Release](https://img.shields.io/github/v/release/autobytaste-lab/taste-code?sort=semver)](https://github.com/autobytaste-lab/taste-code/releases)
[![CI](https://github.com/autobytaste-lab/taste-code/actions/workflows/workspace-ci.yml/badge.svg)](https://github.com/autobytaste-lab/taste-code/actions/workflows/workspace-ci.yml)

[Features](#features) · [Quick Start](#quick-start) · [Flutter UI](#flutter-desktop-mobile--web-ui) · [CLI Reference](#cli-reference) · [Providers](#provider-configuration) · [Architecture](#architecture) · [Development](#development--verification)

</div>

---

TasteCode pairs a high-performance **Go runtime** (interactive terminal UI, one-shot CLI, local web/gateway API, session persistence, multi-provider routing, and tool execution) with a **Flutter client** for macOS, web, and mobile. Both interfaces connect to the same runtime engine so streaming turns, tool events, diff reviews, slash commands, and Superpower workflows stay completely in sync.

## Features

- **Interactive Terminal UI & Scriptable CLI** — Streamed responses, collapsible tool blocks, thinking trace toggle, session picker, pager, and one-shot `--output-format json` / `--compact` modes for automation.
- **Cross-Platform Flutter UI** — Unified chat, project/session sidebar, diff/todo/markdown review panel, integrated multi-session terminal drawer, and Superpower workflow controls.
- **Multi-Provider LLM Routing** — Native support for Anthropic, OpenAI-compatible APIs (OpenAI, OpenRouter, Ollama, vLLM), xAI, DashScope, and Codex/ChatGPT OAuth (`tastecode auth`).
- **Rich Built-In Tooling** — Shell execution with safety validation, file read/write/edit, glob/grep search, web fetch/search, notebook editing, LSP queries, knowledge graph, subagents, todos, cron tasks, and Railway helpers.
- **Extensible Architecture** — Model Context Protocol (MCP) server lifecycle management, custom skills, ACP/Zed editor integration (`tastecode acp` / `acpx`), and bundled plugins (`gsd`, `superpower`, `video`, `voice`).
- **Session Persistence & Context Control** — Append-only JSONL sessions under `.tastecode/sessions/`, instant resume (`--resume latest`), markdown export, and proactive context compaction.
- **Safety & Governance** — Configurable permission modes (`read-only`, `workspace-write`, `danger-full-access`), policy hooks, sandbox diagnostics, and gateway authentication.

## Architecture

```mermaid
flowchart LR
    TUI["Interactive TUI / CLI"] --> RT["TasteCode Go Runtime"]
    UI["Flutter UI (macOS / Web / Mobile)"] <-->|"HTTP + NDJSON / SSE"| WEB["Web & Local Gateway API"]
    WEB <--> RT
    RT <--> LLM["LLM Providers\n(Anthropic · OpenAI · xAI · DashScope · Local)"]
    RT <--> TOOLS["Built-In Tools · MCP · Skills · Plugins"]
    RT <--> SESS["Sessions & Workspace\n(.tastecode/)"]
```

## Quick Start

### Prerequisites

- **Go 1.24+** (for the CLI, TUI, and web runtime)
- **Flutter SDK (Dart 3.4+)** (optional, for the graphical UI)
- At least one configured LLM provider credential (or a local OpenAI-compatible server)

### Option 1: Install Script (macOS / Linux / WSL)

Build and install the `tastecode` binary into `~/.tastecode/bin` and configure your `PATH`:

```bash
git clone https://github.com/autobytaste-lab/taste-code.git
cd taste-code
./tui-install.sh --release
```

### Option 2: Build from Source

```bash
git clone https://github.com/autobytaste-lab/taste-code.git
cd taste-code/go
go build -o tastecode ./cmd/tastecode
```

### Run TasteCode

```bash
# Configure a provider key (Anthropic example)
export ANTHROPIC_API_KEY="sk-ant-..."

# Verify local environment, auth, tools, and sandbox
tastecode doctor

# Start the interactive TUI
tastecode

# Run a one-shot prompt
tastecode prompt "summarize this repository"

# Emit machine-readable JSON output
tastecode --output-format json prompt "list the main packages"

# Resume the most recent session
tastecode --resume latest
```

## Flutter Desktop, Mobile & Web UI

Start the local Go runtime API:

```bash
cd go
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765
```

In a second terminal, launch the Flutter client:

```bash
cd clients/flutter/tastecode_ui
flutter pub get

# macOS desktop
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765

# Web (Chrome)
flutter run -d chrome --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765

# Android emulator
flutter run -d android --dart-define=TASTECODE_API_BASE=http://10.0.2.2:8765
```

Convenience launcher scripts are also available at the repository root (macOS):

- `./server.sh` — Builds and starts the Go runtime API alongside the macOS Flutter app (supports `--host`, `--port`, `--tunnel`).
- `./client.sh` — Launches the macOS Flutter client against a running runtime.
- `./simulator.sh` — Runs the Flutter client on an iOS Simulator.

See [clients/flutter/tastecode_ui/README.md](./clients/flutter/tastecode_ui/README.md) for platform setup and runtime API endpoints.

## CLI Reference

### Subcommands

| Command | Description |
|---|---|
| `tastecode` | Start the interactive TUI REPL |
| `tastecode prompt "TEXT"` | Send a single non-interactive prompt and exit |
| `tastecode web [--host HOST] [--port PORT] [--open]` | Start the local web/runtime API server |
| `tastecode doctor` | Diagnose local auth, config, workspace, MCP, and sandbox health |
| `tastecode status` | Show current workspace, model, and runtime status snapshot |
| `tastecode sandbox` | Inspect sandbox isolation availability |
| `tastecode --resume [SESSION\|latest]` | Resume or inspect a saved session |
| `tastecode auth [status\|login\|refresh]` | Manage Codex/ChatGPT OAuth credentials |
| `tastecode acp [serve]` | ACP/Zed editor integration status and server |
| `tastecode acpx [doctor\|repl\|run]` | Run ACP-compatible agents through `acpx` |
| `tastecode version` / `help` | Print version or full CLI usage |

### Key Flags

- `--model MODEL` — Override the active model (e.g., `claude-sonnet-4-20250514`, `openai/gpt-4.1-mini`)
- `--output-format text|json` — Choose human-readable or JSON output in non-interactive mode
- `--compact` — Print only the final assistant text without tool call details
- `--permission-mode MODE` — Set `read-only`, `workspace-write`, or `danger-full-access`
- `--allowedTools TOOLS` — Restrict enabled tools (comma-separated)
- `--reasoning-effort low|medium|high` — Configure reasoning effort
- `--theme dark|light` — Set the TUI color theme

### Interactive Slash Commands

Inside the REPL, run `/help` to view all commands, including `/status`, `/compact`, `/clear`, `/cost`, `/diff`, `/session`, `/resume`, `/export`, `/config`, `/mcp`, `/plugin`, `/agents`, `/skills`, `/memory`, `/thinking`, `/expand`, `/history`, and `/doctor`.

## Provider Configuration

TasteCode automatically routes requests based on model prefix, base URL overrides, and configured credentials:

| Provider | Auth Env Var(s) | Optional Base URL Env Var |
|---|---|---|
| **Anthropic** | `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN` | `ANTHROPIC_BASE_URL` |
| **OpenAI / OpenAI-compatible** *(OpenRouter, Ollama, vLLM)* | `OPENAI_API_KEY` *(optional for local servers)* | `OPENAI_BASE_URL` |
| **xAI** | `XAI_API_KEY` | `XAI_BASE_URL` |
| **Alibaba DashScope** | `DASHSCOPE_API_KEY` | `DASHSCOPE_BASE_URL` |
| **Codex / ChatGPT OAuth** | Managed via `tastecode auth login` | — |

## Repository Layout

```text
.
├── go/                               # Go runtime, CLI, TUI, web/gateway API, tools, tests
│   ├── cmd/tastecode/                # CLI entry point
│   ├── internal/                     # Core runtime, API providers, TUI, gateway, MCP, tools
│   ├── plugins/                      # Bundled plugins (gsd, superpower, video, voice)
│   └── docs/                         # Architecture, workflow, and runtime documentation
├── clients/flutter/tastecode_ui/     # Cross-platform Flutter UI (macOS, iOS, web, mobile)
├── landing/tastecode/                # Static marketing landing page
├── Makefile                          # Unified verification and build targets
├── tui-install.sh                    # macOS / Linux / WSL binary installer
├── server.sh / client.sh / simulator.sh  # macOS desktop & iOS Simulator helpers
├── Containerfile                     # Go 1.24 container build definition
└── LICENSE                           # MIT License
```

## Development & Verification

Run repository checks from the root directory:

```bash
# Run all checks (scripts, Go, Flutter, landing page)
make check

# Targeted checks
make check-scripts
make check-go
make check-flutter
make check-landing

# Build the Go CLI binary
make build-go
```

## Documentation

| Document | Description |
|---|---|
| [go/README.md](./go/README.md) | Go runtime package map and operational guide |
| [go/docs/architecture.md](./go/docs/architecture.md) | Full Go system architecture |
| [go/docs/flutter-mac-mobile-runtime-architecture.md](./go/docs/flutter-mac-mobile-runtime-architecture.md) | Flutter ↔ Go runtime communication architecture |
| [go/docs/tastecode-ui-superpower-tutorial.md](./go/docs/tastecode-ui-superpower-tutorial.md) | Superpower workflow guide in the Flutter UI |
| [go/docs/gsd-tutorial.md](./go/docs/gsd-tutorial.md) | GSD workflow tutorial |
| [clients/flutter/tastecode_ui/README.md](./clients/flutter/tastecode_ui/README.md) | Flutter client setup and runtime API endpoints |
| [landing/tastecode/README.md](./landing/tastecode/README.md) | Landing page local development and checks |

## Contributing

Contributions are welcome! Please open a feature branch from `main`, run the relevant `make check-*` targets, and submit a pull request.

## License

TasteCode is released under the [MIT License](./LICENSE).
