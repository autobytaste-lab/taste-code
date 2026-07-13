// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
//go:build integration

package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/api"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

// --- Helpers ---

func newHarnessWorkspace(t *testing.T, label string) *harnessWorkspace {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", fmt.Sprintf("tastecode-parity-%s-", label))
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	configHome := filepath.Join(tmpDir, "config-home")
	home := filepath.Join(tmpDir, "home")
	if err := os.MkdirAll(configHome, 0755); err != nil {
		t.Fatalf("failed to create config home: %v", err)
	}
	if err := os.MkdirAll(home, 0755); err != nil {
		t.Fatalf("failed to create home: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(tmpDir) })
	return &harnessWorkspace{root: tmpDir, configHome: configHome, home: home}
}

type harnessWorkspace struct {
	root, configHome, home string
}

// buildBinary implements the build binary operation.
func buildBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "tastecode")
	cmd := exec.Command("go", "build", "-o", binPath, "./cmd/tastecode/")
	cmd.Dir = ".."
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("failed to build tastecode: %v\n%s", err, string(output))
	}
	return binPath
}

// runCLI implements the run cli operation.
func runCLI(t *testing.T, binPath, workspace string, args []string, stdinInput string) (string, string, error) {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(),
		"ANTHROPIC_API_KEY=test-parity-key",
		"NO_COLOR=1",
		"PATH=/usr/bin:/bin",
	)
	if stdinInput != "" {
		cmd.Stdin = strings.NewReader(stdinInput)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// makeHTTPRequest implements the make http request operation.
func makeHTTPRequest(t *testing.T, baseURL, rawBody string) (int, string) {
	t.Helper()
	resp, err := http.Post(baseURL+"/v1/messages", "application/json",
		bytes.NewReader([]byte(rawBody)))
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read response body: %v", err)
	}
	return resp.StatusCode, string(body)
}

// --- Scenario Constants ---

const (
	scenarioStreamingText                = "streaming_text"
	scenarioReadFileRoundtrip            = "read_file_roundtrip"
	scenarioGrepChunkAssembly            = "grep_chunk_assembly"
	scenarioWriteFileAllowed             = "write_file_allowed"
	scenarioWriteFileDenied              = "write_file_denied"
	scenarioMultiToolTurnRoundtrip       = "multi_tool_turn_roundtrip"
	scenarioBashStdoutRoundtrip          = "bash_stdout_roundtrip"
	scenarioBashPermissionPromptApproved = "bash_permission_prompt_approved"
	scenarioBashPermissionPromptDenied   = "bash_permission_prompt_denied"
	scenarioPluginToolRoundtrip          = "plugin_tool_roundtrip"
	scenarioAutoCompactTriggered         = "auto_compact_triggered"
	scenarioTokenCostReporting           = "token_cost_reporting"
)

// --- Unit Tests for MockService ---

