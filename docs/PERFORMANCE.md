# TasteCode — Long-Session Performance Guide

Addresses the specific pattern where context window growth makes model responses
progressively slower and more expensive during extended claw sessions.

---

## Root Causes in This Codebase

| Problem | Location | Effect |
|---|---|---|
| Compaction summary is metadata-only | `runtime/src/compact.rs:summarize_messages` | Summary carries no semantic content — model loses task context after compaction |
| Completion cache TTL is 30s | `api/src/prompt_cache.rs:DEFAULT_COMPLETION_TTL_SECS` | Nearly every repeated prompt misses cache; full re-evaluation on each turn |
| New Tokio runtime per bash call | `runtime/src/bash.rs` | 500+ bash calls = 500 runtime alloc/dealloc cycles; memory fragmentation under load |
| New HTTP client per WebFetch | `tools/src/lib.rs:build_http_client` | Connection pool torn down and recreated on each fetch |
| Worker events unbounded | `runtime/src/worker_boot.rs:Worker.events` | Long sessions accumulate hundreds of events per worker, inflating session size |
| Task messages/output unbounded | `runtime/src/task_registry.rs` | Tasks with 1000+ updates or large stdout keep all content in memory |
| Global registries never evict | `tools/src/lib.rs:global_*_registry` | LSP caches, MCP schemas, completed tasks grow for the whole process lifetime |

---

## Fix 1 — Richer Compaction Summaries (Highest Impact)

The current `summarize_messages` in `compact.rs` produces structural metadata
(message counts, tool names, file paths) but no semantic content. After
compaction, the model no longer knows *what decision was made* or *what code was
written* — it can only see turn counts.

**Change**: Before dropping messages, extract assistant conclusions and pending
work items as prose, not just bullet counts.

```rust
// runtime/src/compact.rs — extend summarize_messages()

fn extract_assistant_conclusions(messages: &[ConversationMessage]) -> Vec<String> {
    messages
        .iter()
        .filter(|m| m.role == MessageRole::Assistant)
        .filter_map(first_text_block)
        .filter(|text| text.len() > 60)          // skip short acks
        .rev()
        .take(5)
        .map(|text| truncate_summary(text, 300))
        .collect::<Vec<_>>()
        .into_iter()
        .rev()
        .collect()
}
```

Add to the `lines` vec in `summarize_messages`:

```rust
let conclusions = extract_assistant_conclusions(messages);
if !conclusions.is_empty() {
    lines.push("- Key assistant conclusions:".to_string());
    lines.extend(conclusions.into_iter().map(|c| format!("  - {c}")));
}
```

This keeps the compaction cost-free (no extra API call) while giving the model
enough semantic context to continue without re-deriving prior decisions.

---

## Fix 2 — Tune Compaction Thresholds

`CompactionConfig::default()` preserves only 4 recent messages and triggers at
10 000 estimated tokens. For a claw session with large tool outputs (e.g. bash
returning file trees), this fires too late and removes too many messages at once.

Recommended config for agent sessions:

```rust
impl Default for CompactionConfig {
    fn default() -> Self {
        Self {
            preserve_recent_messages: 8,     // was 4 — keep more tail context
            max_estimated_tokens: 6_000,     // was 10_000 — compact earlier, more often
        }
    }
}
```

Compacting earlier and more often keeps each summary smaller and more accurate
than one large summary of 200 messages.

---

## Fix 3 — Extend Completion Cache TTL

`DEFAULT_COMPLETION_TTL_SECS = 30` means cached completions expire in 30 seconds.
For a claw session issuing the same `tastecode doctor` or `tastecode status` call
repeatedly, every invocation after 30s pays full inference cost.

```rust
// api/src/prompt_cache.rs
const DEFAULT_COMPLETION_TTL_SECS: u64 = 5 * 60;  // was 30 — match prompt cache TTL
```

For deterministic read-only queries (status checks, doctor, config reads) the
output does not change between calls in the same session. A 5-minute TTL
eliminates redundant API calls during the typical agent planning loop.

---

## Fix 4 — Shared Tokio Runtime for Bash

Each synchronous bash call in `runtime/src/bash.rs` creates a full
`tokio::runtime`. Over 500 calls this is 500 scheduler allocations.

