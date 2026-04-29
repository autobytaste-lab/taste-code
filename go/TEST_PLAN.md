# Test Plan: Go Codebase Integration & Coverage

## Overview
This plan covers 5 phases to bring the Go codebase to parity with the Rust codebase's test coverage, focusing on the biggest gaps:
- **Current coverage:** 21.3% overall
- **Target:** 40%+ overall, with critical packages at 30%+
- **12 packages with 0% coverage** (30,452 lines)
- **runtime** (9,169 lines, 8%) and **mcp** (4,213 lines, 12.5%) are critical

## Phase 1: Mock Anthropic Service (Go)
**Goal:** Build a Go HTTP mock service mirroring the Rust `mock-anthropic-service` crate.

### Deliverables
1. `internal/api/mock_service.go` — HTTP server that:
   - Binds to `127.0.0.1:0` (random port)
   - Captures all incoming requests
   - Detects parity scenarios from prompt text (`PARITY_SCENARIO:<name>`)
   - Returns SSE streams matching the 12 Rust scenarios
   - Supports both streaming and non-streaming responses
   - Provides `CapturedRequests()` and `BaseURL()` methods
   - Auto-shutdown on Drop/test cleanup

2. Scenario responses for all 12 cases:
   - `streaming_text` — Hello message SSE stream
   - `read_file_roundtrip` — Tool use → tool result → final text
   - `grep_chunk_assembly` — Chunked JSON SSE → final text
   - `write_file_allowed` — Tool use → success → final text
   - `write_file_denied` — Tool use → error → final text
   - `multi_tool_turn_roundtrip` — Two tool uses in one turn
   - `bash_stdout_roundtrip` — Bash tool use → result → final text
   - `bash_permission_prompt_approved` — Bash approved → result
   - `bash_permission_prompt_denied` — Bash denied → result
   - `plugin_tool_roundtrip` — Plugin tool use → result → final text
   - `auto_compact_triggered` — Final text with high token counts
   - `token_cost_reporting` — Final text with usage reporting

3. `internal/api/mock_service_test.go` — Unit tests for the mock service itself

### Design Notes
- Pure Go, no external dependencies beyond stdlib + `encoding/json`
- Uses `net/http` server with raw TCP for SSE streaming
- Scenario detection via text prefix in user messages
- Each scenario returns 2 turns (tool use then final response) except single-turn scenarios
- Captures requests in a thread-safe `sync.Mutex` protected slice

## Phase 2: Port 12 Rust Parity Scenarios to Go
**Goal:** Port the 883-line Rust `mock_parity_harness.rs` to Go integration tests.

### Deliverables
1. `internal/api/parity_integration_test.go` — Integration test file with:
   - Test harness that spawns mock service, runs Go CLI binary
   - 12 scenario tests matching Rust parity harness
   - Each test:
     - Creates temp workspace with fixtures
     - Runs `tastecode` binary pointing at mock service
     - Validates JSON output matches expected structure
     - Verifies tool uses, tool results, iterations
   - Captured request count verification (21 requests for 12 scenarios)

2. Scenario tests:
   - `TestParityStreamingText` — No tool calls, streaming text
   - `TestParityReadFileRoundtrip` — read_file tool, content roundtrip
   - `TestParityGrepChunkAssembly` — grep_search with chunked JSON
   - `TestParityWriteFileAllowed` — write_file with workspace-write permission
   - `TestParityWriteFileDenied` — write_file blocked by read-only permission
   - `TestParityMultiToolTurnRoundtrip` — read_file + grep_search in one turn
   - `TestParityBashStdoutRoundtrip` — bash execution roundtrip
   - `TestParityBashPermissionPromptApproved` — bash with y approval
   - `TestParityBashPermissionPromptDenied` — bash with n rejection
   - `TestParityPluginToolRoundtrip` — External plugin tool execution
   - `TestParityAutoCompactTriggered` — Auto-compaction with token threshold
   - `TestParityTokenCostReporting` — Usage tokens + estimated cost

### Design Notes
- Uses `os/exec` to run Go binary (same approach as Rust harness)
- JSON output parsing from stdout (last JSON object)
- Temp workspace per test, cleaned up after
- Permission modes: read-only, workspace-write, danger-full-access
- Stdin piping for bash permission prompts (y\n / n\n)

## Phase 3: Runtime Integration Tests
**Goal:** Add integration tests for `internal/runtime` (9,169 lines, 8% coverage).

### Deliverables
1. `internal/runtime/session_control_integration_test.go` — Tests for:
   - `SessionStore` creation (FromCwd, FromDataDir)
   - Session lifecycle: CreateHandle, Save, Load, Delete
   - Workspace fingerprint stability
   - Session reference resolution (aliases: latest, last, recent)
   - Managed session listing and sorting
   - Fork session with lineage metadata
   - Workspace mismatch detection
   - Legacy session handling

