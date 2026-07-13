# TasteCode

Copyright © 2025 AutoByTaste Corporation. All rights reserved.

This project is proprietary commercial software licensed under the TasteCode Commercial License - see the [LICENSE](LICENSE) file for details.
Unauthorized copying, modification, distribution, hosting, resale, commercial use, or use of this software and its source code is strictly prohibited except as expressly authorized in writing by AutoByTaste Corporation.

<p align="center">
  <a href="https://github.com/autobytaste-lab/taste-code">autobytaste-lab/taste-code</a>
  ·
  <a href="./go/README.md">Go runtime</a>
  ·
  <a href="./clients/flutter/tastecode_ui/README.md">Flutter macOS UI</a>
  ·
  <a href="./clients/flutter/tastecode_ios/README.md">Flutter iOS UI</a>
  ·
  <a href="./go/docs/flutter-mac-mobile-runtime-architecture.md">Runtime architecture</a>
</p>

TasteCode is an AI coding assistant workspace built around a Go runtime and
separate Flutter desktop and iOS clients. The Go runtime provides the command-line REPL,
one-shot prompt execution, session persistence, provider routing, tool execution,
local runtime APIs, and project-scoped gateway APIs. The Flutter client connects
to the same runtime API to provide a graphical chat, project sidebar, review
panel, terminal panel, and AutoByTaste workflow controls.

This repository contains the active implementation for:

- `go/` — the TasteCode Go CLI, TUI, runtime API, gateway, tools, plugins,
  sessions, provider clients, and tests.
- `clients/flutter/tastecode_ui/` — the Flutter macOS desktop client.
- `clients/flutter/tastecode_ios/` — the standalone Flutter iOS client.
- `go/README.md`, `go/docs/`, `docs/`, and
  `clients/flutter/*/README.md` — runtime, architecture, product, and client
  setup documentation.

## What TasteCode does

- **Interactive coding REPL** — start a terminal UI with streamed assistant
  responses, tool events, status, and session state.
- **One-shot prompts** — run a single prompt from the CLI for scripting or quick
  questions.
- **Flutter clients** — run `tastecode web` for the local runtime API and
  connect the Flutter desktop or iOS UI to it.
- **Session persistence** — save and resume conversations from `.tastecode/`
  session data.
- **Provider routing** — use Anthropic, OpenAI-compatible endpoints, xAI, or
  DashScope through the Go provider layer.
- **Built-in tools** — shell commands including Windows PowerShell/cmd, file
  read/write/edit, glob/grep search, web fetch/search, notebook editing, LSP
  queries, MCP, plugins, skills, agents, todos, cron tasks, remote triggers,
  and Railway helpers.
- **Team Agents** — split larger objectives into persisted parallel agent lanes
  with routing metadata, optional worktree isolation, and workforce status. See
  [`docs/team-agent.md`](./docs/team-agent.md).
- **Project-aware workflows** — git context, workspace files, review panels,
  markdown artifact tabs, local gateway project APIs, and project-scoped
  AutoByTaste workflow state.
- **Doctor diagnostics** — local health checks plus stored tool-error sessions,
  grouped issue summaries, generated `BUG_REPORT.md` files, and guided `--fix`
  flows from both the CLI and REPL slash command.
- **Safety controls** — permission modes, policy checks, gateway authentication,
  audit events, and tool execution boundaries.

## Quick start

```bash
# Clone and enter the Go runtime
git clone https://github.com/autobytaste-lab/taste-code
cd taste-code/go

# Build the CLI
go build ./cmd/tastecode

# Configure at least one provider key in ~/.tastecode/settings.json, for example:
# {"providers":{"anthropic":{"apiKey":"sk-ant-..."}}}

# Run diagnostics
./tastecode doctor

# Start the interactive REPL
./tastecode

# Or run a one-shot prompt
./tastecode prompt "summarize this repository"
```

## Run the Flutter clients

Start the local Go runtime API:

```bash
cd go
go run ./cmd/tastecode web --host 127.0.0.1 --port 8765
```

In another terminal, run the macOS Flutter client:

```bash
cd clients/flutter/tastecode_ui
flutter pub get
flutter run -d macos --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

To run the iOS client, use the separate package:

```bash
cd clients/flutter/tastecode_ios
flutter pub get
flutter run -d ios --dart-define=TASTECODE_API_BASE=http://127.0.0.1:8765
```

The macOS UI includes a central chat, project/session sidebar, right-side review
and AutoByTaste panels, and a bottom terminal panel. The iOS UI owns the mobile
pairing flow, APNs push bridge, and iPhone/iPad runner.

## Run the local monitor with Prometheus

Start the monitor coordinator:

```bash
export TASTECODE_MONITOR_TOKEN=tastecode-local-monitor
cd go
go run ./cmd/tastecode monitor --host 127.0.0.1 --port 8775 --token "$TASTECODE_MONITOR_TOKEN"
```

From the repository root, start Prometheus and Grafana:

```bash
docker compose -f deploy/monitor/prometheus.compose.yml up -d
```

Prometheus listens on `http://127.0.0.1:9090`; Grafana listens on
`http://127.0.0.1:3000` with `admin` / `tastecode-local-monitor`. Prometheus
scrapes the authenticated TasteCode monitor metrics endpoint. See
[`deploy/monitor/README.md`](./deploy/monitor/README.md) for runtime-agent
config and token notes.

## Common CLI commands

| Command | Description |
|---|---|
| `help` / `--help` | Show command help |
| `version` | Print the current CLI version |
| `doctor [session-id]` | Run runtime diagnostics, list/inspect stored tool-error sessions, and generate `BUG_REPORT.md` |
| `doctor --fix [session-id|all]` | Start guided doctor auto-fix for one diagnostics session or all sessions with approval |
| `repl [model] [theme]` | Start the interactive REPL |
| `web [--host HOST] [--port PORT] [--open]` | Start the local runtime API for Flutter clients |
| `prompt "message"` | Run a single non-interactive prompt |
| `resume <session-path>` | Resume a saved session |
| `export <ref> [output]` | Export a conversation |
| `status [model] [mode]` | Display model, provider, permission, and runtime status |
| `sandbox` | Show sandbox availability |
| `init [path]` | Initialize configuration |
| `state` | Read `.tastecode/worker-state.json` |

REPL slash commands include matching doctor workflows: `/doctor [session-id]`
lists or inspects stored tool-error diagnostics, while `/doctor --fix [session-id|all]`
starts guided repair flows.

## Repository layout

```text
.
├── README.md                         # Project overview
├── Makefile                          # Root verification/build helpers
├── server.sh                         # Convenience launcher for the Flutter runtime setup
├── go/                               # Go runtime, CLI, TUI, gateway, API, tools, tests
│   ├── cmd/tastecode/                # CLI entry point
│   ├── internal/                     # Runtime packages
│   ├── plugins/                      # Bundled project plugins
│   └── docs/                         # Runtime and architecture docs
└── clients/flutter/
    ├── tastecode_ui/                 # Flutter macOS desktop client source and tests
    └── tastecode_ios/                # Flutter iOS client source, tests, and native runner
```

## Go runtime overview

The Go implementation is organized around these main packages:

- `cmd/tastecode` — CLI entry point, command dispatch, REPL and runtime API startup.
- `internal/runtime` — conversation turns, tool execution, permissions, and
  runtime state.
- `internal/api` — LLM provider clients and streaming response parsing.
- `internal/tui` — terminal UI rendering and interaction.
- `internal/webui` — local runtime API bridge for Flutter clients.
- `internal/gateway` — project-scoped local gateway APIs, authentication,
  repository storage, audit events, and AutoByTaste workflow endpoints.
- `internal/session` — session persistence and resume flows.
- `internal/tools` — built-in tool implementations.
- `internal/mcp`, `internal/plugin`, `internal/skills`, and `plugins/` —
  extension and workflow surfaces.

For a fuller package map, see [`go/README.md`](./go/README.md).

## Flutter client overview

The macOS Flutter client lives in `clients/flutter/tastecode_ui`. It talks to
the Go runtime started by `tastecode web` and provides:

