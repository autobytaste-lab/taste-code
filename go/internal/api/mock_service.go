// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Test doubles: mock LLM server for parity testing. Supports configurable scenarios (streaming text, tool use roundtrips) via PARITY_SCENARIO prefix detection.
package api

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// ScenarioPrefix is the prefix used to detect parity scenarios in user messages.
const ScenarioPrefix = "PARITY_SCENARIO:"

// Scenario identifies a mock parity test scenario.
type Scenario string

const (
	ScenarioStreamingText                Scenario = "streaming_text"
	ScenarioReadFileRoundtrip            Scenario = "read_file_roundtrip"
	ScenarioGrepChunkAssembly            Scenario = "grep_chunk_assembly"
	ScenarioWriteFileAllowed             Scenario = "write_file_allowed"
	ScenarioWriteFileDenied              Scenario = "write_file_denied"
	ScenarioMultiToolTurnRoundtrip       Scenario = "multi_tool_turn_roundtrip"
	ScenarioBashStdoutRoundtrip          Scenario = "bash_stdout_roundtrip"
	ScenarioBashPermissionPromptApproved Scenario = "bash_permission_prompt_approved"
	ScenarioBashPermissionPromptDenied   Scenario = "bash_permission_prompt_denied"
	ScenarioPluginToolRoundtrip          Scenario = "plugin_tool_roundtrip"
	ScenarioAutoCompactTriggered         Scenario = "auto_compact_triggered"
	ScenarioTokenCostReporting           Scenario = "token_cost_reporting"
)

// AllMockParityScenarios returns the Rust mock parity scenarios implemented by
// the Go mock service.
func AllMockParityScenarios() []Scenario {
	return []Scenario{
		ScenarioStreamingText,
		ScenarioReadFileRoundtrip,
		ScenarioGrepChunkAssembly,
		ScenarioWriteFileAllowed,
		ScenarioWriteFileDenied,
		ScenarioMultiToolTurnRoundtrip,
		ScenarioBashStdoutRoundtrip,
		ScenarioBashPermissionPromptApproved,
		ScenarioBashPermissionPromptDenied,
		ScenarioPluginToolRoundtrip,
		ScenarioAutoCompactTriggered,
		ScenarioTokenCostReporting,
	}
}

// CapturedRequest holds a record of an incoming HTTP request.
type CapturedRequest struct {
	Method    string
	Path      string
	Headers   map[string]string
	Scenario  string
	Stream    bool
	RawBody   string
	RequestID string
}

// MockAnthropicService is an HTTP server that mimics the Anthropic Messages API
// for testing parity between the Rust and Go implementations.
type MockAnthropicService struct {
	baseURL  string
	requests []CapturedRequest
	mu       sync.RWMutex
	listener net.Listener
	server   *http.Server
	running  atomic.Bool
	stopped  atomic.Bool
}

// NewMockAnthropicService creates a new mock service bound to a random port.
func NewMockAnthropicService() (*MockAnthropicService, error) {
	return NewMockAnthropicServiceOn("127.0.0.1:0")
}

// NewMockAnthropicServiceOn creates a new mock service bound to the given address.
func NewMockAnthropicServiceOn(addr string) (*MockAnthropicService, error) {
	m := &MockAnthropicService{
		requests: make([]CapturedRequest, 0),
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", addr, err)
	}
	m.listener = ln
	m.baseURL = fmt.Sprintf("http://%s", ln.Addr().String())

	m.server = &http.Server{
		Handler: http.HandlerFunc(m.handleRequest),
	}

	// Start serving in a goroutine
	go func() {
		_ = m.server.Serve(ln)
	}()

	m.running.Store(true)
	return m, nil
}

// Start begins serving on the listener (called after NewMockAnthropicServiceOn
// returns with a nil listener error from Serve).
func (m *MockAnthropicService) Start() error {
	m.running.Store(true)
	return nil
}

// BaseURL returns the base URL of the mock service.
func (m *MockAnthropicService) BaseURL() string {
	return m.baseURL
}

// CapturedRequests returns a copy of all captured requests.
func (m *MockAnthropicService) CapturedRequests() []CapturedRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cpy := make([]CapturedRequest, len(m.requests))
	copy(cpy, m.requests)
	return cpy
}

// Stop gracefully shuts down the mock service.
func (m *MockAnthropicService) Stop() {
	if m.stopped.Swap(true) {
		return
	}
	m.running.Store(false)
	_ = m.server.Close()
	_ = m.listener.Close()
}

// IsRunning reports whether the mock service is currently running.
func (m *MockAnthropicService) IsRunning() bool {
	return m.running.Load()
}

