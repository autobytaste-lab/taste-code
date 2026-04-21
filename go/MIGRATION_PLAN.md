# TasteCode Go Migration Plan

## Overview

This document describes the migration from the existing Rust-based TasteCode CLI to a new Go implementation. The Go version will replicate all core functionality while leveraging Go's strengths: simplicity, fast compilation, excellent concurrency primitives, and broad platform support.

## Architecture Comparison

### Rust (Current)
```
taste-code/rust/
├── Cargo.toml                          # Workspace root
└── crates/
    ├── rusty-claude-cli/               # CLI binary (~15 files: main, TUI modules, render, input, init)
    ├── runtime/                        # Core engine (~48 source files)
    │   ├── conversation.rs             # Conversation loop, tool execution, hooks
    │   ├── session.rs                  # Session persistence (JSONL), forking, compaction metadata
    │   ├── compact.rs                  # Session compaction algorithm
    │   ├── config.rs                   # Multi-level JSON config loading & merging
    │   ├── mcp_stdio.rs                # MCP stdio process management (~2963 lines)
    │   ├── mcp_lifecycle_hardened.rs   # MCP state machine with degraded mode reporting
    │   ├── mcp_server.rs               # MCP server abstraction
    │   ├── mcp_client.rs               # MCP client transport abstraction
    │   ├── mcp_tool_bridge.rs          # Tool bridge between MCP and runtime
    │   ├── policy_engine.rs            # Lane governance, rule evaluation
    │   ├── permissions.rs              # Permission modes (ReadOnly/WorkspaceWrite/DangerFullAccess)
    │   ├── permission_enforcer.rs      # Permission enforcement logic
    │   ├── hooks.rs                    # Pre/post tool-use hook execution
    │   ├── plugin_lifecycle.rs         # Plugin discovery and lifecycle
    │   ├── bootstrap.rs                # Bootstrap phase management
    │   ├── git_context.rs              # Git context (commits, branches)
    │   ├── branch_lock.rs              # Branch locking mechanism
    │   ├── stale_branch.rs             # Stale branch detection & policy
    │   ├── stale_base.rs               # Stale base commit detection
    │   ├── lane_events.rs              # Lane event system
    │   ├── task_packet.rs              # Task packet validation
    │   ├── task_registry.rs            # Background task registry
    │   ├── team_cron_registry.rs       # Team/cron management
    │   ├── worker_boot.rs              # Worker boot session management
    │   ├── usage.rs                    # Token usage tracking & pricing
    │   ├── prompt.rs                   # System prompt assembly
    │   ├── summary_compression.rs      # Summary compression utilities
    │   ├── recovery_recipes.rs         # Error recovery recipes
    │   ├── sandbox.rs                  # Linux sandbox detection/config
    │   ├── remote.rs                   # Remote session/proxy support
    │   ├── oauth.rs                    # OAuth flow (PKCE, token exchange)
    │   ├── sse.rs                      # SSE parsing
    │   ├── lsp_client.rs               # LSP client
    │   ├── bash.rs                     # Bash execution
    │   ├── bash_validation.rs          # Bash command validation
    │   ├── file_ops.rs                 # File operations (read, write, edit, glob, grep)
    │   ├── json.rs                     # Custom JSON value type
    │   ├── threshold_engine.rs         # Dynamic compaction thresholds
    │   ├── codebase_scanner.rs         # Codebase scanning
    │   └── session_control.rs          # Session store management
    ├── api/                            # LLM provider abstraction (~10 files)
    │   ├── client.rs                   # ProviderClient, MessageStream, OAuth token handling
    │   ├── providers/anthropic.rs      # Anthropic API client
    │   ├── providers/openai_compat.rs  # OpenAI-compatible API client
    │   ├── types.rs                    # Request/response types (messages, tools, usage)
    │   ├── sse.rs                      # SSE frame parsing
    │   ├── http_client.rs              # HTTP client with proxy support
    │   ├── error.rs                    # ApiError type
    │   └── prompt_cache.rs             # Prompt caching logic
    ├── commands/                       # Slash command definitions (~1 file)
    ├── tools/                          # Utility tools (~3 files)
    ├── plugins/                        # Plugin system (~3 files)
    ├── telemetry/                      # Tracing & session telemetry (~1 file)
    └── compat-harness/                 # Compatibility test harness (~1 file)
```

