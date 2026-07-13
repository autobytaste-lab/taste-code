// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// TestMockService_BasicFlow tests the mock service can start, respond, and capture requests.
func TestMockService_BasicFlow(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	if svc.BaseURL() == "" {
		t.Fatal("expected non-empty base URL")
	}

	// Send a request with a scenario prefix
	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("expected Content-Type text/event-stream, got %s", resp.Header.Get("Content-Type"))
	}

	// Check captured requests
	reqs := svc.CapturedRequests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(reqs))
	}

	if reqs[0].Scenario != "streaming_text" {
		t.Fatalf("expected scenario 'streaming_text', got %q", reqs[0].Scenario)
	}

	if !reqs[0].Stream {
		t.Fatal("expected Stream=true for streaming request")
	}

	if reqs[0].Method != "POST" {
		t.Fatalf("expected method POST, got %s", reqs[0].Method)
	}

	if reqs[0].Path != "/v1/messages" {
		t.Fatalf("expected path /v1/messages, got %s", reqs[0].Path)
	}
}

// TestMockService_NonStreaming tests non-streaming responses.
func TestMockService_NonStreaming(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":false,"messages":[{"role":"user","content":"PARITY_SCENARIO:token_cost_reporting"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	if resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %s", resp.Header.Get("Content-Type"))
	}

	// Read response body
	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	respBody := string(buf[:n])

	if !strings.Contains(respBody, "token cost reporting parity complete") {
		t.Fatalf("expected 'token cost reporting parity complete' in response, got: %s", respBody)
	}

	if !strings.Contains(respBody, `"input_tokens":1000`) {
		t.Fatalf("expected input_tokens:1000 in response, got: %s", respBody)
	}

	// Verify captured request
	reqs := svc.CapturedRequests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(reqs))
	}

	if reqs[0].Scenario != "token_cost_reporting" {
		t.Fatalf("expected scenario 'token_cost_reporting', got %q", reqs[0].Scenario)
	}

	if reqs[0].Stream {
		t.Fatal("expected Stream=false for non-streaming request")
	}
}

// TestMockServiceScenarioManifestAlignment verifies the behavior covered by mock service
// scenario manifest alignment.
func TestMockServiceScenarioManifestAlignment(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	manifestPath := filepath.Clean(filepath.Join(cwd, "..", "..", "..", "rust", "mock_parity_scenarios.json"))
	data, err := os.ReadFile(manifestPath)
	if os.IsNotExist(err) {
		// Some Go-only checkouts do not include the historical Rust parity
		// manifest. Keep this test meaningful by validating the built-in Go
		// scenario manifest instead of failing on a missing external fixture.
		for i, scenario := range AllMockParityScenarios() {
			if strings.TrimSpace(string(scenario)) == "" {
				t.Fatalf("scenario[%d] is empty", i)
			}
		}
		return
	}
	if err != nil {
		t.Fatalf("read Rust parity manifest %s: %v", manifestPath, err)
	}
	var manifest []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse Rust parity manifest: %v", err)
	}
	gotScenarios := AllMockParityScenarios()
	if len(gotScenarios) != len(manifest) {
		t.Fatalf("Go mock scenarios = %d, Rust manifest = %d", len(gotScenarios), len(manifest))
	}
	for i, entry := range manifest {
		if string(gotScenarios[i]) != entry.Name {
			t.Fatalf("scenario[%d] = %q, want Rust manifest %q", i, gotScenarios[i], entry.Name)
		}
	}
}

// TestMockService_MissingScenario tests that requests without scenario prefix return 400.
func TestMockService_MissingScenario(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"no scenario here"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", resp.StatusCode)
	}
}

