# Codebase Conventions

Live refreshed: 2026-05-18T16:05Z

## Repository Conventions

- Use root `Makefile` targets for standard verification instead of inventing unrelated command sets.
- Treat `go/` as the active runtime implementation, `clients/flutter/tastecode_ui/` as the active macOS UI client, and `clients/flutter/tastecode_ios/` as the active iOS client.
- Treat `.tastecode/`, `go/.tastecode/`, `.dart_tool/`, `build/`, `dist/`, and browser profile directories as generated/local unless a task explicitly targets runtime state or fixtures.
- Planning artifacts live under `.planning/`; codebase mapping should keep exactly these seven standard documents: `STACK.md`, `STRUCTURE.md`, `ARCHITECTURE.md`, `INTEGRATIONS.md`, `TESTING.md`, `CONVENTIONS.md`, `CONCERNS.md`.
- Prefer evidence-backed updates with file paths, commands, and test names over static summaries.

## Go Conventions

- Standard Go layout under `go/cmd/tastecode` and `go/internal/*`.
- App/root orchestration belongs in `go/internal/tastecodeapp`; `go/cmd/tastecode/main.go` should stay minimal.
- Tests live beside packages as `_test.go` and are run with `go test ./...`; CI also runs `go vet ./...`.
- Keep provider interactions mockable; many API/runtime tests rely on fake/mock providers instead of live networks.
- Route tool execution through runtime/tool abstractions so permission, sandbox, diagnostics, and session behavior remain consistent.
- Prefer focused tests in the touched package before broad `make check-go`.

## Flutter Conventions

- Flutter packages use `flutter_lints` and are checked by `flutter analyze`.
- Desktop app source is organized under `clients/flutter/tastecode_ui/lib/src/{app,auth,components,data,design,domain}` and rooted by `src/tastecode_ui.dart`.
- iOS app source is separate under `clients/flutter/tastecode_ios/lib/src/{app,components,core,data,domain,features,legacy,widgets}`.
- Runtime/API model changes should update desktop/iOS DTOs and tests together when shared response shapes change.
- API base is configured with `TASTECODE_API_BASE` at Flutter launch/build time.
- Do not edit generated `.dart_tool`, build outputs, or platform-generated files unless the task targets platform runners explicitly.

## Plugin Conventions

- Bundled plugins define `plugin.json` with name/version/description/defaultEnabled/permissions/tools/schema/command.
- Tool commands generally point to Python drivers in `tools/*.py`; workflow assets are Markdown under plugin asset directories.
- Plugins should support safe setup/status/plan/dry-run modes where live credentials or heavy local dependencies may be absent.
- GSD deterministic codebase scan writes `.planning/codebase` and `.tastecode/gsd/codebase-map.json`; live assistant exploration should refresh stale sections and filter generated scan noise.

## Web/API Conventions

- Local API routes are rooted under `/api/*` in `go/internal/webui` handler files.
- Gateway routes are rooted under `/api/gateway/*` and auth routes under `/api/auth/*`; bearer examples use `TASTECODE_GATEWAY_TOKEN`.
- Tailscale/admin routes are under `/api/tailscale/*`; pairing bootstrap routes are `/api/pairing` and `/api/pairing/verify`.
- When changing response shapes, update Go handler tests and Flutter runtime model/widget tests together.

## Configuration Conventions

- Local/user config and state live under `.tastecode` or `TASTECODE_CONFIG_HOME`.
- Provider config supports named providers/model entries and `baseURL`/`base_url` compatibility in tools/docs.
- Environment-variable-driven behavior should be tested with `t.Setenv` in Go tests when possible.
- Never print or commit local secrets, OAuth tokens, provider keys, MCP tokens, or generated `.tastecode` auth/session state.

## Documentation Conventions

- Keep docs source-of-truth checks passing via `.github/scripts/check_doc_source_of_truth.py`.
- Prefer concrete paths, commands, expected results, and verification notes in plans.
- Avoid preserving stale static GSD output when live file evidence contradicts it.
- Record verification gaps explicitly instead of inventing successful coverage.
