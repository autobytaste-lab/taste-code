# Research: Applying Gas Town to TasteCode

Date: 2026-05-20
Source repo: https://github.com/gastownhall/gastown
Status: research / architecture proposal

## Executive Summary

Gas Town is a Go-based multi-agent workspace manager for Claude Code, Codex, Gemini, Copilot, and other coding CLIs. Its strongest ideas for TasteCode are not a direct code import, but an operating model:

- persistent agent identity and work history;
- git-worktree-backed isolated worker spaces;
- mailbox / handoff / session continuation primitives;
- convoy-style work tracking for multi-agent tasks;
- health monitors and recovery loops for stuck agents;
- merge queue semantics for autonomous agent branches;
- runtime-provider registration that supports many agent CLIs through presets, hooks, and fallbacks.

TasteCode already has overlapping foundations: Go runtime tools, `team_create`, `autonomous`, isolated workspaces, agent manifests, model routing, MCP, plugin manifests, Flutter workforce UI, and planning artifacts. The recommended approach is to adapt Gas Town patterns into TasteCode-native services instead of vendoring the Gastown CLI as the central runtime.

Most valuable near-term application: make TasteCode’s existing team-agent system more persistent and observable by adding a lightweight ledger, mailbox, recovery events, and merge queue states around `go/internal/runtime` and `go/internal/tools/agent.go`.

## Gas Town Findings

### Purpose

Gas Town coordinates many AI coding agents across projects. It frames a workspace as a “Town,” project repositories as “Rigs,” humans as “Crew,” worker agents as “Polecats,” persistent worker state as “Hooks,” and grouped tasks as “Convoys.” It uses git worktrees and Beads issue tracking to persist state outside transient LLM sessions.

### Core Concepts Worth Borrowing

| Gas Town concept | Meaning | TasteCode analogue / opportunity |
|---|---|---|
| Mayor | Primary AI coordinator | TasteCode main chat / `autonomous` coordinator / future “orchestrator lane” |
| Town | Top-level workspace containing projects and config | TasteCode workspace root plus `.tastecode/` |
| Rig | Project repository container | active workspace / project profile |
| Crew | user’s workspace clone | normal TasteCode workspace |
| Polecat | worker agent | TasteCode team agent lane |
| Hook | persistent git worktree for worker state | existing isolated workspace / worktree mode in agent manifests |
| Convoy | multi-bead work unit | `Team`, roadmap phase, automation run, or task group |
| Beads ledger | git-backed structured issue/work state | possible `.tastecode/ledger` JSONL/SQLite/git-backed events layer |
| Witness | per-rig agent health monitor | workforce monitor / lane events / recovery agent |
| Deacon | cross-rig supervisor | background runtime monitor / scheduled cron / autonomous supervisor |
| Refinery | merge queue | `team_orchestrator` merge policy and verification gates |
| Seance | previous-session discovery/query | TasteCode session history + agent live conversation previews |
| Plugin dog dispatch | non-blocking maintenance workers | TasteCode plugin tools / cron tasks / background task packets |

### Architecture Traits

Gas Town’s design is intentionally loose-coupled:

- agents run as external CLIs, usually inside tmux;
- agent-specific support is described in JSON presets rather than hardcoded provider logic;
- hooks provide context injection, mail delivery, and tool guards when a provider supports them;
- without hooks, fallback delivery uses terminal input / startup prompts;
- work state is recorded in git-backed durable structures rather than only in process memory;
- watchers derive truth from the repo, tmux, and ledger instead of relying only on in-memory state.

### Provider Integration Lessons

Gas Town defines integration tiers:

1. **Zero integration**: any terminal CLI can be launched and messaged.
2. **Preset registration**: JSON describes command, args, process names, resume flags, readiness delay/prompt, hook capability, non-interactive mode, etc.
3. **Hooks integration**: agent-specific settings or plugins call common commands for context injection and mail.
4. **Deep integration**: native process/status/send-message/session/usage APIs.

TasteCode’s provider routing is model/API-centric today. Gastown suggests adding a parallel “coding runtime provider” registry for external agent CLIs where a provider can declare launch, resume, readiness, hooks, and non-interactive behavior.

### Plugin System Lessons

Gas Town’s plugin-system doc is still a design proposal, but useful. Its key pattern is not “plugins as direct host code,” but “plugins as agent-executable maintenance workflows”:

- plugin definitions live in town-level and project-level plugin directories;
- a gate decides when to run: cooldown, cron, condition, event, manual;
- a background worker executes the plugin asynchronously;
- result state is recorded as ledger events / wisps;
- daily digests compress high-volume plugin-run events.

TasteCode already has a stronger implemented plugin manifest system (`go/plugins/*/plugin.json`, local tools, UI right-sidebar tabs, MCP servers). The applicable Gas Town idea is gated recurring plugin workflows and durable run history, not replacing TasteCode’s plugin format.

