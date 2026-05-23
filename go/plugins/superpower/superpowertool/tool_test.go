package superpowertool

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCoreActionsLoadBundledSkill(t *testing.T) {
	root := makePluginRoot(t)
	runner := Runner{Version: "test", PluginRoot: root, Workspace: t.TempDir(), CWD: t.TempDir()}

	res := runner.Handle(Request{Action: "load", Skill: "tastecode-plugin-mcp-builder"})
	if res["ok"] != true {
		t.Fatalf("load failed: %#v", res)
	}
	skill := res["skill"].(Skill)
	if skill.Name != "tastecode-plugin-mcp-builder" {
		t.Fatalf("unexpected skill name: %q", skill.Name)
	}
	if skill.Description == "" {
		t.Fatalf("expected parsed description")
	}
	if res["content"] == "" {
		t.Fatalf("expected content")
	}
}

func TestSearchReturnsMatchesWithoutContent(t *testing.T) {
	root := makePluginRoot(t)
	runner := Runner{Version: "test", PluginRoot: root, Workspace: t.TempDir(), CWD: t.TempDir()}

	res := runner.Handle(Request{Action: "search", Query: "mcp"})
	if res["ok"] != true {
		t.Fatalf("search failed: %#v", res)
	}
	if got := int(res["count"].(int)); got != 1 {
		t.Fatalf("expected one match, got %d", got)
	}
	matches := res["matches"].([]Skill)
	if matches[0].Content != "" {
		t.Fatalf("search results should not include full skill content")
	}
}

func TestRejectsPathEscapingSkillName(t *testing.T) {
	root := makePluginRoot(t)
	runner := Runner{Version: "test", PluginRoot: root, Workspace: t.TempDir(), CWD: t.TempDir()}

	res := runner.Handle(Request{Action: "load", Skill: "../secret"})
	if res["ok"] != false {
		t.Fatalf("expected failure, got %#v", res)
	}
}

func TestWorkflowActionsReturnStructuredGuidance(t *testing.T) {
	root := makePluginRoot(t)
	runner := Runner{Version: "test", PluginRoot: root, Workspace: "/workspace", CWD: "/workspace"}

	res := runner.Handle(Request{Action: "run", Skill: "tastecode-plugin-mcp-builder", Prompt: "continue build as Recommendation"})
	if res["ok"] != true {
		t.Fatalf("run failed: %#v", res)
	}
	workflow := res["workflow"].(map[string]any)
	if workflow["mode"] != "run" {
		t.Fatalf("unexpected mode: %#v", workflow["mode"])
	}
	if workflow["prompt"] != "continue build as Recommendation" {
		t.Fatalf("prompt not preserved: %#v", workflow["prompt"])
	}
}

func TestRunCLIInvalidJSONReturnsJSONError(t *testing.T) {
	var stdout bytes.Buffer
	if err := RunCLI(bytes.NewBufferString("{"), &stdout, bytes.NewBuffer(nil), "test"); err != nil {
		t.Fatalf("RunCLI returned error: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v: %s", err, stdout.String())
	}
	if got["ok"] != false {
		t.Fatalf("expected structured failure: %#v", got)
	}
}

func makePluginRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	skillDir := filepath.Join(root, "assets", "skills", "tastecode-plugin-mcp-builder")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `---
name: tastecode-plugin-mcp-builder
description: Use when building TasteCode Plugin MCP integrations.
---
# TasteCode Plugin MCP Builder

Use MCP when an extension connects TasteCode to external tools.
`
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