// DetectScenario extracts the scenario name from a raw request body.
// This is the exported version of the internal detectScenario function.
func DetectScenario(rawBody string) Scenario {
	return detectScenario(rawBody)
}

// LatestToolResult extracts the latest tool result from a raw request body.
// This is the exported version of the internal latestToolResult function.
func LatestToolResult(rawBody string) (string, bool) {
	return latestToolResult(rawBody)
}

// MockAnthropicService.handleRequest implements the handle request operation for the
// MockAnthropicService receiver.
func (m *MockAnthropicService) handleRequest(w http.ResponseWriter, r *http.Request) {
	// Read the full body
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	_ = r.Body.Close()

	rawBody := string(bodyBytes)

	// Parse headers
	headers := make(map[string]string)
	for k, vals := range r.Header {
		if len(vals) > 0 {
			headers[k] = vals[0]
		}
	}

	// Detect scenario from request body
	scenario := detectScenario(rawBody)
	if scenario == "" {
		http.Error(w, "missing scenario prefix", http.StatusBadRequest)
		return
	}

	// Capture the request
	isStream := strings.Contains(rawBody, `"stream":true`) || strings.Contains(rawBody, `"stream": true`)
	m.mu.Lock()
	m.requests = append(m.requests, CapturedRequest{
		Method:   r.Method,
		Path:     r.URL.Path,
		Headers:  headers,
		Scenario: string(scenario),
		Stream:   isStream,
		RawBody:  rawBody,
	})
	m.mu.Unlock()

	// Build response
	if isStream {
		body := buildStreamBody(scenario)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("x-request-id", requestIDFor(scenario))
		w.Header().Set("Transfer-Encoding", "chunked")
		_, _ = w.Write([]byte(body))
	} else {
		resp := buildMessageResponse(scenario, rawBody)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("request-id", requestIDFor(scenario))
		_, _ = w.Write([]byte(resp))
	}
}

// detectScenario extracts the scenario name from the request body.
func detectScenario(rawBody string) Scenario {
	// Find the last user message and look for the scenario prefix
	lines := strings.Split(rawBody, "\n")
	var lastUserText string
	for _, line := range lines {
		if strings.Contains(line, `"role":"user"`) || strings.Contains(line, `"role": "user"`) {
			// Extract text content from this line
			if idx := strings.Index(line, `"text"`); idx > 0 {
				rest := line[idx:]
				if q1 := strings.Index(rest, `":"`); q1 > 0 {
					q2 := strings.Index(rest[q1+3:], `"`)
					if q2 > 0 {
						lastUserText = rest[q1+3 : q1+3+q2]
					}
				}
			}
		}
	}

	// Also check for text in blocks arrays
	if lastUserText == "" {
		// Try to find PARITY_SCENARIO in the raw body
		if idx := strings.Index(rawBody, ScenarioPrefix); idx >= 0 {
			rest := rawBody[idx+len(ScenarioPrefix):]
			end := strings.IndexAny(rest, " \t\n\r\"},]")
			if end > 0 {
				lastUserText = rest[:end]
			}
		}
	}

	return parseScenario(lastUserText)
}

// parseScenario converts a scenario name string to Scenario type.
func parseScenario(value string) Scenario {
	switch strings.TrimSpace(value) {
	case "streaming_text":
		return ScenarioStreamingText
	case "read_file_roundtrip":
		return ScenarioReadFileRoundtrip
	case "grep_chunk_assembly":
		return ScenarioGrepChunkAssembly
	case "write_file_allowed":
		return ScenarioWriteFileAllowed
	case "write_file_denied":
		return ScenarioWriteFileDenied
	case "multi_tool_turn_roundtrip":
		return ScenarioMultiToolTurnRoundtrip
	case "bash_stdout_roundtrip":
		return ScenarioBashStdoutRoundtrip
	case "bash_permission_prompt_approved":
		return ScenarioBashPermissionPromptApproved
	case "bash_permission_prompt_denied":
		return ScenarioBashPermissionPromptDenied
	case "plugin_tool_roundtrip":
		return ScenarioPluginToolRoundtrip
	case "auto_compact_triggered":
		return ScenarioAutoCompactTriggered
	case "token_cost_reporting":
		return ScenarioTokenCostReporting
	default:
		return ""
	}
}

