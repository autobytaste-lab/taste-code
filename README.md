# TasteCode

<p align="center">
  <a href="https://github.com/autobytaste-lab/taste-code">autobytaste-lab/taste-code</a>
  ·
  <a href="./USAGE.md">Usage</a>
  ·
  <a href="./go/README.md">Go runtime</a>
  ·
  <a href="./clients/flutter/tastecode_ui/README.md">Flutter UI</a>
  ·
  <a href="./go/docs/flutter-mac-mobile-runtime-architecture.md">Runtime architecture</a>
</p>

<p align="center">
  <img src="assets/tastecode-hero.jpeg" alt="TasteCode" width="300" />
</p>

TasteCode is an AI coding assistant workspace built around a Go runtime and a
Flutter desktop/mobile client. The Go runtime provides the command-line REPL,
one-shot prompt execution, session persistence, provider routing, tool execution,
local runtime APIs, and project-scoped gateway APIs. The Flutter client connects
to the same runtime API to provide a graphical chat, project sidebar, review
panel, terminal panel, and Superpower workflow controls.

This repository contains the active implementation for:

- `go/` — the TasteCode Go CLI, TUI, web runtime API, gateway, tools, plugins,
  sessions, provider clients, and tests.
- `clients/flutter/tastecode_ui/` — the Flutter client for macOS, web, and other
  Flutter-supported platforms.
- `USAGE.md`, `go/docs/`, and `clients/flutter/tastecode_ui/README.md` — usage,
  architecture, and client setup documentation.

## What TasteCode does

- **Interactive coding REPL** — start a terminal UI with streamed assistant
  responses, tool events, status, and session state.
- **One-shot prompts** — run a single prompt from the CLI for scripting or quick
  questions.
- **Browser and Flutter clients** — run `tastecode web` for the local runtime API
  and connect the Flutter UI to it.
- **Session persistence** — save and resume conversations from `.tastecode/`
  session data.
- **Provider routing** — use Anthropic, OpenAI-compatible endpoints, xAI, or
  DashScope through the Go provider layer.
- **Built-in tools** — shell commands, file read/write/edit, glob/grep search,
  web fetch/search, notebook editing, LSP queries, MCP, plugins, skills, agents,
  todos, cron tasks, remote triggers, and Railway helpers.
- **Project-aware workflows** — git context, workspace files, review panels,
  markdown artifact tabs, local gateway project APIs, and project-scoped
  Superpower workflow state.
- **Safety controls** — permission modes, policy checks, gateway authentication,
  audit events, and tool execution boundaries.

## Quick start

```bash
# Clone and enter the Go runtime
git clone https://github.com/autobytaste-lab/taste-code
cd taste-code/go

# Build the CLI
go build ./cmd/tastecode

# Configure at least one provider key, for example Anthropic
export ANTHROPIC_API_KEY="sk-ant-..."

# Run diagnostics
./tastecode doctor

# Start the interactive REPL
./tastecode

# Or run a one-shot prompt
./tastecode prompt "summarize this repository"
```

## Run the Flutter UI

Start the local Go runtime API:

```bash
cd go
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765
```

In another terminal, run the Flutter client:

```bash
cd clients/flutter/tastecode_ui
flutter pub get
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

The Flutter UI includes a central chat, project/session sidebar, right-side
review and Superpower panels, and a bottom terminal panel.

## Common CLI commands

| Command | Description |
|---|---|
| `help` / `--help` | Show command help |
| `version` | Print the current CLI version |
| `doctor` | Run runtime diagnostics and health checks |
| `repl [model] [theme]` | Start the interactive REPL |
| `web [--host HOST] [--port PORT] [--open]` | Start the local web/runtime API |
| `prompt "message"` | Run a single non-interactive prompt |
| `resume <session-path>` | Resume a saved session |
| `export <ref> [output]` | Export a conversation |
| `status [model] [mode]` | Display model, provider, permission, and runtime status |
| `sandbox` | Show sandbox availability |
| `init [path]` | Initialize configuration |
| `state` | Read `.tastecode/worker-state.json` |

## Repository layout

```text
.
├── README.md                         # Project overview
├── USAGE.md                          # User-facing usage guide
├── Makefile                          # Root verification/build helpers
├── server.sh                         # Convenience launcher for the Flutter runtime setup
├── go/                               # Go runtime, CLI, TUI, gateway, web API, tools, tests
│   ├── cmd/tastecode/                # CLI entry point
│   ├── internal/                     # Runtime packages
│   ├── plugins/                      # Bundled project plugins
│   └── docs/                         # Runtime and architecture docs
└── clients/flutter/tastecode_ui/     # Flutter client source and tests
```

## Go runtime overview

The Go implementation is organized around these main packages:

- `cmd/tastecode` — CLI entry point, command dispatch, REPL and web startup.
- `internal/runtime` — conversation turns, tool execution, permissions, and
  runtime state.
- `internal/api` — LLM provider clients and streaming response parsing.
- `internal/tui` — terminal UI rendering and interaction.
- `internal/webui` — local browser/runtime API bridge.
- `internal/gateway` — project-scoped local gateway APIs, authentication,
  repository storage, audit events, and Superpower workflow endpoints.
- `internal/session` — session persistence and resume flows.
- `internal/tools` — built-in tool implementations.
- `internal/mcp`, `internal/plugin`, `internal/skills`, and `plugins/` —
  extension and workflow surfaces.

For a fuller package map, see [`go/README.md`](./go/README.md).

## Flutter client overview

The Flutter client lives in `clients/flutter/tastecode_ui`. It talks to the Go
runtime started by `tastecode web` and provides:

- streamed chat with tool/event rendering,
- project and saved-session sidebar,
- diff/todo/markdown review panel,
- terminal sessions,
- provider and model controls,
- Superpower mode with project-scoped workflow state and live gateway updates.

See [`clients/flutter/tastecode_ui/README.md`](./clients/flutter/tastecode_ui/README.md)
for client-specific setup.

## Authentication and providers

TasteCode reads provider credentials from environment variables or configured
runtime settings.

| Provider | Env var(s) |
|---|---|
| Anthropic | `ANTHROPIC_API_KEY` or `ANTHROPIC_AUTH_TOKEN` |
| OpenAI-compatible | `OPENAI_API_KEY`, optionally `OPENAI_BASE_URL` |
| xAI | `XAI_API_KEY` |
| DashScope | `DASHSCOPE_API_KEY` |

Model aliases and provider routing are implemented in the Go runtime. Any model
name that is not an alias is passed through to the selected provider.

## Verification

Run the repository checks before shipping changes:

```bash
make check
make build
```

Runtime-specific checks:

```bash
cd go
go test ./...

cd ../clients/flutter/tastecode_ui
flutter test
```

## Documentation

| File | Purpose |
|---|---|
| [`USAGE.md`](./USAGE.md) | CLI and workflow usage |
| [`go/README.md`](./go/README.md) | Go runtime architecture and operational notes |
| [`go/docs/architecture.md`](./go/docs/architecture.md) | Go system architecture |
| [`go/docs/flutter-mac-mobile-runtime-architecture.md`](./go/docs/flutter-mac-mobile-runtime-architecture.md) | Flutter/runtime communication architecture |
| [`clients/flutter/tastecode_ui/README.md`](./clients/flutter/tastecode_ui/README.md) | Flutter client setup |

## Versions

| Implementation | Version | Status |
|---|---|---|
| Go runtime | `v0.1.0` | Active |
| Flutter UI | `0.1.0` | Active |
