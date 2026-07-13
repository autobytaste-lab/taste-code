// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfficeSkillToolListSearchLoadRun(t *testing.T) {
	root := writeTestOfficePlugin(t)
	t.Setenv("TASTECODE_PLUGIN_ROOT", root)

	list := runTool(t, `{"action":"list","max_results":5}`, 0)
	if list.Result["skills"] == nil {
		t.Fatalf("list result missing skills: %#v", list)
	}

	search := runTool(t, `{"action":"search","query":"document","max_results":5}`, 0)
	if !strings.Contains(mustJSON(t, search.Result), "documents") {
		t.Fatalf("search did not find documents: %#v", search.Result)
	}

	load := runTool(t, `{"action":"load","name":"documents"}`, 0)
	if !strings.Contains(mustJSON(t, load.Result), "Document skill body") {
		t.Fatalf("load missing content: %#v", load.Result)
	}

	run := runTool(t, `{"action":"run","name":"documents","args":"draft a memo"}`, 0)
	if !strings.Contains(mustJSON(t, run.Result), "Task/context") || !strings.Contains(mustJSON(t, run.Result), "draft a memo") {
		t.Fatalf("run missing prompt context: %#v", run.Result)
	}
}

func TestOfficeSkillToolGuideStatusMCPHelpers(t *testing.T) {
	root := writeTestOfficePlugin(t)
	t.Setenv("TASTECODE_PLUGIN_ROOT", root)

	guide := runTool(t, `{"action":"guide"}`, 0)
	if !strings.Contains(mustJSON(t, guide.Result), "office_skill_tool") {
		t.Fatalf("guide should mention renamed direct tool: %#v", guide.Result)
	}

	status := runTool(t, `{"action":"status"}`, 0)
	statusJSON := mustJSON(t, status.Result)
	if !strings.Contains(statusJSON, "office-skills-mcp") || !strings.Contains(statusJSON, "office_skill_list") {
		t.Fatalf("status missing MCP fields: %s", statusJSON)
	}

	config := runTool(t, `{"action":"mcp_config"}`, 0)
	if !strings.Contains(mustJSON(t, config.Result), filepath.Join(root, "bin", "tastecode-office-skills-mcp")) {
		t.Fatalf("mcp_config missing absolute command path: %#v", config.Result)
	}

	setup := runTool(t, `{"action":"mcp_setup"}`, 0)
	if !strings.Contains(mustJSON(t, setup.Result), "__list_tools") {
		t.Fatalf("mcp_setup missing discovery guidance: %#v", setup.Result)
	}
}

func TestOfficeSkillToolErrorsAreJSON(t *testing.T) {
	root := writeTestOfficePlugin(t)
	t.Setenv("TASTECODE_PLUGIN_ROOT", root)
	invalid := runTool(t, `{"action":`, 1)
	if invalid.OK || !strings.Contains(invalid.Error, "invalid JSON input") {
		t.Fatalf("invalid json payload = %#v", invalid)
	}
	unknown := runTool(t, `{"action":"unknown"}`, 1)
	if unknown.OK || !strings.Contains(unknown.Error, "unknown action: unknown") || len(unknown.SupportedActions) == 0 {
		t.Fatalf("unknown payload = %#v", unknown)
	}
	missing := runTool(t, `{"action":"load"}`, 1)
	if missing.OK || !strings.Contains(missing.Error, "name is required") {
		t.Fatalf("missing name payload = %#v", missing)
	}
	secret := runTool(t, `{"action":"load","name":"token=secret-token"}`, 1)
	if strings.Contains(secret.Error, "secret-token") || !strings.Contains(secret.Error, "[REDACTED]") {
		t.Fatalf("secret error not redacted: %#v", secret)
	}
}

type toolPayload struct {
	OK               bool           `json:"ok"`
	Action           string         `json:"action"`
	Plugin           string         `json:"plugin"`
	Result           map[string]any `json:"result"`
	Error            string         `json:"error"`
	SupportedActions []string       `json:"supported_actions"`
}

func runTool(t *testing.T, input string, wantCode int) toolPayload {
	t.Helper()
	var stdout bytes.Buffer
	code := run(bytes.NewBufferString(input), &stdout, &bytes.Buffer{})
	if code != wantCode {
		t.Fatalf("exit code = %d, want %d, stdout=%q", code, wantCode, stdout.String())
	}
	var payload toolPayload
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("decode stdout %q: %v", stdout.String(), err)
	}
	return payload
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeTestOfficePlugin(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeSkill(t, root, "documents", "Documents", "Document skill body")
	writeSkill(t, root, "spreadsheets", "Spreadsheets", "Spreadsheet skill body")
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "tastecode-office-skills-mcp"), []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func writeSkill(t *testing.T, root, name, description, body string) {
	t.Helper()
	dir := filepath.Join(root, "assets", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\ndescription: " + description + "\n---\n# " + name + "\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