// latestToolResult extracts the latest tool result from a raw request body.
func latestToolResult(rawBody string) (string, bool) {
	// Simple extraction: find the last "output" field in a tool_result block
	// This is a simplified parser that works for the parity scenarios
	lastOutput := ""
	lastIsError := false
	inToolResult := false

	for i := 0; i < len(rawBody); i++ {
		if i+13 <= len(rawBody) && rawBody[i:i+13] == `"tool_result"` {
			inToolResult = true
		}
		if inToolResult {
			if i+9 <= len(rawBody) && rawBody[i:i+9] == `"output"` {
				// Find the value after "output"
				rest := rawBody[i+9:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					quote := strings.Index(rest, `"`)
					if quote >= 0 {
						rest = rest[quote+1:]
						endQuote := strings.Index(rest, `"`)
						if endQuote > 0 {
							lastOutput = rest[:endQuote]
						}
					}
				}
			}
			if i+10 <= len(rawBody) && rawBody[i:i+10] == `"is_error"` {
				rest := rawBody[i+10:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					rest = strings.TrimSpace(rest)
					lastIsError = strings.HasPrefix(rest, "true")
				}
			}
		}
	}

	if lastOutput != "" {
		return lastOutput, lastIsError
	}
	return "", false
}

// toolResultsByNamed extracts tool results keyed by tool name from raw body.
func toolResultsByNamed(rawBody string) map[string]string {
	results := make(map[string]string)

	// Find tool_use blocks and their IDs
	type toolUse struct {
		id   string
		name string
	}
	var toolUses []toolUse

	inToolUse := false
	var currentID, currentName string

	for i := 0; i < len(rawBody); i++ {
		if i+10 <= len(rawBody) && rawBody[i:i+10] == `"tool_use"` {
			inToolUse = true
			currentID = ""
			currentName = ""
		}
		if inToolUse {
			if i+5 <= len(rawBody) && rawBody[i:i+5] == `"id"` {
				rest := rawBody[i+5:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					quote := strings.Index(rest, `"`)
					if quote > 0 {
						currentID = rest[quote+1 : quote+strings.Index(rest[quote+1:], `"`)]
					}
				}
			}
			if i+7 <= len(rawBody) && rawBody[i:i+7] == `"name"` {
				rest := rawBody[i+7:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					quote := strings.Index(rest, `"`)
					if quote > 0 {
						currentName = rest[quote+1 : quote+strings.Index(rest[quote+1:], `"`)]
					}
				}
			}
			// End of tool_use block
			if i+1 <= len(rawBody) && rawBody[i:i+1] == "}" && currentID != "" && currentName != "" {
				toolUses = append(toolUses, toolUse{id: currentID, name: currentName})
				inToolUse = false
			}
		}
	}

	// Now find tool_result blocks and match by tool_use_id
	inToolResult := false
	var currentResultID string
	for i := 0; i < len(rawBody); i++ {
		if i+13 <= len(rawBody) && rawBody[i:i+13] == `"tool_result"` {
			inToolResult = true
			currentResultID = ""
		}
		if inToolResult {
			if i+12 <= len(rawBody) && rawBody[i:i+12] == `"tool_use_id"` {
				rest := rawBody[i+12:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					quote := strings.Index(rest, `"`)
					if quote > 0 {
						currentResultID = rest[quote+1 : quote+strings.Index(rest[quote+1:], `"`)]
					}
				}
			}
			if i+9 <= len(rawBody) && rawBody[i:i+9] == `"output"` {
				rest := rawBody[i+9:]
				colon := strings.Index(rest, ":")
				if colon >= 0 {
					rest = rest[colon+1:]
					quote := strings.Index(rest, `"`)
					if quote > 0 {
						endQuote := strings.Index(rest[quote+1:], `"`)
						if endQuote > 0 {
							output := rest[quote+1 : quote+1+endQuote]
							// Find which tool this result belongs to
							for _, tu := range toolUses {
								if tu.id == currentResultID {
									results[tu.name] = output
									break
								}
							}
						}
					}
				}
			}
		}
	}

	return results
}

// --- Scenario response builders ---

const defaultModel = "claude-sonnet-4-6"

// requestIDFor implements the request id for operation.
func requestIDFor(s Scenario) string {
	switch s {
	case ScenarioStreamingText:
		return "req_streaming_text"
	case ScenarioReadFileRoundtrip:
		return "req_read_file_roundtrip"
	case ScenarioGrepChunkAssembly:
		return "req_grep_chunk_assembly"
	case ScenarioWriteFileAllowed:
		return "req_write_file_allowed"
	case ScenarioWriteFileDenied:
		return "req_write_file_denied"
	case ScenarioMultiToolTurnRoundtrip:
		return "req_multi_tool_turn_roundtrip"
	case ScenarioBashStdoutRoundtrip:
		return "req_bash_stdout_roundtrip"
	case ScenarioBashPermissionPromptApproved:
		return "req_bash_permission_prompt_approved"
	case ScenarioBashPermissionPromptDenied:
		return "req_bash_permission_prompt_denied"
	case ScenarioPluginToolRoundtrip:
		return "req_plugin_tool_roundtrip"
	case ScenarioAutoCompactTriggered:
		return "req_auto_compact_triggered"
	case ScenarioTokenCostReporting:
		return "req_token_cost_reporting"
	default:
		return "req_unknown"
	}
}

