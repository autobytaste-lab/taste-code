# Development Plan

Derived from ROADMAP.md. Each phase maps to a ROADMAP phase, lists the key implementation files, tracks status, and provides verification criteria.

Verification after every phase (from `rust/`):
```bash
cargo fmt
cargo clippy --workspace --all-targets -- -D warnings
cargo test --workspace
```

---

## Phase 1 — Reliable Worker Boot

**Goal:** Workers have deterministic lifecycle states; trust prompts and startup blocks are machine-visible and auto-resolvable.

### Status: Largely complete

| Item | File | Status |
|---|---|---|
| `WorkerStatus` state machine (`Spawning → TrustRequired → ReadyForPrompt → PromptAccepted → Running → Finished/Failed`) | `runtime/src/worker_boot.rs` | ✓ done |
| Trust auto-resolve + trust gate cleared gating | `runtime/src/trust_resolver.rs` | ✓ done |
| `WorkerRegistry` with `session_control` | `runtime/src/session_control.rs` | ✓ done |
| Prompt misdelivery detection + replay recovery | `runtime/src/recovery_recipes.rs` | ✓ done |
| Boot preflight / doctor contract | `rusty-claude-cli/src/main.rs` (`/doctor`) | ✓ done |

### Remaining tasks

#### 1a — Emit WorkerStatus to `.tastecode/worker-state.json`

`WorkerRegistry::transition()` in `worker_boot.rs` must atomically write `.tastecode/worker-state.json` on every state change. This is the blessed observability surface for clawhip (HTTP endpoint is out-of-scope — tastecode is a plugin, cannot add routes to `opencode serve`).

**Fields to emit:**
```json
{
  "status": "ready_for_prompt",
  "is_ready": true,
  "trust_gate_cleared": true,
  "last_event": "trust_resolved",
  "seconds_since_update": 3,
  "updated_at": "2026-04-18T10:00:00Z"
}
```

**Files to change:**
- `runtime/src/worker_boot.rs` — add `emit_state_file()` called from `WorkerRegistry::transition()`
- `rusty-claude-cli/src/main.rs` — add `tastecode state` subcommand that reads and prints `.tastecode/worker-state.json`

**Test:** `tastecode state --output-format json` emits valid JSON with expected fields after a worker transition.

#### 1b — `trusted_roots` default in config

Workers with no `trusted_roots` stall at `TrustRequired`. Batch tooling must not need to pass this field on every `WorkerCreate`.

**Files to change:**
- `runtime/src/config.rs` — add `trusted_roots: Vec<String>` field to `RuntimeConfig`
- `runtime/src/worker_boot.rs` — `WorkerRegistry::spawn_worker()` merges config-level roots with per-call overrides
- `runtime/src/config_validate.rs` — validate new field

**Test:** config with `trusted_roots = ["/tmp"]` → worker spawned in `/tmp/x` auto-resolves trust without caller passing the field.

---

## Phase 2 — Event-Native Clawhip Integration

**Goal:** All lane lifecycle transitions emit typed, machine-readable events. Downstream claws never infer state from prose.

### Status: Core schema done; structured reporting contract not yet built

| Item | File | Status |
|---|---|---|
| `LaneEvent` enum (`Started/Blocked/Failed/Finished`) | `runtime/src/lane_events.rs` | ✓ done |
| `LaneEvent::new()` typed constructor | `runtime/src/lane_events.rs` | ✓ done |
| `SummaryCompressor` wired into lane event pipeline | `runtime/src/summary_compression.rs` | ✓ done |
| Lane completion auto-detection (`LaneContext::completed`) | `tools/src/lane_completion.rs` | ✓ done |
| `LaneCommitProvenance` with branch/worktree/supersession metadata | `runtime/src/lane_events.rs` | ✓ done |
| Per-worktree session isolation (`SessionStore` namespace) | `runtime/src/session.rs` | ✓ done |
| Session event ordering + terminal-state reconciliation | — | ✗ not built |
| Event provenance / environment labeling | — | ✗ not built |
| Session identity completeness at creation time | — | ✗ not built |
| Duplicate terminal-event suppression | — | ✗ not built |
| Nudge acknowledgment / dedupe contract | — | ✗ not built |
| Stable roadmap-id assignment | — | ✗ not built |
| Report backpressure / delta-first summaries | — | ✗ not built |
| No-change / no-op acknowledgment | — | ✗ not built |
| Observation freshness / staleness-age contract | — | ✗ not built |

