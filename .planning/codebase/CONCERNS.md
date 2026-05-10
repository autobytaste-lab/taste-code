# Codebase Concerns

Live refreshed: 2026-05-09T17:06Z

## High-Coupling / Large Files

- `go/cmd/tastecode/main.go` is a major composition hub; graph reports 6,391 lines and `runReplFrontend` has total graph degree 710.
- `go/internal/webui/server.go` is another large hub; graph reports 5,991 lines and many API routes/embedded UI behaviors.
- `go/internal/runtime` is the highest-degree package (799), so runtime changes can have broad blast radius.
- `go/internal/api`, `tui`, `commands`, `mcp`, `webui`, `gateway`, `session`, and `tools` are high-coupling areas that deserve focused tests before refactors.

## Generated/Local State Noise

- Static GSD scan surfaced generated Flutter `.dart_tool/flutter_build/...` stamp files as possible use cases. These should not be treated as product flows.
- Knowledge graph communities included `.tastecode/browser-profile-*` JavaScript/WasmTtsEngine files and `go/.tastecode/browser-profile-*`; these are local/generated browser artifacts and can skew hub/search results.
- Mapping and code search should exclude `.git`, `.tastecode/browser-profile-*`, `go/.tastecode/browser-profile-*`, `.dart_tool`, `build`, and distribution artifacts where possible.

## Verification Risks

- Full `make check` depends on Go, Flutter, Node/npm, Python, and macOS for Flutter macOS build in CI; local machines may not have all toolchains.
- External integrations (LLM providers, MCP servers, Railway, GitHub MCP, mobile pairing/push, browser/macOS automation, video/voice engines) need credentials or host capabilities and should be mock-tested by default.
- API shape changes require both Go web/gateway tests and Flutter model tests; otherwise the client/runtime contract can drift.

## Architecture Risks

- Centralized tool execution is powerful but risky: new tools must preserve permission checks, sandbox behavior, diagnostics, result compaction, and provider tool-call pair validity.
- GSD live mapping depends on both deterministic Python scanning and assistant-led exploration; stale codebase docs can persist if only static scan output is preserved.
- Provider routing spans config, API client, OAuth, runtime model routing, and agent/team tools; partial changes can break specific provider families.

## Security / Secrets Concerns

- Environment integrations include API keys and bearer tokens (`ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `OPENAI_AUTH_TOKEN`, `RAILWAY_API_TOKEN`, `GITHUB_PERSONAL_ACCESS_TOKEN`, `TASTECODE_GATEWAY_TOKEN`). Never commit local secrets or `.tastecode` auth state.
- MCP and plugin tools can execute external processes; permission/sandbox pathways need regression coverage.

## TODO/FIXME Evidence

- Live TODO/FIXME scan found many occurrences in docs/plans/tests/examples and generated/project files, but no obvious active source `TODO`/`FIXME` hotspot in core Go runtime from the first 120 matches.
- `go/cmd/tastecode/main.go:4753` includes the GSD live-mapping instruction to include TODO/FIXME evidence and verification gaps, confirming this map should record absence/presence rather than invent work.
- Tests intentionally contain TODO/FIXME strings as rendering fixtures, for example `clients/flutter/tastecode_ui/test/runtime_models_test.dart`.

## Current Workspace State

- Live `git status --short` produced no tracked/untracked changes before rewriting these mapping docs in this session. Re-check status after mapping before committing.

## Recommended Mitigations

- Add ignore/exclusion rules to future GSD scans for generated local state if not already configurable.
- Split large composition files opportunistically only with strong regression coverage.
- For any runtime/provider/tool change, run focused tests first, then `make check-go`; run Flutter tests when API models are affected.
- Keep `.planning/codebase` refreshed after major architecture or command changes.