### Go (Target)
```
taste-code/go/
├── go.mod                              # Module root
├── cmd/
│   └── tastecode/
│       └── main.go                     # CLI entry point
├── internal/
│   ├── config/                         # Phase 1: Config loading & merging
│   │   ├── loader.go                   # Multi-level JSON config discovery
│   │   ├── types.go                    # RuntimeConfig, McpServerConfig, etc.
│   │   └── validate.go                 # Config validation
│   ├── session/                        # Phase 1: Session management
│   │   ├── session.go                  # Session struct, persistence (JSONL)
│   │   ├── store.go                    # SessionStore, workspace isolation
│   │   └── fork.go                     # Session forking logic
│   ├── types/                          # Phase 1: Core types
│   │   ├── message.go                  # ConversationMessage, ContentBlock, MessageRole
│   │   ├── usage.go                    # TokenUsage, UsageTracker, pricing
│   │   └── event.go                    # AssistantEvent, AutoCompactionEvent
│   ├── api/                            # Phase 2: LLM provider abstraction
│   │   ├── client.go                   # ProviderClient interface, MessageStream
│   │   ├── anthropic.go                # Anthropic API implementation
│   │   ├── openai_compat.go            # OpenAI-compatible implementation
│   │   ├── types.go                    # Request/response types
│   │   └── sse.go                      # SSE frame parsing
│   ├── runtime/                        # Phase 3: Core conversation loop
│   │   ├── conversation.go             # ConversationRuntime, run_turn loop
│   │   ├── tool_executor.go            # ToolExecutor interface & dispatch
│   │   ├── permissions.go              # PermissionPolicy, PermissionContext
│   │   └── hooks.go                    # HookRunner, pre/post tool hooks
│   ├── compact/                        # Phase 4: Session compaction
│   │   ├── compact.go                  # compact_session algorithm
│   │   ├── estimate.go                 # Token estimation
│   │   └── threshold.go                # DynamicThreshold, ThresholdEngine
│   ├── mcp/                            # Phase 5: MCP server management
│   │   ├── manager.go                  # McpServerManager
│   │   ├── stdio.go                    # Stdio process spawning & JSON-RPC
│   │   ├── lifecycle.go                # Hardened state machine
│   │   ├── client.go                   # Client transport abstraction
│   │   └── bridge.go                   # Tool bridge
│   ├── git/                            # Phase 6: Git workflow automation
│   │   ├── context.go                  # GitContext, branch detection
│   │   ├── policy.go                   # PolicyEngine, rule evaluation
│   │   ├── branch_lock.go              # Branch locking
│   │   └── stale_branch.go             # Stale branch detection
│   ├── cli/                            # Phase 7: CLI frontend
│   │   ├── main.go                     # Root command setup
│   │   ├── input.go                    # User input handling
│   │   ├── render.go                   # Output rendering
│   │   └── tui/                        # TUI components (optional, later)
│   │       ├── layout.go
│   │       ├── streaming.go
│   │       └── theme.go
│   └── tools/                          # Utility tools
│       ├── bash.go                     # Bash execution
│       ├── file_ops.go                 # File read/write/edit/glob/grep
│       └── web_fetch.go                # Web fetch utility
├── pkg/                                # Public API (if needed for external use)
│   └── tastecode/
└── testdata/                           # Test fixtures
```

## Phase-by-Phase Build Plan

### Phase 1: Project Scaffolding, Core Types & Config (~2 days)

**Goal**: Establish the Go module structure and implement foundational types that everything else depends on.

#### Deliverables:
1. **`go.mod`** — Module `github.com/autobytaste-lab/tastecode-go`, Go 1.22+
2. **Core Types (`internal/types/`)**:
   - `MessageRole` enum (System, User, Assistant, Tool)
   - `ContentBlock` union type (Text, ToolUse, ToolResult)
   - `ConversationMessage` with role + blocks + optional usage
   - `TokenUsage` struct (input_tokens, output_tokens, cache_creation_input_tokens, cache_read_input_tokens)
   - `UsageTracker` — cumulative token tracking with pricing
   - `AssistantEvent` enum (TextDelta, ToolUse, Usage, PromptCache, MessageStop)
   - `AutoCompactionEvent` struct

3. **Session Management (`internal/session/`)**:
   - `Session` struct with all fields from Rust version
   - JSONL persistence format (same wire format as Rust for compatibility)
   - Atomic writes via temp file + rename
   - File rotation (256KB threshold, max 3 rotated files)
   - Monotonic timestamp generation (CAS loop for thread safety)
   - Session forking with parent_session_id + branch_name
   - `SessionStore` — workspace-fingerprinted session directory