// uniqueMessageID implements the unique message id operation.
func uniqueMessageID() string {
	nanos := time.Now().UnixNano()
	return fmt.Sprintf("msg_%d", nanos)
}

// usageJSON implements the usage json operation.
func usageJSON(inputTokens, outputTokens uint32) string {
	return fmt.Sprintf(
		`{"input_tokens":%d,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":%d}`,
		inputTokens, outputTokens,
	)
}

// appendSSE implements the append sse operation.
func appendSSE(buf *strings.Builder, event string, payload string) {
	buf.WriteString("event: ")
	buf.WriteString(event)
	buf.WriteString("\n")
	buf.WriteString("data: ")
	buf.WriteString(payload)
	buf.WriteString("\n\n")
}

// streamingTextSSE implements the streaming text sse operation.
func streamingTextSSE() string {
	var buf strings.Builder
	msgID := "msg_streaming_text"
	appendSSE(&buf, "message_start",
		fmt.Sprintf(`{"type":"message_start","message":{"id":"%s","type":"message","role":"assistant","content":[],"model":"%s","stop_reason":null,"stop_sequence":null,"usage":%s}}`,
			msgID, defaultModel, usageJSON(11, 0)))
	appendSSE(&buf, "content_block_start",
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	appendSSE(&buf, "content_block_delta",
		`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Mock streaming says hello from the parity harness."}}`)
	appendSSE(&buf, "content_block_stop",
		`{"type":"content_block_stop","index":0}`)
	appendSSE(&buf, "message_delta",
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":%s}`,
			usageJSON(11, 8)))
	appendSSE(&buf, "message_stop",
		`{"type":"message_stop"}`)
	return buf.String()
}

// toolUseSSE implements the tool use sse operation.
func toolUseSSE(toolID, toolName, jsonChunk string) string {
	var buf strings.Builder
	msgID := "msg_" + toolID
	appendSSE(&buf, "message_start",
		fmt.Sprintf(`{"type":"message_start","message":{"id":"%s","type":"message","role":"assistant","content":[],"model":"%s","stop_reason":null,"stop_sequence":null,"usage":%s}}`,
			msgID, defaultModel, usageJSON(12, 0)))
	appendSSE(&buf, "content_block_start",
		fmt.Sprintf(`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"%s","name":"%s","input":{}}}`,
			toolID, toolName))
	appendSSE(&buf, "content_block_delta",
		fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"%s"}}`,
			jsonChunk))
	appendSSE(&buf, "content_block_stop",
		`{"type":"content_block_stop","index":0}`)
	appendSSE(&buf, "message_delta",
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":%s}`,
			usageJSON(12, 4)))
	appendSSE(&buf, "message_stop",
		`{"type":"message_stop"}`)
	return buf.String()
}

// toolUsesSSE implements the tool uses sse operation.
func toolUsesSSE(uses []struct{ id, name, chunks string }) string {
	var buf strings.Builder
	firstID := "msg_tool_use"
	if len(uses) > 0 {
		firstID = "msg_" + uses[0].id
	}
	appendSSE(&buf, "message_start",
		fmt.Sprintf(`{"type":"message_start","message":{"id":"%s","type":"message","role":"assistant","content":[],"model":"%s","stop_reason":null,"stop_sequence":null,"usage":%s}}`,
			firstID, defaultModel, usageJSON(12, 0)))

	for idx, use := range uses {
		appendSSE(&buf, "content_block_start",
			fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":"%s","name":"%s","input":{}}}`,
				idx, use.id, use.name))
		appendSSE(&buf, "content_block_delta",
			fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":"%s"}}`,
				idx, use.chunks))
		appendSSE(&buf, "content_block_stop",
			fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, idx))
	}

	appendSSE(&buf, "message_delta",
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":%s}`,
			usageJSON(12, 4)))
	appendSSE(&buf, "message_stop",
		`{"type":"message_stop"}`)
	return buf.String()
}

// finalTextSSE implements the final text sse operation.
func finalTextSSE(text string) string {
	return finalTextSSEWithUsage(text, 14, 7)
}

