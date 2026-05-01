package runtime

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

func installStubAgentRunner(t *testing.T) {
	t.Helper()
	t.Setenv("TASTECODE_AGENT_WORKTREE", "off")
	restore := tools.InstallAgentJobRunner(func(_ *tools.AgentStore, _ *tools.AgentJob) error {
		return nil
	})
	t.Cleanup(restore)
}

func TestRuntimeBackedAgentRunnerRunsConversationAndWritesResult(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", filepath.Join(tmp, "home"))

	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requestBody = string(body)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{"content":"agent result"},"finish_reason":null}]}` + "\n\n"))
		w.Write([]byte(`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n"))
		w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer server.Close()
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_KEY", "test-key")

	cwd := filepath.Join(tmp, "workspace")
	if err := os.MkdirAll(filepath.Join(cwd, ".tastecode"), 0755); err != nil {
		t.Fatal(err)
	}
	settings := `{"model":"claude-test","defaultProvider":"anthropic","baseURL":"http://127.0.0.1:1"}`
	if err := os.WriteFile(filepath.Join(cwd, ".tastecode", "settings.json"), []byte(settings), 0644); err != nil {
		t.Fatal(err)
	}
	model := "gpt-test"
	baseURL := server.URL
	outputFile := filepath.Join(tmp, "agents", "agent-test.md")
	manifestFile := filepath.Join(tmp, "agents", "agent-test.json")
	job := &tools.AgentJob{
		Manifest: tools.AgentOutput{
			AgentID:      "agent-test",
			Model:        &model,
			BaseURL:      &baseURL,
			OutputFile:   outputFile,
			ManifestFile: manifestFile,
		},
		Prompt:       "do the task",
		SystemPrompt: []string{"agent system prompt"},
		AllowedTools: map[string]struct{}{"read_file": {}},
		WorkspaceDir: cwd,
	}

	if err := runRuntimeBackedAgent(tools.NewAgentStore(filepath.Join(tmp, "agents")), job); err != nil {
		t.Fatalf("runRuntimeBackedAgent failed: %v", err)
	}
	if job.Result != "agent result" {
		t.Fatalf("job result = %q; want agent result", job.Result)
	}
	data, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}
	if !strings.Contains(string(data), "## Result") || !strings.Contains(string(data), "agent result") {
		t.Fatalf("agent output file should include result, got:\n%s", string(data))
	}
	if !strings.Contains(requestBody, "do the task") || !strings.Contains(requestBody, "read_file") {
		t.Fatalf("provider request should contain prompt and restricted tool schema: %s", requestBody)
	}
	if !strings.Contains(requestBody, "agent system prompt") ||
		!strings.Contains(requestBody, "## Context") ||
		!strings.Contains(requestBody, "Workspace context") ||
		!strings.Contains(requestBody, cwd) {
		t.Fatalf("provider request should contain enriched agent workspace system prompt: %s", requestBody)
	}
	if _, err := os.Stat(filepath.Join(tmp, "agents", "agent-test.session.jsonl")); err != nil {
		t.Fatalf("agent session should be persisted: %v", err)
	}
}