4. **Config System (`internal/config/`)**:
   - Multi-level config discovery (User → Project → Local)
   - Deep JSON merge across levels
   - MCP server config parsing (stdio, SSE, HTTP, WS, SDK, managed-proxy)
   - OAuth config parsing
   - Hook config parsing
   - Plugin config parsing
   - Permission mode resolution (ReadOnly/WorkspaceWrite/DangerFullAccess)
   - Sandbox config parsing
   - Provider fallback chain parsing
   - Config validation with line-number-aware error reporting

**Key Go idioms to use**:
- `encoding/json` for JSON serialization
- `sync.Mutex` or `atomic` for concurrency safety (no channels needed here)
- `os.FileMode(0600)` for secure config file permissions
- `filepath.WalkDir` for config discovery

### Phase 2: API Layer — LLM Provider Abstraction (~3 days)

**Goal**: Implement the LLM provider interface and concrete implementations.

#### Deliverables:
1. **Provider Interface (`internal/api/`)**:
   - `ProviderClient` interface with `Stream(ctx, request)` method returning event channel
   - `MessageRequest`, `MessageResponse` types matching Anthropic/OpenAI wire formats
   - `ToolDefinition`, `ToolChoice`, `InputMessage`, `OutputContentBlock` types

2. **Anthropic Client (`internal/api/anthropic.go`)**:
   - HTTP client with proper headers (x-api-key, anthropic-version)
   - SSE streaming using Go's `bufio.Scanner` or custom line reader
   - Event parsing: message_start, content_block_delta, message_delta, message_stop, ping
   - Token usage extraction from message_delta event
   - Prompt cache events (usage with cache_read_input_tokens / cache_creation_input_tokens)

3. **OpenAI-Compatible Client (`internal/api/openai_compat.go`)**:
   - HTTP client for OpenAI-compatible endpoints
   - Streaming via SSE (same format as Anthropic but different field names)
   - Tool calling support (function_call → tool_use mapping)
   - Model alias resolution

4. **HTTP Client (`internal/api/http_client.go`)**:
   - Shared `http.Client` with connection pooling
   - Proxy configuration (HTTPS_PROXY, HTTP_PROXY, NO_PROXY)
   - Timeout handling
   - OAuth token injection

5. **SSE Parser (`internal/api/sse.go`)**:
   - Frame-by-frame SSE parsing
   - Event type detection
   - JSON payload extraction per frame

**Key Go idioms to use**:
- `io.ReadCloser` + `bufio.Scanner` for streaming
- `context.Context` for cancellation and timeouts
- Channels (`chan AssistantEvent`) for event streaming
- `http.Client` with custom transport for connection pooling

### Phase 3: Session & Conversation Runtime (~4 days)

**Goal**: Implement the core conversation loop — the heart of TasteCode.

#### Deliverables:
1. **ConversationRuntime (`internal/runtime/`)**:
   - Builder pattern: `NewConversationRuntime(session, apiClient, toolExecutor, permissionPolicy)`
   - `WithMaxIterations()`, `WithAutoCompactionThreshold()`, etc.
   - `RunTurn(userInput, prompter) -> TurnSummary` — the main loop

2. **Turn Loop Logic**:
   - Session health probe after compaction (glob_search canary)
   - Oversized input detection and truncation
   - Pre-flight auto-compaction check before API call
   - API streaming with empty-stream retry logic (up to 3 retries, 1s delay)
   - Assistant message reconstruction from events (text deltas + tool uses)
   - Tool execution loop: for each pending tool use → permission check → execute → post-hook
   - Post-turn auto-compaction based on cumulative input tokens

3. **Tool Executor (`internal/runtime/tool_executor.go`)**:
   - `ToolExecutor` interface with `Execute(toolName, input) -> (output, error)`
   - Permission enforcement before execution
   - Hook integration (pre-tool-use can modify input/output)

4. **Permissions (`internal/runtime/permissions.go`)**:
   - `PermissionPolicy` — mode-based authorization (ReadOnly/WorkspaceWrite/DangerFullAccess)
   - Rule-based allow/deny/ask lists from config
   - `PermissionPrompter` interface for interactive approval

5. **Hooks (`internal/runtime/hooks.go`)**:
   - Shell command execution for pre/post tool-use hooks
   - Hook result propagation (cancel, deny, modify input/output)
   - Hook abort signal support

**Key Go idioms to use**:
- `context.Context` throughout for cancellation
- Channels for streaming events back to caller
- Builder pattern with functional options
- Interface segregation (ApiClient, ToolExecutor, PermissionPrompter)