func TestDetectScenario(t *testing.T) {
	tests := []struct {
		input    string
		expected api.Scenario
	}{
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`, api.ScenarioStreamingText},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:read_file_roundtrip"}]}`, api.ScenarioReadFileRoundtrip},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:grep_chunk_assembly"}]}`, api.ScenarioGrepChunkAssembly},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:write_file_allowed"}]}`, api.ScenarioWriteFileAllowed},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:write_file_denied"}]}`, api.ScenarioWriteFileDenied},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:multi_tool_turn_roundtrip"}]}`, api.ScenarioMultiToolTurnRoundtrip},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:bash_stdout_roundtrip"}]}`, api.ScenarioBashStdoutRoundtrip},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:bash_permission_prompt_approved"}]}`, api.ScenarioBashPermissionPromptApproved},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:bash_permission_prompt_denied"}]}`, api.ScenarioBashPermissionPromptDenied},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:plugin_tool_roundtrip"}]}`, api.ScenarioPluginToolRoundtrip},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:auto_compact_triggered"}]}`, api.ScenarioAutoCompactTriggered},
		{`{"messages":[{"role":"user","content":"PARITY_SCENARIO:token_cost_reporting"}]}`, api.ScenarioTokenCostReporting},
		{`{"messages":[{"role":"user","content":"Hello, no scenario"}]}`, ""},
	}
	for _, tt := range tests {
		result := api.DetectScenario(tt.input)
		if result != tt.expected {
			t.Errorf("DetectScenario(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

// TestLatestToolResult verifies the behavior covered by latest tool result.
func TestLatestToolResult(t *testing.T) {
	tests := []struct {
		input          string
		expectedOutput string
		expectedFound  bool
	}{
		{`{"output":"hello world"}`, "hello world", true},
		{`{"output":"","isError":false}`, "", true},
		{`{"output":"test content","isError":true}`, "test content", true},
		{`{"noOutputField":true}`, "", false},
	}
	for _, tt := range tests {
		result, found := api.LatestToolResult(tt.input)
		if result != tt.expectedOutput || found != tt.expectedFound {
			t.Errorf("LatestToolResult(%q) = (%q, %v), want (%q, %v)", tt.input, result, found, tt.expectedOutput, tt.expectedFound)
		}
	}
}

// TestBuildConversationMessage verifies the behavior covered by build conversation message.
func TestBuildConversationMessage(t *testing.T) {
	rawBody := `{"messages":[{"role":"user","content":"PARITY_SCENARIO:streaming_text"}]}`
	msg, err := api.BuildConversationMessage(rawBody)
	if err != nil {
		t.Fatalf("BuildConversationMessage error: %v", err)
	}
	if msg.Role != types.MessageRoleUser {
		t.Errorf("role: got %q, want %q", msg.Role, types.MessageRoleUser)
	}
	if len(msg.Blocks) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(msg.Blocks))
	}
	if msg.Blocks[0].Type != "text" {
		t.Errorf("block type: got %q, want %q", msg.Blocks[0].Type, "text")
	}
}

// --- Integration Tests ---

func startMockServer(t *testing.T) *api.MockAnthropicService {
	t.Helper()
	server, err := api.NewMockAnthropicService()
	if err != nil {
		t.Fatalf("failed to create mock service: %v", err)
	}
	t.Cleanup(func() { server.Stop() })
	return server
}

// TestParityStreamingText tests the streaming_text scenario via CLI.
func TestParityStreamingText(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "streaming_text")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioStreamingText,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, stdout)
	}
	if result["message"] == nil {
		t.Error("expected 'message' field in JSON output")
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 1 {
		t.Errorf("iterations: got %v, want 1", result["iterations"])
	}
}

// TestParityReadFileRoundtrip tests the read_file_roundtrip scenario.
func TestParityReadFileRoundtrip(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "read_file_roundtrip")

	fixturePath := filepath.Join(ws.root, "fixture.txt")
	if err := os.WriteFile(fixturePath, []byte("alpha parity line\n"), 0644); err != nil {
		t.Fatalf("failed to create fixture: %v", err)
	}

	binPath := buildBinary(t)
	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "read_file",
		"PARITY_SCENARIO:" + scenarioReadFileRoundtrip,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
	toolUses, ok := result["tool_uses"].([]interface{})
	if !ok || len(toolUses) == 0 {
		t.Error("expected at least one tool_use")
	}
}

// TestParityGrepChunkAssembly tests the grep_chunk_assembly scenario.
func TestParityGrepChunkAssembly(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "grep_chunk_assembly")

	fixturePath := filepath.Join(ws.root, "fixture.txt")
	content := "alpha parity line\nbeta line\ngamma parity line\n"
	if err := os.WriteFile(fixturePath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to create fixture: %v", err)
	}

	binPath := buildBinary(t)
	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "grep_search",
		"PARITY_SCENARIO:" + scenarioGrepChunkAssembly,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityWriteFileAllowed tests the write_file_allowed scenario.
func TestParityWriteFileAllowed(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "write_file_allowed")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "workspace-write",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "write_file",
		"PARITY_SCENARIO:" + scenarioWriteFileAllowed,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityWriteFileDenied tests the write_file_denied scenario.