// finalTextSSEWithUsage implements the final text sse with usage operation.
func finalTextSSEWithUsage(text string, inputTokens, outputTokens uint32) string {
	var buf strings.Builder
	msgID := uniqueMessageID()
	appendSSE(&buf, "message_start",
		fmt.Sprintf(`{"type":"message_start","message":{"id":"%s","type":"message","role":"assistant","content":[],"model":"%s","stop_reason":null,"stop_sequence":null,"usage":%s}}`,
			msgID, defaultModel, usageJSON(inputTokens, 0)))
	appendSSE(&buf, "content_block_start",
		`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	appendSSE(&buf, "content_block_delta",
		fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"%s"}}`,
			text))
	appendSSE(&buf, "content_block_stop",
		`{"type":"content_block_stop","index":0}`)
	appendSSE(&buf, "message_delta",
		fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":%s}`,
			usageJSON(inputTokens, outputTokens)))
	appendSSE(&buf, "message_stop",
		`{"type":"message_stop"}`)
	return buf.String()
}

// textMessageResponse implements the text message response operation.
func textMessageResponse(id, text string, inputTokens, outputTokens uint32) string {
	content := fmt.Sprintf(`[{"type":"text","text":"%s"}]`,
		strings.ReplaceAll(text, `"`, `\"`))
	return fmt.Sprintf(
		`{"id":"%s","type":"message","role":"assistant","content":%s,"model":"%s","stop_reason":"end_turn","stop_sequence":null,"usage":%s}`,
		id, content, defaultModel, usageJSON(inputTokens, outputTokens))
}

// buildStreamBody generates the SSE stream for a given scenario.
func buildStreamBody(scenario Scenario) string {
	switch scenario {
	case ScenarioStreamingText:
		return streamingTextSSE()

	case ScenarioReadFileRoundtrip:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			content := extractReadContent(toolOutput)
			return finalTextSSE(fmt.Sprintf("read_file roundtrip complete: %s", content))
		}
		return toolUseSSE("toolu_read_fixture", "read_file", `{"path":"fixture.txt"}`)

	case ScenarioGrepChunkAssembly:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			num := extractNumMatches(toolOutput)
			return finalTextSSE(fmt.Sprintf("grep_search matched %d occurrences", num))
		}
		// Chunked JSON for grep
		var buf strings.Builder
		msgID := "msg_grep_fixture"
		appendSSE(&buf, "message_start",
			fmt.Sprintf(`{"type":"message_start","message":{"id":"%s","type":"message","role":"assistant","content":[],"model":"%s","stop_reason":null,"stop_sequence":null,"usage":%s}}`,
				msgID, defaultModel, usageJSON(12, 0)))
		appendSSE(&buf, "content_block_start",
			`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"toolu_grep_fixture","name":"grep_search","input":{}}}`)
		appendSSE(&buf, "content_block_delta",
			`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"pattern\":\"par"}}`)
		appendSSE(&buf, "content_block_delta",
			`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"ity\",\"path\":\"fixture.txt\","}}`)
		appendSSE(&buf, "content_block_delta",
			`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"\"output_mode\":\"count\"}}"}`)
		appendSSE(&buf, "content_block_stop",
			`{"type":"content_block_stop","index":0}`)
		appendSSE(&buf, "message_delta",
			fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":%s}`,
				usageJSON(12, 4)))
		appendSSE(&buf, "message_stop",
			`{"type":"message_stop"}`)
		return buf.String()

	case ScenarioWriteFileAllowed:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			path := extractFilePath(toolOutput)
			return finalTextSSE(fmt.Sprintf("write_file succeeded: %s", path))
		}
		return toolUseSSE("toolu_write_allowed", "write_file",
			`{"path":"generated/output.txt","content":"created by mock service
"}`)

	case ScenarioWriteFileDenied:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			return finalTextSSE(fmt.Sprintf("write_file denied as expected: %s", toolOutput))
		}
		return toolUseSSE("toolu_write_denied", "write_file",
			`{"path":"generated/denied.txt","content":"should not exist
"}`)

	case ScenarioMultiToolTurnRoundtrip:
		// For now, just return the multi-tool use (two tool uses in one turn)
		// The second turn will return the final text with results
		return toolUsesSSE([]struct{ id, name, chunks string }{
			{id: "toolu_multi_read", name: "read_file", chunks: `{"path":"fixture.txt"}`},
			{id: "toolu_multi_grep", name: "grep_search", chunks: `{"pattern":"par` + `ity","path":"fixture.txt","output_mode":"count"}`},
		})

	case ScenarioBashStdoutRoundtrip:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			stdout := extractBashStdout(toolOutput)
			return finalTextSSE(fmt.Sprintf("bash completed: %s", stdout))
		}
		return toolUseSSE("toolu_bash_stdout", "bash",
			`{"command":"printf 'alpha from bash'","timeout":1000}`)

	case ScenarioBashPermissionPromptApproved:
		if toolOutput, isError := latestToolResult(""); toolOutput != "" {
			if isError {
				return finalTextSSE(fmt.Sprintf("bash approval unexpectedly failed: %s", toolOutput))
			}
			stdout := extractBashStdout(toolOutput)
			return finalTextSSE(fmt.Sprintf("bash approved and executed: %s", stdout))
		}
		return toolUseSSE("toolu_bash_prompt_allow", "bash",
			`{"command":"printf 'approved via prompt'","timeout":1000}`)

	case ScenarioBashPermissionPromptDenied:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			return finalTextSSE(fmt.Sprintf("bash denied as expected: %s", toolOutput))
		}
		return toolUseSSE("toolu_bash_prompt_deny", "bash",
			`{"command":"printf 'should not run'","timeout":1000}`)

	case ScenarioPluginToolRoundtrip:
		if toolOutput, _ := latestToolResult(""); toolOutput != "" {
			msg := extractPluginMessage(toolOutput)
			return finalTextSSE(fmt.Sprintf("plugin tool completed: %s", msg))
		}
		return toolUseSSE("toolu_plugin_echo", "plugin_echo",
			`{"message":"hello from plugin parity"}`)

	case ScenarioAutoCompactTriggered:
		return finalTextSSEWithUsage("auto compact parity complete.", 50_000, 200)

	case ScenarioTokenCostReporting:
		return finalTextSSEWithUsage("token cost reporting parity complete.", 1_000, 500)

	default:
		return finalTextSSE("unknown scenario")
	}
}