### Phase 4: Compaction Engine & Threshold System (~2 days)

**Goal**: Implement session compaction and dynamic threshold management.

#### Deliverables:
1. **Compaction (`internal/compact/`)**:
   - `CompactSession(session, config) -> CompactionResult`
   - Token estimation (rough character-to-token ratio)
   - Message selection for preservation (recent messages first)
   - Summary generation placeholder (can use simple truncation initially)
   - Oversized input handling

2. **Threshold Engine (`internal/compact/threshold.go`)**:
   - `DynamicThreshold` struct with threshold value and metadata
   - `ThresholdEngine` — configurable dynamic threshold source
   - Fallback to static environment variable threshold
   - `getEffectiveThreshold()` integration into ConversationRuntime

**Key Go idioms to use**:
- Simple structs + methods (no complex generics needed)
- `sync.RWMutex` for thread-safe threshold updates

### Phase 5: MCP Server Management (~4 days)

**Goal**: Implement the full MCP server lifecycle — this is one of the most complex modules.

#### Deliverables:
1. **JSON-RPC Layer (`internal/mcp/stdio.go`)**:
   - `JsonRpcRequest`, `JsonRpcResponse`, `JsonRpcError` types
   - Message framing (Content-Length header + JSON body)
   - Bidirectional communication via stdin/stdout pipes

2. **Process Management (`internal/mcp/stdio.go`)**:
   - `McpStdioProcess` — spawn, manage, kill child process
   - Stdin/stdout/stderr pipe setup
   - Graceful shutdown with SIGTERM → SIGKILL escalation
   - Timeout handling for initialization and tool calls

3. **Client Protocol (`internal/mcp/client.go`)**:
   - Initialize handshake (protocol version negotiation)
   - List tools, call tools, list resources, read resources
   - Notification handling (progress, log messages)
   - Error handling with JSON-RPC error codes

4. **Lifecycle State Machine (`internal/mcp/lifecycle.go`)**:
   - States: Disconnected → Initializing → Ready → Degraded → Failed
   - Phase tracking (initialization, tool discovery, ongoing operation)
   - Degraded mode reporting (partial functionality with warnings)
   - Auto-recovery attempts

5. **Server Manager (`internal/mcp/manager.go`)**:
   - `McpServerManager` — manages multiple MCP servers
   - Discovery report generation
   - Per-server lifecycle management
   - Tool name qualification (server_name::tool_name)

6. **Tool Bridge (`internal/mcp/bridge.go`)**:
   - Map MCP tools to runtime tool names
   - Forward tool calls from runtime to appropriate MCP server
   - Result transformation back to runtime format

**Key Go idioms to use**:
- `os/exec.Cmd` for process management
- `io.Pipe()` + goroutines for bidirectional communication
- `sync.Map` or `map[string]*McpServer` with mutex for multi-server tracking
- State machine pattern with explicit state transitions

### Phase 6: Git Workflow Automation & Policy Engine (~3 days)

**Goal**: Implement Git context detection, branch management, and policy evaluation.

#### Deliverables:
1. **Git Context (`internal/git/context.go`)**:
   - `git rev-parse --show-toplevel` for workspace root
   - `git status --porcelain` for dirty state detection
   - `git log --oneline` for recent commits
   - Branch name detection from HEAD/ref

2. **Branch Locking (`internal/git/branch_lock.go`)**:
   - Detect branch lock collisions across lanes
   - File-based or in-memory locking mechanism

3. **Stale Branch Detection (`internal/git/stale_branch.go`)**:
   - Compare local branch vs remote tracking branch
   - Calculate staleness duration
   - Apply stale branch policy (merge forward, block, etc.)

4. **Policy Engine (`internal/git/policy.go`)**:
   - `PolicyRule` with condition + action + priority
   - Condition types: And/Or chains, GreenAt level, StaleBranch, LaneCompleted, ReviewPassed, TimedOut
   - Action types: MergeToDev, Block, Escalate, Reconcile, Notify
   - Rule evaluation sorted by priority

5. **Lane Events (`internal/git/lane_events.go`)**:
   - Event types for lane lifecycle (created, completed, reconciled)
   - Deduplication of superseded/terminal events
   - Fingerprint computation for event uniqueness

**Key Go idioms to use**:
- `os/exec.Cmd` for git commands with output capture
- Structured error wrapping (`fmt.Errorf("context: %w", err)`)
- Simple rule evaluation loop (no complex pattern matching needed)

### Phase 7: CLI Frontend (~3 days)

**Goal**: Build the command-line interface that ties everything together.

