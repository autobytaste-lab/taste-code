# taste-code Use Cases From Codebase

Generated: 2026-05-03T23:59:26Z

## Candidate Use Cases

| # | Use Case | Source | Evidence |
| --- | --- | --- | --- |
| 1 | Understand current product promise | README | <p align="center"> |
| 2 | Exercise anthropic flow | route/file | go/internal/api/anthropic.go |
| 3 | Exercise anthropic test flow | route/file | go/internal/api/anthropic_test.go |
| 4 | Exercise client flow | route/file | go/internal/api/client.go |
| 5 | Exercise client test flow | route/file | go/internal/api/client_test.go |
| 6 | Install, run, and verify the project locally | tooling | local commands not detected |

## README Signal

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

##

## Git Metadata

- Remote: git@github.com:autobytaste-lab/taste-code.git
- Branch: codex/go
- HEAD: 9908567

## GSD Planning Use

- Use these use cases to seed `REQUIREMENTS.md`.
- Convert important use cases into roadmap phases or phase acceptance criteria.
- Ask the user only when the codebase does not reveal product intent.