2. `internal/runtime/conversation_integration_test.go` — Tests for:
   - `ConversationBuilder` message assembly
   - System prompt injection
   - Tool result message formatting
   - Context window management
   - Message serialization/deserialization

3. `internal/runtime/mcp_lifecycle_integration_test.go` — Tests for:
   - MCP manager start/stop lifecycle
   - Server discovery and registration
   - Tool bridge initialization
   - Stdio transport setup
   - SSE transport configuration

4. `internal/runtime/policy_integration_test.go` — Tests for:
   - Policy rule evaluation with multiple conditions
   - Stale branch detection + policy flow
   - Green contract satisfaction checks
   - Reconciled lane policy actions
   - Permission enforcement rules

### Design Notes
- Use temp directories for session storage
- Mock file system where needed
- Test both success and error paths
- Verify data persistence (read back from disk)
- Test edge cases: empty sessions, corrupted files, permission errors

## Phase 4: Output Format & Resume Session Tests
**Goal:** Add output format contract tests and resume session behavior tests.

### Deliverables
1. `internal/api/output_format_test.go` — Tests for:
   - JSON output structure contract
   - Required fields: message, iterations, tool_uses, tool_results, usage
   - Token usage field presence and types
   - Estimated cost format (dollar-prefixed string)
   - Auto-compaction field presence
   - Error output format

2. `internal/session/resume_integration_test.go` — Tests for:
   - Session resume from persisted state
   - Message history restoration
   - Token usage restoration
   - Fork session resumption
   - Session reference resolution on resume
   - Invalid session reference handling

3. `internal/runtime/git_workflow_integration_test.go` — Tests for:
   - Lane creation and listing
   - Branch detection and stale detection
   - PR creation workflow
   - Merge forward actions

## Phase 5: TUI and Tools Tests
**Goal:** Add tests for previously uncovered packages.

### Deliverables
1. `internal/tui/layout_test.go` — Tests for:
   - Layout calculation for various terminal sizes
   - Column splitting logic
   - Content overflow handling
   - Status bar rendering calculations

2. `internal/tui/theme_test.go` — Tests for:
   - Default theme values
   - Color code generation
   - Dark/light theme switching
   - Color support detection

3. `internal/tui/streaming_renderer_test.go` — Tests for:
   - Event accumulation
   - Text delta rendering
   - Tool call tracking
   - Duration and progress updates

4. `internal/tui/tool_block_test.go` — Tests for:
   - Tool block expansion/contraction
   - Diff rendering
   - File path display
   - Syntax highlighting triggers

5. `internal/tools/file_ops_test.go` — Tests for:
   - read_file with valid/invalid paths
   - write_file content validation
   - Permission enforcement
   - Path traversal prevention

6. `internal/tools/bash_test.go` — Tests for:
   - Command execution
   - Timeout handling
   - Output capture
   - Permission mode enforcement

7. `internal/tools/web_fetch_test.go` — Tests for:
   - URL validation
   - HTTP request handling
   - Response parsing

8. `internal/tui/turn_summary_test.go` — Tests for:
   - Turn summary formatting
   - Tool name shortening
   - Cost calculation
   - File path extraction

## Acceptance Criteria

### Phase 1
- [ ] Mock service starts and binds to random port
- [ ] All 12 scenarios return correct SSE streams
- [ ] Request capture works correctly
- [ ] Service shuts down cleanly
- [ ] 80%+ coverage of mock_service.go

### Phase 2
- [ ] All 12 parity scenarios pass
- [ ] JSON output structure matches Rust harness expectations
- [ ] Tool use/result roundtrips verified
- [ ] Permission enforcement verified (allow/deny)
- [ ] 21 captured requests for 12 scenarios

### Phase 3
- [ ] Session control: 30%+ coverage
- [ ] Conversation builder tests pass
- [ ] MCP lifecycle tests pass
- [ ] Policy integration tests pass
- [ ] runtime package: 20%+ coverage

### Phase 4
- [ ] Output format contract tests pass
- [ ] Resume session tests pass
- [ ] Git workflow integration tests pass

### Phase 5
- [ ] TUI package: 15%+ coverage
- [ ] Tools package: 10%+ coverage
- [ ] All new tests pass

### Overall
- [ ] All existing tests still pass
- [ ] Overall coverage: 40%+
- [ ] No race conditions (go test -race)
- [ ] go vet clean
- [ ] go fmt clean

## Risk Mitigation
- Phase 1 is foundational — if mock service fails, Phase 2 cannot proceed
- Phase 3 tests are isolated — they don't depend on mock service
- Integration tests (Phase 2) are slow — mark with `//go:build integration` tag
- Use `t.Parallel()` where tests are independent
- Temp directories cleaned up with `t.Cleanup()`
