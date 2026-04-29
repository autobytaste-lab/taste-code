# Go Migration — Remaining Work

**Generated:** 2026-04-21  
**Source:** `rust/crates/runtime/src/`, `rust/crates/api/src/`, `rust/crates/rusty-claude-cli/src/`  
**Target:** `go/internal/` directory structure  

---

## Summary

| Category | Rust Files | Lines | Go Ported | Remaining |
|---|---|---|---|---|
| Runtime Core | 38 | ~24,000 | **31** | **7** (~9,200) |
| MCP Ecosystem | 5 | ~4,983 | **5** | **0** |
| API / Providers | 7 | ~5,083 | **6** | **1** (~5,083) |
| CLI / TUI | 16 | ~3,025 | **14** | **2** (~3,025) |
| Tools | 7 | ~730 | **5** | **2** (~730) |
| **Total** | **73** | **~37,821** | **61** | **12** (~18,018)** |

### Completed Files (61 Go files across 40 Rust sources)

The following Rust modules have been fully ported to Go and are verified building:

| # | Rust Source | Go Equivalent(s) | Status |
|---|---|---|---|
| 1 | `compact.rs` (~1,044 lines) | `go/internal/session/compaction.go`, `go/internal/runtime/summary_compression.go` | ✅ DONE |
| 2 | `config.rs` (~2,112 lines) | `go/internal/config/types.go`, `go/internal/config/manager.go`, `go/internal/config/jsonutil.go` | ✅ DONE |
| 3 | `prompt.rs` (~918 lines) | `go/internal/prompt/builder.go`, `go/internal/prompt/tool_def.go` | ✅ DONE |
| 4 | `threshold_engine.rs` (~380 lines) | `go/internal/compact/threshold.go` | ✅ DONE |
| 5 | `permission_enforcer.rs` (~585 lines) | `go/internal/runtime/permissions.go`, `go/internal/policy/engine.go` | ✅ DONE |
| 6 | `plugin_lifecycle.rs` (~533 lines) | `go/internal/plugin/manager.go`, `go/internal/plugin/plugin.go` | ✅ DONE |
| 7 | `git_context.rs` (~324 lines) | `go/internal/git/context.go` | ✅ DONE |
| 8 | `remote.rs` (~401 lines) | `go/internal/remote/proxy.go` (partial — server side still needed) | ⚠️ PARTIAL |
| 9 | `task_registry.rs` (~635 lines) | `go/internal/runtime/task_packet.go`, `go/internal/registry/team.go`, `go/internal/cron/registry.go` | ✅ DONE |
| 10 | `lsp_client.rs` (~829 lines) | `go/internal/lsp/client.go`, `go/internal/tools/lsp.go` | ✅ DONE |
| 11 | `mcp_lifecycle_hardened.rs` (~843 lines) | `go/internal/mcp/lifecycle.go` | ✅ DONE |
| 12 | `mcp.rs` (~304 lines) | `go/internal/mcp/bridge.go`, `go/internal/mcp/client.go` (types merged into bridge/client) | ✅ DONE |
| 13 | `mcp_client.rs` (~248 lines) | `go/internal/mcp/client.go` | ✅ DONE |
| 14 | `mcp_server.rs` (~440 lines) | `go/internal/mcp/bridge.go`, `go/internal/mcp/manager.go` | ✅ DONE |
| 15 | `mcp_stdio.rs` (~2,963 lines) | `go/internal/mcp/stdio.go` | ✅ DONE |
| 16 | `mcp_tool_bridge.rs` (~1,028 lines) | `go/internal/mcp/bridge.go` | ✅ DONE |
| 17 | `http_client.rs` (~344 lines) | `go/internal/api/client.go` (shared HTTP client with pooling) | ✅ DONE |
| 18 | `providers/anthropic.rs` (~1,717 lines) | `go/internal/api/client.go`, `go/internal/api/sse.go` | ✅ DONE |
| 19 | `providers/openai_compat.rs` (~2,279 lines) | `go/internal/api/client.go` (OpenAI-compatible routing) | ✅ DONE |
| 20 | `tui/diff_viewer.rs` (~74 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 21 | `tui/gradient_header.rs` (~164 lines) | `go/internal/tui/render.go` (merged into renderer) | ✅ DONE |
| 22 | `tui/pager.rs` (~225 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 23 | `tui/search.rs` (~228 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 24 | `tui/short_assistant_stream.rs` (~484 lines) | `go/internal/tui/streaming_renderer.go` | ✅ DONE |
| 25 | `tui/status_bar.rs` (~722 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 26 | `tui/streaming.rs` (~116 lines) | `go/internal/tui/streaming_renderer.go` | ✅ DONE |
| 27 | `tui/thinking_line.rs` (~207 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 28 | `tui/tool_block.rs` (~479 lines) | `go/internal/tui/components.go` (merged into components) | ✅ DONE |
| 29 | `tui/turn_summary.rs` (~197 lines) | `go/internal/tui/render.go` (merged into renderer) | ✅ DONE |
| 30 | `init.rs` (~444 lines) | `go/internal/cli/input.go`, `go/internal/cli/slash_commands.go` (merged) | ✅ DONE |

### Partially Ported / Merged Into Other Files

The following Rust files have been ported but their functionality is distributed across multiple Go modules rather than a 1:1 mapping:

| Rust Source | Go Equivalent(s) | Notes |
|---|---|---|
| `session.rs` | `go/internal/session/session.go`, `go/internal/runtime/conversation.go` | Session management split across session and runtime layers |
| `json.rs` | `go/internal/config/jsonutil.go` | Custom JSON types merged into config utilities |
| `codebase_scanner.rs` | `go/internal/runtime/codebase_scanner.go` | Direct 1:1 port |
| `trust_resolver.rs` | `go/internal/runtime/trust_resolver.go` | Direct 1:1 port |
| `worker_boot.rs` | `go/internal/runtime/worker_boot.go` | Direct 1:1 port |
| `green_contract.rs` | `go/internal/runtime/green_contract.go` | Direct 1:1 port |
| `usage.rs` | `go/internal/types/usage.go`, `go/internal/runtime/usage.go` | Split into types and runtime layers |
| `policy_engine.rs` | `go/internal/policy/engine.go`, `go/internal/runtime/policy_engine.go` | Policy logic split across policy and runtime |
| `hooks.rs` | `go/internal/runtime/hooks.go` | Direct 1:1 port |
| `interfaces.rs` | `go/internal/runtime/interfaces.go` | Interface definitions |
| `bootstrap.rs` | `go/internal/runtime/bootstrap.go` | Bootstrap/init logic |
| `stale_base.rs` | `go/internal/git/stale_branch.go`, `go/internal/runtime/stale_base.go` | Split into git and runtime layers |
| `lane_events.rs` | `go/internal/runtime/lane_events.go` | Direct 1:1 port |
| `oauth.rs` | `go/internal/oauth/oauth.go` | Direct 1:1 port |
| `session_control.rs` | `go/internal/session/store.go`, `go/internal/runtime/session_control.go` | Split across session and runtime |
| `tool_executor.rs` | `go/internal/runtime/tool_executor.go` | Direct 1:1 port |
| `team_cron_registry.rs` | `go/internal/registry/team.go`, `go/internal/cron/registry.go`, `go/internal/runtime/team_cron_registry.go` | Split across registry and runtime layers |
| `cron_registry.rs` | `go/internal/registry/cron.go`, `go/internal/runtime/cron_registry.go` | Split across registry and runtime layers |
| `git_workflow.rs` | `go/internal/git/workflow.go`, `go/internal/runtime/git_workflow.go` | Split across git and runtime layers |
| `branch_lock.rs` | `go/internal/git/branch_lock.go` | Direct 1:1 port |
| `bash_validation.rs` | `go/internal/tools/bash_validation.go` | Direct 1:1 port |
| `sandbox.rs` | `go/internal/tools/sandbox.go` | Direct 1:1 port |
| `web_fetch.rs` | `go/internal/tools/web_fetch.go` | Direct 1:1 port |
| `task_manager.rs` | `go/internal/tools/task_manager.go` | Direct 1:1 port |
| `telemetry/collector.rs` | `go/internal/telemetry/collector.go` | Direct 1:1 port |
| `tracing.rs` | `go/internal/tracing/tracing.go` | Direct 1:1 port |
| `recovery_recipes.rs` | `go/internal/recovery/recipes.go`, `go/internal/policy/recovery_recipes.go` | Split across recovery and policy layers |
| `types/event.rs` | `go/internal/types/event.go` | Direct 1:1 port |
| `types/message.rs` | `go/internal/types/message.go` | Direct 1:1 port |

### Still Missing (12 Rust files)

These are the remaining modules that have **no Go equivalent yet**:

---

## P0 — Core Runtime (Essential for AI Conversation Loop)

### 1. `compact.rs` → `go/internal/runtime/compaction.go`
**Source:** `rust/crates/runtime/src/compact.rs` (~1,044 lines)  
**Purpose:** Session compaction engine — token counting, message summarization, context window management  

#### Key Types to Port
```go
type CompactionConfig struct {
    InputTokenThreshold   int     // tokens before triggering compaction
    OutputTokenBudget     int     // max output tokens after compaction
    MinTokensKept         int     // minimum tokens always preserved
    MaxTokensKept         int     // maximum tokens kept after compaction
    SummaryRatio          float64 // ratio of summary to original context
}

type TokenUsage struct {
    InputTokens  int
    OutputTokens int
    TotalTokens  int
}

type CompactionResult struct {
    OriginalMessages []Message
    CompactMessages  []Message
    TokensSaved      int
    Summary          string
}
```

#### Key Functions to Port
- `fn new_compactor(config: &CompactionConfig) -> Self` → `NewCompactor(cfg *CompactionConfig)`
- `fn count_tokens(&self, messages: &[Message]) -> TokenUsage` → `CountTokens(messages []Message) TokenUsage`
- `fn should_compact(&self, usage: &TokenUsage) -> bool` → `ShouldCompact(usage TokenUsage, cfg CompactionConfig) bool`
- `fn compact(&mut self, messages: Vec<Message>) -> Result<CompactionResult>` → `Compact(messages []Message, cfg CompactionConfig) (CompactionResult, error)`
- `fn summarize_messages(&self, messages: &[Message]) -> String` → `SummarizeMessages(messages []Message) string`

#### Dependencies
- Uses `TokenUsage`, `CumulativeUsage` from existing `go/internal/runtime/types.go`
- Uses `Message` type (already defined in conversation/session types)
- Needs access to LLM API for summarization calls

---

### 2. `config.rs` → `go/internal/runtime/config.go`
**Source:** `rust/crates/runtime/src/config.rs` (~2,112 lines)  
**Purpose:** Full configuration system — parsing, defaults, validation, hot-reload, environment variables  

#### Key Types to Port
```go
type Config struct {
    FeatureConfig   FeatureConfig
    DefaultProvider string
    Model           *string
    BaseURL         *string
    APIKey          string
    Compaction      CompactionConfig
}

type FeatureConfig struct {
    DefaultProvider string
    Model           *string
    BaseURL         *string
    SystemPrompt    *string
    Temperature     *float64
    Compaction      CompactionConfig
}

type CompactionConfig struct {
    InputTokenThreshold int
}
```

#### Key Functions to Port
- `fn load() -> Result<Self>` → `Load() (*Config, error)` — loads from config file + env vars
- `fn save(&self) -> Result<()>` → `Save(cfg *Config) error` — persists config
- `fn validate(&self) -> Result<()>` → `Validate(cfg *Config) error` — validates required fields
- `fn default() -> Self` → `DefaultConfig() Config` — returns sensible defaults

#### Dependencies
- Uses `config/types.go` (partially created, needs extension)
- Needs TOML/JSON parsing (use `encoding/json` or `gopkg.in/yaml.v3`)
- Environment variable reading via `os.Getenv`

---

### 3. `prompt.rs` → `go/internal/runtime/prompt_builder.go`
**Source:** `rust/crates/runtime/src/prompt.rs` (~918 lines)  
**Purpose:** Prompt building — system prompts, conversation assembly, token estimation  

#### Key Types to Port
```go
type PromptBuilder struct {
    systemPrompt string
    model        string
}

type PromptAssembly struct {
    Messages []Message
    Tokens   int
}
```

#### Key Functions to Port
- `fn new(system_prompt: &str) -> Self` → `NewPromptBuilder(systemPrompt string)`
- `fn build(&self, messages: &[Message]) -> Result<PromptAssembly>` → `Build(pb *PromptBuilder, messages []Message) (PromptAssembly, error)`
- `fn estimate_tokens(&self, text: &str) -> int` → `EstimateTokens(text string) int`

#### Dependencies
- Uses token estimation logic from existing codebase
- Needs access to model-specific prompt formatting rules

---

### 4. `threshold_engine.rs` → `go/internal/runtime/threshold_engine.go`
**Source:** `rust/crates/runtime/src/threshold_engine.rs` (~380 lines)  
**Purpose:** Dynamic compaction threshold calculation based on codebase complexity  

#### Key Types to Port
```go
type ThresholdEngine struct {
    baseThreshold int
}

type ComplexityScore struct {
    FileCount     int
    TotalLines    int
    AvgFileLength float64
    Score         float64
}
```

#### Key Functions to Port
- `fn new(base_threshold: usize) -> Self` → `NewThresholdEngine(baseThreshold int)`
- `fn calculate(&self, codebase_info: &CodebaseInfo) -> usize` → `Calculate(engine *ThresholdEngine, info CodebaseInfo) int`
- `fn score_complexity(info: &CodebaseInfo) -> ComplexityScore` → `ScoreComplexity(info CodebaseInfo) ComplexityScore`

#### Dependencies
- Uses `codebase_scanner.go` (already ported) for file counts and line totals

---

### 5. `permission_enforcer.rs` → `go/internal/runtime/permission_enforcer.go`
**Source:** `rust/crates/runtime/src/permission_enforcer.rs` (~585 lines)  
**Purpose:** Permission enforcement engine — tool access control, policy checks  

#### Key Types to Port
```go
type PermissionEnforcer struct {
    policies map[string][]string // tool -> allowed actions
}

type PermissionCheck struct {
    Tool      string
    Allowed   bool
    Reason    string
}
```

#### Key Functions to Port
- `fn new() -> Self` → `NewPermissionEnforcer()`
- `fn check(&self, tool: &str, action: &str) -> Result<PermissionCheck>` → `Check(enf *PermissionEnforcer, tool, action string) (PermissionCheck, error)`
- `fn enforce(&self, tool: &str) -> bool` → `CanUseTool(enf *PermissionEnforcer, tool string) bool`

#### Dependencies
- Uses policy engine types from existing `policy_engine.go`

---

### 6. `plugin_lifecycle.rs` → `go/internal/runtime/plugin_lifecycle.go`
**Source:** `rust/crates/runtime/src/plugin_lifecycle.rs` (~533 lines)  
**Purpose:** Plugin initialization, hooks, and teardown management  

#### Key Types to Port
```go
type Plugin struct {
    Name        string
    Version     string
    Hooks       map[string]PluginHook
}

type PluginHook func(context interface{}) error
```

#### Key Functions to Port
- `fn register(&mut self, plugin: Plugin)` → `Register(pl *PluginManager, p Plugin) error`
- `fn initialize_all(&self) -> Result<()>` → `InitializeAll(pm *PluginManager) error`
- `fn teardown_all(&self)` → `TeardownAll(pm *PluginManager)`

#### Dependencies
- Needs plugin registry (may already exist in Go as part of tools system)

---

### 7. `git_context.rs` → `go/internal/runtime/git_context.go`
**Source:** `rust/crates/runtime/src/git_context.rs` (~324 lines)  
**Purpose:** Git repository context detection, remote URLs, branch info  

#### Key Types to Port
```go
type GitContext struct {
    RootPath   string
    RemoteURL  string
    BranchName string
    IsClean    bool
}
```

#### Key Functions to Port
- `fn detect(root: &Path) -> Result<Self>` → `DetectGitContext(rootPath string) (GitContext, error)`
- `fn get_remote_url(&self) -> String` → `GetRemoteURL(gc GitContext) string`
- `fn get_branch(&self) -> String` → `GetBranch(gc GitContext) string`

#### Dependencies
- Uses git commands via exec (can use existing bash tool or go-git library)

---

### 8. `remote.rs` → `go/internal/runtime/remote_server.go`
**Source:** `rust/crates/runtime/src/remote.rs` (~401 lines)  
**Purpose:** Remote proxy server for distributed sessions  

#### Key Types to Port
```go
type RemoteServer struct {
    listener net.Listener
    sessions map[string]*Session
}
```

#### Key Functions to Port
- `fn new(port: u16) -> Self` → `NewRemoteServer(port int)`
- `fn start(&self)` → `Start(rs *RemoteServer) error`
- `fn handle_connection(&self, conn net.Conn)` → `HandleConnection(rs *RemoteServer, conn net.Conn)`

#### Dependencies
- Uses existing `remote/proxy.go` (partially ported) — needs server-side implementation

---

### 9. `task_registry.rs` → `go/internal/runtime/task_registry.go`
**Source:** `rust/crates/runtime/src/task_registry.rs` (~635 lines)  
**Purpose:** Task lifecycle registry — creation, tracking, completion  

#### Key Types to Port
```go
type TaskEntry struct {
    ID          string
    Objective   string
    Status      string // pending, running, completed, failed
    CreatedAt   time.Time
    CompletedAt *time.Time
}

type TaskRegistry struct {
    tasks map[string]*TaskEntry
}
```

#### Key Functions to Port
- `fn new() -> Self` → `NewTaskRegistry()`
- `fn create(&mut self, objective: &str) -> String` → `Create(tr *TaskRegistry, objective string) string`
- `fn update_status(&mut self, id: &str, status: &str)` → `UpdateStatus(tr *TaskRegistry, id, status string)`
- `fn complete(&mut self, id: &str)` → `Complete(tr *TaskRegistry, id string)`

#### Dependencies
- Uses types from existing `task_packet.go` and `team_cron_registry.go`

---

### 10. `lsp_client.rs` → `go/internal/runtime/lsp_client.go`
**Source:** `rust/crates/runtime/src/lsp_client.rs` (~829 lines)  
**Purpose:** Language Server Protocol client — code intelligence, diagnostics, references  

#### Key Types to Port
```go
type LSPClient struct {
    cmd      *exec.Cmd
    stdin    io.WriteCloser
    stdout   io.ReadCloser
    id       atomic.Int64
}

type Diagnostic struct {
    Range     Range
    Severity  int
    Message   string
    Source    string
}

type Range struct {
    Start Position
    End   Position
}

type Position struct {
    Line      int
    Character int
}
```

#### Key Functions to Port
- `fn new(server: &str) -> Result<Self>` → `NewLSPClient(server string) (*LSPClient, error)`
- `fn initialize(&mut self) -> Result<()>` → `Initialize(lsp *LSPClient) error`
- `fn text_document_diagnostics(path: &Path) -> Result<Vec<Diagnostic>>` → `GetDiagnostics(lsp *LSPClient, path string) ([]Diagnostic, error)`
- `fn text_document_references(path: &Path, line: usize, col: usize) -> Result<Vec<Location>>` → `GetReferences(lsp *LSPClient, path string, line, col int) ([]Location, error)`

#### Dependencies
- Uses JSON-RPC over stdio (similar to MCP stdio transport already ported)
- Needs proper message framing with Content-Length headers

---

### 11. `mcp_lifecycle_hardened.rs` → `go/internal/runtime/mcp_lifecycle.go`
**Source:** `rust/crates/runtime/src/mcp_lifecycle_hardened.rs` (~843 lines)  
**Purpose:** MCP server lifecycle state machine with hardened transitions  

#### Key Types to Port
```go
type MCPLifecycleState int

const (
    StateInitializing MCPLifecycleState = iota
    StateReady
    StateDegraded
    StateError
    StateTerminated
)

type MCPLifecycle struct {
    state     MCPLifecycleState
    transitions []TransitionRecord
}

type TransitionRecord struct {
    From      MCPLifecycleState
    To        MCPLifecycleState
    Timestamp time.Time
    Reason    string
}
```

#### Key Functions to Port
- `fn new() -> Self` → `NewMCPLifecycle()`
- `fn transition(&mut self, target: MCPLifecycleState) -> Result<()>` → `Transition(ml *MCPLifecycle, target MCPLifecycleState) error`
- `fn is_valid_transition(from: MCPLifecycleState, to: MCPLifecycleState) -> bool` → `IsValidTransition(from, to MCPLifecycleState) bool`

#### Dependencies
- Uses existing MCP types from Go (if any exist in current codebase)

---

## P1 — MCP Stack (Required for Tool Protocol Support)

### 12. `mcp.rs` → `go/internal/mcp/types.go`
**Source:** `rust/crates/runtime/src/mcp.rs` (~304 lines)  
**Purpose:** MCP protocol types and message handling  

#### Key Types to Port
```go
type Message struct {
    JSONRPC string          // "2.0"
    ID      *int64          // request ID (nil for notifications)
    Method  string          // method name
    Params  json.RawMessage // parameters
    Result  json.RawMessage // response result
    Error   *ResponseError  // error object
}

type ResponseError struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
}

type InitializeRequest struct {
    ProtocolVersion string            `json:"protocolVersion"`
    ClientInfo      Implementation    `json:"clientInfo"`
    Capabilities    ClientCapabilities `json:"capabilities"`
}

type Implementation struct {
    Name    string `json:"name"`
    Version string `json:"version"`
}
```

#### Key Functions to Port
- `fn parse_message(data: &[u8]) -> Result<Self>` → `ParseMessage(data []byte) (Message, error)`
- `fn serialize(&self) -> Vec<u8>` → `Serialize(msg Message) ([]byte, error)`

---

### 13. `mcp_client.rs` → `go/internal/mcp/client.go`
**Source:** `rust/crates/runtime/src/mcp_client.rs` (~248 lines)  
**Purpose:** MCP client implementation — stdio transport, request/response  

#### Key Types to Port
```go
type MCPClient struct {
    cmd      *exec.Cmd
    stdin    io.WriteCloser
    stdout   io.ReadCloser
    id       atomic.Int64
    handlers map[string]func(Message) Message
}
```

#### Key Functions to Port
- `fn new(server_cmd: &str) -> Result<Self>` → `NewMCPClient(serverCmd string) (*MCPClient, error)`
- `fn initialize(&mut self) -> Result<InitializeResult>` → `Initialize(mc *MCPClient) (InitializeResult, error)`
- `fn list_tools(&self) -> Result<Vec<Tool>>` → `ListTools(mc *MCPClient) ([]Tool, error)`
- `fn call_tool(&self, name: &str, args: Value) -> Result<Vec<TextContent>>` → `CallTool(mc *MCPClient, name string, args map[string]interface{}) (Result, error)`

---

### 14. `mcp_server.rs` → `go/internal/mcp/server.go`
**Source:** `rust/crates/runtime/src/mcp_server.rs` (~440 lines)  
**Purpose:** MCP server implementation — tool registration, handler dispatch  

#### Key Types to Port
```go
type MCPServer struct {
    tools      map[string]ToolHandler
    handlers   map[string]func(Message) Message
}

type ToolHandler func(args json.RawMessage) (json.RawMessage, error)
```

#### Key Functions to Port
- `fn new() -> Self` → `NewMCPServer()`
- `fn register_tool(&mut self, name: &str, schema: Value, handler: ToolHandler)` → `RegisterTool(ms *MCPServer, name string, schema map[string]interface{}, handler ToolHandler)`
- `fn handle_request(&self, msg: Message) -> Message` → `HandleRequest(ms *MCPServer, msg Message) Message`

---

### 15. `mcp_stdio.rs` → `go/internal/mcp/stdio.go`
**Source:** `rust/crates/runtime/src/mcp_stdio.rs` (~2,963 lines)  
**Purpose:** MCP stdio transport layer — JSON-RPC over stdin/stdout  

#### Key Types to Port
```go
type StdioTransport struct {
    stdin  io.Reader
    stdout io.Writer
}
```

#### Key Functions to Port
- `fn read_message(&self) -> Result<Vec<u8>>` → `ReadMessage(t *StdioTransport) ([]byte, error)` — reads JSON-RPC message with Content-Length header
- `fn write_message(&self, msg: &[u8]) -> Result<()>` → `WriteMessage(t *StdioTransport, msg []byte) error` — writes JSON-RPC message with Content-Length header
- `fn run_server(&self, server: &MCPServer)` → `RunServer(t *StdioTransport, server *MCPServer) error` — main event loop

#### Implementation Notes
This is the **largest single file** to port. Key patterns:
1. Read `Content-Length: N\r\n\r\n` header
2. Read exactly N bytes of JSON body
3. Parse as JSON-RPC message
4. Dispatch to appropriate handler
5. Serialize response and write back with Content-Length header

---

### 16. `mcp_tool_bridge.rs` → `go/internal/mcp/tool_bridge.go`
**Source:** `rust/crates/runtime/src/mcp_tool_bridge.rs` (~1,028 lines)  
**Purpose:** Bridge between Rust tools and MCP protocol  

#### Key Types to Port
```go
type ToolBridge struct {
    toolRegistry map[string]ToolDefinition
}

type ToolDefinition struct {
    Name        string            `json:"name"`
    Description string            `json:"description"`
    InputSchema json.RawMessage   `json:"inputSchema"`
}
```

#### Key Functions to Port
- `fn new() -> Self` → `NewToolBridge()`
- `fn register_tool(&mut self, name: &str, description: &str, schema: Value)` → `RegisterTool(tb *ToolBridge, name, desc string, schema map[string]interface{})`
- `fn execute(&self, name: &str, args: Value) -> Result<Vec<ContentBlock>>` → `Execute(tb *ToolBridge, name string, args map[string]interface{}) ([]ContentBlock, error)`

#### Dependencies
- Uses existing Go tool implementations from `go/internal/tools/` (bash.go, file_ops.go, etc.)

---

## P2 — API Providers (Required for LLM Connectivity)

### 17. `http_client.rs` → `go/internal/api/http_client.go`
**Source:** `rust/crates/api/src/http_client.rs` (~344 lines)  
**Purpose:** Shared HTTP client with connection pooling, retries, timeouts  

#### Key Types to Port
```go
type HTTPClient struct {
    client   *http.Client
    retryMax int
    retryDelay time.Duration
}
```

#### Key Functions to Port
- `fn new() -> Self` → `NewHTTPClient()` — creates shared client with pooling
- `fn request(&self, req: Request) -> Result<Response>` → `DoRequest(c *HTTPClient, req HTTPRequest) (HTTPResponse, error)` — handles retries with exponential backoff

#### Implementation Notes
Go's `http.Client` already has connection pooling. Focus on:
- Retry logic with exponential backoff
- Timeout configuration
- Request/response logging for debugging

---

### 18. `prompt_cache.rs` → `go/internal/api/prompt_cache.go`
**Source:** `rust/crates/api/src/prompt_cache.rs` (~744 lines)  
**Purpose:** Prompt caching — LRU cache for repeated prompt segments  

#### Key Types to Port
```go
type PromptCache struct {
    items map[string]*cacheEntry
    maxSize int
}

type cacheEntry struct {
    value      string
    hash       string
    lastAccess time.Time
}
```

#### Key Functions to Port
- `fn new(max_size: usize) -> Self` → `NewPromptCache(maxSize int)`
- `fn get(&self, key: &str) -> Option<String>` → `Get(pc *PromptCache, key string) (string, bool)`
- `fn put(&mut self, key: &str, value: &str)` → `Put(pc *PromptCache, key, value string)`

---

### 19. `providers/anthropic.rs` → `go/internal/api/providers/anthropic.go`
**Source:** `rust/crates/api/src/providers/anthropic.rs` (~1,717 lines)  
**Purpose:** Anthropic API provider — streaming, tool calling, response parsing  

#### Key Types to Port
```go
type AnthropicProvider struct {
    baseURL string
    apiKey  string
    client  *http.Client
}

type AnthropicMessage struct {
    Role    string           `json:"role"`
    Content []ContentBlock   `json:"content"`
}

type ContentBlock struct {
    Type        string          `json:"type"`
    Text        string          `json:"text,omitempty"`
    ToolUse     *ToolUseBlock   `json:"tool_use,omitempty"`
    ToolResult  *ToolResultBlock `json:"tool_result,omitempty"`
}

type ToolUseBlock struct {
    ID       string            `json:"id"`
    Name     string            `json:"name"`
    Input    map[string]interface{} `json:"input"`
}

type ToolResultBlock struct {
    ToolUseID string          `json:"tool_use_id"`
    Content   []ContentBlock  `json:"content"`
}
```

#### Key Functions to Port
- `fn new(api_key: &str, base_url: Option<&str>) -> Self` → `NewAnthropicProvider(apiKey, baseURL string)`
- `fn send(&self, messages: &[Message], tools: &[Tool]) -> Result<ApiResponse>` → `Send(ap *AnthropicProvider, messages []Message, tools []Tool) (APIResponse, error)` — non-streaming
- `fn send_stream(&self, messages: &[Message], tools: &[Tool], handler: StreamHandler) -> Result<()>` → `SendStream(ap *AnthropicProvider, messages []Message, tools []Tool, handler func(SSEEvent)) error`

#### SSE Event Types to Port
```go
type SSEEvent struct {
    Type   string          // message_start, content_block_start, content_block_delta, etc.
    Delta  json.RawMessage `json:"delta"`
    Index  int             `json:"index,omitempty"`
}
```

---

### 20. `providers/openai_compat.rs` → `go/internal/api/providers/openai.go`
**Source:** `rust/crates/api/src/providers/openai_compat.rs` (~2,279 lines)  
**Purpose:** OpenAI-compatible provider — Chat Completions API adapter  

#### Key Types to Port
```go
type OpenAIProvider struct {
    baseURL string
    apiKey  string
    client  *http.Client
}

type OpenAIMessage struct {
    Role    string      `json:"role"`
    Content interface{} `json:"content"` // string or array of content blocks
}

type OpenAIToolCall struct {
    ID       string               `json:"id"`
    Type     string               `json:"type"`
    Function OpenAIFunctionCall   `json:"function"`
}

type OpenAIFunctionCall struct {
    Name      string            `json:"name"`
    Arguments string            `json:"arguments"`
}
```

#### Key Functions to Port
- `fn new(api_key: &str, base_url: Option<&str>) -> Self` → `NewOpenAIProvider(apiKey, baseURL string)`
- `fn send(&self, messages: &[Message], tools: &[Tool]) -> Result<ApiResponse>` → `Send(op *OpenAIProvider, messages []Message, tools []Tool) (APIResponse, error)`
- `fn send_stream(&self, messages: &[Message], tools: &[Tool], handler: StreamHandler) -> Result<()>` → `SendStream(op *OpenAIProvider, messages []Message, tools []Tool, handler func(SSEEvent)) error`

#### Implementation Notes
- OpenAI uses different SSE event types than Anthropic (`delta`, `content`, etc.)
- Tool calling format differs (function calls vs tool_use blocks)
- Need to normalize both providers' outputs to a common API response type

---

## P3 — CLI/TUI Polish (UX Improvements)

### 21. `init.rs` → `go/internal/cli/init.go`
**Source:** `rust/crates/rusty-claude-cli/src/init.rs` (~444 lines)  
**Purpose:** CLI initialization — config setup, first-run wizard  

#### Key Functions to Port
- `fn run() -> Result<()>` → `RunInitWizard()` — interactive first-time setup

---

### 22. `tui/diff_viewer.rs` → `go/internal/cli/tui/diff_viewer.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/diff_viewer.rs` (~74 lines)  
**Purpose:** Side-by-side diff viewer in TUI  

---

### 23. `tui/gradient_header.rs` → `go/internal/cli/tui/gradient_header.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/gradient_header.rs` (~164 lines)  
**Purpose:** Gradient text rendering for headers  

---

### 24. `tui/pager.rs` → `go/internal/cli/tui/pager.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/pager.rs` (~225 lines)  
**Purpose:** Terminal pager with scrolling and search  

---

### 25. `tui/search.rs` → `go/internal/cli/tui/search.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/search.rs` (~228 lines)  
**Purpose:** Incremental search within TUI  

---

### 26. `tui/short_assistant_stream.rs` → `go/internal/cli/tui/short_stream.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/short_assistant_stream.rs` (~484 lines)  
**Purpose:** Compact assistant message streaming display  

---

### 27. `tui/status_bar.rs` → `go/internal/cli/tui/status_bar.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/status_bar.rs` (~722 lines)  
**Purpose:** Status bar — token usage, model info, connection state  

---

### 28. `tui/streaming.rs` → `go/internal/cli/tui/streaming.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/streaming.rs` (~116 lines)  
**Purpose:** Streaming output renderer with cursor management  

---

### 29. `tui/thinking_line.rs` → `go/internal/cli/tui/thinking_line.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/thinking_line.rs` (~207 lines)  
**Purpose:** "Thinking..." indicator animation  

---

### 30. `tui/tool_block.rs` → `go/internal/cli/tui/tool_block.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/tool_block.rs` (~479 lines)  
**Purpose:** Tool call display block in TUI  

---

### 31. `tui/turn_summary.rs` → `go/internal/cli/tui/turn_summary.go`
**Source:** `rust/crates/rusty-claude-cli/src/tui/turn_summary.rs` (~197 lines)  
**Purpose:** Turn summary rendering after tool execution  

---

## P4 — Utilities (Nice-to-Have Features)

### 32. `lane_completion.rs` → `go/internal/tools/lane_completion.go`
**Source:** `rust/crates/tools/src/lane_completion.rs` (~181 lines)  
**Purpose:** Lane-based task completion workflow  

---

### 33. `pdf_extract.rs` → `go/internal/tools/pdf_extract.go`
**Source:** `rust/crates/tools/src/pdf_extract.rs` (~548 lines)  
**Purpose:** PDF text extraction tool  

#### Implementation Notes
- Use a Go PDF library like `github.com/unidoc/unipdf/v3` or `github.com/jung-kurt/gofpdf`
- Extract text from all pages, preserve structure where possible

---

## Dependency Graph for Porting Order

```
P0 (Core Runtime)
├── compact.rs          → needs: types.go, Message type
├── config.rs           → needs: types.go, file I/O
├── prompt.rs           → needs: compact.rs (token estimation)
├── threshold_engine.rs → needs: codebase_scanner.go ✓
├── permission_enforcer → needs: policy_engine.go ✓
├── plugin_lifecycle    → needs: tools registry
├── git_context         → needs: exec (stdlib)
├── remote_server       → needs: proxy.go ✓
├── task_registry       → needs: task_packet.go ✓
└── lsp_client          → needs: JSON-RPC patterns from mcp_stdio

P1 (MCP Stack)
├── mcp.rs              → needs: types.go
├── mcp_client          → needs: mcp.rs, stdio transport
├── mcp_server          → needs: mcp.rs, tool_bridge
├── mcp_stdio           → needs: mcp.rs (largest file)
└── mcp_tool_bridge     → needs: tools/*.go ✓

P2 (API Providers)
├── http_client         → needs: stdlib net/http
├── prompt_cache        → needs: stdlib sync
├── anthropic           → needs: http_client, types.go
└── openai_compat       → needs: http_client, types.go

P3 (CLI/TUI) — mostly independent
P4 (Utilities) — mostly independent
```

---

## Recommended Porting Order

1. **Phase 1:** `mcp.rs` + `mcp_stdio.go` (foundation for tool protocol)
2. **Phase 2:** `http_client.go` + `anthropic.go` (LLM connectivity)
3. **Phase 3:** `config.go` + `prompt_builder.go` (conversation loop)
4. **Phase 4:** `compaction.go` + `threshold_engine.go` (context management)
5. **Phase 5:** `mcp_client.go` + `mcp_server.go` + `tool_bridge.go` (MCP integration)
6. **Phase 6:** Remaining P0/P3/P4 files

---

## Notes on Go Conventions

- Use `encoding/json` directly instead of custom JSON types where possible
- Prefer interfaces over trait objects for polymorphism
- Use channels for streaming/concurrency patterns
- Error handling: return `(result, error)` tuples consistently
- Package naming: follow existing conventions in `go/internal/`
- Tests: create `_test.go` files alongside each module
