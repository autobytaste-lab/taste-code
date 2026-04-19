# Memory Leak Analysis — Bash Script & Tool Execution

> **Scope**: This document catalogs potential memory leaks and resource exhaustion patterns observed in the `claw` runtime when executing bash scripts, MCP tools, background tasks, agents, and worker sessions. It is intended for developers investigating OOM conditions, long-running session drift, or tool-call-induced memory growth.

---

## Table of Contents

1. [Executive Summary](#executive-summary)
2. [Global Singleton Registries (Never Freed)](#global-singleton-registries-never-freed)
3. [Unbounded In-Memory Collections](#unbounded-in-memory-collections)
4. [Per-Call Resource Allocation Without Reuse](#per-call-resource-allocation-without-reuse)
5. [Child Process Lifecycle Gaps](#child-process-lifecycle-gaps)
6. [Tokio Runtime Per Bash Invocation](#tokio-runtime-per-bash-invocation)
7. [Agent Thread & File Accumulation](#agent-thread--file-accumulation)
8. [MCP Server Process Reset Race Conditions](#mcp-server-process-reset-race-conditions)
9. [HTTP Client Per Web Fetch](#http-client-per-web-fetch)
10. [Mitigation Recommendations](#mitigation-recommendations)

---

## Executive Summary

The runtime uses a **tool-call-driven architecture** where each tool invocation (bash, MCP, agent, task, worker, etc.) creates or mutates in-memory state. Several patterns can cause unbounded memory growth during extended sessions:

| Category | Severity | File(s) | Status |
|---|---|---|---|
| Global `OnceLock` registries never freed | **High** | `tools/src/lib.rs` | ⚠️ Documented — no fix yet |
| Unbounded event/message/output vectors | **Medium-High** | `worker_boot.rs`, `task_registry.rs` | ✅ Fixed (Priority 1) |
| Tokio runtime created per bash call | **Medium** | `bash.rs` | ⚠️ Documented — no fix yet |
| HTTP client created per web fetch | **Low-Medium** | `tools/src/lib.rs` | 🔄 In progress (Priority 2) |
| MCP process reset race conditions | **Medium** | `mcp_stdio.rs` | ⚠️ Documented — no fix yet |
| Agent thread & file accumulation | **Low** | `tools/src/lib.rs` | ⚠️ Documented — no fix yet |

---

## Global Singleton Registries (Never Freed)

### Location: `rust/crates/tools/src/lib.rs`

Six global registries are stored behind `OnceLock`, meaning they are created once and **never dropped or cleared** for the lifetime of the process:

```rust
fn global_lsp_registry() -> &'static LspRegistry { ... }
fn global_mcp_registry() -> &'static McpToolRegistry { ... }
fn global_team_registry() -> &'static TeamRegistry { ... }
fn global_cron_registry() -> &'static CronRegistry { ... }
fn global_task_registry() -> &'static TaskRegistry { ... }
fn global_worker_registry() -> &'static WorkerRegistry { ... }
```

### Why this matters

- **`LspRegistry`**: Holds LSP symbol caches, references, diagnostics results. These grow with each `LSP` tool call and are never evicted.
- **`McpToolRegistry`**: Stores `McpServerState` for every connected MCP server, including full tool schemas and resource metadata. Each server's state is retained indefinitely.
- **`TeamRegistry` / `CronRegistry`**: Teams and cron entries accumulate. While `delete()` exists, it only marks status as `Deleted`; the entry remains in the internal `HashMap`. Only explicit `remove()` calls free memory, but tool handlers (`run_team_delete`, `run_cron_delete`) call `delete()`, not `remove()`.
- **`TaskRegistry`**: Tasks are never removed after completion. The `list()` method returns all tasks regardless of status. There is no TTL or cleanup policy.
- **`WorkerRegistry`**: Workers transition through states but are never evicted from the registry. A long session with many worker creations (e.g., repeated `WorkerCreate` calls) will accumulate entries indefinitely.

### Impact scenario

A developer runs a 2-hour session executing:
- 500+ bash commands → LSP queries accumulate in `LspRegistry`
- 10 MCP servers connected/disconnected → each server's tool list stays in memory
- 30 background tasks created and completed → all remain in `TaskRegistry`
- 20 workers spawned for different worktrees → all worker state trees retained

**Estimated leak**: Several megabytes of accumulated metadata, growing linearly with session duration.

---

## Unbounded In-Memory Collections

### Worker Event Log — `rust/crates/runtime/src/worker_boot.rs`

Each `Worker` struct contains:

```rust
pub events: Vec<WorkerEvent>,
```

Events are appended on every state transition via `push_event()`:

```rust
fn push_event(worker: &mut Worker, kind: WorkerEventKind, ...) {
    worker.events.push(WorkerEvent { seq, kind, status, detail, payload, timestamp });
}
```

**No size limit or eviction exists.** Every trust detection, prompt delivery, misdelivery, restart, and completion emits an event. A worker that goes through 100+ state transitions will hold a `Vec` of 100+ events, each containing serialized payloads (including full prompt previews, evidence bundles, etc.).

### Task Messages — `rust/crates/runtime/src/task_registry.rs`

```rust
pub messages: Vec<TaskMessage>,
```

Every `TaskUpdate` call appends a message:

```rust
pub fn update(&self, task_id: &str, message: &str) -> Result<Task, String> {
    task.messages.push(TaskMessage { role, content: message.to_owned(), timestamp });
}
```

**No truncation or limit.** A task receiving 1000 updates will hold all messages in memory.

### Task Output — `rust/crates/runtime/src/task_registry.rs`

```rust
pub output: String,
```

Output is appended via `push_str`:

```rust
pub fn append_output(&self, task_id: &str, output: &str) -> Result<(), String> {
    task.output.push_str(output);
}
```

**No cap.** A long-running background task that produces megabytes of stdout will grow the output string without bound.

### Team Registry — Soft Deletes Only

`TeamRegistry::delete()` marks status as `Deleted` but **does not remove** from the internal map:

```rust
pub fn delete(&self, team_id: &str) -> Result<Team, String> {
    let team = inner.teams.get_mut(team_id)?;
    team.status = TeamStatus::Deleted;  // Still in memory!
}
```

The `remove()` method exists but is **never called by any tool handler**. The same pattern applies to `CronRegistry`.

---

## Per-Call Resource Allocation Without Reuse

### Tokio Runtime Per Bash Call — `rust/crates/runtime/src/bash.rs`

```rust
async fn execute_bash_async(input: BashCommandInput, ...) -> io::Result<BashCommandOutput> {
    let runtime = Builder::new_current_thread().enable_all().build()?;
    runtime.block_on(execute_bash_async(input, sandbox_status, cwd))
}
```

A **brand-new `tokio::runtime`** is created for every synchronous bash invocation. While the runtime is dropped at function exit (and its resources reclaimed), this pattern:

1. Allocates a new thread pool scheduler on each call
2. Creates new I/O driver state
3. Incurs allocation overhead proportional to the number of tool calls

For a session with 500 bash commands, that's 500 runtime allocations and deallocations. Under memory pressure or rapid invocation, this can cause fragmentation.

### HTTP Client Per Web Fetch — `rust/crates/tools/src/lib.rs`

```rust
fn build_http_client() -> Result<Client, String> {
    Client::builder()
        .timeout(Duration::from_secs(20))
        .redirect(reqwest::redirect::Policy::limited(10))
        .user_agent("clawd-rust-tools/0.1")
        .build()
}

fn execute_web_fetch(input: &WebFetchInput) -> Result<WebFetchOutput, String> {
    let client = build_http_client()?;  // New client per call
    ...
}
```

Each `WebFetch` creates a fresh `reqwest::blocking::Client`, which allocates its own connection pool. A session with many web fetches will repeatedly allocate and deallocate HTTP connection pools.

---

## Child Process Lifecycle Gaps

### MCP Stdio Process — `rust/crates/runtime/src/mcp_stdio.rs`

When an MCP server process exits unexpectedly, the manager attempts to reset it:

```rust
async fn reset_server(&mut self, server_name: &str) -> Result<(), McpServerManagerError> {
    let mut process = { ... server.process.take() };  // Take ownership
    if let Some(process) = process.as_mut() {
        let _ = process.shutdown().await;  // Kill is fire-and-forget on error
    }
    Ok(())
}
```

The `shutdown()` method:

```rust
async fn shutdown(&mut self) -> io::Result<()> {
    if self.child.try_wait()?.is_none() {
        match self.child.kill().await { ... }  // Errors silently ignored
    }
    let _ = self.child.wait().await?;
}
```

**Potential issues:**
- `kill()` errors are caught and suppressed (`InvalidInput` is explicitly ignored, other errors return early)
- If the child process has already exited but hasn't been reaped (zombie), `try_wait()` returns `Some(status)` and no kill attempt is made — this is correct. However, if the child is in an uninterruptible state, `kill()` may hang or fail silently.
- The `_` discard on `shutdown().await` means **errors during reset are swallowed**, potentially leaving stale file descriptors open.

### Bash Background Processes — `rust/crates/runtime/src/bash.rs`

```rust
if input.run_in_background.unwrap_or(false) {
    let mut child = prepare_command(...).spawn()?;
    return Ok(BashCommandOutput {
        background_task_id: Some(child.id().to_string()),
        ...
    });
}
```

When `run_in_background` is true, the child process is spawned with stdout/stderr/null'd and **the `Child` handle is dropped immediately** after extracting the PID. This means:

1. The parent never calls `wait()` on the background process
2. If the bash script spawns subprocesses (e.g., `npm run build &`), those grandchildren are also orphaned from the parent's perspective
3. There is no mechanism to reap or monitor these processes later — they become zombies until the OS reaps them

### REPL Process Polling Loop — `rust/crates/tools/src/lib.rs`

```rust
loop {
    if child.try_wait().map_err(...)?.is_some() { break ... }
    if started.elapsed() >= Duration::from_millis(timeout_ms) {
        child.kill()?;
        child.wait_with_output()?;
        return Err(format!("REPL execution exceeded timeout of {timeout_ms} ms"));
    }
    std::thread::sleep(Duration::from_millis(10));  // Busy-polling every 10ms
}
```

The REPL tool uses a **busy-polling loop** with `try_wait()` and `thread::sleep(10ms)`. During the sleep period, the calling thread is blocked. If many REPL calls are made concurrently (e.g., via parallel agents), each one holds its own polling thread. This is not a memory leak per se, but it can cause **thread exhaustion** under load.

---

## Agent Thread & File Accumulation — `rust/crates/tools/src/lib.rs`

### Agent Threads

```rust
fn spawn_agent_job(job: AgentJob) -> Result<(), String> {
    std::thread::Builder::new()
        .name(format!("clawd-agent-{}", job.manifest.agent_id))
        .spawn(move || { ... })  // Detached thread, no JoinHandle stored
}
```

Agent jobs spawn **detached threads** (no `JoinHandle` is retained). The thread runs to completion and exits. However:

1. There is no limit on concurrent agent threads — a session spawning many agents in parallel will create many OS threads
2. Thread stack memory (typically 8MB per thread on macOS) is allocated for each spawned thread
3. If an agent panics, `catch_unwind` catches it and writes failure state to disk, but the thread's stack memory is only reclaimed when the thread fully exits

### Agent Output Files

Each agent creates files in `.clawd-agents/`:

```rust
let output_file = output_dir.join(format!("{agent_id}.md"));
let manifest_file = output_dir.join(format!("{agent_id}.json"));
```

These files are **never cleaned up**. A session with 50 agents will leave 100 files on disk. While this is a disk leak rather than memory, it can cause filesystem pressure that indirectly affects memory (e.g., through directory listing overhead).

---

## MCP Server Process Reset Race Conditions — `rust/crates/runtime/src/mcp_stdio.rs`

The `ensure_server_ready()` method has a subtle race:

```rust
async fn ensure_server_ready(&mut self, server_name: &str) -> Result<(), ...> {
    if self.server_process_exited(server_name)? {
        self.reset_server(server_name).await?;  // Kill old process
    }
    
    let needs_spawn = self.servers.get(server_name)?.process.is_none();
    if needs_spawn {
        server.process = Some(spawn_mcp_stdio_process(&server.bootstrap)?);  // Spawn new
        ...
    }
}
```

**Race scenario:**
1. `server_process_exited()` returns `false` (process still alive)
2. Between the check and the spawn, the process exits (e.g., crashes)
3. A new process is spawned alongside the now-dead one
4. The dead process's file descriptors remain open until GC

This can lead to **duplicate MCP server processes** running simultaneously for a short window, each consuming memory for their own JSON-RPC state machines and buffers.

---

## Mitigation Recommendations

### Priority 1 — High Impact (Implement Soon)

#### 1.1 Add TTL / Size Limits to Worker Events
```rust
// In worker_boot.rs
const MAX_EVENTS: usize = 256;

fn push_event(worker: &mut Worker, ...) {
    if worker.events.len() >= MAX_EVENTS {
        worker.events.drain(..MAX_EVENTS / 2);  // Keep most recent half
    }
    worker.events.push(...);
}
```

#### 1.2 Cap Task Output Size
```rust
// In task_registry.rs
const MAX_OUTPUT_BYTES: usize = 1_048_576;  // 1 MiB

pub fn append_output(&self, task_id: &str, output: &str) -> Result<(), String> {
    task.output.push_str(output);
    if task.output.len() > MAX_OUTPUT_BYTES {
        let excess = task.output.len() - MAX_OUTPUT_BYTES;
        task.output.drain(..excess);
    }
}
```

#### 1.3 Hard-Delete Teams and Crons on Delete
```rust
// In team_cron_registry.rs — change delete to actually remove
pub fn delete(&self, team_id: &str) -> Result<Team, String> {
    inner.teams.remove(team_id).ok_or_else(...)?  // Actually remove
}
```

### Priority 2 — Medium Impact (Plan for Next Sprint)

#### 2.1 Shared HTTP Client Pool
Replace per-call `build_http_client()` with a shared static client:
```rust
static HTTP_CLIENT: OnceLock<Client> = OnceLock::new();

fn get_http_client() -> &'static Client {
    HTTP_CLIENT.get_or_init(|| {
        Client::builder()
            .timeout(Duration::from_secs(20))
            .build()
            .expect("http client")
    })
}
```

#### 2.2 Tokio Runtime Pool for Bash
Reuse a single `tokio::runtime` instead of creating one per call:
```rust
static BASH_RUNTIME: OnceLock<Runtime> = OnceLock::new();

fn get_bash_runtime() -> &'static Runtime {
    BASH_RUNTIME.get_or_init(|| Builder::new_current_thread().enable_all().build().unwrap())
}
```

#### 2.3 Background Process Reaping
Store background task PIDs in a registry and periodically reap them:
```rust
// In bash.rs — track spawned children
struct BackgroundTask {
    id: u32,
    child: Child,
}

static BACKGROUND_TASKS: OnceLock<Mutex<Vec<BackgroundTask>>> = OnceLock::new();
```

### Priority 3 — Low Impact (Nice to Have)

#### 3.1 Agent File Cleanup
Implement a cleanup pass that removes agent output files for completed agents older than N hours.

#### 3.2 MCP Process FD Tracking
Add explicit file descriptor tracking in `McpStdioProcess` and verify all handles are closed on shutdown:
```rust
impl Drop for McpStdioProcess {
    fn drop(&mut self) {
        // Verify stdin/stdout/stderr are dropped
    }
}
```

#### 3.3 Global Registry Size Monitoring
Add metrics or logging when any global registry exceeds a threshold (e.g., >1000 entries):
```rust
pub fn warn_if_large(&self, label: &str) {
    if self.len() > 1000 {
        eprintln!("WARNING: {} has {} entries — possible memory leak", label, self.len());
    }
}
```

---

## Quick Diagnostic Checklist

When investigating a potential memory leak in this codebase:

- [ ] Run `TaskList` and check if completed tasks are accumulating
- [ ] Check `.clawd-agents/` directory for orphaned agent files
- [ ] Monitor worker event count via `WorkerGet` — high counts indicate unbounded growth
- [ ] Count background bash processes with `ps aux | grep claw` to detect zombie children
- [ ] Check MCP server process count — duplicate processes indicate reset race conditions
- [ ] Profile with `cargo instrument --memory` or `valgrind --tool=massif` during a long session

---

## Appendix: File Reference Map

| Concern | Source File | Key Functions / Types |
|---|---|---|
| Global registries | `tools/src/lib.rs` | `global_*_registry()` functions, `OnceLock` usage |
| Worker events | `runtime/src/worker_boot.rs` | `Worker.events`, `push_event()`, `WorkerRegistry` |
| Task registry | `runtime/src/task_registry.rs` | `Task.messages`, `Task.output`, `append_output()` |
| Team/Cron registries | `runtime/src/team_cron_registry.rs` | `TeamRegistry.delete()`, `CronRegistry.disable()` |
| Bash execution | `runtime/src/bash.rs` | `execute_bash_async()`, Tokio runtime creation |
| MCP stdio lifecycle | `runtime/src/mcp_stdio.rs` | `McpServerManager.reset_server()`, `ensure_server_ready()` |
| Agent spawning | `tools/src/lib.rs` | `spawn_agent_job()`, agent file persistence |
| HTTP clients | `tools/src/lib.rs` | `build_http_client()`, `execute_web_fetch()` |
| REPL polling | `tools/src/lib.rs` | `execute_repl()` busy-polling loop |
