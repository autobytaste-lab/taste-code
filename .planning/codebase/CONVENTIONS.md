# Codebase Conventions

Live refreshed: 2026-05-04T00:41Z

## Go Conventions

- Go code follows standard package layout with internal packages under `go/internal/*` and a single CLI entry package under `go/cmd/tastecode`.
- Tests are colocated as `*_test.go` and use package-specific unit tests rather than a separate top-level Go test tree.
- Many packages include `doc.go` files for package-level documentation.
- Runtime abstractions are interface-driven: e.g. `ConversationRuntime` accepts options, tool executors, permission policies, prompt providers, hook runners, usage trackers, and plugin tool providers.
- Permission/capability boundaries are explicit: `ToolSpec`, `RuntimeToolDefinition`, `PluginTool`, and `RequiredPermission` appear in `go/internal/runtime/tool_registry.go`.
- Provider routing is table/prefix based with tests for aliases, env sniffing, auth hints, token limits, and capability overrides (`go/internal/api/provider_routing.go`, `provider_routing_test.go`).

## Rust Conventions

- Rust workspace uses edition 2021 and forbids unsafe code at workspace lint level (`rust/Cargo.toml`).
- Clippy `all` and `pedantic` are warning-level; selected lints are allowed for module repetitions and missing panic/error docs.
- Rust is structured by crates under `rust/crates/*` and should be treated as reference/parity-sensitive.

## Documentation And Planning Conventions

- GSD-generated planning files belong under `.planning/`.
- Codebase maps use the seven standard files in `.planning/codebase/`: `STACK.md`, `STRUCTURE.md`, `ARCHITECTURE.md`, `INTEGRATIONS.md`, `TESTING.md`, `CONVENTIONS.md`, and `CONCERNS.md`.
- TasteCode runtime metadata belongs under `.tastecode/`; do not commit local secrets or transient sessions unless intentionally required.
- Product docs are extensive; prefer updating nearby docs (`go/README.md`, `go/docs/*`, root docs) when changing behavior.

## Configuration Conventions

- Runtime settings are JSON in `.tastecode/settings.json` and map to `go/internal/config` types/validation.
- Environment variables are used for provider credentials and endpoint overrides; dotenv loading behavior is tested in `go/internal/api/dotenv_test.go`.
- MCP server configs may launch external commands (e.g. Docker for GitHub MCP), so changes should preserve explicit command/args/env fields.

## Implementation Guidance

- Add code in the closest existing package; avoid broad rewrites of `cmd/tastecode/main.go` or `runtime` unless needed.
- For provider work, update `provider_routing.go`, `client.go`, model capability metadata, and corresponding tests together.
- For TUI work, verify both `go/internal/tui` and `go/cmd/tastecode` because CLI build depends on TUI package compilation.
- For GSD behavior, inspect both slash command rendering (`go/internal/commands/slash_commands.go`) and plugin driver (`go/plugins/gsd/tools/gsd.py`).
- Keep unrelated dirty workspace changes isolated; current branch already has modified Go files in CLI/API/runtime/TUI.