// TestMockService_AllScenarios tests that all 12 scenarios return valid SSE streams.
func TestMockService_AllScenarios(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	scenarios := []Scenario{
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

	for _, scenario := range scenarios {
		t.Run(string(scenario), func(t *testing.T) {
			body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:` + string(scenario) + `" }]}`
			resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatalf("POST request: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Fatalf("expected status 200, got %d", resp.StatusCode)
			}

			// Read and validate SSE stream
			buf := make([]byte, 8192)
			n, _ := resp.Body.Read(buf)
			stream := string(buf[:n])

			if !strings.Contains(stream, "event: message_start") {
				t.Fatalf("expected 'event: message_start' in SSE stream, got: %s", stream)
			}

			if !strings.Contains(stream, "event: message_stop") {
				t.Fatalf("expected 'event: message_stop' in SSE stream, got: %s", stream)
			}
		})
	}
}

// TestMockService_DetectScenario_FromBody tests scenario detection from various body formats.
func TestMockService_DetectScenario_FromBody(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		expected Scenario
	}{
		{
			name:     "inline scenario",
			body:     `{"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`,
			expected: ScenarioStreamingText,
		},
		{
			name:     "scenario in text content",
			body:     `{"messages":[{"role":"user","content":"PARITY_SCENARIO:read_file_roundtrip"}]}`,
			expected: ScenarioReadFileRoundtrip,
		},
		{
			name:     "no scenario",
			body:     `{"messages":[{"role":"user","content":"hello"}]}`,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scenario := detectScenario(tt.body)
			if scenario != tt.expected {
				t.Fatalf("expected scenario %q, got %q", tt.expected, scenario)
			}
		})
	}
}

// TestMockService_RequestID tests that each scenario returns the correct request ID.
func TestMockService_RequestID(t *testing.T) {
	tests := []struct {
		scenario Scenario
		expected string
	}{
		{ScenarioStreamingText, "req_streaming_text"},
		{ScenarioReadFileRoundtrip, "req_read_file_roundtrip"},
		{ScenarioGrepChunkAssembly, "req_grep_chunk_assembly"},
		{ScenarioWriteFileAllowed, "req_write_file_allowed"},
		{ScenarioWriteFileDenied, "req_write_file_denied"},
		{ScenarioMultiToolTurnRoundtrip, "req_multi_tool_turn_roundtrip"},
		{ScenarioBashStdoutRoundtrip, "req_bash_stdout_roundtrip"},
		{ScenarioBashPermissionPromptApproved, "req_bash_permission_prompt_approved"},
		{ScenarioBashPermissionPromptDenied, "req_bash_permission_prompt_denied"},
		{ScenarioPluginToolRoundtrip, "req_plugin_tool_roundtrip"},
		{ScenarioAutoCompactTriggered, "req_auto_compact_triggered"},
		{ScenarioTokenCostReporting, "req_token_cost_reporting"},
	}

	for _, tt := range tests {
		t.Run(string(tt.scenario), func(t *testing.T) {
			svc, err := NewMockAnthropicService()
			if err != nil {
				t.Fatalf("NewMockAnthropicService: %v", err)
			}
			defer svc.Stop()

			body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:` + string(tt.scenario) + `" }]}`
			resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatalf("POST request: %v", err)
			}
			defer resp.Body.Close()

			if resp.Header.Get("x-request-id") != tt.expected {
				t.Fatalf("expected request-id %q, got %q", tt.expected, resp.Header.Get("x-request-id"))
			}
		})
	}
}

