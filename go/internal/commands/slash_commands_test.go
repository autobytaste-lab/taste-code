package commands

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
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

func TestCommandRegistryRenameUpdatesAndPersistsActiveSession(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	sess := session.New()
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

	out, err := reg.Execute("/rename Production parity")
	if err != nil {
		t.Fatalf("execute rename: %v", err)
	}
	if !strings.Contains(out, "Session renamed to: Production parity") {
		t.Fatalf("unexpected rename output: %s", out)
	}
	if sess.Title != "Production parity" {
		t.Fatalf("Title = %q, want Production parity", sess.Title)
	}
	if saveCount != 1 {
		t.Fatalf("save count = %d, want 1", saveCount)
	}
	loaded, err := session.LoadFromPath(path)
	if err != nil {
		t.Fatalf("load renamed session: %v", err)
	}
	if loaded.Title != "Production parity" {
		t.Fatalf("loaded title = %q, want Production parity", loaded.Title)
	}

	status, err := reg.Execute("/status")
	if err != nil {
		t.Fatalf("execute status: %v", err)
	}
	if !strings.Contains(status, "Title: Production parity") {
		t.Fatalf("status missing title:\n%s", status)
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

func TestCommandRegistryShareCreatesLocalMarkdownSnapshot(t *testing.T) {
	tmp := t.TempDir()
	sess := session.New()
	sess.Title = "Share Test"
	sess.Messages = []types.ConversationMessage{
		types.NewUserText("hello share"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("shared response")}),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
		CWD: tmp,
	})

	out, err := reg.Execute("/share report name")
	if err != nil {
		t.Fatalf("execute share: %v", err)
	}
	if !strings.Contains(out, "Share created") || !strings.Contains(out, "report-name.md") {
		t.Fatalf("unexpected share output:\n%s", out)
	}
	path := filepath.Join(tmp, ".tastecode", "shares", "report-name.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read share file: %v", err)
	}
	for _, want := range []string{"# Conversation Export", "hello share", "shared response"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("share file missing %q:\n%s", want, string(data))
		}
	}
}

func TestCommandRegistryShareRequiresActiveSession(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	out, err := reg.Execute("/share")
	if err != nil {
		t.Fatalf("execute share: %v", err)
	}
	if !strings.Contains(out, "active session") {
		t.Fatalf("unexpected share output: %s", out)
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

func TestCommandRegistryAgentsListsTaskBackedWork(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	prompt := "agent slash test " + strconv.FormatInt(int64(os.Getpid()), 10)
	created, err := reg.Execute("/tasks create " + prompt)
	if err != nil {
		t.Fatalf("execute /tasks create: %v", err)
	}
	taskID := extractTaskIDFromCommandOutput(t, created)

	out, err := reg.Execute("/agents list")
	if err != nil {
		t.Fatalf("execute /agents list: %v", err)
	}
	if !strings.Contains(out, "Agents and task-backed work") || !strings.Contains(out, taskID) || !strings.Contains(out, prompt) {
		t.Fatalf("agents list missing task-backed work:\n%s", out)
	}

	detail, err := reg.Execute("/agents task " + taskID)
	if err != nil {
		t.Fatalf("execute /agents task: %v", err)
	}
	if !strings.Contains(detail, "Agent task:") || !strings.Contains(detail, taskID) {
		t.Fatalf("agents task missing detail:\n%s", detail)
	}
}

func TestCommandRegistryPlanCreatesTaskBackedPrompt(t *testing.T) {
	reg := NewCommandRegistry(&CommandContext{CWD: t.TempDir()})
	out, err := reg.Execute("/plan migrate slash command depth")
	if err != nil {
		t.Fatalf("execute /plan: %v", err)
	}
	for _, want := range []string{"Created planning task:", "plan: migrate slash command depth", "Plan the following work"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/plan output missing %q:\n%s", want, out)
		}
	}
}

func TestCommandRegistryReviewCreatesTaskFromGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	tmp := t.TempDir()
	runGit(t, tmp, "init")
	runGit(t, tmp, "config", "user.email", "test@example.com")
	runGit(t, tmp, "config", "user.name", "TasteCode Test")
	path := filepath.Join(tmp, "README.md")
	if err := os.WriteFile(path, []byte("hello\n"), 0644); err != nil {
		t.Fatalf("write initial file: %v", err)
	}
	runGit(t, tmp, "add", "README.md")
	runGit(t, tmp, "commit", "-m", "initial")
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0644); err != nil {
		t.Fatalf("write changed file: %v", err)
	}

	reg := NewCommandRegistry(&CommandContext{CWD: tmp})
	out, err := reg.Execute("/review README.md")
	if err != nil {
		t.Fatalf("execute /review: %v", err)
	}
	for _, want := range []string{"Created review task:", "review: README.md", "Review the following git diff"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/review output missing %q:\n%s", want, out)
		}
	}
}

func TestCommandRegistryResumeUsesActiveSessionLoader(t *testing.T) {
	loaded := session.New()
	loaded.SessionID = "session-loaded"
	loaded.Messages = []types.ConversationMessage{types.NewUserText("loaded prompt")}
	called := false
	reg := NewCommandRegistry(&CommandContext{
		LoadSession: func(reference string) (*session.Session, string, error) {
			called = true
			if reference != "recent" {
				t.Fatalf("reference = %q, want recent", reference)
			}
			return loaded, "/tmp/session-loaded.jsonl", nil
		},
	})

	out, err := reg.Execute("/resume recent")
	if err != nil {
		t.Fatalf("execute /resume: %v", err)
	}
	if !called {
		t.Fatalf("expected LoadSession to be called")
	}
	for _, want := range []string{"Loaded session session-loaded", "Autosave: /tmp/session-loaded.jsonl", "Messages: 1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/resume output missing %q:\n%s", want, out)
		}
	}
}

func TestCommandRegistrySummaryUsesActiveSession(t *testing.T) {
	sess := session.New()
	sess.Title = "Summary Test"
	sess.Model = "test-model"
	sess.Messages = []types.ConversationMessage{
		types.NewSystem([]types.ContentBlock{types.NewTextBlock("system instructions")}),
		types.NewUserText("please explain the change"),
		types.NewAssistant([]types.ContentBlock{types.NewTextBlock("here is the explanation")}),
		types.NewToolResult("tool-1", "bash", "ok", false),
	}
	reg := NewCommandRegistry(&CommandContext{
		ActiveSession: func() *session.Session {
			return sess
		},
	})

	out, err := reg.Execute("/summary")
	if err != nil {
		t.Fatalf("execute /summary: %v", err)
	}
	for _, want := range []string{"Session summary:", "Summary Test", "Messages:   4", "user=1 assistant=1 tool=1 system=1", "please explain the change", "here is the explanation"} {
		if !strings.Contains(out, want) {
			t.Fatalf("/summary output missing %q:\n%s", want, out)
		}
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

func runGit(t *testing.T, cwd string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(output))
	}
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