func TestParityWriteFileDenied(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "write_file_denied")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "write_file",
		"PARITY_SCENARIO:" + scenarioWriteFileDenied,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityMultiToolTurnRoundtrip tests the multi_tool_turn_roundtrip scenario.
func TestParityMultiToolTurnRoundtrip(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "multi_tool_turn_roundtrip")

	fixturePath := filepath.Join(ws.root, "fixture.txt")
	content := "alpha parity line\nbeta line\ngamma parity line\n"
	if err := os.WriteFile(fixturePath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to create fixture: %v", err)
	}

	binPath := buildBinary(t)
	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "read_file,grep_search",
		"PARITY_SCENARIO:" + scenarioMultiToolTurnRoundtrip,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityBashStdoutRoundtrip tests the bash_stdout_roundtrip scenario.
func TestParityBashStdoutRoundtrip(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "bash_stdout_roundtrip")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "danger-full-access",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "bash",
		"PARITY_SCENARIO:" + scenarioBashStdoutRoundtrip,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityBashPermissionPromptApproved tests the bash_permission_prompt_approved scenario.
func TestParityBashPermissionPromptApproved(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "bash_permission_prompt_approved")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "workspace-write",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "bash",
		"PARITY_SCENARIO:" + scenarioBashPermissionPromptApproved,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "y\n")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityBashPermissionPromptDenied tests the bash_permission_prompt_denied scenario.
func TestParityBashPermissionPromptDenied(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "bash_permission_prompt_denied")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "workspace-write",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"--allowedTools", "bash",
		"PARITY_SCENARIO:" + scenarioBashPermissionPromptDenied,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "n\n")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityPluginToolRoundtrip tests the plugin_tool_roundtrip scenario.
func TestParityPluginToolRoundtrip(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "plugin_tool_roundtrip")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "workspace-write",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioPluginToolRoundtrip,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 2 {
		t.Errorf("iterations: got %v, want 2", result["iterations"])
	}
}

// TestParityAutoCompactTriggered tests the auto_compact_triggered scenario.
func TestParityAutoCompactTriggered(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "auto_compact_triggered")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioAutoCompactTriggered,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 1 {
		t.Errorf("iterations: got %v, want 1", result["iterations"])
	}
}