### Remaining tasks

#### 2a — Terminal-event ordering and reconciliation (ROADMAP §4.5)

`LaneEvent` emissions can arrive out-of-order when a session burst (`completed → idle → error → completed`) crosses a transport drop. Add causal sequence numbers to lifecycle events and a reconciler that collapses duplicates into one canonical terminal outcome.

**Files to change / create:**
- `runtime/src/lane_events.rs` — add `seq: u64` field to `LaneEvent`; add `LaneEventReconciler::reconcile()` that returns the canonical terminal outcome when multiple terminal events arrive for the same lane
- `tools/src/lib.rs` — wire reconciler before agent manifests are written

**Test:** feed `[Finished(seq=1), Idle(seq=2), Failed(seq=3), Finished(seq=4)]` → reconciler returns `Finished(seq=4)` as canonical outcome.

#### 2b — Event provenance labeling (ROADMAP §4.6)

Every emitted event must carry source kind (`live_lane`, `test`, `healthcheck`, `replay`, `transport`), environment/channel label, and emitter identity so clawhip can filter test noise from production truth.

**Files to change / create:**
- `runtime/src/lane_events.rs` — add `EventProvenance { source_kind, env_label, emitter_id, confidence }` struct; attach to `LaneEvent`
- `tools/src/lib.rs` — populate provenance when events are constructed

**Test:** events emitted from test harness carry `source_kind = "test"` and are not mistaken for live-lane state.

#### 2c — Session identity completeness (ROADMAP §4.7)

New sessions must emit stable title, workspace/worktree path, and purpose at creation time. Unknown fields emit typed placeholders, not bare `"(untitled)"`.

**Files to change:**
- `runtime/src/session.rs` — `SessionRecord` gains `title: SessionTitle` (enum: `Known(String)` | `Pending(String /* reason */)`) and `workspace_root: Option<PathBuf>`
- `runtime/src/lane_events.rs` — `LaneEvent::Started` carries the enriched `SessionRecord`

**Test:** creating a session without a title emits `title: Pending("not yet assigned")`, not `"(untitled)"`.

#### 2d — Duplicate terminal-event suppression (ROADMAP §4.8)

Repeated `completed`/`failed` notifications for the same lane collapse to one actionable finish event downstream.

**Files to change / create:**
- `runtime/src/lane_events.rs` — add `terminal_fingerprint(lane_id, outcome)` fn; add `TerminalEventDeduplicator` with a short reconciliation window (configurable, default 30s)
- Wire into `tools/src/lib.rs` before channel emission

**Test:** five identical `Finished` events within 5s for the same lane → one event reaches the downstream consumer.

#### 2e — Delta-first report backpressure (ROADMAP §4.18–4.19)

Periodic dogfood summaries emit compact delta-first payloads. Unchanged items are collapsed. No-change cycles emit a `{type: "noop", nudge_id: "..."}` acknowledgment instead of a re-broadcast of the full backlog.

**Files to change / create:**
- `runtime/src/summary_compression.rs` — add `DeltaSummary { changed: Vec<ReportField>, unchanged_count: usize, noop: bool, nudge_id: Option<String> }`
- `tools/src/lib.rs` — use `DeltaSummary` when building `LaneEvent::Finished` detail

**Test:** two identical consecutive reports → second is emitted as `noop` with `nudge_id` bound.

#### 2f — Observation freshness contract (ROADMAP §4.20)

Every reported status, pinpoint, and blocker carries `observed_at` timestamp and `age_seconds`. Stale observations degrade from `current` to `stale` when age exceeds TTL.