## TasteCode Current Integration Points

This research read the current TasteCode architecture docs and implementation entry points.

### Relevant Existing Pieces

- `go/internal/runtime/autonomous.go`
  - launches multi-lane autonomous teams through `handleTeamCreateBuiltin`;
  - supports lane responsibility, privacy, model routing, capabilities, and isolated workspaces.

- `go/internal/runtime/agent_runner.go`
  - executes a team agent with runtime-backed model client;
  - records live conversation previews and session JSONL near agent manifests;
  - configures allowed tools, permission policy, model routing fallback, and project context filtering.

- `go/internal/runtime/team_status.go`
  - builds snapshots with agent status, workspace mode, branch, current activity, blockers, results, and orchestration status.

- `go/internal/runtime/team_orchestrator.go`
  - likely closest place to enrich with Refinery-like merge queue semantics and post-agent verification.

- `go/internal/tools/agent.go`
  - likely owns agent manifest storage, execution, and isolated workspace creation.

- `go/internal/plugin/plugin.go`
  - implemented plugin manifest model with local tools, lifecycle hooks, UI manifests, and MCP server declarations.

- `go/internal/mcp/bridge.go`
  - MCP server state registry and tool/resource mapping.

- `go/internal/webui/routes.go`
  - exposes workforce, plugin, MCP, settings, git, terminal, skills, and runtime APIs to the Flutter UI.

- `docs/superpowers/diagrams/tastecode-plugin-architecture.md`
  - documents plugin discovery, local tools, MCP provider flow, and host-rendered UI surfaces.

- `docs/superpowers/diagrams/mcp-architecture.md`
  - documents MCP client, transport, lifecycle, and invocation flow.

### Existing Overlap

TasteCode already has:

- multi-agent team creation;
- background agent manifests;
- per-agent conversation/session files;
- isolated workspace mode;
- branch metadata and merge policy fields;
- UI workforce status endpoints;
- plugin + MCP marketplace work underway;
- slash commands and GSD/automation planning flows.

Therefore, Gastown should be treated as a source of patterns, not as a replacement orchestrator.

## Recommended Application Strategy

### Recommendation 1: Add a TasteCode Work Ledger

Create a durable, append-only event layer for teams, agents, lanes, plugins, and merge attempts.

Possible storage options:

- v1: `.tastecode/work-ledger/events.jsonl` plus compacted summaries;
- v2: SQLite with JSON event payloads and indexed fields;
- optional: commit/sync selected ledger artifacts into git for portability.

Events to record:

- team created / started / completed / failed;
- lane assigned / started / heartbeat / blocked / recovered / completed;
- workspace created / branch updated / merge requested;
- tool failure / diagnostic / recovery prompt generated;
- plugin run started / succeeded / failed;
- user nudge / agent handoff / session continuation;
- verification gate started / passed / failed.

Why this matters:

- lets agents restart without losing operational state;
- gives Flutter UI a single timeline for workforce activity;
- unlocks health monitoring and recovery rules;
- gives future mobile/public runtime logs a stable format.

Implementation anchor:

- Add `go/internal/runtime/workledger` or `go/internal/workledger`.
- Call it from `agent_runner.go`, `team_status.go`, `team_orchestrator.go`, plugin tool execution, and workforce handlers.

### Recommendation 2: Introduce Mailbox + Handoff Primitives

Gas Town’s mail / nudge / handoff model addresses a common multi-agent failure: agents complete or crash without preserving the decision context needed by the next session.

TasteCode can add a small native abstraction:

```text
.tastecode/agents/
  <agent-id>/
    inbox.jsonl
    outbox.jsonl
    handoff.md
    blockers.jsonl
```

Candidate APIs/tools:

- `team_message` or `agent_mail`: send message to one lane, all lanes, or role group;
- `agent_handoff`: write/read a structured handoff note;
- `agent_blocker`: create/ack/resolve blockers;
- UI: show unread lane messages and blocker status in workforce panel.

This should integrate with existing lane event/blocker fields in `teamAgentSnapshot` rather than creating a separate UI concept.

### Recommendation 3: Make Isolated Workspaces First-Class

Gas Town’s “Hooks” work because every worker has durable git-backed state. TasteCode already supports isolated workspaces/worktrees, but should expose the state more explicitly.

Enhancements:

- show `workspace_mode`, branch, repo, managed status, and stale-base status prominently in the UI;
- add stable workspace lifecycle events to the ledger;
- keep a per-agent `README.md` or `AGENT_CONTEXT.md` in managed worktrees with assignment, tools, and done criteria;
- add cleanup policies: keep successful branches for N days, preserve failed worktrees until user resolves.

Implementation anchors:

- `go/internal/tools/agent.go` for creation/cleanup;
- `team_status.go` snapshot already has the fields to display;
- `team_cleanup.go` for retention policy;
- Flutter workforce components for visibility.

### Recommendation 4: Add Refinery-Like Merge Queue States

TasteCode’s `merge_policy` and `team_orchestrator` should evolve toward a small Bors-style merge pipeline.

State model:

1. `merge_requested`
2. `batch_created`
3. `verification_running`
4. `verification_passed` / `verification_failed`
5. `merged` / `skipped` / `needs_fix`
6. `recovery_dispatched`

Initial gate choices:

- `git status --porcelain` cleanliness;
- changed files summary;
- project-defined verification command from `.tastecode/settings.json`;
- Go tests for Go-only changes;
- Flutter tests for Flutter-only changes;
- optional model-generated review summary.

Avoid implementing full bisecting queues immediately. Start by recording queue state and running one deterministic verification stack.

Implementation anchor:

- `go/internal/runtime/team_orchestrator.go` and `team_status.go` orchestration snapshots.

### Recommendation 5: Add a Coding Runtime Provider Registry

TasteCode model routing handles LLM APIs. Gastown’s provider preset model handles external coding CLIs. TasteCode can add a separate registry for “agent runtime providers” used by team lanes or terminal-backed agents.

A TasteCode-native preset might include:

```json
{
  "version": 1,
  "providers": {
    "codex-cli": {
      "command": "codex",
      "args": ["--dangerously-bypass-approvals-and-sandbox"],
      "processNames": ["codex"],
      "promptMode": "stdin",
      "readyDelayMs": 3000,
      "resume": { "style": "subcommand", "value": "resume" },
      "instructionsFile": "AGENTS.md",
      "nonInteractive": { "subcommand": "exec", "promptFlag": "-p", "outputFlag": "--json" }
    }
  }
}
```

This should not replace current API-model routing. It should be a second execution backend for lanes that need real CLI-native behavior.

Potential path:

- `.tastecode/runtime-providers.json` or a section in `.tastecode/settings.json`;
- Go structs under `go/internal/runtimeproviders`;
- UI settings tab for provider presets;
- `team_create` can accept `runtime_provider` in addition to `provider/model/base_url`.

### Recommendation 6: Extend Plugin Run History with Gates

TasteCode plugins are already manifest-driven. Borrow Gas Town’s gate/run/digest idea to support recurring maintenance or setup workflows.

Add optional manifest section:

```json
{
  "workflows": [
    {
      "id": "doctor-nightly",
      "title": "Nightly plugin doctor",
      "gate": { "type": "cron", "schedule": "0 3 * * *" },
      "tool": "doctor",
      "input": { "mode": "full" },
      "timeoutSeconds": 300,
      "recordHistory": true
    }
  ]
}
```

Use cases:

- MCP provider smoke tests;
- plugin dependency checks;
- marketplace catalog refresh;
- docs generation;
- local helper setup validation.

Implementation anchor:

- `go/internal/plugin` manifest model;
- existing cron/task facilities;
- work ledger for run results.

### Recommendation 7: Session Continuation / “Seance” for TasteCode

TasteCode already persists sessions and agent conversation previews. Add a user-facing and model-facing primitive for querying previous lane sessions.

Simple v1:

- `agent_session_search`: list prior agent sessions by team, lane, branch, responsibility, or changed files;
- `agent_session_summary`: return compact summary plus links to JSONL/conversation files;
- UI: workforce lane “Previous context” button.

This is lower risk than trying to fork/resume external model sessions and gives much of the benefit.

## Direct Vendoring vs Pattern Adaptation

### Do Not Directly Replace TasteCode Runtime with `gt`

Reasons:

- TasteCode already owns a Go runtime, Flutter UI, MCP bridge, plugins, model routing, and public/mobile gateway concerns.
- Gas Town assumes a Town/Rig/tmux/Beads worldview that would be intrusive.
- Gas Town’s terminology and workflows are powerful but different from TasteCode’s beginner-focused MCP/plugin marketplace UX.
- Some Gas Town plugin pieces are design proposals, not production features.

### Safe Integration Modes

1. **Research-only pattern borrowing**: recommended default.
2. **Optional external tool plugin**: expose `gt` setup/status commands if users already use Gas Town.
3. **Import selected schemas/ideas**: provider presets, gate specs, work ledger event fields.
4. **Do not import internal Go packages**: Gas Town docs explicitly warn provider integrations not to couple to internals.

## Proposed Roadmap

### Phase 0: Alignment and Vocabulary

- Map Gas Town concepts to TasteCode terms in docs.
- Decide user-facing language: avoid exposing “polecat/deacon/refinery” unless explicitly creating a power-user mode.
- Add architecture note linking this research from the team-agent docs.