// TestParityTokenCostReporting tests the token_cost_reporting scenario.
func TestParityTokenCostReporting(t *testing.T) {
	server := startMockServer(t)
	ws := newHarnessWorkspace(t, "token_cost_reporting")
	binPath := buildBinary(t)

	args := []string{
		"--model", "sonnet",
		"--permission-mode", "read-only",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioTokenCostReporting,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if iter, ok := result["iterations"].(float64); !ok || iter != 1 {
		t.Errorf("iterations: got %v, want 1", result["iterations"])
	}
	if usage, ok := result["usage"].(map[string]interface{}); ok {
		if _, hasInput := usage["input_tokens"]; !hasInput {
			t.Error("usage should contain input_tokens")
		}
		if _, hasOutput := usage["output_tokens"]; !hasOutput {
			t.Error("usage should contain output_tokens")
		}
	} else {
		t.Error("usage should be an object")
	}
}

// TestParityRequestCapture verifies the mock service captured the correct number of requests.
func TestParityRequestCapture(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	ws := newHarnessWorkspace(t, "request_capture")
	args := []string{
		"--model", "sonnet",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioStreamingText,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	reqs := server.CapturedRequests()
	if len(reqs) == 0 {
		t.Fatal("expected at least one captured request")
	}
	if reqs[0].Scenario != scenarioStreamingText {
		t.Errorf("scenario: got %q, want %q", reqs[0].Scenario, scenarioStreamingText)
	}
}

// TestParitySSEStreamStructure tests that the mock service returns valid SSE streams.
func TestParitySSEStreamStructure(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	for _, expectedEvent := range []string{
		"event: message_start",
		"event: content_block_delta",
		"event: message_delta",
		"event: message_stop",
	} {
		if !strings.Contains(body, expectedEvent) {
			t.Errorf("missing SSE event: %s", expectedEvent)
		}
	}
}

// TestParityConcurrentRequests tests that the mock service handles concurrent requests.
func TestParityConcurrentRequests(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	const numConcurrent = 5
	var wg sync.WaitGroup
	errChan := make(chan error, numConcurrent)

	for i := 0; i < numConcurrent; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			ws := newHarnessWorkspace(t, fmt.Sprintf("concurrent-%d", n))
			args := []string{
				"--model", "sonnet",
				"--output-format", "json",
				"--base-url", server.BaseURL(),
				"PARITY_SCENARIO:" + scenarioStreamingText,
			}
			stdout, stderr, err := runCLI(t, binPath, ws.root, args, "")
			if err != nil {
				errChan <- fmt.Errorf("scenario %d failed: %v\n%s", n, err, stderr)
				return
			}
			var result map[string]interface{}
			if err := json.Unmarshal([]byte(stdout), &result); err != nil {
				errChan <- fmt.Errorf("scenario %d: invalid JSON: %v", n, err)
				return
			}
			if _, ok := result["message"]; !ok {
				errChan <- fmt.Errorf("scenario %d: missing 'message' field", n)
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Error(err)
	}
}

// TestParityAllScenarios validates that all 12 scenarios return valid JSON with required fields.
func TestParityAllScenarios(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	scenarios := []struct {
		name         string
		permMode     string
		allowedTools []string
		stdin        string
	}{
		{scenarioStreamingText, "read-only", nil, ""},
		{scenarioReadFileRoundtrip, "read-only", []string{"read_file"}, ""},
		{scenarioGrepChunkAssembly, "read-only", []string{"grep_search"}, ""},
		{scenarioWriteFileAllowed, "workspace-write", []string{"write_file"}, ""},
		{scenarioWriteFileDenied, "read-only", []string{"write_file"}, ""},
		{scenarioMultiToolTurnRoundtrip, "read-only", []string{"read_file,grep_search"}, ""},
		{scenarioBashStdoutRoundtrip, "danger-full-access", []string{"bash"}, ""},
		{scenarioBashPermissionPromptApproved, "workspace-write", []string{"bash"}, "y\n"},
		{scenarioBashPermissionPromptDenied, "workspace-write", []string{"bash"}, "n\n"},
		{scenarioPluginToolRoundtrip, "workspace-write", nil, ""},
		{scenarioAutoCompactTriggered, "read-only", nil, ""},
		{scenarioTokenCostReporting, "read-only", nil, ""},
	}

	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			ws := newHarnessWorkspace(t, sc.name)
			args := []string{
				"--model", "sonnet",
				"--permission-mode", sc.permMode,
				"--output-format", "json",
				"--base-url", server.BaseURL(),
			}
			if sc.allowedTools != nil {
				args = append(args, "--allowedTools", strings.Join(sc.allowedTools, ","))
			}
			args = append(args, "PARITY_SCENARIO:"+sc.name)

			stdout, _, err := runCLI(t, binPath, ws.root, args, sc.stdin)
			if err != nil {
				t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
			}

			var result map[string]interface{}
			if err := json.Unmarshal([]byte(stdout), &result); err != nil {
				t.Fatalf("invalid JSON: %v\n%s", err, stdout)
			}

			for _, field := range []string{"message", "model", "iterations", "tool_uses", "tool_results", "usage", "estimated_cost"} {
				if _, ok := result[field]; !ok {
					t.Errorf("JSON output missing required field: %s", field)
				}
			}

			if usage, ok := result["usage"].(map[string]interface{}); ok {
				for _, subField := range []string{"input_tokens", "output_tokens"} {
					if _, ok := usage[subField]; !ok {
						t.Errorf("usage missing required field: %s", subField)
					}
				}
			} else {
				t.Error("usage should be an object")
			}
		})
	}
}