#### Deliverables:
1. **CLI Entry Point (`cmd/tastecode/main.go`)**:
   - Flag parsing for --model, --config, --session, etc.
   - Bootstrap sequence initialization
   - Graceful shutdown on SIGINT/SIGTERM

2. **Input Handling (`internal/cli/input.go`)**:
   - Interactive input loop (read user text)
   - Slash command parsing (/compact, /session new, etc.)
   - Multi-line input support

3. **Output Rendering (`internal/cli/render.go`)**:
   - Stream rendering for assistant responses
   - Tool use block display
   - Error formatting with context
   - ANSI color support (detect terminal capabilities)

4. **Bootstrap (`internal/runtime/bootstrap.go`)**:
   - Phase-based initialization (config → session → MCP → runtime)
   - Progress reporting during bootstrap
   - Error handling per phase

5. **TUI Components (`internal/cli/tui/`)** — *Optional, can be added iteratively*:
   - Layout management (header, status bar, main content area)
   - Streaming text rendering with cursor positioning
   - Theme support (dark/light)
   - Session picker overlay

**Key Go idioms to use**:
- `flag` package or `cobra` for CLI argument parsing
- `os.Stdin` + `bufio.Scanner` for interactive input
- `fmt.Fprintf(os.Stderr, ...)` for progress/error output
- `signal.Notify` for graceful shutdown

## Cross-Cutting Concerns

### Error Handling
- Go's `error` interface with wrapped errors using `%w`
- Custom error types for domain-specific failures (SessionError, ApiError, ConfigError)
- User-friendly error messages with actionable suggestions

### Concurrency Model
- **No goroutine leaks**: Every goroutine has a clear lifecycle tied to context cancellation
- **Channel-based streaming**: Events flow through channels with proper close semantics
- **Mutex protection**: Shared state protected by `sync.Mutex` or `atomic` operations
- **Timeout everywhere**: All I/O operations have deadlines

### Testing Strategy
- Unit tests for all pure functions (config parsing, compaction, policy evaluation)
- Table-driven tests (Go's standard pattern)
- Integration tests with mock HTTP server for API layer
- JSONL session file round-trip tests to verify format compatibility with Rust version

### Configuration Compatibility
- **JSON wire format must be identical** between Rust and Go versions for session files
- Config discovery paths match: `~/.tastecode/settings.json`, `.tastecode/settings.json`, etc.
- Environment variable names preserved (`CLAUDE_CODE_AUTO_COMPACT_INPUT_TOKENS`)

## Dependencies (Go Modules)

```toml
require (
    github.com/spf13/cobra v1.x        # CLI framework (optional, can use stdlib flag)
    github.com/sahilm/fuzzy v0.1.x     # Fuzzy search for session picker
    golang.org/x/term v0.x             # Terminal handling
    golang.org/x/text v0.x             # Unicode text processing
)

# Standard library only (preferred):
# encoding/json, os/exec, io, net/http, context, sync, time, filepath, crypto/sha256
```

## Risk Mitigation

| Risk | Mitigation |
|------|-----------|
| SSE parsing differences between providers | Write provider-agnostic SSE parser with adapter layer per provider |
| MCP JSON-RPC edge cases | Start with stdio transport only; add HTTP/SSE/WebSocket later |
| Performance regression vs Rust | Go's GC is mature; profile early. Use `sync.Pool` for frequently allocated structs |
| Session file incompatibility | Maintain identical JSON schema; write migration tests against Rust-generated files |
| Hook shell command injection | Validate hook commands, use safe exec with restricted env vars |

## Success Criteria

1. **Functional parity**: All core features from Rust version work in Go
2. **Session compatibility**: Can load sessions created by the Rust version and vice versa
3. **Config compatibility**: Same config files work for both versions
4. **Test coverage**: >60% test coverage on critical paths (conversation loop, session persistence, config loading)
5. **Build time**: <10 seconds full build from cold start
6. **Binary size**: <20MB statically linked binary

## Estimated Timeline

| Phase | Duration | Cumulative |
|-------|----------|------------|
| 1. Scaffolding & Core Types | 2 days | 2 days |
| 2. API Layer | 3 days | 5 days |
| 3. Conversation Runtime | 4 days | 9 days |
| 4. Compaction Engine | 2 days | 11 days |
| 5. MCP Server Management | 4 days | 15 days |
| 6. Git & Policy | 3 days | 18 days |
| 7. CLI Frontend | 3 days | 21 days |

**Total estimated: ~3 weeks of focused development**