- streamed chat with tool/event rendering,
- project and saved-session sidebar,
- diff/todo/markdown review panel with fallback totals from raw diffs,
- terminal sessions,
- provider and model controls,
- AutoByTaste mode with project-scoped workflow state and live gateway updates.

See [`clients/flutter/tastecode_ui/README.md`](./clients/flutter/tastecode_ui/README.md)
for macOS setup. The standalone iOS app lives in
[`clients/flutter/tastecode_ios`](./clients/flutter/tastecode_ios/README.md).

## Authentication and providers

TasteCode reads runtime-behavior overrides from environment variables. Put
workspace-local Go runtime values in `go/.env`, and keep the shareable variable
list in `go/.env.example`. Plugin-specific local values should stay in that
plugin's own `.env`, next to its `.env.example`.

Keep LLM provider credentials, provider API URLs, provider definitions, model
registry entries, active provider/model selection, and agent routing in
`/Users/dev/.tastecode/settings.json`.

| Provider | User settings keys |
|---|---|
| Anthropic | `providers.anthropic.apiKey`, `providers.anthropic.baseURL` |
| OpenAI-compatible | `providers.openai.apiKey`, `providers.openai.baseURL` |
| DeepSeek | `providers.deepseek.apiKey`, `providers.deepseek.baseURL` |
| xAI | `providers.xai.apiKey`, `providers.xai.baseURL` |
| DashScope | `providers.dashscope.apiKey`, `providers.dashscope.baseURL` |
| Z.ai | `providers.zai.apiKey`, `providers.zai.baseURL` |
| vMLX/local | `providers.vmlx.baseURL` or `providers.local.baseURL` |

Model aliases and provider routing are implemented in the Go runtime. Any model
name that is not an alias is passed through to the selected provider.

## Verification

Run the repository checks before shipping changes:

```bash
make check
make build
```

Build specific release artifacts when needed:

```bash
make build-go
make build-flutter-macos
make build-flutter-macos-dmg
```

Runtime-specific checks:

```bash
cd go
go test ./...

cd ../clients/flutter/tastecode_ui
flutter test

cd ../tastecode_ios
flutter test
```

## Documentation

| File | Purpose |
|---|---|
| [`go/README.md`](./go/README.md) | Go runtime architecture and operational notes |
| [`go/docs/architecture.md`](./go/docs/architecture.md) | Go system architecture |
| [`go/docs/runtime-architecture-diagram.md`](./go/docs/runtime-architecture-diagram.md) | Go runtime architecture diagrams |
| [`go/docs/flutter-mac-mobile-runtime-architecture.md`](./go/docs/flutter-mac-mobile-runtime-architecture.md) | Flutter/runtime communication architecture |
| [`clients/flutter/tastecode_ui/README.md`](./clients/flutter/tastecode_ui/README.md) | Flutter macOS client setup |
| [`clients/flutter/tastecode_ios/README.md`](./clients/flutter/tastecode_ios/README.md) | Flutter iOS client setup |

## Doctor diagnostics

`tastecode doctor` reports local runtime health and scans stored tool-error
diagnostics from user and workspace roots. By default it looks under:

- `~/.tastecode/doctor/<session-id>/`
- `<workspace>/.tastecode/diagnostics/<session-id>/`
- `<workspace>/.tastecode/doctor/<session-id>/` for legacy workspace artifacts

Each diagnostics session can contain `events.jsonl`, grouped `issues.json`,
`notifications.jsonl`, `fix_status.json`, and a concise generated
`BUG_REPORT.md`. The bug report is refreshed when failures are recorded or when
a doctor command inspects a session, and it intentionally omits raw tool input
and output unless an operator opens the raw events file. Use:

```bash
tastecode doctor
tastecode doctor <session-id>
tastecode doctor --fix <session-id>
tastecode doctor --fix all
```

Inside the interactive REPL, the same workflows are available as `/doctor`,
`/doctor <session-id>`, and `/doctor --fix [session-id|all]`.

## Versions

| Implementation | Version | Status |
|---|---|---|
| Go runtime | `v0.1.3` | Active |
| Flutter UI | `0.1.3` | Active |
