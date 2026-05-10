# Codebase Conventions

Live refreshed: 2026-05-09T17:06Z

## Repository Conventions

- Use root `Makefile` targets for standard verification instead of ad hoc command sets.
- Treat `go/` as the active runtime implementation and `clients/flutter/tastecode_ui/` as the active UI client.
- Treat `.tastecode/`, `.dart_tool/`, `build/`, and browser profile directories as local/generated unless a task explicitly targets runtime state or fixtures.
- Planning artifacts live under `.planning/`; codebase mapping should keep exactly these seven documents: `STACK.md`, `STRUCTURE.md`, `ARCHITECTURE.md`, `INTEGRATIONS.md`, `TESTING.md`, `CONVENTIONS.md`, `CONCERNS.md`.

## Go Conventions

- Standard Go package layout under `go/cmd/tastecode` and `go/internal/*`.
- Tests live beside packages as `_test.go` files and are run with `go test ./...`.
- CI also runs `go vet ./...`.
- Keep provider interactions mockable; many API/runtime tests rely on fake/mock providers instead of live networks.
- Tool execution paths should go through runtime/tool abstractions so permission, sandbox, diagnostics, and session behavior remain consistent.
- Prefer adding focused tests in the touched package for new runtime/tool/provider behavior.

## Flutter Conventions

- Flutter package uses `flutter_lints` and is checked by `flutter analyze`.
- Runtime/API models should be covered in `clients/flutter/tastecode_ui/test/runtime_models_test.dart` or sibling focused tests.
- API base is compile-time configured with `TASTECODE_API_BASE`.
- Keep generated platform/build files separate from app/model source changes.

## Plugin Conventions

- Bundled plugins define `plugin.json` with name/version/description/defaultEnabled/permissions/tools/schema/command.
- Tool commands generally point to Python drivers in `tools/*.py`.
- Workflow assets are Markdown under plugin asset directories and are loaded/searched by plugin drivers.
- GSD deterministic codebase scan writes `.planning/codebase` and `.tastecode/gsd/codebase-map.json`, then live assistant exploration should deepen the static map.

## Web/API Conventions

- Local API routes are rooted under `/api/*` in `go/internal/webui/server.go`.
- Gateway routes are rooted under `/api/gateway/*` and use bearer token examples with `TASTECODE_GATEWAY_TOKEN`.
- When changing response shapes, update Go handler tests and Flutter runtime model tests together.

## Configuration Conventions

- Local/user config and state live under `.tastecode` or `TASTECODE_CONFIG_HOME`.
- Provider config supports named providers/model entries and `baseURL`/`base_url` style compatibility in tools/docs.
- Environment-variable-driven behavior should be tested with `t.Setenv` in Go tests when possible.

## Documentation Conventions

- Keep docs source-of-truth check passing via `.github/scripts/check_doc_source_of_truth.py`.
- Prefer concrete paths, commands, expected results, and verification notes in plans.
- Avoid preserving stale static GSD output when live file evidence contradicts it.