// buildMessageResponse generates a non-streaming JSON response for a scenario.
func buildMessageResponse(scenario Scenario, rawBody string) string {
	switch scenario {
	case ScenarioStreamingText:
		return textMessageResponse("msg_streaming_text",
			"Mock streaming says hello from the parity harness.", 10, 6)

	case ScenarioReadFileRoundtrip:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			content := extractReadContent(toolOutput)
			return textMessageResponse("msg_read_file_final",
				fmt.Sprintf("read_file roundtrip complete: %s", content), 10, 6)
		}
		return toolMessageResponse("msg_read_file_tool",
			"toolu_read_fixture", "read_file", `{"path":"fixture.txt"}`)

	case ScenarioGrepChunkAssembly:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			num := extractNumMatches(toolOutput)
			return textMessageResponse("msg_grep_final",
				fmt.Sprintf("grep_search matched %d occurrences", num), 10, 6)
		}
		return toolMessageResponse("msg_grep_tool",
			"toolu_grep_fixture", "grep_search",
			`{"pattern":"parity","path":"fixture.txt","output_mode":"count"}`)

	case ScenarioWriteFileAllowed:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			path := extractFilePath(toolOutput)
			return textMessageResponse("msg_write_allowed_final",
				fmt.Sprintf("write_file succeeded: %s", path), 10, 6)
		}
		return toolMessageResponse("msg_write_allowed_tool",
			"toolu_write_allowed", "write_file",
			`{"path":"generated/output.txt","content":"created by mock service
"}`)

	case ScenarioWriteFileDenied:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			return textMessageResponse("msg_write_denied_final",
				fmt.Sprintf("write_file denied as expected: %s", toolOutput), 10, 6)
		}
		return toolMessageResponse("msg_write_denied_tool",
			"toolu_write_denied", "write_file",
			`{"path":"generated/denied.txt","content":"should not exist
"}`)

	case ScenarioMultiToolTurnRoundtrip:
		results := toolResultsByNamed(rawBody)
		readOutput, hasRead := results["read_file"]
		grepOutput, hasGrep := results["grep_search"]
		if hasRead && hasGrep {
			content := extractReadContent(readOutput)
			num := extractNumMatches(grepOutput)
			return textMessageResponse("msg_multi_tool_final",
				fmt.Sprintf("multi-tool roundtrip complete: %s / %d occurrences", content, num), 10, 6)
		}
		// Return multi-tool use
		return multiToolMessageResponse("msg_multi_tool_start", rawBody)

	case ScenarioBashStdoutRoundtrip:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			stdout := extractBashStdout(toolOutput)
			return textMessageResponse("msg_bash_stdout_final",
				fmt.Sprintf("bash completed: %s", stdout), 10, 6)
		}
		return toolMessageResponse("msg_bash_stdout_tool",
			"toolu_bash_stdout", "bash",
			`{"command":"printf 'alpha from bash'","timeout":1000}`)

	case ScenarioBashPermissionPromptApproved:
		toolOutput, isError := latestToolResult(rawBody)
		if toolOutput != "" {
			if isError {
				return textMessageResponse("msg_bash_prompt_allow_error",
					fmt.Sprintf("bash approval unexpectedly failed: %s", toolOutput), 10, 6)
			}
			stdout := extractBashStdout(toolOutput)
			return textMessageResponse("msg_bash_prompt_allow_final",
				fmt.Sprintf("bash approved and executed: %s", stdout), 10, 6)
		}
		return toolMessageResponse("msg_bash_prompt_allow_tool",
			"toolu_bash_prompt_allow", "bash",
			`{"command":"printf 'approved via prompt'","timeout":1000}`)

	case ScenarioBashPermissionPromptDenied:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			return textMessageResponse("msg_bash_prompt_deny_final",
				fmt.Sprintf("bash denied as expected: %s", toolOutput), 10, 6)
		}
		return toolMessageResponse("msg_bash_prompt_deny_tool",
			"toolu_bash_prompt_deny", "bash",
			`{"command":"printf 'should not run'","timeout":1000}`)

	case ScenarioPluginToolRoundtrip:
		toolOutput, _ := latestToolResult(rawBody)
		if toolOutput != "" {
			msg := extractPluginMessage(toolOutput)
			return textMessageResponse("msg_plugin_tool_final",
				fmt.Sprintf("plugin tool completed: %s", msg), 10, 6)
		}
		return toolMessageResponse("msg_plugin_tool_start",
			"toolu_plugin_echo", "plugin_echo",
			`{"message":"hello from plugin parity"}`)

	case ScenarioAutoCompactTriggered:
		return textMessageResponse("msg_auto_compact_triggered",
			"auto compact parity complete.", 50_000, 200)

	case ScenarioTokenCostReporting:
		return textMessageResponse("msg_token_cost_reporting",
			"token cost reporting parity complete.", 1_000, 500)

	default:
		return textMessageResponse("msg_unknown", "unknown scenario", 10, 6)
	}
}