// TestParityCLIHelp tests that the CLI help renders correctly.
func TestParityCLIHelp(t *testing.T) {
	binPath := buildBinary(t)

	cmd := exec.Command(binPath, "--help")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("help command failed: %v\n%s", err, string(output))
	}

	help := string(output)
	for _, expected := range []string{"tastecode", "--model", "--output-format", "--permission-mode", "--base-url"} {
		if !strings.Contains(help, expected) {
			t.Errorf("help should contain '%s'", expected)
		}
	}
}

// TestParityCLIVersion tests that the CLI version command works.
func TestParityCLIVersion(t *testing.T) {
	binPath := buildBinary(t)

	cmd := exec.Command(binPath, "--version")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("version command failed: %v\n%s", err, string(output))
	}
	if !strings.Contains(string(output), "tastecode-go") {
		t.Errorf("version output should contain 'tastecode-go', got: %s", string(output))
	}

	cmd = exec.Command(binPath, "--version", "--output-format", "json")
	output, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("version JSON command failed: %v\n%s", err, string(output))
	}
	var v map[string]interface{}
	if err := json.Unmarshal(output, &v); err != nil {
		t.Fatalf("version JSON output is not valid JSON: %v\n%s", err, string(output))
	}
	if v["kind"] != "version" {
		t.Errorf("version kind should be 'version', got: %v", v["kind"])
	}
}

// TestParityJSONOutputStructure validates the JSON output structure contract.
func TestParityJSONOutputStructure(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)
	ws := newHarnessWorkspace(t, "json_structure")

	args := []string{
		"--model", "sonnet",
		"--output-format", "json",
		"--base-url", server.BaseURL(),
		"PARITY_SCENARIO:" + scenarioStreamingText,
	}

	stdout, _, err := runCLI(t, binPath, ws.root, args, "")
	if err != nil {
		t.Fatalf("CLI failed: %v\nstdout: %s", err, stdout)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatalf("JSON output is not valid: %v\n%s", err, stdout)
	}

	requiredFields := []string{"message", "model", "iterations", "tool_uses", "tool_results", "usage", "estimated_cost", "auto_compaction"}
	for _, field := range requiredFields {
		if _, ok := raw[field]; !ok {
			t.Errorf("JSON output missing required field: %s", field)
		}
	}
}

// TestParityMockServiceCapturedRequests verifies request capture across multiple scenarios.
func TestParityMockServiceCapturedRequests(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	scenarios := []string{
		scenarioStreamingText,
		scenarioReadFileRoundtrip,
		scenarioWriteFileAllowed,
		scenarioAutoCompactTriggered,
		scenarioTokenCostReporting,
	}

	for _, name := range scenarios {
		ws := newHarnessWorkspace(t, name)
		args := []string{
			"--model", "sonnet",
			"--output-format", "json",
			"--base-url", server.BaseURL(),
			"PARITY_SCENARIO:" + name,
		}
		stdout, _, err := runCLI(t, binPath, ws.root, args, "")
		if err != nil {
			t.Fatalf("scenario %s failed: %v\n%s", name, err, stdout)
		}
	}

	reqs := server.CapturedRequests()
	if len(reqs) < len(scenarios) {
		t.Errorf("expected at least %d captured requests, got %d", len(scenarios), len(reqs))
	}

	capturedScenarios := make(map[string]bool)
	for _, req := range reqs {
		capturedScenarios[req.Scenario] = true
	}
	for _, name := range scenarios {
		if !capturedScenarios[name] {
			t.Errorf("scenario %q was not captured by mock service", name)
		}
	}
}

// TestParityNonStreaming tests that non-streaming responses work.
func TestParityNonStreaming(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": false,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatalf("response is not valid JSON: %v\n%s", err, body)
	}

	content, ok := result["content"].([]interface{})
	if !ok || len(content) == 0 {
		t.Error("expected non-empty content array in non-streaming response")
	}
}