**Files to change:**
- `runtime/src/lane_events.rs` — add `FreshnessInfo { observed_at: DateTime<Utc>, ttl_seconds: u64 }` to blocker and status fields; add `is_stale()` helper
- `tools/src/lib.rs` — populate `observed_at` at emission time

**Test:** observation with TTL=60 written 90s ago → `is_stale()` returns true.

---

## Phase 3 — Branch/Test Awareness and Auto-Recovery

**Goal:** Stale branches are detected before broad test runs. Common failures have automatic one-attempt recovery. Green-ness is graded and unambiguous.

### Status: Mostly complete

| Item | File | Status |
|---|---|---|
| Stale-branch detection (`branch.stale_against_main`) | `runtime/src/stale_branch.rs` | ✓ done |
| Recovery recipes (trust prompt, prompt misdelivery, stale branch, MCP handshake) | `runtime/src/recovery_recipes.rs` | ✓ done |
| Green-ness contract (targeted / package / workspace / merge-ready) | `runtime/src/green_contract.rs` | ✓ done |
| `test.hung` classification + per-test timeouts | `runtime/src/green_contract.rs` | ✓ done |

### Remaining tasks

#### 3a — Recovery attempt ledger (ROADMAP §8.5)

Make automatic recovery progress machine-readable so clawhip can see what has been tried, what is still running, and why escalation occurred.

**Files to change / create:**
- `runtime/src/recovery_recipes.rs` — add `RecoveryLedger { recipe_id, attempts: Vec<RecoveryAttempt>, state, last_failure, escalation_reason }`
- `RecoveryAttempt` fields: `started_at`, `finished_at`, `outcome (succeeded/failed/exhausted)`
- Emit `LaneEvent` with ledger snapshot when escalation triggers

**Test:** trust-prompt recovery attempted twice → ledger shows `state: exhausted`, `escalation_reason: "max_attempts_reached"`.

#### 3b — `blocked.subphase` contract (ROADMAP §6.5)

When `lane.blocked` is emitted, also expose which subphase stopped progress:
`blocked.trust_prompt | blocked.prompt_delivery | blocked.plugin_init | blocked.mcp_handshake | blocked.branch_freshness | blocked.test_hang | blocked.report_pending`

**Files to change:**
- `runtime/src/lane_events.rs` — add `BlockedSubphase` enum to `LaneEvent::Blocked` variant
- `runtime/src/recovery_recipes.rs` — populate `subphase` when escalating

**Test:** MCP handshake failure → `LaneEvent::Blocked { subphase: MchHandshake }` is emitted.

#### 3c — Transport outage vs lane failure boundary (ROADMAP §5.5)

When the control server drops, annotate impacted lanes with `blocked_by_transport` rather than rewriting them as ordinary lane errors. Preserve last-known-good state before transport loss.

**Files to change / create:**
- `runtime/src/lane_events.rs` — add `LaneEvent::TransportOutage { scope, impacted_lanes: Vec<LaneId> }`; add `BlockedReason::Transport` variant
- Wire transport-down detection from `runtime/src/remote.rs` or `runtime/src/sse.rs`

**Test:** simulated server-down → impacted lanes emit `blocked_reason: transport`, not `failed`.

---

## Phase 4 — Claws-First Task Execution

**Goal:** Work can be dispatched as typed packets. Policy rules are executable. A machine-readable lane board surfaces full system status.

### Status: Mostly complete

| Item | File | Status |
|---|---|---|
| `TaskPacket` struct with validation and serialization | `runtime/src/task_packet.rs` | ✓ done |
| `TaskScope` resolution (workspace/module/single-file/custom) | `runtime/src/task_packet.rs` | ✓ done |
| Policy engine (merge, stale-branch, recovery, closeout rules) | `runtime/src/policy_engine.rs` | ✓ done |
| Lane board / machine-readable status API | `tools/src/lib.rs` | ✓ done |
| Agent manifest derived machine states | `runtime/src/session.rs` | ✓ done |

### Remaining tasks

#### 4a — Running-state liveness heartbeat (ROADMAP §12.5)

While a lane is `working`, emit a lightweight heartbeat so clawhip can distinguish quiet-but-progressing from silent stall.