// toolMessageResponse implements the tool message response operation.
func toolMessageResponse(id, toolID, toolName, inputJSON string) string {
	content := fmt.Sprintf(
		`[{"type":"tool_use","id":"%s","name":"%s","input":%s}]`,
		toolID, toolName, inputJSON)
	return fmt.Sprintf(
		`{"id":"%s","type":"message","role":"assistant","content":%s,"model":"%s","stop_reason":"tool_use","stop_sequence":null,"usage":%s}`,
		id, content, defaultModel, usageJSON(10, 3))
}

// multiToolMessageResponse implements the multi tool message response operation.
func multiToolMessageResponse(id, rawBody string) string {
	results := toolResultsByNamed(rawBody)
	readOutput, hasRead := results["read_file"]
	grepOutput, hasGrep := results["grep_search"]
	if hasRead && hasGrep {
		content := extractReadContent(readOutput)
		num := extractNumMatches(grepOutput)
		return textMessageResponse(id,
			fmt.Sprintf("multi-tool roundtrip complete: %s / %d occurrences", content, num), 10, 6)
	}
	// Return both tool uses
	content := fmt.Sprintf(
		`[{"type":"tool_use","id":"toolu_multi_read","name":"read_file","input":{"path":"fixture.txt"}},` +
			`{"type":"tool_use","id":"toolu_multi_grep","name":"grep_search","input":{"pattern":"parity","path":"fixture.txt","output_mode":"count"}}]`)
	return fmt.Sprintf(
		`{"id":"%s","type":"message","role":"assistant","content":%s,"model":"%s","stop_reason":"tool_use","stop_sequence":null,"usage":%s}`,
		id, content, defaultModel, usageJSON(10, 3))
}

// --- Extraction helpers ---

func extractReadContent(toolOutput string) string {
	// Try to parse as JSON and extract file.content
	// Format: {"filePath":"...","content":"..."} or similar
	start := strings.Index(toolOutput, `"content"`)
	if start < 0 {
		return toolOutput
	}
	rest := toolOutput[start+9:] // skip "content"
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return toolOutput
	}
	rest = rest[colon+1:]
	quote := strings.Index(rest, `"`)
	if quote < 0 {
		return toolOutput
	}
	rest = rest[quote+1:]
	endQuote := strings.Index(rest, `"`)
	if endQuote < 0 {
		return toolOutput
	}
	return rest[:endQuote]
}

