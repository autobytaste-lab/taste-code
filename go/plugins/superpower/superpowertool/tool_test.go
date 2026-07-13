// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package AutoByTastetool

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

	res := runner.Handle(Request{Action: "search", Query: "mcp", MaxResults: 1})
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
	if matches[0].Preview == "" {
		t.Fatalf("expected search preview")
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
	skill := res["skill"].(map[string]any)
	prompt := skill["prompt"].(string)
	if !strings.Contains(prompt, "Use the AutoByTaste skill `tastecode-plugin-mcp-builder`") {
		t.Fatalf("prompt did not include skill header: %s", prompt)
	}
	if !strings.Contains(prompt, "continue build as Recommendation") {
		t.Fatalf("prompt not preserved: %s", prompt)
	}
}

func TestGuideAndTransformerPayloadsMatchAutoByTasteContract(t *testing.T) {
	root := makePluginRoot(t)
	runner := Runner{Version: "test", PluginRoot: root, Workspace: "/workspace", CWD: "/workspace"}

	guide := runner.Handle(Request{Action: "guide"})
	if guide["ok"] != true {
		t.Fatalf("guide failed: %#v", guide)
	}
	if !strings.Contains(guide["guide"].(string), "using-AutoByTaste") {
		t.Fatalf("guide missing default flow: %#v", guide["guide"])
	}
	bootstrap := guide["bootstrap_skill"].(Skill)
	if bootstrap.Name != "using-AutoByTaste" {
		t.Fatalf("unexpected bootstrap skill: %s", bootstrap.Name)
	}

	transformed := runner.Handle(Request{Action: "transform", Args: "build pairing recovery"})
	if transformed["ok"] != true {
		t.Fatalf("transform failed: %#v", transformed)
	}
	workflow := transformed["workflow"].(map[string]any)
	if workflow["type"] != "AutoByTaste_transformer" || workflow["mode"] != "transformer" {
		t.Fatalf("unexpected transformer workflow: %#v", workflow)
	}
	if workflow["requirement"] != "build pairing recovery" {
		t.Fatalf("requirement not preserved: %#v", workflow["requirement"])
	}
	policy := workflow["policy"].(map[string]any)
	if policy["use_gsd"] != false || policy["verification_required"] != true {
		t.Fatalf("unexpected policy: %#v", policy)
	}
	if !strings.Contains(workflow["prompt"].(string), "Do not use GSD") {
		t.Fatalf("transformer prompt missing policy: %s", workflow["prompt"])
	}
}

func TestBuilderStatusActionIsHandledByGoDriver(t *testing.T) {
	root := makePluginRoot(t)
	workspace := t.TempDir()
	runner := Runner{Version: "test", PluginRoot: root, Workspace: workspace, CWD: workspace}

	res := runner.Handle(Request{Action: "plugin_mcp_status"})
	if res["ok"] != true {
		t.Fatalf("plugin_mcp_status failed: %#v", res)
	}
	builder := res["builder"].(map[string]any)
	if builder["state"] != "ready" {
		t.Fatalf("unexpected builder state: %#v", builder["state"])
	}
	if builder["root"] != filepath.Join(workspace, ".tastecode", "plugin-mcp-builder") {
		t.Fatalf("unexpected builder root: %#v", builder["root"])
	}
}

func TestBuilderGenerateBundleUsesShellHelperInsteadOfPython(t *testing.T) {
	root := makePluginRoot(t)
	workspace := t.TempDir()
	runner := Runner{Version: "test", PluginRoot: root, Workspace: workspace, CWD: workspace}
	analysis := map[string]any{
		"strategy":                "native_mcp",
		"confidence":              "high",
		"repo_url":                "https://github.com/example/source-repo",
		"clone_path":              filepath.Join(workspace, "source-repo"),
		"recommended_command":     []string{"npm", "start"},
		"recommended_smoke_tests": []map[string]any{{"name": "list-tools", "tool": "__list_tools", "input": map[string]any{}}},
	}
	analysisPath := filepath.Join(workspace, "analysis.json")
	writeJSONForTest(t, analysisPath, analysis)

	res := runner.Handle(Request{Action: "plugin_mcp_generate_bundle", AnalysisPath: analysisPath})
	if res["ok"] != true {
		t.Fatalf("generate bundle failed: %#v", res)
	}
	builder := res["builder"].(map[string]any)
	pluginPath := builder["plugin_path"].(string)
	manifest := readJSONForTest(t, filepath.Join(pluginPath, "plugin.json"))
	tool := anySlice(manifest["tools"])[0].(map[string]any)
	command := stringField(tool, "command")
	if strings.HasSuffix(command, ".py") || strings.Contains(command, "python") {
		t.Fatalf("generated helper still uses python: %s", command)
	}
	if command != "./tools/source_repo-tool.sh" {
		t.Fatalf("unexpected helper command: %s", command)
	}
	out, err := exec.Command(filepath.Join(pluginPath, "tools", "source_repo-tool.sh")).Output()
	if err != nil {
		t.Fatalf("generated helper failed: %v", err)
	}
	var status map[string]any
	if err := json.Unmarshal(out, &status); err != nil {
		t.Fatalf("helper output was not JSON: %v\n%s", err, string(out))
	}
	if status["ok"] != true || !strings.Contains(status["message"].(string), "MCP-provided tools") {
		t.Fatalf("unexpected helper status: %#v", status)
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
	writeSkill(t, root, "tastecode-plugin-mcp-builder", "Use when building TasteCode Plugin MCP integrations.", "Use MCP when an extension connects TasteCode to external tools.")
	writeSkill(t, root, "using-AutoByTaste", "Use when loading AutoByTaste workflows.", "Start by loading the right AutoByTaste skill for the work.")
	writeSkill(t, root, "mcp-go", "Use when building a local GitHub mcp-go wrapper.", "GitHub repository URL github.com/mark3labs/mcp-go local wrapper guidance.")
	return root
}

func writeSkill(t *testing.T, root, name, description, body string) {
	t.Helper()
	skillDir := filepath.Join(root, "assets", "skills", name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	title := strings.Join(strings.Split(name, "-"), " ")
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n# " + title + "\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeJSONForTest(t *testing.T, path string, payload any) {
	t.Helper()
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSONForTest(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