**Fields:** `current_phase`, `seconds_since_last_progress`, `seconds_since_last_heartbeat`, `active_step_label`, `background_work_expected: bool`

**Files to change / create:**
- `runtime/src/worker_boot.rs` — add `HeartbeatEmitter` that fires every N seconds (configurable, default 15s) while `WorkerStatus == Running`
- Appends a `LaneEvent::Heartbeat` variant to `lane_events.rs`
- Writes updated heartbeat fields into `.tastecode/worker-state.json`

**Test:** lane in `Running` for 20s with no other events → at least one `Heartbeat` event emitted.

#### 4b — Policy-blocked action handoff (ROADMAP §4.37)

Policy-blocked requests (e.g. direct `main` push) emit a structured refusal with the next safe execution path, not just freeform prose.

**Files to change:**
- `runtime/src/policy_engine.rs` — add `PolicyRefusal { reason: PolicyBlockReason, governing_policy, safe_fallback: Option<FallbackAction> }` returned from `evaluate_action()`
- `runtime/src/lane_events.rs` — add `LaneEvent::PolicyBlocked { refusal: PolicyRefusal }`

**Test:** `merge_to_main` action → `PolicyRefusal { reason: MainPushForbidden, safe_fallback: CreatePr }` is returned.

---

## Phase 5 — Plugin and MCP Lifecycle Maturity

**Goal:** Every plugin/MCP integration has a config-validation contract, startup healthcheck, degraded-mode behavior, and structured shutdown.

### Status: Mostly complete

| Item | File | Status |
|---|---|---|
| MCP degraded-startup reporting | `runtime/src/mcp_stdio.rs` | ✓ done |
| Failed server classification (startup/handshake/config/partial) | `runtime/src/mcp_stdio.rs` | ✓ done |
| Plugin lifecycle init/shutdown + test isolation | `plugins/src/lib.rs`, `plugins/src/test_isolation.rs` | ✓ done |
| MCP lifecycle hardening | `runtime/src/mcp_lifecycle_hardened.rs` | ✓ done |
| Broken plugin load failures surfaced in `plugin_registry_report` | `plugins/src/lib.rs` | ✓ done |

### Remaining tasks

#### 5a — Hook JSON failure opacity (ROADMAP Backlog #42)

When a hook emits malformed JSON, the error must carry: hook phase/name, command/path, exit status, and a bounded raw stdout/stderr preview. Class: `hook_invalid_json`.

**Files to change:**
- `runtime/src/hooks.rs` — extend `HookRunResult` to carry `raw_stdout_preview: Option<String>` (max 500 chars) and `hook_failure_class: Option<HookFailureClass>`
- Add `HookFailureClass::InvalidJson { hook_name, exit_status, preview }` variant
- `rusty-claude-cli/src/main.rs` — render `hook_invalid_json` events with the preview

**Test:** hook returning `{"invalid": json}` → error includes hook name, exit status, and raw preview.

#### 5b — MCP end-to-end lifecycle parity audit (ROADMAP §14)

Audit and close gaps across: config load → server registration → spawn/connect → initialize handshake → tool/resource discovery → invocation path → error surfacing → shutdown/cleanup.

**Files to review:**
- `runtime/src/mcp.rs`, `mcp_client.rs`, `mcp_server.rs`, `mcp_tool_bridge.rs`, `mcp_lifecycle_hardened.rs`

**Deliverable:** parity matrix listing each lifecycle stage, current test coverage, and any gap. Close gaps with regression tests before marking done.

---

## Immediate Backlog — High Priority Remaining Items

These were filed in ROADMAP.md and are not yet marked done.

### B1 — Auth error copy: env-var / bearer-token mismatch hints

**Done (partially — `ff1df4c`):** `MissingCredentials` carries adjacent-provider hints and Anthropic 401+`sk-ant-*` bearer gets a correction hint.

