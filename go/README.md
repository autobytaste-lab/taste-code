# TasteCode

TasteCode is an AI-powered terminal coding assistant built in Go. It provides both interactive REPL and one-shot non-interactive modes for pairing with LLMs to read files, run commands, edit code, manage sessions, and more — all from your terminal.

---

## Features

- **Interactive REPL** — Chat-driven coding workflow right in the terminal
- **Non-interactive mode** — Pass a single prompt on the command line and get results back
- **Session management** — Auto-save conversations to `.tastecode/sessions/`, resume anytime with `--resume`
- **Rich toolset** — Bash execution, file read/write/edit, glob & grep search, web fetch, MCP server integration, notebook editing, LSP code intelligence, and more
- **Sandbox isolation** — Secure execution boundaries for namespace, network, and filesystem access
- **Plugin & skill system** — Extend functionality with plugins and reusable skills
- **Model agnostic** — Override the active model at runtime with `--model`
- **ACP / Zed integration** — Editor-facing launch contract support

---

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

---

## Architecture

TasteCode follows a layered architecture: **CLI → Runtime Engine → API Client**, with cross-cutting concerns (config, session, tools) wired through dependency injection via functional options.

### High-Level Diagram

```
┌───────────────────── CLI Layer ────────────────────┐
│  main.go                                           │
│  ├─ cli.ParseArgs()      → dispatch by action     │
│  ├─ runRepl()            → interactive REPL loop   │
│  ├─ runPrompt()          → single-shot prompt      │
│  ├─ resumeSession()      → restore + execute cmds  │
│  └─ handleInitCommand()  → project scaffolding     │
└──────────────┬────────────────────┬───────────────┘
               │                    │
               ▼                    ▼
┌──────────────┐        ┌────────────────────── Config Layer ────────┐
│  Runtime      │        │                                            │
│  Engine       │◄──────►│  config.LoadFromDir()                      │
│               │        │    ├─ .tastecode/settings.json             │
│ConversationRuntime         │    └─ .tastecode.json (permissions)     │
└──────────────┬──────────┘                                            │
               │                    └───────────────────────────────────┘
               ▼
┌───────────────────── API Layer ────────────────────┐
│  api.Client                                         │
│  ├─ NewClient(cfg)      → provider + model resolve   │
│  └─ SendMessage()       → streaming SSE to LLM       │
└─────────────────────────────────────────────────────┘
```

### Core Packages

| Package | Responsibility |
|---|---|
| `cmd/tastecode/` | CLI entry point — arg parsing, command dispatch, REPL loop |
| `internal/cli/` | Argument parsing (`ParseArgs`), help rendering, output formatting (text / JSON) |
| `internal/runtime/` | **Conversation engine**: turn execution, tool-use loops, streaming assembly, auto-compaction, permission enforcement |
| `internal/api/` | LLM provider client — HTTP streaming (SSE), token estimation, send options (model, tools, temperature, system prompt) |
| `internal/session/` | Session state: JSONL persistence, message push/pop, compaction, session store & handle management |
| `internal/types/` | Domain types: `ConversationMessage`, `ContentBlock`, `MessageRole`, `TokenUsage`, `StreamEvent`, `TurnSummary` |
| `internal/config/` | Config loading from `.tastecode/settings.json` and `.tastecode.json`; validation; feature flags (compaction thresholds, permission modes) |
| `internal/tools/` | Tool implementations: file ops, bash, grep/glob search, web fetch, task manager, LSP, notebook edit, skill, agent, sandbox |
| `internal/lsp/` | Language Server Protocol integration — symbols, references, diagnostics, definition lookups |
| `internal/mcp/` | Model Context Protocol server lifecycle & resource reading |
| `internal/tui/` | Terminal UI rendering: streaming output, status bar, themes, diff viewer, tool blocks, pager, session picker |
| `internal/commands/` | Slash command registry — `/status`, `/compact`, `/diff`, `/export`, `/mcp`, etc. |
| `internal/plugins/` | Plugin system — install, enable/disable, lifecycle management |
| `internal/oauth/` | OAuth authentication for MCP servers and external services |
| `internal/compact/` | Compaction thresholds and policies — aggressive vs. standard compaction strategies |
| `internal/git/` | Git operations — diff generation, branch detection, stale base commit tracking |

---

## Data Flow

### 1. CLI Entry → Action Dispatch

```
os.Args[1:] ──► cli.ParseArgs() ──► *cli.Action (type switch)
                          │
          ┌───────────────┼─────────────────────────┐
          ▼               ▼                         ▼
     runRepl()       runPrompt()            resumeSession()
```

### 2. Single Conversation Turn

This is the core loop inside `ConversationRuntime.RunTurn()`:

```
  ┌─────────────── RunTurn(ctx, userInput) ─────────────┐
  │                                                      │
  │  1. Push user message to session                    │
  │     Session.PushUserText(userInput)                 │
  │         │                                            │
  │         ▼                                            │
  │  2. Pre-flight compaction (if tokens ≥ threshold)   │
  │     CompactSession(session, config)                  │
  │         │                                            │
  │         ▼                                            │
  │  3. Build tool definitions from registry            │
  │     ToolRegistry.Definitions(allowedTools)           │
  │         │                                            │
  │         ▼                                            │
  │  4. Send to LLM via streaming API                   │
  │     apiClient.SendMessage(ctx, messages, opts)      │
  │         │                                            │
  │         ▼                                            │
  │  5. Assemble assistant message from stream          │
  │     buildAssistantMessage(eventsChan):              │
  │       ├─ EventTextDelta   → append to text buffer    │
  │       ├─ EventToolUse     → flush text, add block    │
  │       ├─ EventUsage       → record token usage       │
  │       └─ EventMessageStop → signal end               │
  │         │                                            │
  │         ▼                                            │
  │  6. Push assistant message to session               │
  │     Session.PushMessage(assistantMsg)                │
  │         │                                            │
  │         ▼                                            │
  │  7. Execute tool calls (if any) ──┐                  │
  │     for each tool_use:            │                  │
  │       ├─ PermissionPolicy.check() │                  │
  │       ├─ ToolExecutor.Execute()   │                  │
  │       └─ Push tool result         │                  │
  │                                   │                  │
  │     ───── back to step 4 ────────┘ (loop ≤ maxIterations)│
  │                                                      │
  │  8. Post-turn compaction check                       │
  │  9. Save session to .jsonl                           │
  │ 10. Return TurnSummary                                │
  └──────────────────────────────────────────────────────┘
```

### 3. Tool Execution Pipeline

```
ToolExecutor.Execute(ctx, toolName, inputJSON)
        │
        ▼
canonicalExecutorToolName(toolName)   ← alias normalization (e.g., "readfile" → "read_file")
        │
        ▼
  ┌─────┴──────────────────────────────────────┐
  │                                             │
  │ read_file      → FileOps.ReadFile()         │
  │ write_file     → FileOps.WriteFile()        │
  │ edit_file      → FileOps.EditFile()         │
  │ glob_search    → FileOps.GlobFiles()        │
  │ grep_search    → FileOps.GrepSearch()       │
  │ bash           → ExecuteBash(ctx, input)     │
  │ web_fetch      → FetchURL(url, timeout)      │
  │ lsp            → LspRegistry.Dispatch()      │
  │ repl           → ExecuteREPL(ctx, input)     │
  │ agent          → handleAgent(input)          │
  │ task_*         → TaskManager.Create/Get/List │
  │ worker_*       → Worker Boot Lifecycle       │
  │ mcp            → MCP Server Tool Invocation   │
  │ skill          → Skill Loader & Invocation    │
  │ ... (~40 total tools)                        │
  └─────────────────────────────────────────────┘
        │
        ▼
  JSON output string (or error)
```

### 4. Session Persistence Flow

```
Session.New()
    │
    ├─ WithPersistencePath(path)   → .tastecode/sessions/<id>.jsonl
    │
    ├─ PushUserText(text)           → append user message block
    ├─ PushMessage(msg)             → append any role message
    │
    ├─ SaveToPath()                 → write all messages as JSONL lines
    │
    ├─ LoadFromPath(path)           → read JSONL, reconstruct session
    │
    └─ CompactSession(config)       → remove older messages,
                                       preserve recent N + summary
```

### 5. Permission Enforcement

```
PermissionPolicy.check(toolName, input)
        │
   ┌────┴─────────────────────────────┐
   ▼                                  ▼
dontAsk (default)              alwaysApprove / neverApprove
   │                                  │
   ├─ read-only tools  → allow         │
   ├─ write tools      → prompt        ▼
   └─ bash/agent tools → prompt    policy decision
                                   (allow / deny)
```

---

## Key Design Patterns

- **Functional Options** — `ConversationRuntime` is configured via `WithPermissionPolicy()`, `WithAllowedTools()`, etc.
- **Strategy Pattern** — `ToolExecutor` dispatches to per-tool handlers; `PermissionPolicy` abstracts approval logic
- **Event Stream** — LLM responses arrive as a channel of `types.AssistantEvent` (text delta, tool use, usage, stop)
- **Compaction Trigger** — Pre-flight check before each API call; post-turn check on cumulative token budget
- **Hook System** — Pre/post tool-use hooks via `HookRunner` interface for extensibility

---

## Slash Commands (Interactive Mode)

| Command | Description |
|---|---|
| `/help` | List available slash commands |
| `/status` | Show current session status |
| `/compact` | Compact conversation to reduce context usage |
| `/clear [--confirm]` | Start a fresh session |
| `/cost` | Show token usage and estimated cost |
| `/resume <session>` | Resume a saved session |
| `/diff` | Show git diff of changes |
| `/export [file]` | Export session as markdown transcript |
| `/doctor` | Run diagnostics on local setup |

---

## License

© Autobytaste Lab