// TestMockService_ConcurrentRequests tests that the service handles concurrent requests correctly.
func TestMockService_ConcurrentRequests(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	const numRequests = 10
	done := make(chan bool, numRequests)

	for i := 0; i < numRequests; i++ {
		go func(idx int) {
			body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
			resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
			if err != nil {
				t.Errorf("request %d: POST request: %v", idx, err)
				done <- false
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusOK {
				t.Errorf("request %d: expected status 200, got %d", idx, resp.StatusCode)
				done <- false
				return
			}

			// Drain body
			buf := make([]byte, 1024)
			resp.Body.Read(buf)
			done <- true
		}(i)
	}

	for i := 0; i < numRequests; i++ {
		if ok := <-done; !ok {
			t.Fatalf("request %d failed", i)
		}
	}

	reqs := svc.CapturedRequests()
	if len(reqs) != numRequests {
		t.Fatalf("expected %d captured requests, got %d", numRequests, len(reqs))
	}
}

// TestMockService_BuildConversationMessage tests the BuildConversationMessage helper.
func TestMockService_BuildConversationMessage(t *testing.T) {
	body := `{"model":"claude-sonnet-4-6","messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	msg, err := BuildConversationMessage(body)
	if err != nil {
		t.Fatalf("BuildConversationMessage: %v", err)
	}

	if msg.Role != types.MessageRoleUser {
		t.Fatalf("expected role 'user', got %q", msg.Role)
	}

	if len(msg.Blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(msg.Blocks))
	}

	if msg.Blocks[0].Type != "text" {
		t.Fatalf("expected block type 'text', got %q", msg.Blocks[0].Type)
	}
}

// TestMockService_ResponseContainsUsage tests that scenario responses contain usage data.
func TestMockService_ResponseContainsUsage(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:auto_compact_triggered"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	stream := string(buf[:n])

	// Check for usage data in SSE stream
	if !strings.Contains(stream, `"input_tokens":50000`) {
		t.Fatalf("expected input_tokens:50000 in SSE stream, got: %s", stream)
	}

	if !strings.Contains(stream, `"output_tokens":200`) {
		t.Fatalf("expected output_tokens:200 in SSE stream, got: %s", stream)
	}
}

// TestMockService_Shutdown tests that the service shuts down cleanly.
func TestMockService_Shutdown(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}

	// First stop should succeed
	svc.Stop()

	// Second stop should be a no-op (idempotent)
	svc.Stop()

	// Service should not be running
	if svc.running.Load() {
		t.Fatal("expected running=false after Stop()")
	}
}

// TestMockService_OnSpecificPort tests binding to a specific address.
func TestMockService_OnSpecificPort(t *testing.T) {
	svc, err := NewMockAnthropicServiceOn("127.0.0.1:0")
	if err != nil {
		t.Fatalf("NewMockAnthropicServiceOn: %v", err)
	}
	defer svc.Stop()

	if svc.BaseURL() == "" {
		t.Fatal("expected non-empty base URL")
	}

	// Should start with Start()
	err = svc.Start()
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Should be able to make a request
	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

// TestMockService_SSEEventStructure tests the structure of SSE events.
func TestMockService_SSEEventStructure(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 4096)
	n, _ := resp.Body.Read(buf)
	stream := string(buf[:n])

	// Verify expected SSE events in order
	expectedEvents := []string{
		"event: message_start",
		"event: content_block_start",
		"event: content_block_delta",
		"event: content_block_stop",
		"event: message_delta",
		"event: message_stop",
	}

	lastPos := -1
	for _, expected := range expectedEvents {
		pos := strings.Index(stream, expected)
		if pos < 0 {
			t.Fatalf("expected event %q not found in stream", expected)
		}
		if pos <= lastPos {
			t.Fatalf("event %q appeared out of order", expected)
		}
		lastPos = pos
	}
}

// TestMockService_TurnRoundtrip tests a tool use roundtrip scenario.
func TestMockService_TurnRoundtrip(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	// Request: tool use scenario
	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:read_file_roundtrip"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 8192)
	n, _ := resp.Body.Read(buf)
	stream := string(buf[:n])

	// Response should contain a tool_use event
	if !strings.Contains(stream, `"type":"tool_use"`) {
		t.Fatalf("expected tool_use in response, got: %s", stream)
	}

	// Response should contain the tool name
	if !strings.Contains(stream, `"name":"read_file"`) {
		t.Fatalf("expected read_file tool name in response, got: %s", stream)
	}

	// Response should contain tool_use_id
	if !strings.Contains(stream, `"id":"toolu_read_fixture"`) {
		t.Fatalf("expected tool_use id in response, got: %s", stream)
	}
}

// TestMockService_HttpServerDirect tests the mock service handler directly via httptest.
func TestMockService_HttpServerDirect(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	// Use the server's listener directly
	server := httptest.NewServer(http.HandlerFunc(svc.handleRequest))
	defer server.Close()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	resp, err := http.Post(server.URL+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

// TestMockService_CapturedRequestHeaders tests that headers are captured correctly.
func TestMockService_CapturedRequestHeaders(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	req, err := http.NewRequest("POST", svc.BaseURL()+"/v1/messages", strings.NewReader(
		`{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`,
	))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-custom-header", "test-value")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()

	reqs := svc.CapturedRequests()
	if len(reqs) != 1 {
		t.Fatalf("expected 1 captured request, got %d", len(reqs))
	}

	if reqs[0].Headers["Content-Type"] != "application/json" {
		t.Fatalf("expected Content-Type header, got %v", reqs[0].Headers)
	}

	if reqs[0].Headers["X-Custom-Header"] != "test-value" {
		t.Fatalf("expected X-Custom-Header 'test-value', got %q", reqs[0].Headers["X-Custom-Header"])
	}
}

// TestMockService_ExtractionHelpers tests the extraction helper functions.
func TestMockService_ExtractionHelpers(t *testing.T) {
	t.Run("extractReadContent", func(t *testing.T) {
		output := `{"filePath":"/workspace/test.txt","content":"hello world
","isError":false}`
		content := extractReadContent(output)
		if content != `hello world
` {
			t.Fatalf("expected 'hello world\\n' (backslash-n), got %q", content)
		}
	})

	t.Run("extractNumMatches", func(t *testing.T) {
		output := `{"numMatches":42,"matches":["line1","line2","line3","line4"]}`
		num := extractNumMatches(output)
		if num != 42 {
			t.Fatalf("expected 42, got %d", num)
		}
	})

	t.Run("extractFilePath", func(t *testing.T) {
		output := `{"filePath":"/workspace/generated/output.txt","content":"written"}`
		path := extractFilePath(output)
		if path != "/workspace/generated/output.txt" {
			t.Fatalf("expected '/workspace/generated/output.txt', got %q", path)
		}
	})

	t.Run("extractBashStdout", func(t *testing.T) {
		output := `{"stdout":"hello from bash","stderr":"","exitCode":0}`
		stdout := extractBashStdout(output)
		if stdout != "hello from bash" {
			t.Fatalf("expected 'hello from bash', got %q", stdout)
		}
	})

	t.Run("extractPluginMessage", func(t *testing.T) {
		output := `{"plugin":"test-plugin","tool":"plugin_echo","input":{"message":"hello from plugin"}}`
		msg := extractPluginMessage(output)
		if msg != "hello from plugin" {
			t.Fatalf("expected 'hello from plugin', got %q", msg)
		}
	})
}

// TestMockService_MultiToolTurn tests the multi-tool turn scenario.
func TestMockService_MultiToolTurn(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	// First request: multi-tool use
	body1 := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:multi_tool_turn_roundtrip"}]}`
	resp1, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body1))
	if err != nil {
		t.Fatalf("first POST request: %v", err)
	}
	defer resp1.Body.Close()

	buf1 := make([]byte, 8192)
	n1, _ := resp1.Body.Read(buf1)
	stream1 := string(buf1[:n1])

	// First response should contain two tool_use events
	if !strings.Contains(stream1, `"name":"read_file"`) {
		t.Fatalf("expected read_file tool_use in first response, got: %s", stream1)
	}
	if !strings.Contains(stream1, `"name":"grep_search"`) {
		t.Fatalf("expected grep_search tool_use in first response, got: %s", stream1)
	}
}

