package commands

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	"github.com/autobytaste-lab/tastecode-go/internal/runtime"
	"github.com/autobytaste-lab/tastecode-go/internal/session"
	"github.com/autobytaste-lab/tastecode-go/internal/types"
)

func TestCommandRegistryStatusUsesActiveSession(t *testing.T) {
	sess := session.New()
	if err := sess.PushUserText("hello"); err != nil {
		t.Fatalf("push user text: %v", err)
	}
	reg := NewCommandRegistry(&CommandContext{
		PermissionMode: runtime.PermissionWorkspaceWrite,
		ModelName:      "test-model",
		ProviderName:   "openai",
		ActiveSession: func() *session.Session {
			return sess
		},
		SessionPath: func() string {
			return "/tmp/session.jsonl"
		},
	})

	out, err := reg.Execute("/status")
	if err != nil {
		t.Fatalf("execute status: %v", err)
	}
	for _, want := range []string{sess.SessionID, "Messages: 1", "Model: test-model", "Provider: openai", "Autosave: /tmp/session.jsonl"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q:\n%s", want, out)
		}
	}
}

func TestCommandRegistryClearRewindAndSaveActiveSession(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("one"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("two")}),
		types.NewUserText("three"),
	}
	saveCount := 0
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		SaveSession: func() error {
			saveCount++
			return sess.SaveToPath(path)
		},
	})

	out, err := reg.Execute("/rewind 2")
	if err != nil {
		t.Fatalf("execute rewind: %v", err)
	}
	if !strings.Contains(out, "removed 1 messages") {
		t.Fatalf("unexpected rewind output: %s", out)
	}
	if len(sess.Messages) != 2 {
		t.Fatalf("messages after rewind = %d, want 2", len(sess.Messages))
	}

	out, err = reg.Execute("/clear --confirm")
	if err != nil {
		t.Fatalf("execute clear: %v", err)
	}
	if !strings.Contains(out, "Session cleared") {
		t.Fatalf("unexpected clear output: %s", out)
	}
	if len(sess.Messages) != 0 {
		t.Fatalf("messages after clear = %d, want 0", len(sess.Messages))
	}
	if saveCount != 2 {
		t.Fatalf("save count = %d, want 2", saveCount)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session was not persisted: %v", err)
	}
}

func TestCommandRegistryExportActiveSession(t *testing.T) {
	tmp := t.TempDir()
	outPath := filepath.Join(tmp, "export.md")
	sess := session.New()
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello"),
		types.NewAssistant([]types.ContentBlock{types.NewToolUseBlock("call-1", "bash", `{"command":"pwd"}`)}),
		types.NewToolResult("call-1", "bash", "/tmp\n", false),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/export " + outPath)
	if err != nil {
		t.Fatalf("execute export: %v", err)
	}
	if !strings.Contains(out, "wrote markdown transcript") {
		t.Fatalf("unexpected export output: %s", out)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read export: %v", err)
	}
	for _, want := range []string{"# Conversation Export", "hello", "**Tool call** `bash`", "**Tool result** `bash`"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("export missing %q:\n%s", want, string(data))
		}
	}
}

func TestCommandRegistryMCPListUsesActiveManager(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-started-for-list",
	}}, 100, 100)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	out, err := reg.Execute("/mcp list")
	if err != nil {
		t.Fatalf("execute /mcp list: %v", err)
	}
	if !strings.Contains(out, "MCP servers:") || !strings.Contains(out, "github") {
		t.Fatalf("/mcp list should show configured servers:\n%s", out)
	}
	if strings.Contains(out, "requires runtime integration") {
		t.Fatalf("/mcp list should not return placeholder text:\n%s", out)
	}
}

func TestCommandRegistryMCPShowResolvesAliasAndSurfacesDegradedFailure(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "definitely-not-a-real-mcp-command",
	}}, 100, 100)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	out, err := reg.Execute("/mcp show git")
	if err != nil {
		t.Fatalf("execute /mcp show: %v", err)
	}
	for _, want := range []string{"MCP server: github", "Alias: git -> github", "Status: degraded", "Failure:", "initialize"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/mcp show missing %q:\n%s", want, out)
		}
	}
}

func TestCommandRegistryMCPToolsAndResources(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("test executable: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: exe,
		Args:    []string{"-test.run=TestMCPCommandHelperProcess", "--"},
		Env:     map[string]string{"TASTECODE_COMMANDS_MCP_HELPER": "1"},
	}}, 1000, 1000)
	reg := NewCommandRegistry(&CommandContext{MCPManager: manager})

	tools, err := reg.Execute("/mcp tools git")
	if err != nil {
		t.Fatalf("execute /mcp tools: %v", err)
	}
	if !strings.Contains(tools, "MCP tools for github") || !strings.Contains(tools, "github::echo") {
		t.Fatalf("/mcp tools should show discovered tools:\n%s", tools)
	}

	resources, err := reg.Execute("/mcp resources github")
	if err != nil {
		t.Fatalf("execute /mcp resources: %v", err)
	}
	if !strings.Contains(resources, "github://repo/example") {
		t.Fatalf("/mcp resources should show discovered resources:\n%s", resources)
	}
}

