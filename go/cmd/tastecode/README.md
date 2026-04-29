# TasteCode

TasteCode is an AI-powered terminal coding assistant built in Go. It provides both interactive REPL and one-shot non-interactive modes for pairing with LLMs to read files, run commands, edit code, manage sessions, and more — all from your terminal.

## Features

- **Interactive REPL** — Chat-driven coding workflow right in the terminal
- **Non-interactive mode** — Pass a single prompt on the command line and get results back
- **Session management** — Auto-save conversations to `.tastecode/sessions/`, resume anytime with `--resume`
- **Rich toolset** — Bash execution, file read/write/edit, glob & grep search, web fetch, MCP server integration, notebook editing, LSP code intelligence, and more
- **Sandbox isolation** — Secure execution boundaries for namespace, network, and filesystem access
- **Plugin & skill system** — Extend functionality with plugins and reusable skills
- **Model agnostic** — Override the active model at runtime with `--model`
- **ACP / Zed integration** — Editor-facing launch contract support

## Quick Start

```bash
# Interactive REPL
tastecode

# One-shot prompt
tastecode "summarize this repo"

# With a specific model and JSON output
tastecode --model claude-opus --output-format json "explain src/main.go"

# Resume the latest session
tastecode --resume latest
```

## Slash Commands (Interactive Mode)

| Command | Description |
|---|---|
| `/help` | List available slash commands |
| `/status` | Show current session status |
| `/compact` | Compact conversation to reduce context usage |
| `/clear` | Start a fresh session |
| `/cost` | Show token usage and estimated cost |
| `/resume <session>` | Resume a saved session |
| `/diff` | Show git diff of changes |
| `/export [file]` | Export session as markdown transcript |
| `/doctor` | Run diagnostics on local setup |

## License

© Autobytaste Lab