// extractNumMatches implements the extract num matches operation.
func extractNumMatches(toolOutput string) int {
	// Look for numMatches field
	start := strings.Index(toolOutput, `"numMatches"`)
	if start < 0 {
		start = strings.Index(toolOutput, `"num_matches"`)
	}
	if start < 0 {
		start = strings.Index(toolOutput, `"count"`)
	}
	if start < 0 {
		return 0
	}
	rest := toolOutput[start:]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return 0
	}
	rest = rest[colon+1:]
	// Skip whitespace
	for len(rest) > 0 && (rest[0] == ' ' || rest[0] == '\t') {
		rest = rest[1:]
	}
	// Parse number
	numStr := ""
	for len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
		numStr += string(rest[0])
		rest = rest[1:]
	}
	if numStr == "" {
		return 0
	}
	var n int
	for _, c := range numStr {
		n = n*10 + int(c-'0')
	}
	return n
}

// extractFilePath implements the extract file path operation.
func extractFilePath(toolOutput string) string {
	start := strings.Index(toolOutput, `"filePath"`)
	if start < 0 {
		start = strings.Index(toolOutput, `"path"`)
	}
	if start < 0 {
		return toolOutput
	}
	rest := toolOutput[start+8:]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return toolOutput
	}
	rest = rest[colon+1:]
	quote := strings.Index(rest, `"`)
	if quote < 0 {
		return toolOutput
	}
	rest = rest[quote+1:]
	endQuote := strings.Index(rest, `"`)
	if endQuote < 0 {
		return toolOutput
	}
	return rest[:endQuote]
}

// extractBashStdout implements the extract bash stdout operation.
func extractBashStdout(toolOutput string) string {
	start := strings.Index(toolOutput, `"stdout"`)
	if start < 0 {
		return toolOutput
	}
	rest := toolOutput[start+7:]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return toolOutput
	}
	rest = rest[colon+1:]
	quote := strings.Index(rest, `"`)
	if quote < 0 {
		return toolOutput
	}
	rest = rest[quote+1:]
	endQuote := strings.Index(rest, `"`)
	if endQuote < 0 {
		return toolOutput
	}
	return rest[:endQuote]
}

// extractPluginMessage implements the extract plugin message operation.
func extractPluginMessage(toolOutput string) string {
	// Look for "input":{"message":"..."}
	start := strings.Index(toolOutput, `"message"`)
	if start < 0 {
		return toolOutput
	}
	rest := toolOutput[start+8:]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return toolOutput
	}
	rest = rest[colon+1:]
	quote := strings.Index(rest, `"`)
	if quote < 0 {
		return toolOutput
	}
	rest = rest[quote+1:]
	endQuote := strings.Index(rest, `"`)
	if endQuote < 0 {
		return toolOutput
	}
	return rest[:endQuote]
}

// BuildConversationMessage converts a raw request body into a types.ConversationMessage
// for testing purposes.
func BuildConversationMessage(rawBody string) (types.ConversationMessage, error) {
	// This is a simplified parser for parity test scenarios.
	// It extracts the last user message from the request body.
	var msg types.ConversationMessage

	// Find the last user message's text content
	lastText := ""
	inUserBlock := false

	for i := 0; i < len(rawBody); i++ {
		if i+7 <= len(rawBody) && rawBody[i:i+7] == `"user"` {
			// Check if this is a role field
			before := ""
			if i >= 8 {
				before = rawBody[i-8 : i]
			}
			if strings.Contains(before, `"role"`) || i == 0 {
				inUserBlock = true
			}
		}
		if inUserBlock && i+6 <= len(rawBody) && rawBody[i:i+6] == `"text"` {
			rest := rawBody[i+6:]
			colon := strings.Index(rest, ":")
			if colon >= 0 {
				rest = rest[colon+1:]
				quote := strings.Index(rest, `"`)
				if quote >= 0 {
					rest = rest[quote+1:]
					endQuote := strings.Index(rest, `"`)
					if endQuote > 0 {
						text := rest[:endQuote]
						if strings.HasPrefix(text, ScenarioPrefix) {
							text = text[len(ScenarioPrefix):]
							// Remove trailing scenario name
							spaceIdx := strings.IndexAny(text, " \t\n\r")
							if spaceIdx > 0 {
								text = text[:spaceIdx]
							}
						}
						lastText = text
					}
				}
			}
		}
	}

	msg.Role = types.MessageRoleUser
	msg.Blocks = []types.ContentBlock{{Type: "text", Text: lastText}}
	return msg, nil
}