Acceptance:

- This doc exists.
- Open questions are captured as follow-up issues/plans.

### Phase 1: Work Ledger MVP

- Implement append-only JSONL event writer/reader.
- Add event emission for team create, lane start, lane activity, lane complete/fail, blocker changes, and orchestration verification.
- Add `/api/workforce/events` support if current endpoint does not already provide durable replay from disk.
- Add tests around event append/replay/compaction boundaries.

Acceptance:

- Killing/restarting TasteCode preserves lane timeline.
- Flutter workforce can reconstruct recent team history from persisted events.

### Phase 2: Mailbox / Handoff

- Add per-agent inbox/outbox/handoff files.
- Add tools/API endpoints for send/list/ack messages.
- Include unread/blocker counts in team snapshots.
- Teach autonomous/team prompts to write handoff notes before completion.

Acceptance:

- A failed lane can be restarted with its previous assignment, handoff, and blocker history.

### Phase 3: Merge Queue Visibility

- Add explicit merge queue state to `TeamOrchestration`.
- Run one verification stack before merges.
- Record merge attempts in ledger.
- Surface merge queue status in right panel/workforce UI.

Acceptance:

- User can see which agent branch is waiting, verifying, merged, failed, or skipped.

### Phase 4: Runtime Provider Presets

- Define `runtimeProvider` schema for external coding CLIs.
- Add CLI-backed lane execution as an opt-in experimental backend.
- Start with one provider: Codex CLI or Claude Code, depending on local support.
- Add readiness/fallback strategy and safety warnings.

Acceptance:

- A `team_create` lane can run through a configured external CLI provider without changing core model routing.

### Phase 5: Plugin Workflow Gates

- Extend plugin manifest with optional gated workflows.
- Execute via existing task/cron infrastructure.
- Record plugin run events in ledger.
- Show history in plugin details UI.

Acceptance:

- A plugin can declare a smoke-test workflow that runs manually and records durable results.

## Risks and Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Concept overload | UI becomes harder for beginners | Keep Gas Town terms internal; expose “team,” “lane,” “handoff,” “verification” |
| Duplicate orchestration systems | Maintenance burden | Extend existing `team_create` / `autonomous`; do not add separate `gt` orchestration path |
| Unsafe external CLI execution | Security and data loss | Make CLI-backed providers opt-in; require permissions; use workspace isolation; surface commands before launch |
| Ledger growth | Performance / disk usage | JSONL compaction and summaries; retention policy; SQLite if needed |
| Merge automation breaks branches | User trust loss | Start with verification-only visibility; require explicit merge policy; keep branches recoverable |
| Provider-specific hacks | Fragility | Use registry/preset schema; avoid hardcoding providers into core switches |

## Open Questions

1. Should the work ledger be JSONL-first or SQLite-first?
2. Should ledger artifacts be committed into git, or kept local under `.tastecode/`?
3. Which current team/orchestration fields are authoritative versus derived?
4. What verification command should be the default for mixed Go + Flutter workspaces?
5. Should runtime provider presets live in `.tastecode/settings.json`, plugin manifests, or a separate file?
6. How should mobile/public runtime views redact agent logs and tool arguments?
7. Should MCP provider smoke tests use the same gated workflow mechanism as plugins?

## Suggested Next Implementation Task

Implement **Work Ledger MVP** as the first concrete step. It is the lowest-risk, highest-leverage adaptation from Gas Town because it strengthens existing TasteCode features without forcing a new runtime model.

Suggested task prompt:

> Add a TasteCode work ledger MVP under `go/internal/workledger` with JSONL append/replay, event types for team/lane lifecycle, tests, and initial emission from team creation/status/orchestration paths. Preserve current APIs while enabling `/api/workforce/events` to replay persisted events after restart.

## References

- Gas Town repository: https://github.com/gastownhall/gastown
- Gas Town README concepts: Mayor, Town, Rig, Crew, Polecat, Hooks, Convoys, Beads, Witness, Deacon, Refinery, Seance, Wasteland.
- Gas Town plugin design: `docs/design/plugin-system.md` in upstream repo.
- Gas Town agent provider integration: `docs/agent-provider-integration.md` in upstream repo.
- TasteCode plugin architecture: `docs/superpowers/diagrams/tastecode-plugin-architecture.md`.
- TasteCode MCP architecture: `docs/superpowers/diagrams/mcp-architecture.md`.
- TasteCode runtime entry points: `go/internal/runtime/autonomous.go`, `go/internal/runtime/agent_runner.go`, `go/internal/runtime/team_status.go`, `go/internal/runtime/team_orchestrator.go`.
- TasteCode plugin and MCP entry points: `go/internal/plugin/plugin.go`, `go/internal/mcp/bridge.go`, `go/internal/webui/routes.go`.