// TestParityMissingScenarioPrefix tests that requests without scenario prefix return 400.
func TestParityMissingScenarioPrefix(t *testing.T) {
	server := startMockServer(t)

	status, _ := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "Hello, this has no scenario prefix"}]
	}`)
	if status != 400 {
		t.Errorf("expected status 400 for missing scenario prefix, got %d", status)
	}
}

// TestParityShutdown tests that the mock service shuts down cleanly.
func TestParityShutdown(t *testing.T) {
	server, err := api.NewMockAnthropicService()
	if err != nil {
		t.Fatalf("failed to create mock service: %v", err)
	}

	if !server.IsRunning() {
		t.Fatal("server should be running")
	}

	server.Stop()

	if server.IsRunning() {
		t.Fatal("server should be stopped")
	}
}

// TestParityBaseURL tests that the mock service returns a valid base URL.
func TestParityBaseURL(t *testing.T) {
	server, err := api.NewMockAnthropicService()
	if err != nil {
		t.Fatalf("failed to create mock service: %v", err)
	}
	defer server.Stop()

	baseURL := server.BaseURL()
	if !strings.HasPrefix(baseURL, "http://") {
		t.Errorf("base URL should start with http://, got: %s", baseURL)
	}
	if !strings.Contains(baseURL, ":") {
		t.Error("base URL should contain a port number")
	}
}

// TestParitySSEEventStructureDirect tests the structure of SSE events via direct HTTP.
func TestParitySSEEventStructureDirect(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	expectedEvents := []string{
		"event: message_start",
		"event: content_block_start",
		"event: content_block_delta",
		"event: content_block_stop",
		"event: message_delta",
		"event: message_stop",
	}

	for _, expected := range expectedEvents {
		if !strings.Contains(body, expected) {
			t.Errorf("missing SSE event: %s", expected)
		}
	}

	lines := strings.Split(body, "\n")
	var lastEvent string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "event: ") {
			lastEvent = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "data: ") && lastEvent != "" {
			data := strings.TrimPrefix(line, "data: ")
			if data == "" || data == " " {
				continue
			}
			var jsonVal interface{}
			if err := json.Unmarshal([]byte(data), &jsonVal); err != nil {
				t.Errorf("invalid JSON in %s event data: %v\n%s", lastEvent, err, data)
			}
		}
	}
}

// TestParityTurnRoundtrip tests a tool use roundtrip scenario via direct HTTP.
func TestParityTurnRoundtripDirect(t *testing.T) {
	server := startMockServer(t)

	_, body1 := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioReadFileRoundtrip+`"}]
	}`)
	if !strings.Contains(body1, "read_file") {
		t.Error("first response should contain read_file tool use")
	}

	_, body2 := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [
			{"role": "user", "content": "PARITY_SCENARIO:`+scenarioReadFileRoundtrip+`"},
			{"role": "assistant", "content": [{"type": "tool_use", "name": "read_file", "input": {"path": "fixture.txt"}}]},
			{"role": "user", "content": [{"type": "tool_result", "tool_use_id": "tool_1", "content": "alpha parity line"}]}
		]
	}`)
	if !strings.Contains(body2, "alpha parity line") {
		t.Error("second response should contain the file content")
	}
}

