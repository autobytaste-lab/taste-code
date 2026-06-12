# Plugin MCP Builder Workflow Design

Date: 2026-05-15

## Summary

Add a real Plugin MCP Builder workflow to TasteCode. The first shippable version accepts a GitHub or repository URL, clones it read-only into a controlled cache, analyzes whether it is a native MCP server or a wrapper candidate, generates or updates a TasteCode plugin bundle when confidence is high, and runs layered acceptance checks. The workflow complements the existing `tastecode-plugin-mcp-builder` AutoByTaste skill by turning the skill guidance into repeatable tooling and structured reports.

The builder reports explicit `ready`, `blocked`, `degraded`, `failed`, or `skipped` states instead of treating plugin manifest creation as completion. Acceptance is layered: static checks always run, raw MCP protocol checks run when safe and runnable, and TasteCode runtime checks run when a local runtime context is available.

## Goals

- Accept a GitHub/repository URL as the first primary input source.
- Clone the repository automatically and read-only into a controlled cache/service directory.
- Analyze the repository for native MCP server evidence, package/runtime shape, CLI/API wrapper opportunities, auth requirements, and candidate smoke tests.
- Generate or update a plugin bundle automatically when analysis confidence is high.
- If no native MCP server exists, produce an integration plan or wrapper draft when the repo exposes a suitable API or CLI.
- Run layered acceptance checks and produce machine-readable artifacts.
- Preserve evidence and recovery steps for every blocked, degraded, or failed layer.
- Never leak secrets in manifests, logs, reports, API responses, or test output.
- Update the `tastecode-plugin-mcp-builder` skill so agents follow the same workflow and acceptance semantics.

## Non-goals

- Do not build a general autonomous app builder.
- Do not initially add a full Flutter UI, job queue, or long-running backend service.
- Do not assume every repository can be safely wrapped as MCP.
- Do not run arbitrary install/build/start commands silently.
- Do not require live credentials, Docker, network access, or third-party services in unit tests.
- Do not write directly into `go/plugins` by default; generated output should stay in a controlled builder path unless explicitly targeted later.

## Current Context

TasteCode already has several related pieces:

- `go/plugins/AutoByTaste/assets/skills/tastecode-plugin-mcp-builder/SKILL.md` documents plugin/MCP contracts, UI contracts, self-host workflows, and acceptance expectations.
- `go/internal/plugin/plugin.go` supports plugin manifests, tools, UI declarations, and `mcpServers` declarations.
- `go/internal/pluginmcp/coordinator.go` converts plugin-declared MCP servers into managed runtime server configs, resolves required secrets, discovers tools, and runs smoke tests.
- `go/plugins/AutoByTaste/plugin.json` now declares a bundled AutoByTaste MCP server with smoke tests.
- `go/plugins/AutoByTaste/tools/AutoByTaste_mcp_server.py` and its tests show the expected pattern for a small bundled stdio MCP server plus manifest smoke-test coverage.
- Existing docs under `docs/AutoByTaste/specs` and `docs/AutoByTaste/plans` describe plugin-owned MCP registration and MCP architecture.

The new builder should reuse these contracts rather than create a second MCP runtime.

## User Workflow

The first complete workflow is a `build` action:

1. User provides a GitHub/repository URL.
2. Builder validates the URL and derives a safe cache key.
3. Builder clones or updates the repository read-only under a controlled builder cache.
4. Builder records the repository URL, commit SHA, clone path, and run ID.
5. Builder scans source files, docs, package manifests, Docker files, examples, and likely server entrypoints.
6. Builder classifies the repo as:
   - `native_mcp`,
   - `wrapper_candidate`, or
   - `unsupported`.
7. For native MCP repos, builder generates or updates a plugin bundle with a `plugin.json` `mcpServers` declaration and smoke tests.
8. For wrapper candidates, builder generates an integration plan and may generate a wrapper draft only when evidence is clear enough.
9. Builder runs layered acceptance checks.
10. Builder writes analysis and acceptance artifacts.
11. Builder returns concise JSON with final state, artifact paths, generated plugin path, and next steps.

## Architecture

### Builder Skill Guidance

Update `tastecode-plugin-mcp-builder/SKILL.md` to require the new workflow when agents build, modify, or review plugin MCP integrations from external repos. The skill should instruct agents to:

- classify repo shape using evidence,
- preserve file-path evidence and snippets,
- distinguish native MCP from API/CLI wrapper candidates,
- require layered acceptance before declaring completion,
- report `blocked` and `degraded` states clearly,
- avoid secret leakage,
- avoid treating static manifest generation as done.

### Builder Tool Surface

Add a repeatable tool surface, initially as a plugin action, with actions such as:

- `analyze_repo`: clone and analyze a repo, writing `analysis.json`.
- `generate_bundle`: generate or update a plugin bundle from an analysis artifact.
- `acceptance`: run layered acceptance for a generated or existing plugin bundle.
- `build`: run clone, analyze, generate/update, acceptance, and report.
- `status`: summarize previous runs and generated artifacts.