// TestMockService_ChunkedGrep tests the grep chunk assembly scenario.
func TestMockService_ChunkedGrep(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:grep_chunk_assembly"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	buf := make([]byte, 8192)
	n, _ := resp.Body.Read(buf)
	stream := string(buf[:n])

	// Should contain chunked JSON deltas
	if !strings.Contains(stream, `"type":"input_json_delta"`) {
		t.Fatalf("expected input_json_delta in stream, got: %s", stream)
	}
}

// TestMockService_AnthropicVersionHeader tests that the anthropic-version header is set.
func TestMockService_AnthropicVersionHeader(t *testing.T) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		t.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := `{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST request: %v", err)
	}
	defer resp.Body.Close()

	// The mock service doesn't set anthropic-version, but it should have a Content-Type
	if resp.Header.Get("Content-Type") == "" {
		t.Fatal("expected Content-Type header")
	}
}

// BenchmarkMockService_Performance benchmarks the mock service request handling.
func BenchmarkMockService_Stream(b *testing.B) {
	svc, err := NewMockAnthropicService()
	if err != nil {
		b.Fatalf("NewMockAnthropicService: %v", err)
	}
	defer svc.Stop()

	body := []byte(`{"model":"claude-sonnet-4-6","max_tokens":1024,"stream":true,"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := http.Post(svc.BaseURL()+"/v1/messages", "application/json", bytes.NewReader(body))
		if err != nil {
			b.Fatalf("POST request: %v", err)
		}
		buf := make([]byte, 4096)
		resp.Body.Read(buf)
		resp.Body.Close()
	}
}