**Remaining:** Wire the deeper provider routing fix (#29 — `DynamicApiClient`) so prefix routing (`openai/model`) wins over `ANTHROPIC_API_KEY` presence. **Status: done at `8dc6580`** — verify on current HEAD.

### B2 — `.tastecodeIgnore` / token-risk preflight (ROADMAP §4.41–4.43)

New users burn tokens on junk. Needed:
1. Document whether `.tastecodeIgnore` / `.claudeignore` / `.gitignore` are honored in `rust/README.md`
2. First-run workspace weight preview — scan for high-risk token sinks before deep indexing
3. Quick-apply action to narrow scope or generate ignore stub

**Files to change / create:**
- `rusty-claude-cli/src/main.rs` — add `WorkspaceScopePreflight` that runs before first session start; emits `{type: "workspace_weight_warning", heavy_dirs: [...], recommendation: "..."}`
- `rust/README.md` — add "Reducing context bloat" section

### B3 — Scope the remaining 4.x structured reporting items

ROADMAP §4.9–4.36 describe an extensive structured reporting contract (ownership/scope binding, nudge acknowledgment, roadmap-id assignment, field-level delta attribution, schema versioning, consumer capability negotiation, audience-specific projections, redaction provenance, etc.).

These are **not yet prioritized for implementation**. When picked up, address in this order:
1. §4.9 Lane ownership / scope binding — highest value for clawhip filtering
2. §4.10 Nudge acknowledgment / dedupe — stops synthetic follow-ups
3. §4.11 Stable roadmap-id assignment — enables machine-trackable pinpoints
4. §4.12 Roadmap item lifecycle state — stops re-reporting resolved gaps
5. §4.18–4.19 Backpressure / no-op acknowledgment — reduces channel noise
6. §4.20–4.23 Freshness, fact/hypothesis labeling, negative-evidence — observability quality
7. §4.24–4.36 Schema versioning, projections, redaction — defer until consumer demand justifies the complexity

---

## Dependency Summary

| Phase | Key crates touched | New crates |
|---|---|---|
| 1 | `runtime`, `rusty-claude-cli` | none |
| 2 | `runtime`, `tools` | none |
| 3 | `runtime` | none |
| 4 | `runtime`, `tools` | none |
| 5 | `runtime`, `plugins` | none |

---

## Out of Scope

- Full-screen ratatui TUI (`--tui` flag) — tracked separately in the original TUI plan; not required for clawability
- Voice capture, mascot animation, kitty image protocol
- HTTP `/state` endpoint in `opencode serve` — requires upstream PR to sst/opencode; file-based `.tastecode/worker-state.json` is the canonical surface
- Session branching UI — backend supports branching; CLI flag sufficient
- `acpx`/`use-droid`/`run-acpx` executor quirks — external tooling, not in-repo scope

---

## File Reference Map

| This project | ROADMAP item |
|---|---|
| `runtime/src/worker_boot.rs` | Phase 1 — WorkerStatus state machine + state file emission |
| `runtime/src/trust_resolver.rs` | Phase 1 — trust auto-resolve |
| `runtime/src/session_control.rs` | Phase 1 — structured session control API |
| `runtime/src/config.rs` | Phase 1 — trusted_roots config field |
| `runtime/src/lane_events.rs` | Phase 2 — canonical lane event schema, provenance, reconciliation |
| `runtime/src/summary_compression.rs` | Phase 2 — delta-first summaries |
| `tools/src/lane_completion.rs` | Phase 2 — lane completion auto-detection |
| `runtime/src/stale_branch.rs` | Phase 3 — stale-branch detection |
| `runtime/src/recovery_recipes.rs` | Phase 3 — recovery recipes + ledger |
| `runtime/src/green_contract.rs` | Phase 3 — green-ness contract |
| `runtime/src/task_packet.rs` | Phase 4 — typed task packet |
| `runtime/src/policy_engine.rs` | Phase 4 — policy engine |
| `runtime/src/mcp_stdio.rs` | Phase 5 — MCP degraded startup |
| `runtime/src/mcp_lifecycle_hardened.rs` | Phase 5 — MCP lifecycle parity |
| `plugins/src/lib.rs` | Phase 5 — plugin lifecycle contract |
| `plugins/src/hooks.rs` | Backlog B1 — hook JSON failure opacity |
