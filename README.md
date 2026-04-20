# TasteCode

<p align="center">
  <a href="https://github.com/ultraworkers/tastecode">ultraworkers/tastecode</a>
  ·
  <a href="./USAGE.md">Usage</a>
  ·
  <a href="./rust/README.md">Rust workspace</a>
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

**TasteCode is a Rust-based CLI agent harness for autonomous coding workflows.** It provides an interactive REPL, one-shot prompts, session persistence, multi-provider support (Anthropic, OpenAI-compatible, xAI, DashScope), and a rich tool system — all designed to be both human-friendly and machine-consumable.

> [!TIP]
> Start with [`USAGE.md`](./USAGE.md) for build instructions, auth setup, CLI commands, session management, and provider configuration. Run `tastecode doctor` as your first health check after building. See [`rust/README.md`](./rust/README.md) for crate-level details and workspace layout.

## What it does

- **Interactive REPL** — full TUI with streaming output, tool call rendering, and tab-completion
- **One-shot prompts** — run `tastecode prompt "explain this"` without entering the REPL
- **Session persistence** — resume conversations across restarts via `.tastecode/sessions/`
- **Multi-provider support** — Anthropic (direct), OpenAI-compatible, xAI, DashScope, Ollama, and any OpenAI wire-format endpoint
- **Rich tool system** — bash, file read/write/edit, grep, glob, web search/fetch, agents, todo tracking, notebook editing, MCP, skills, plugins
- **Structured output** — `--output-format json` for scripting and automation across all CLI surfaces
- **Slash commands** — `/status`, `/cost`, `/compact`, `/commit`, `/mcp`, `/skills`, `/agents`, `/doctor`, `/plugin`, `/cron`, and more
- **Worker lifecycle management** — explicit state machine (`Spawning → TrustRequired → ReadyForPrompt → Running → Finished/Failed`) with auto-recovery
- **Lane events & task packets** — typed structured events for autonomous orchestration (clawhip integration)

## Quick start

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
> **Windows (PowerShell):** the binary is `tastecode.exe`. Use `.\\target\\debug\\tastecode.exe` or run `cargo run -- prompt "say hello"` to skip path lookup.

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

```bash
cd rust
cargo test --workspace
cargo fmt --all --check
cargo clippy --workspace --all-targets -- -D warnings
```

## Ownership / affiliation disclaimer

- This repository does **not** claim ownership of the original Claude Code source material.
- This repository is **not affiliated with, endorsed by, or maintained by Anthropic**.