func TestCommandRegistryTasksUsesRuntimeTaskTools(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	prompt := "write migration test " + strconv.FormatInt(int64(os.Getpid()), 10)

	created, err := reg.Execute("/tasks create " + prompt)
	if err != nil {
		t.Fatalf("execute /tasks create: %v", err)
	}
	if !strings.Contains(created, "Created task:") || !strings.Contains(created, prompt) {
		t.Fatalf("unexpected create output:\n%s", created)
	}

	taskID := extractTaskIDFromCommandOutput(t, created)
	listed, err := reg.Execute("/tasks list")
	if err != nil {
		t.Fatalf("execute /tasks list: %v", err)
	}
	if !strings.Contains(listed, taskID) || !strings.Contains(listed, prompt) {
		t.Fatalf("list output missing created task:\n%s", listed)
	}

	got, err := reg.Execute("/tasks get " + taskID)
	if err != nil {
		t.Fatalf("execute /tasks get: %v", err)
	}
	if !strings.Contains(got, "Task:") || !strings.Contains(got, taskID) {
		t.Fatalf("unexpected get output:\n%s", got)
	}

	stopped, err := reg.Execute("/tasks stop " + taskID)
	if err != nil {
		t.Fatalf("execute /tasks stop: %v", err)
	}
	if !strings.Contains(stopped, "Stopped task:") || !strings.Contains(stopped, "stopped") {
		t.Fatalf("unexpected stop output:\n%s", stopped)
	}
}

func TestCommandRegistryHooksShowsConfiguredHooks(t *testing.T) {
	cfg := &config.RuntimeFeatureConfig{
		Hooks: config.RuntimeHookConfig{
			PreToolUse:         []string{"echo pre"},
			PostToolUse:        []string{"echo post"},
			PostToolUseFailure: []string{"echo failure"},
		},
	}
	reg := NewCommandRegistry(&CommandContext{Config: cfg})

	out, err := reg.Execute("/hooks")
	if err != nil {
		t.Fatalf("execute /hooks: %v", err)
	}
	for _, want := range []string{"pre_tool_use (1)", "echo pre", "post_tool_use (1)", "echo post", "post_tool_use_failure (1)", "echo failure"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/hooks missing %q:\n%s", want, out)
		}
	}

	pre, err := reg.Execute("/hooks pre")
	if err != nil {
		t.Fatalf("execute /hooks pre: %v", err)
	}
	if !strings.Contains(pre, "echo pre") || strings.Contains(pre, "echo post") {
		t.Fatalf("/hooks pre should only show pre hooks:\n%s", pre)
	}
}

func extractTaskIDFromCommandOutput(t *testing.T, output string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ID:") {
			id := strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
			if id != "" {
				return id
			}
		}
	}
	t.Fatalf("task ID not found in output:\n%s", output)
	return ""
}

func TestMCPCommandHelperProcess(t *testing.T) {
	if os.Getenv("TASTECODE_COMMANDS_MCP_HELPER") != "1" {
		return
	}
	if err := runMCPCommandHelper(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(0)
}

func runMCPCommandHelper(in io.Reader, out io.Writer) error {
	reader := bufio.NewReader(in)
	for {
		payload, err := readMCPCommandHelperPayload(reader)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var request struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      interface{}     `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.Unmarshal(payload, &request); err != nil {
			return err
		}
		if request.ID == nil {
			continue
		}
		result := map[string]interface{}{}
		switch request.Method {
		case "initialize":
			result = map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}, "resources": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "helper", "version": "0.1.0"},
			}
		case "tools/list":
			result = map[string]interface{}{
				"tools": []map[string]interface{}{{
					"name":        "echo",
					"description": "Echoes text",
					"inputSchema": map[string]interface{}{"type": "object"},
				}},
			}
		case "resources/list":
			result = map[string]interface{}{
				"resources": []map[string]interface{}{{
					"uri":         "github://repo/example",
					"name":        "example",
					"description": "Example repository",
					"mimeType":    "application/json",
				}},
			}
		default:
			result = map[string]interface{}{}
		}
		response := map[string]interface{}{
			"jsonrpc": "2.0",
			"id":      request.ID,
			"result":  result,
		}
		if err := writeMCPCommandHelperPayload(out, response); err != nil {
			return err
		}
	}
}

func readMCPCommandHelperPayload(reader *bufio.Reader) ([]byte, error) {
	length := 0
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), "content-length") {
			continue
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		length = parsed
	}
	if length <= 0 {
		return nil, fmt.Errorf("missing content-length")
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func writeMCPCommandHelperPayload(out io.Writer, value interface{}) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Content-Length: %d\r\n\r\n%s", len(payload), payload)
	return err
}