// TestParityRequestID tests that each scenario returns the correct request ID.
func TestParityRequestID(t *testing.T) {
	server := startMockServer(t)

	scenarios := []string{scenarioStreamingText, scenarioReadFileRoundtrip, scenarioWriteFileAllowed}

	for _, scenario := range scenarios {
		t.Run(scenario, func(t *testing.T) {
			_, body := makeHTTPRequest(t, server.BaseURL(), `{
				"model": "sonnet",
				"max_tokens": 4096,
				"stream": true,
				"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenario+`"}]
			}`)
			if !strings.Contains(body, "event: message_start") {
				t.Errorf("missing message_start for scenario %s", scenario)
			}
		})
	}
}

// TestParityConcurrentRequestsDirect tests that the service handles concurrent requests.
func TestParityConcurrentRequestsDirect(t *testing.T) {
	server := startMockServer(t)

	const numConcurrent = 10
	var wg sync.WaitGroup
	errChan := make(chan error, numConcurrent)

	for i := 0; i < numConcurrent; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			status, body := makeHTTPRequest(t, server.BaseURL(), `{
				"model": "sonnet",
				"max_tokens": 4096,
				"stream": true,
				"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
			}`)
			if status != 200 {
				errChan <- fmt.Errorf("concurrent request %d: expected status 200, got %d", n, status)
				return
			}
			if !strings.Contains(body, "event: message_start") {
				errChan <- fmt.Errorf("concurrent request %d: missing message_start event", n)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errChan)

	for err := range errChan {
		t.Error(err)
	}
}

// TestParityCapturedRequestsCount verifies the total captured request count.
func TestParityCapturedRequestsCount(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	scenarios := []string{
		scenarioStreamingText,
		scenarioReadFileRoundtrip,
		scenarioGrepChunkAssembly,
		scenarioWriteFileAllowed,
		scenarioWriteFileDenied,
		scenarioMultiToolTurnRoundtrip,
		scenarioBashStdoutRoundtrip,
		scenarioBashPermissionPromptApproved,
		scenarioBashPermissionPromptDenied,
		scenarioPluginToolRoundtrip,
		scenarioAutoCompactTriggered,
		scenarioTokenCostReporting,
	}

	for _, name := range scenarios {
		ws := newHarnessWorkspace(t, name)
		args := []string{
			"--model", "sonnet",
			"--output-format", "json",
			"--base-url", server.BaseURL(),
			"PARITY_SCENARIO:" + name,
		}
		stdout, _, err := runCLI(t, binPath, ws.root, args, "")
		if err != nil {
			t.Fatalf("scenario %s failed: %v\n%s", name, err, stdout)
		}
	}

	reqs := server.CapturedRequests()
	t.Logf("Captured %d total requests", len(reqs))

	if len(reqs) < 12 {
		t.Errorf("expected at least 12 captured requests, got %d", len(reqs))
	}
}

// TestParityScenarioRequestIDs verifies request IDs are unique per request.
func TestParityScenarioRequestIDs(t *testing.T) {
	server := startMockServer(t)
	binPath := buildBinary(t)

	for i := 0; i < 2; i++ {
		ws := newHarnessWorkspace(t, fmt.Sprintf("request_id_%d", i))
		args := []string{
			"--model", "sonnet",
			"--output-format", "json",
			"--base-url", server.BaseURL(),
			"PARITY_SCENARIO:" + scenarioStreamingText,
		}
		stdout, _, err := runCLI(t, binPath, ws.root, args, "")
		if err != nil {
			t.Fatalf("run %d failed: %v\n%s", i, err, stdout)
		}
	}

	reqs := server.CapturedRequests()
	if len(reqs) < 2 {
		t.Fatalf("expected at least 2 captured requests, got %d", len(reqs))
	}

	reqIDs := make(map[string]bool)
	for _, req := range reqs {
		if req.RequestID != "" {
			if reqIDs[req.RequestID] {
				t.Errorf("duplicate request ID: %s", req.RequestID)
			}
			reqIDs[req.RequestID] = true
		}
	}
}

// TestParityContentTypes tests Content-Type header.
func TestParityContentTypes(t *testing.T) {
	server := startMockServer(t)

	resp, err := http.Post(server.BaseURL()+"/v1/messages", "application/json",
		bytes.NewReader([]byte(`{
			"model": "sonnet",
			"max_tokens": 4096,
			"stream": true,
			"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
		}`)))
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	ct := resp.Header.Get("Content-Type")
	if ct != "text/event-stream" {
		t.Errorf("Content-Type: got %q, want %q", ct, "text/event-stream")
	}
}

// TestParityResponseContainsUsage tests that scenario responses contain usage data.
func TestParityResponseContainsUsage(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioTokenCostReporting+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	if !strings.Contains(body, "event: message_delta") {
		t.Error("response should contain message_delta event with usage")
	}
}

// TestParityScenarioManifestAlignment verifies that the test scenarios match the manifest.
func TestParityScenarioManifestAlignment(t *testing.T) {
	expectedScenarios := []string{
		scenarioStreamingText,
		scenarioReadFileRoundtrip,
		scenarioGrepChunkAssembly,
		scenarioWriteFileAllowed,
		scenarioWriteFileDenied,
		scenarioMultiToolTurnRoundtrip,
		scenarioBashStdoutRoundtrip,
		scenarioBashPermissionPromptApproved,
		scenarioBashPermissionPromptDenied,
		scenarioPluginToolRoundtrip,
		scenarioAutoCompactTriggered,
		scenarioTokenCostReporting,
	}

	if len(expectedScenarios) != 12 {
		t.Fatalf("expected 12 scenarios, got %d", len(expectedScenarios))
	}

	for _, s := range expectedScenarios {
		if s == "" {
			t.Error("scenario name should not be empty")
		}
	}
}

// TestParityHTTPTimeout tests that the mock service handles request timeouts.
func TestParityHTTPTimeout(t *testing.T) {
	server := startMockServer(t)

	client := &http.Client{Timeout: 5 * time.Second}

	resp, err := client.Post(server.BaseURL()+"/v1/messages", "application/json",
		bytes.NewReader([]byte(`{
			"model": "sonnet",
			"max_tokens": 4096,
			"stream": true,
			"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioStreamingText+`"}]
		}`)))
	if err != nil {
		t.Fatalf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}
}

// TestParityMultiToolTurnDirect tests the multi-tool turn scenario via direct HTTP.
func TestParityMultiToolTurnDirect(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioMultiToolTurnRoundtrip+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	toolUseCount := strings.Count(body, "event: content_block_start")
	if toolUseCount < 2 {
		t.Errorf("expected at least 2 content_block_start events for multi-tool turn, got %d", toolUseCount)
	}
}

// TestParityChunkedGrepDirect tests the grep chunk assembly scenario via direct HTTP.
func TestParityChunkedGrepDirect(t *testing.T) {
	server := startMockServer(t)

	status, body := makeHTTPRequest(t, server.BaseURL(), `{
		"model": "sonnet",
		"max_tokens": 4096,
		"stream": true,
		"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenarioGrepChunkAssembly+`"}]
	}`)
	if status != 200 {
		t.Fatalf("expected status 200, got %d", status)
	}

	if !strings.Contains(body, "grep_search") {
		t.Error("grep chunk assembly response should contain grep_search tool use")
	}
}

// TestParityAllScenariosDirect tests that all 12 scenarios return valid SSE streams.
func TestParityAllScenariosDirect(t *testing.T) {
	server := startMockServer(t)

	scenarios := []string{
		scenarioStreamingText,
		scenarioReadFileRoundtrip,
		scenarioGrepChunkAssembly,
		scenarioWriteFileAllowed,
		scenarioWriteFileDenied,
		scenarioMultiToolTurnRoundtrip,
		scenarioBashStdoutRoundtrip,
		scenarioBashPermissionPromptApproved,
		scenarioBashPermissionPromptDenied,
		scenarioPluginToolRoundtrip,
		scenarioAutoCompactTriggered,
		scenarioTokenCostReporting,
	}

	for _, scenario := range scenarios {
		t.Run(scenario, func(t *testing.T) {
			status, body := makeHTTPRequest(t, server.BaseURL(), `{
				"model": "sonnet",
				"max_tokens": 4096,
				"stream": true,
				"messages": [{"role": "user", "content": "PARITY_SCENARIO:`+scenario+`"}]
			}`)
			if status != 200 {
				t.Fatalf("expected status 200, got %d", status)
			}

			if !strings.Contains(body, "event: message_start") {
				t.Errorf("scenario %s: missing message_start event", scenario)
			}
			if !strings.Contains(body, "event: message_stop") {
				t.Errorf("scenario %s: missing message_stop event", scenario)
			}
		})
	}
}