This may live inside the existing AutoByTaste plugin first, because the existing builder skill is bundled there. A later iteration may split it into a dedicated `plugin-mcp-builder` bundled plugin if the workflow grows large.

### Repo Cache Manager

A small driver owns repository checkout and source snapshots. It should:

- accept explicit user-supplied GitHub/repository URLs only,
- validate URL shape and reject unsafe local shell expansions,
- clone into a controlled builder cache such as `.tastecode/plugin-mcp-builder/repos/<safe-id>` or an equivalent service cache,
- record commit SHA and origin URL,
- avoid modifying the cloned repo during analysis,
- expose cache paths in reports without exposing secrets,
- support future cache cleanup without affecting generated plugin bundles.

### Analyzer

The analyzer scans the cloned source tree and emits structured evidence. It should inspect:

- package manifests: `package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml`, and similar files,
- Docker and compose files,
- README, docs, examples, env templates, and self-host instructions,
- MCP signals: `@modelcontextprotocol`, FastMCP, `mcp.server`, JSON-RPC `initialize`, `tools/list`, resources handlers, and known MCP SDK imports,
- command candidates: `npx`, `node`, `python -m`, script entrypoints, `go run`, Docker Compose, or documented server commands,
- auth/env signals and secret names,
- candidate safe smoke-test tools.

The analyzer returns:

- detected language/runtime,
- strategy: `native_mcp`, `wrapper_candidate`, or `unsupported`,
- confidence: `high`, `medium`, or `low`,
- evidence items with file paths and short snippets,
- recommended commands/configuration,
- required dependencies,
- required secret names and prompts,
- recommended smoke tests.

### Generator and Updater

The generator creates or updates a plugin bundle in a controlled output path. By default, generated bundles should be written under:

```text
.tastecode/plugin-mcp-builder/generated/<plugin-name>/
```

Generated files may include:

- `plugin.json` with `mcpServers` declarations,
- `tools/<plugin>.py` for setup, status, and verification guidance,
- `tools/<plugin>_mcp_server.py` only for clear wrapper candidates,
- helper script templates such as `.tastecode/<plugin>-local.sh`,
- tests for static manifest shape and MCP server smoke behavior,
- a generated README or report explaining assumptions and next steps.

Generation rules:

- High-confidence native MCP repo: generate plugin bundle and run acceptance.
- High-confidence API/CLI wrapper candidate: generate a wrapper plan and a minimal wrapper only when the evidence clearly identifies safe non-destructive commands.
- Medium-confidence repo: generate a draft/report and mark acceptance `degraded` unless the user later confirms assumptions.
- Low-confidence repo: do not generate a bundle; produce an unsupported/failed report with evidence.

Generated changes must stay bounded to the selected output path. The builder should not write directly into `go/plugins` unless a later workflow explicitly targets bundled-source integration.

### Acceptance Runner

The acceptance runner produces a layered report. Static acceptance always runs. Raw protocol and TasteCode runtime acceptance run only when safe and applicable.

Layer states are:

- `ready`: all checks for the layer passed.
- `blocked`: the layer cannot proceed without user input, a secret, a dependency, or a running service.
- `degraded`: useful output exists, but the layer could not fully verify or encountered a non-fatal failure.
- `failed`: required validation failed and output should not be treated as usable.
- `skipped`: the layer is not applicable for this run.

#### Static Acceptance

Static acceptance checks:

- generated `plugin.json` parses,
- `mcpServers` declarations are valid,
- relative commands/scripts exist,
- smoke tests are declared for MCP servers,
- generated setup/status actions return structured JSON when present,
- no secret-like values appear in manifests, reports, generated settings, or stdout,
- generated plugin permissions and `requiredPermission` are narrow enough for the declared behavior.

#### Raw MCP Protocol Acceptance

Raw protocol acceptance runs when the candidate MCP server can start without missing secrets or unavailable dependencies. It checks:

- process or endpoint startup/connectivity,
- initialize succeeds,
- `tools/list` returns at least one tool,
- declared smoke-test tools exist,
- safe non-destructive smoke calls succeed when declared,
- stdout/stderr, timeout, transport framing, and startup errors are reported separately.

#### TasteCode Runtime Acceptance

TasteCode runtime acceptance runs when a local runtime context is available. It checks:

- plugin discovery sees the generated/updated plugin,
- `/api/plugins` includes the plugin and MCP summary,
- plugin-owned MCP server state is reported as ready, blocked, degraded, or failed accurately,
- MCP tool discovery works through TasteCode's runtime bridge,
- smoke invocation goes through TasteCode runtime, not only raw protocol.

## Data and Artifacts

Each build run writes artifacts under a run directory:

```text
.tastecode/plugin-mcp-builder/runs/<run-id>/analysis.json
.tastecode/plugin-mcp-builder/runs/<run-id>/acceptance.json
.tastecode/plugin-mcp-builder/runs/<run-id>/summary.json
```

### Analysis Artifact

`analysis.json` should include:

- repo URL,
- commit SHA,
- clone path,
- analysis timestamp,
- detected language/runtime,
- package manager and command evidence,
- MCP evidence with file paths and snippets,
- API/CLI wrapper evidence,
- auth/env variables discovered,
- recommended command/config,
- recommended smoke tests,
- confidence,
- strategy.

### Acceptance Artifact

`acceptance.json` should include:

- run ID,
- plugin path,
- per-layer state,
- attempted commands/config with secrets redacted,
- evidence paths/snippets,
- blocked reasons,
- recovery steps,
- retry guidance,
- final state.

### Tool Output

The builder should return concise JSON. Example:

```json
{
  "ok": true,
  "state": "degraded",
  "strategy": "native_mcp",
  "plugin_path": ".tastecode/plugin-mcp-builder/generated/example",
  "analysis_path": ".tastecode/plugin-mcp-builder/runs/abc/analysis.json",
  "acceptance_path": ".tastecode/plugin-mcp-builder/runs/abc/acceptance.json",
  "next_steps": ["Set EXAMPLE_API_TOKEN", "Run acceptance again"]
}
```

## Error Handling and Safety

The builder treats external repos as untrusted input.

Safety requirements:

- Clone only explicit URLs supplied by the user.
- Clone into a controlled cache, never directly into source plugin directories.
- Do not run install/build/start commands silently.
- Label live-execution steps clearly in action/report output.
- Redact tokens, OAuth codes, private env values, full auth headers, and generated secret values.
- Keep generated manifests to secret names/prompts, not secret values.
- Keep generated changes bounded to the selected output directory.
- Prefer drafts and reports when confidence is medium.
- Refuse to invent unsupported MCP commands when evidence is low.

Every error should include:

- failed layer,
- sanitized attempted command/config,
- evidence path or snippet,
- retryability,
- exact recovery step.

This should make failures distinguishable: repo-shape problem, missing dependency, missing secret, stdio framing mismatch, startup failure, raw MCP protocol failure, runtime registration failure, or smoke tool failure.

## Testing Strategy

### Unit Tests

Unit tests must not require network, live credentials, Docker, or real third-party services. They should cover:

- URL validation and safe cache path derivation,
- analyzer classification using fixture repos,
- generated `plugin.json` parse/validation,
- generated command/script existence checks,
- secret redaction in reports and stdout,
- acceptance report state transitions,
- setup/status JSON output shape,
- raw MCP protocol checks against tiny fake MCP servers.

### Fixture-Based Integration Tests

Use local fixture repositories:

1. Native MCP fixture:
   - contains a minimal stdio MCP server,
   - analyzer classifies `native_mcp`,
   - generator writes `mcpServers`,
   - acceptance reaches `ready`.

2. API/CLI wrapper fixture:
   - contains a simple CLI or API-like shape,
   - analyzer classifies `wrapper_candidate`,
   - generator writes wrapper plan or minimal wrapper,
   - acceptance is `ready` or `degraded` depending on fixture executability.

3. Unsupported fixture:
   - contains no MCP/API/CLI evidence,
   - builder does not invent an integration,
   - report is `failed` or unsupported with evidence.

4. Missing secret fixture:
   - docs/config imply required token,
   - static acceptance passes,
   - raw protocol is `blocked`,
   - no secret value leaks.

### Existing Runtime Tests

Extend or mirror existing tests where relevant:

- `go/internal/pluginmcp/coordinator_test.go` for command resolution, smoke states, blocked states, and sanitized errors.
- `go/plugins/AutoByTaste/tools/AutoByTaste_mcp_server_test.py` pattern for manifest smoke tools matching implemented MCP tools.
- Builder-specific Python or Go tests for generated plugin bundles, acceptance JSON, and redaction.

## Success Criteria

A user can provide a GitHub MCP repo URL and receive:

- cloned/analyzed source snapshot metadata,
- a generated or updated plugin bundle when confidence is high,
- declared smoke tests,
- a layered acceptance report,
- explicit `ready`, `blocked`, `degraded`, or `failed` state,
- TasteCode-ready next steps,
- no leaked secrets,
- enough evidence to debug failures without guessing which layer broke.

## Implementation Boundary

The first implementation should be a repeatable tool/action and artifact workflow. It should not require a custom Flutter UI or persistent job queue. Existing workflow panels can call the tool, but the core deliverable is reliable builder execution and reports.

If this first version proves useful, later iterations can add:

- dedicated Flutter UI for run history and progress,
- background job execution,
- richer wrapper generation,
- direct opt-in generation into `go/plugins`,
- plugin marketplace publishing flow,
- broader input sources such as local paths and existing plugin directories.