```rust
// runtime/src/bash.rs
use std::sync::OnceLock;
use tokio::runtime::{Builder, Runtime};

fn bash_runtime() -> &'static Runtime {
    static RT: OnceLock<Runtime> = OnceLock::new();
    RT.get_or_init(|| {
        Builder::new_current_thread()
            .enable_all()
            .build()
            .expect("bash runtime")
    })
}

// Replace the inline Builder::new_current_thread().build() call with:
fn execute_bash(input: BashCommandInput, ...) -> io::Result<BashCommandOutput> {
    bash_runtime().block_on(execute_bash_async(input, sandbox_status, cwd))
}
```

---

## Fix 5 — Shared HTTP Client

```rust
// tools/src/lib.rs
fn http_client() -> &'static reqwest::blocking::Client {
    static CLIENT: OnceLock<reqwest::blocking::Client> = OnceLock::new();
    CLIENT.get_or_init(|| {
        reqwest::blocking::Client::builder()
            .timeout(Duration::from_secs(20))
            .redirect(reqwest::redirect::Policy::limited(10))
            .user_agent("clawd-rust-tools/0.1")
            .build()
            .expect("http client")
    })
}

// Replace build_http_client() call in execute_web_fetch:
fn execute_web_fetch(input: &WebFetchInput) -> Result<WebFetchOutput, String> {
    let client = http_client();
    // ...
}
```

---

## Fix 6 — Cap Worker Events and Task Output

Prevents session-level memory growth during long agent runs. See `LEAK-MEMORY.md`
Priority 1 items for full code snippets.

Quick caps to add:

```rust
// runtime/src/worker_boot.rs
const MAX_WORKER_EVENTS: usize = 256;

// runtime/src/task_registry.rs
const MAX_TASK_OUTPUT_BYTES: usize = 1_048_576;  // 1 MiB
const MAX_TASK_MESSAGES: usize = 500;
```

Apply ring-buffer semantics: drain the front half when the limit is hit, keep
the recent tail.

---

## Fix 7 — Hard-Delete Completed Tasks and Teams

`TaskRegistry`, `TeamRegistry`, and `CronRegistry` use soft deletes that leave
entries in memory. For long sessions with many worker cycles:

```rust
// runtime/src/task_registry.rs
pub fn remove_completed(&self) {
    let mut inner = self.inner.lock().unwrap_or_else(PoisonError::into_inner);
    inner.tasks.retain(|_, task| {
        !matches!(task.status, TaskStatus::Completed | TaskStatus::Failed)
    });
}
```

Call this from the session cleanup path or expose it as a `TaskGC` tool so
claw workflows can trigger it at phase boundaries.

---

## Architectural Pattern — Phase Boundary Context Resets

For multi-phase claw sessions, the most effective technique is not tuning
individual thresholds but structuring work so context is never allowed to grow
unboundedly.

Pattern:

1. At the start of a phase, write all relevant state to files (not conversation).
2. Execute the phase with a focused context (system prompt + task files only).
3. At phase end, write results to files, then start a new session for the next phase.
4. The new session reads files — it never inherits the previous session's full turn history.

This is already the philosophy articulated in `PHILOSOPHY.md`:
> notification routing is pushed out of the agent context window

Apply the same principle to *all* state: push decisions, results, and pending
work into files at phase boundaries so they survive context resets without
inflating session token counts.

---

## Measurement

Before tuning, instrument what is actually growing:

```bash
# Watch session token estimate as a session progresses
tastecode session info --json | jq '.estimated_tokens'

# Check prompt cache hit rate
tastecode cache stats

# Count live tasks and workers
tastecode task list | wc -l
tastecode worker list | wc -l
```

Check `PromptCacheStats.unexpected_cache_breaks` after long sessions — an
unexpected break means the prompt fingerprint was stable but cache tokens
dropped, which points to provider-side eviction rather than client-side
configuration.

---

## Priority Order

| Priority | Fix | Effort | Impact |
|---|---|---|---|
| 1 | Richer compaction summaries | Medium | High — model retains task context across compactions |
| 2 | Earlier compaction threshold (6k tokens) | Trivial | High — prevents single large context dump |
| 3 | Completion cache TTL → 5m | Trivial | Medium — cuts redundant API calls in planning loops |
| 4 | Phase boundary context resets (architectural) | Medium | High — eliminates unbounded growth by design |
| 5 | Shared Tokio runtime | Small | Medium — reduces fragmentation in bash-heavy sessions |
| 6 | Worker event / task output caps | Small | Medium — prevents MB-scale memory growth in long sessions |
| 7 | Hard-delete completed tasks | Small | Low-Medium — reduces registry overhead over multi-hour sessions |
