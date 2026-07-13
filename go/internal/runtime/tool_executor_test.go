// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/tools"
)

// TestToolExecutorDirectAgentUsesContextDefaultRoute verifies that direct Agent tool calls
// inherit the active per-turn chat route when the lane did not explicitly choose a provider.
func TestToolExecutorDirectAgentUsesContextDefaultRoute(t *testing.T) {
	input := tools.AgentInput{Prompt: "inspect route"}
	defaults := AgentDefaultRoute{
		Provider: "codex",
		Model:    "gpt-5.5",
		BaseURL:  "https://chatgpt.com/backend-api/codex",
	}
	applyAgentDefaultRouteToAgentInput(&input, defaults)

	if stringPtrValue(input.Provider) != "codex" {
		t.Fatalf("provider = %q, want codex", stringPtrValue(input.Provider))
	}
	if stringPtrValue(input.Model) != "gpt-5.5" {
		t.Fatalf("model = %q, want gpt-5.5", stringPtrValue(input.Model))
	}
	if stringPtrValue(input.BaseURL) != "https://chatgpt.com/backend-api/codex" {
		t.Fatalf("baseURL = %q, want codex backend", stringPtrValue(input.BaseURL))
	}
	if stringPtrValue(input.BaseURLCamel) != "https://chatgpt.com/backend-api/codex" {
		t.Fatalf("baseURL camel = %q, want codex backend", stringPtrValue(input.BaseURLCamel))
	}

	explicitProvider := "local"
	explicit := tools.AgentInput{Prompt: "inspect route", Provider: &explicitProvider}
	applyAgentDefaultRouteToAgentInput(&explicit, defaults)
	if stringPtrValue(explicit.Provider) != "local" {
		t.Fatalf("explicit provider was overwritten: %+v", explicit)
	}
	if stringPtrValue(explicit.Model) != "" || stringPtrValue(explicit.BaseURL) != "" {
		t.Fatalf("explicit provider lanes should not receive default model/baseURL: %+v", explicit)
	}
}

// TestStaticToolExecutor verifies the behavior covered by static tool executor.
func TestStaticToolExecutor(t *testing.T) {
	t.Run("execute registered handler", func(t *testing.T) {
		exec := NewStaticToolExecutor().Register("test_tool", func(input string) (string, error) {
			return "result: " + input, nil
		})

		output, err := exec.Execute(context.Background(), "test_tool", "hello")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if output != "result: hello" {
			t.Errorf("expected 'result: hello', got '%s'", output)
		}
	})

	t.Run("execute unknown tool returns error", func(t *testing.T) {
		exec := NewStaticToolExecutor()
		_, err := exec.Execute(context.Background(), "unknown_tool", "{}")
		if err == nil {
			t.Fatal("expected error for unknown tool, got nil")
		}
	})

	t.Run("chained registration", func(t *testing.T) {
		exec := NewStaticToolExecutor().
			Register("tool1", func(input string) (string, error) { return "r1", nil }).
			Register("tool2", func(input string) (string, error) { return "r2", nil })

		out1, _ := exec.Execute(context.Background(), "tool1", "")
		if out1 != "r1" {
			t.Errorf("expected 'r1', got '%s'", out1)
		}
		out2, _ := exec.Execute(context.Background(), "tool2", "")
		if out2 != "r2" {
			t.Errorf("expected 'r2', got '%s'", out2)
		}
	})

	t.Run("handler error propagation", func(t *testing.T) {
		exec := NewStaticToolExecutor().Register("err_tool", func(input string) (string, error) {
			return "", fmt.Errorf("tool failure")
		})

		_, err := exec.Execute(context.Background(), "err_tool", "")
		if err == nil {
			t.Fatal("expected error from handler, got nil")
		}
	})
}

// TestToolExecutorBashRunsFromBaseDir verifies the behavior covered by tool executor bash runs
// from base dir.
func TestToolExecutorBashRunsFromBaseDir(t *testing.T) {
	baseDir := t.TempDir()
	nestedDir := filepath.Join(baseDir, "clients", "flutter", "tastecode_ui", "lib")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir nested dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "main.dart"), []byte("void main() {}\n"), 0o644); err != nil {
		t.Fatalf("write nested file: %v", err)
	}
	exec := NewToolExecutor(baseDir)
	output, err := exec.Execute(context.Background(), "bash", `{"command":"pwd"}`)
	if err != nil {
		t.Fatalf("bash failed: %v; output=%s", err, output)
	}
	if !strings.Contains(output, baseDir) {
		t.Fatalf("bash should run from base dir %q, got %s", baseDir, output)
	}

	output, err = exec.Execute(context.Background(), "bash", `{"command":"find clients/flutter/tastecode_ui/lib -maxdepth 1 -type f -name '*.dart' -print"}`)
	if err != nil {
		t.Fatalf("relative find should run from base dir: %v; output=%s", err, output)
	}
	if !strings.Contains(output, "clients/flutter/tastecode_ui/lib/main.dart") {
		t.Fatalf("relative find should resolve from base dir %q, got %s", baseDir, output)
	}
}

// TestParseBashToolInputHandlesLocalProviderNullMetadata verifies the behavior covered by
// parse bash tool input handles local provider null metadata.
func TestParseBashToolInputHandlesLocalProviderNullMetadata(t *testing.T) {
	input := `{"allowedMounts":null,"autoInstallMissingTools":true,"command":"printf ok","namespaceRestrictions":null,"stdin":null}`
	parsed := parseBashToolInput(input)
	if parsed.Command != "printf ok" {
		t.Fatalf("command = %q, want printf ok", parsed.Command)
	}
	if parsed.AllowedMounts != nil {
		t.Fatalf("allowed mounts = %#v, want nil", parsed.AllowedMounts)
	}
	if parsed.Stdin != nil {
		t.Fatalf("stdin = %#v, want nil", parsed.Stdin)
	}
}

// TestParseBashToolInputExtractsCommandFromMalformedLocalProviderInput verifies the behavior
// covered by parse bash tool input extracts command from malformed local provider input.
func TestParseBashToolInputExtractsCommandFromMalformedLocalProviderInput(t *testing.T) {
	input := `"allowedMounts":null,"command":"printf local-ok","stdin":null`
	parsed := parseBashToolInput(input)
	if parsed.Command != "printf local-ok" {
		t.Fatalf("command = %q, want printf local-ok", parsed.Command)
	}
}

// TestParseBashToolInputDoesNotExecuteMalformedJSONAsCommand verifies the behavior covered by
// parse bash tool input does not execute malformed json as command.
func TestParseBashToolInputDoesNotExecuteMalformedJSONAsCommand(t *testing.T) {
	input := `{"allowedMounts":null,"stdin":null`
	parsed := parseBashToolInput(input)
	if parsed.Command != "" {
		t.Fatalf("malformed JSON-like tool input should not become a shell command: %q", parsed.Command)
	}
}

// TestToolExecutorBashRewritesRepoRelativeFindFromSubWorkspace verifies the behavior covered
// by tool executor bash rewrites repo relative find from sub workspace.
func TestToolExecutorBashRewritesRepoRelativeFindFromSubWorkspace(t *testing.T) {
	repoRoot := t.TempDir()
	workspaceRoot := filepath.Join(repoRoot, "clients", "flutter", "tastecode_ui")
	libDir := filepath.Join(workspaceRoot, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatalf("mkdir lib dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(libDir, "main.dart"), []byte("void main() {}\n"), 0o644); err != nil {
		t.Fatalf("write main.dart: %v", err)
	}
	if _, err := osexec.Command("git", "-C", repoRoot, "init").CombinedOutput(); err != nil {
		t.Skipf("git init unavailable: %v", err)
	}

	exec := NewToolExecutor(workspaceRoot)
	output, err := exec.Execute(context.Background(), "bash", `{"command":"find clients/flutter/tastecode_ui/lib -maxdepth 1 -type f -name '*.dart' -print"}`)
	if err != nil {
		t.Fatalf("repo-relative find should be rewritten to the git root: %v; output=%s", err, output)
	}
	expected := filepath.Join(repoRoot, "clients", "flutter", "tastecode_ui", "lib", "main.dart")
	if !strings.Contains(output, expected) {
		t.Fatalf("expected rewritten find output to contain %q, got %s", expected, output)
	}
}

// TestNormalizeAssistantBashPathOperandsPreservesQuotedPatterns verifies the behavior covered
// by normalize assistant bash path operands preserves quoted patterns.
func TestNormalizeAssistantBashPathOperandsPreservesQuotedPatterns(t *testing.T) {
	workspaceRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspaceRoot, "lib"), 0o755); err != nil {
		t.Fatalf("mkdir lib: %v", err)
	}
	command := normalizeAssistantBashPathOperands("find lib -name '*.dart' -print", workspaceRoot)
	if !strings.Contains(command, filepath.Join(workspaceRoot, "lib")) {
		t.Fatalf("expected lib operand to become absolute, got %q", command)
	}
	if !strings.Contains(command, "'*.dart'") {
		t.Fatalf("quoted glob pattern should be preserved, got %q", command)
	}

	grepCommand := normalizeAssistantBashPathOperands("rg main.dart lib", workspaceRoot)
	if strings.Contains(grepCommand, filepath.Join(workspaceRoot, "main.dart")) {
		t.Fatalf("dotted search pattern should not become an absolute path, got %q", grepCommand)
	}
	if !strings.Contains(grepCommand, filepath.Join(workspaceRoot, "lib")) {
		t.Fatalf("source directory operand should become absolute, got %q", grepCommand)
	}
}

// TestToolExecutorVideoBuiltinStatusUsesWorkspace verifies the behavior covered by tool
// executor video builtin status uses workspace.
func TestToolExecutorVideoBuiltinStatusUsesWorkspace(t *testing.T) {
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	output, err := exec.Execute(ctx, "video", `{"action":"status"}`)
	if err != nil {
		t.Fatalf("video status failed: %v; output=%s", err, output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("video output is not JSON: %v; output=%s", err, output)
	}
	expectedWorkspace := baseDir
	if resolved, err := filepath.EvalSymlinks(baseDir); err == nil {
		expectedWorkspace = resolved
	}
	if parsed["action"] != "status" || parsed["workspace"] != expectedWorkspace {
		t.Fatalf("unexpected video status output: %#v", parsed)
	}
}

// TestVideoToolSchemaExposesSmartZoomOptions verifies the behavior covered by video tool
// schema exposes smart zoom options.
func TestVideoToolSchemaExposesSmartZoomOptions(t *testing.T) {
	schema := videoToolInputSchema()
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("video schema properties missing: %#v", schema)
	}
	for _, key := range []string{"zoom_mode", "fit_mode", "window_fit", "subject_padding", "min_zoom", "max_zoom", "zoom_smoothing", "zoom_dead_zone"} {
		if _, ok := properties[key]; !ok {
			t.Fatalf("video schema missing %s", key)
		}
	}
	for _, key := range []string{"script", "generate_subtitles", "burn_subtitles", "mux_subtitles", "generate_audio", "voice"} {
		if _, ok := properties[key]; !ok {
			t.Fatalf("video schema missing demo option %s", key)
		}
	}
	focus, ok := properties["focus_mode"].(map[string]interface{})
	if !ok {
		t.Fatalf("focus_mode schema missing: %#v", properties["focus_mode"])
	}
	values, ok := focus["enum"].([]string)
	if !ok {
		t.Fatalf("focus_mode enum missing: %#v", focus)
	}
	foundWindow := false
	for _, value := range values {
		if value == "window" {
			foundWindow = true
			break
		}
	}
	if !foundWindow {
		t.Fatalf("focus_mode should include window: %#v", values)
	}
}

// TestToolExecutorRgSearchBuiltin verifies the behavior covered by tool executor rg search builtin.
func TestToolExecutorRgSearchBuiltin(t *testing.T) {
	baseDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseDir, "alpha.txt"), []byte("hello rg\nneedle one\n"), 0o644); err != nil {
		t.Fatalf("write alpha: %v", err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "beta.go"), []byte("package main\n// needle two\n"), 0o644); err != nil {
		t.Fatalf("write beta: %v", err)
	}

	exec := NewToolExecutor(baseDir)
	out, err := exec.Execute(context.Background(), "rg", `{"pattern":"needle","glob":"*.txt","output_mode":"content","head_limit":10}`)
	if err != nil {
		t.Fatalf("rg execution failed: %v; output=%s", err, out)
	}
	var parsed GrepSearchOutput
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("rg output is not GrepSearchOutput JSON: %v; output=%s", err, out)
	}
	if parsed.Content == nil || !strings.Contains(*parsed.Content, "alpha.txt") || strings.Contains(*parsed.Content, "beta.go") {
		t.Fatalf("rg glob/content output unexpected: %#v", parsed)
	}
}

func TestToolExecutorReadFileAcceptsStringOffsetAndLimit(t *testing.T) {
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "range.txt")
	if err := os.WriteFile(path, []byte("zero\none\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatalf("write range file: %v", err)
	}

	exec := NewToolExecutor(baseDir)
	input := fmt.Sprintf(`{"path":%q,"offset":"2","limit":"2"}`, path)
	out, err := exec.Execute(context.Background(), "read_file", input)
	if err != nil {
		t.Fatalf("read_file execution failed: %v; output=%s", err, out)
	}
	var parsed tools.ReadFileOutput
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("read_file output is not JSON: %v; output=%s", err, out)
	}
	if parsed.File.StartLine != 3 || parsed.File.NumLines != 2 || parsed.File.Content != "two\nthree" {
		t.Fatalf("read_file string range output unexpected: %+v", parsed.File)
	}
}

func TestToolExecutorGrepSearchAcceptsStringRangeFields(t *testing.T) {
	baseDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(baseDir, "first.txt"), []byte("needle first\n"), 0o644); err != nil {
		t.Fatalf("write first: %v", err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "second.txt"), []byte("needle second\n"), 0o644); err != nil {
		t.Fatalf("write second: %v", err)
	}
	if err := os.WriteFile(filepath.Join(baseDir, "third.txt"), []byte("needle third\n"), 0o644); err != nil {
		t.Fatalf("write third: %v", err)
	}

	exec := NewToolExecutor(baseDir)
	out, err := exec.Execute(context.Background(), "grep_search", `{"pattern":"needle","glob":"*.txt","output_mode":"content","head_limit":"1","offset":"1"}`)
	if err != nil {
		t.Fatalf("grep_search execution failed: %v; output=%s", err, out)
	}
	var parsed tools.GrepSearchOutput
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("grep_search output is not JSON: %v; output=%s", err, out)
	}
	if parsed.AppliedLimit == nil || *parsed.AppliedLimit != 1 {
		t.Fatalf("applied limit = %v, want 1", parsed.AppliedLimit)
	}
	if parsed.AppliedOffset == nil || *parsed.AppliedOffset != 1 {
		t.Fatalf("applied offset = %v, want 1", parsed.AppliedOffset)
	}
}

func TestToolExecutorRgImplementationMode(t *testing.T) {
	baseDir := t.TempDir()
	source := `package main

func runner() {
	targetWorker()
}

func targetWorker() {
	println("implementation body")
}
`
	if err := os.WriteFile(filepath.Join(baseDir, "worker.go"), []byte(source), 0o644); err != nil {
		t.Fatalf("write worker: %v", err)
	}

	exec := NewToolExecutor(baseDir)
	out, err := exec.Execute(context.Background(), "rg", `{"pattern":"targetWorker","glob":"**/*.go","output_mode":"implementation","symbol":"targetWorker","head_limit":20}`)
	if err != nil {
		t.Fatalf("rg implementation execution failed: %v; output=%s", err, out)
	}
	var parsed GrepSearchOutput
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("rg output is not GrepSearchOutput JSON: %v; output=%s", err, out)
	}
	if parsed.Mode == nil || *parsed.Mode != "implementation" {
		t.Fatalf("mode = %v, want implementation", parsed.Mode)
	}
	if parsed.Content == nil || !strings.Contains(*parsed.Content, "func targetWorker()") || !strings.Contains(*parsed.Content, "implementation body") {
		t.Fatalf("rg implementation output missing body: %#v", parsed)
	}
	if strings.Contains(*parsed.Content, "func runner()") {
		t.Fatalf("rg implementation output included call site: %s", *parsed.Content)
	}
}

// TestToolExecutorAcceptsCanonicalMvpToolNames verifies the behavior covered by tool executor
// accepts canonical mvp tool names.
func TestToolExecutorAcceptsCanonicalMvpToolNames(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir)

	for _, spec := range mvpToolSpecs() {
		t.Run(spec.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
			defer cancel()

			_, err := exec.Execute(ctx, spec.Name, nonExecutingProbeInput(spec.Name, baseDir))
			if err != nil && strings.Contains(err.Error(), "unknown tool") {
				t.Fatalf("canonical tool %q has no conversation dispatch path: %v", spec.Name, err)
			}
		})
	}
}

// TestToolExecutorAcceptsRustMvpToolNamesAsAliases verifies the behavior covered by tool
// executor accepts rust mvp tool names as aliases.
func TestToolExecutorAcceptsRustMvpToolNamesAsAliases(t *testing.T) {
	t.Setenv("TASTECODE_CONFIG_HOME", t.TempDir())
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir)

	for rustName, canonicalName := range rustToolNameAliases() {
		t.Run(rustName, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
			defer cancel()

			_, err := exec.Execute(ctx, rustName, nonExecutingProbeInput(canonicalName, baseDir))
			if err != nil && strings.Contains(err.Error(), "unknown tool") {
				t.Fatalf("Rust tool name %q should alias to canonical %q: %v", rustName, canonicalName, err)
			}
		})
	}
}

// TestToolExecutorBashAcceptsRustCompatibleJSONInput verifies the behavior covered by tool
// executor bash accepts rust compatible json input.
func TestToolExecutorBashAcceptsRustCompatibleJSONInput(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "bash", `{"command":"printf tool-json-ok"}`)
	if err != nil {
		t.Fatalf("bash tool execution failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); !strings.Contains(stdout, "tool-json-ok") {
		t.Fatalf("stdout = %q; want tool-json-ok", stdout)
	}
	if _, ok := parsed["noOutputExpected"]; !ok {
		t.Fatalf("bash output missing Rust-compatible noOutputExpected key: %s", output)
	}
	if _, ok := parsed["no_output_expected"]; ok {
		t.Fatalf("bash output should not use snake_case no_output_expected: %s", output)
	}
}

// TestToolExecutorBashContextForcesDangerouslyDisableSandbox verifies the behavior covered by
// tool executor bash context forces dangerously disable sandbox.
func TestToolExecutorBashContextForcesDangerouslyDisableSandbox(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	ctx := ContextWithDangerouslyDisableSandbox(context.Background())

	output, err := exec.Execute(ctx, "bash", `{"command":"printf sandbox-ok","dangerouslyDisableSandbox":false}`)
	if err != nil {
		t.Fatalf("bash tool execution failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	if got, _ := parsed["dangerouslyDisableSandbox"].(bool); !got {
		t.Fatalf("dangerouslyDisableSandbox = %#v, want true; output=%s", parsed["dangerouslyDisableSandbox"], output)
	}
}

// TestBashToolSchemaExposesAutoInstallOptOut verifies the behavior covered by bash tool schema
// exposes auto install opt out.
func TestBashToolSchemaExposesAutoInstallOptOut(t *testing.T) {
	specs := mvpToolSpecs()
	var bashSpec *ToolSpec
	for i := range specs {
		if specs[i].Name == "bash" {
			bashSpec = &specs[i]
			break
		}
	}
	if bashSpec == nil {
		t.Fatal("bash tool spec missing")
	}
	properties, ok := bashSpec.InputSchema["properties"].(map[string]interface{})
	if !ok {
		t.Fatalf("bash schema properties missing: %#v", bashSpec.InputSchema)
	}
	autoInstall, ok := properties["autoInstallMissingTools"].(map[string]interface{})
	if !ok {
		t.Fatalf("bash schema missing autoInstallMissingTools: %#v", properties)
	}
	if autoInstall["type"] != "boolean" {
		t.Fatalf("autoInstallMissingTools type = %v, want boolean", autoInstall["type"])
	}
}

// TestBuiltInFileToolSchemasAskForAbsolutePaths verifies the behavior covered by built in file
// tool schemas ask for absolute paths.
func TestBuiltInFileToolSchemasAskForAbsolutePaths(t *testing.T) {
	for _, spec := range mvpToolSpecs() {
		switch spec.Name {
		case "bash", "read_file", "write_file", "edit_file", "glob_search", "grep_search":
		default:
			continue
		}
		if !strings.Contains(strings.ToLower(spec.Description), "absolute") {
			t.Fatalf("%s description should mention absolute paths: %q", spec.Name, spec.Description)
		}
		properties, ok := spec.InputSchema["properties"].(map[string]interface{})
		if !ok {
			t.Fatalf("%s schema properties missing: %#v", spec.Name, spec.InputSchema)
		}
		field := "path"
		if spec.Name == "bash" {
			field = "command"
		}
		prop, ok := properties[field].(map[string]interface{})
		if !ok {
			t.Fatalf("%s schema missing %s property: %#v", spec.Name, field, properties)
		}
		description, _ := prop["description"].(string)
		if !strings.Contains(strings.ToLower(description), "absolute") {
			t.Fatalf("%s.%s description should mention absolute paths: %q", spec.Name, field, description)
		}
	}
}

// TestToolExecutorBashPassesStdinToCommand verifies the behavior covered by tool executor bash
// passes stdin to command.
func TestToolExecutorBashPassesStdinToCommand(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "bash", `{"command":"read value; printf stdin:%s \"$value\"","stdin":"from-user
","timeout":1000}`)
	if err != nil {
		t.Fatalf("bash tool execution with stdin failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "stdin:from-user" {
		t.Fatalf("stdout = %q; want stdin:from-user", stdout)
	}
}

// TestToolExecutorCmdRunsViaCmdExe verifies the Windows cmd built-in dispatches to cmd.exe.
func TestToolExecutorCmdRunsViaCmdExe(t *testing.T) {
	dir := t.TempDir()
	fakeCmd := filepath.Join(dir, "cmd.exe")
	if err := os.WriteFile(fakeCmd, []byte("#!/bin/sh\necho cmd:$*\n"), 0755); err != nil {
		t.Fatalf("write fake cmd.exe: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	executor := NewToolExecutor(dir).(*toolExecutor)
	executor.hostGOOS = "windows"
	out, err := executor.Execute(context.Background(), "cmd", `{"command":"echo ok"}`)
	if err != nil {
		t.Fatalf("cmd Execute error: %v", err)
	}
	if !strings.Contains(out, "cmd:/D /S /C echo ok") {
		t.Fatalf("cmd output = %s", out)
	}
}

func TestToolExecutorWindowsStatusReportsShellReadiness(t *testing.T) {
	executor := NewToolExecutor(t.TempDir()).(*toolExecutor)
	executor.hostGOOS = "windows"
	executor.SetWindowsTerminalBackend(&fakeWindowsTerminalBackend{})

	out, err := executor.Execute(context.Background(), "windows_status", `{}`)
	if err != nil {
		t.Fatalf("windows_status Execute error: %v", err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("windows_status output is not JSON: %v; output=%s", err, out)
	}
	if parsed["host_os"] != "windows" {
		t.Fatalf("host_os = %#v; want windows", parsed["host_os"])
	}
	commands, ok := parsed["commands"].(map[string]interface{})
	if !ok {
		t.Fatalf("commands = %#v; want object", parsed["commands"])
	}
	if _, ok := commands["cmd"]; !ok {
		t.Fatalf("commands missing cmd: %#v", commands)
	}
	provider, ok := parsed["windows_computer_use_provider"].(map[string]interface{})
	if !ok || provider["healthy"] != true {
		t.Fatalf("windows_computer_use_provider = %#v; want healthy provider", parsed["windows_computer_use_provider"])
	}
}

// TestToolExecutorBashIgnoresModelTimeout verifies the behavior covered by tool executor bash
// ignores model timeout.
func TestToolExecutorBashIgnoresModelTimeout(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	input, err := json.Marshal(map[string]interface{}{
		"command": `python3 -c 'import time; time.sleep(0.05); print("done", end="")'`,
		"timeout": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	output, err := exec.Execute(ctx, "bash", string(input))
	if err != nil {
		t.Fatalf("bash tool execution failed: %v; output=%s", err, output)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "done" {
		t.Fatalf("stdout = %q; want done", stdout)
	}
	if interrupted, _ := parsed["interrupted"].(bool); interrupted {
		t.Fatalf("bash should not be interrupted by model timeout: %s", output)
	}
	if reason, _ := parsed["returnCodeInterpretation"].(string); strings.Contains(reason, "timeout") {
		t.Fatalf("returnCodeInterpretation = %q; should not be timeout", reason)
	}
}

// TestToolExecutorBashIgnoresModelIdleTimeout verifies the behavior covered by tool executor
// bash ignores model idle timeout.
func TestToolExecutorBashIgnoresModelIdleTimeout(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	input, err := json.Marshal(map[string]interface{}{
		"command":       `python3 -c 'import time; time.sleep(0.05); print("idle-ok", end="")'`,
		"idleTimeoutMs": 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	output, err := exec.Execute(context.Background(), "bash", string(input))
	if err != nil {
		t.Fatalf("bash tool execution failed: %v; output=%s", err, output)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "idle-ok" {
		t.Fatalf("stdout = %q; want idle-ok", stdout)
	}
	if interrupted, _ := parsed["interrupted"].(bool); interrupted {
		t.Fatalf("bash should not be interrupted by model idle timeout: %s", output)
	}
}

// TestToolExecutorBashAppliesRuntimeTimeout verifies hung shell commands become
// terminal tool results even though model-supplied timeout fields are ignored.
func TestToolExecutorBashAppliesRuntimeTimeout(t *testing.T) {
	t.Setenv("TASTECODE_BASH_TOOL_TIMEOUT_SECONDS", "0.02")
	t.Setenv("TASTECODE_BASH_TOOL_IDLE_TIMEOUT_SECONDS", "1")
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "bash", `{"command":"python3 -c 'import time; time.sleep(5)'","timeout":100000}`)
	if err == nil {
		t.Fatalf("bash tool execution should report timeout; output=%s", output)
	}

	var parsed map[string]interface{}
	if jsonErr := json.Unmarshal([]byte(output), &parsed); jsonErr != nil {
		t.Fatalf("bash timeout output is not JSON: %v; output=%s", jsonErr, output)
	}
	if interrupted, _ := parsed["interrupted"].(bool); !interrupted {
		t.Fatalf("bash timeout should mark interrupted: %s", output)
	}
	if reason, _ := parsed["returnCodeInterpretation"].(string); reason != "timeout" {
		t.Fatalf("returnCodeInterpretation = %q; want timeout", reason)
	}
	if stderr, _ := parsed["stderr"].(string); !strings.Contains(stderr, "Command interrupted: timeout") {
		t.Fatalf("stderr = %q; want timeout marker", stderr)
	}
}

// TestToolExecutorBashIgnoresTimeoutForPipedRunResult verifies the behavior covered by tool
// executor bash ignores timeout for piped run result.
func TestToolExecutorBashIgnoresTimeoutForPipedRunResult(t *testing.T) {
	if _, err := osexec.LookPath("rg"); err != nil {
		t.Skip("rg is required for this regression test")
	}

	baseDir := t.TempDir()
	writeFile := func(path string, content string) {
		t.Helper()
		fullPath := filepath.Join(baseDir, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("create test directory for %s: %v", path, err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatalf("write test file %s: %v", path, err)
		}
	}
	writeFile("go/internal/webui/server.go", strings.Repeat("// filler\n", 120)+"type settingsDTO struct{}\nfunc handleSettings() {}\n")
	writeFile("go/internal/webui/server_test.go", "var settingsResponse = `ok`\n")
	writeFile("go/internal/config/types.go", "type Config struct { SettingsPath string }\n")

	exec := NewToolExecutor(baseDir)
	input, err := json.Marshal(map[string]interface{}{
		"command":       `rg -n "settingsDTO|handleSettings|SettingsPath|settingsResponse" go/internal/webui/server.go go/internal/webui/server_test.go go/internal/config/types.go | sed -n '1,220p' && sed -n '1,80p' go/internal/webui/server.go`,
		"timeout":       1,
		"idleTimeoutMs": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	output, err := exec.Execute(ctx, "bash", string(input))
	if err != nil {
		t.Fatalf("bash tool execution failed: %v; output=%s", err, output)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash output is not JSON: %v; output=%s", err, output)
	}
	stdout, _ := parsed["stdout"].(string)
	stderr, _ := parsed["stderr"].(string)
	for _, want := range []string{"settingsDTO", "handleSettings", "settingsResponse", "SettingsPath"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout missing %q; stdout=%q", want, stdout)
		}
	}
	if interrupted, _ := parsed["interrupted"].(bool); interrupted {
		t.Fatalf("bash should not be interrupted by model timeout fields: %s", output)
	}
	if reason, _ := parsed["returnCodeInterpretation"].(string); strings.Contains(reason, "timeout") {
		t.Fatalf("returnCodeInterpretation = %q; should not be timeout", reason)
	}
	if strings.Contains(stderr, "Command interrupted: timeout") {
		t.Fatalf("stderr should not contain timeout marker: %q", stderr)
	}
}

// TestBashBuiltinIgnoresModelTimeout verifies the behavior covered by bash builtin ignores
// model timeout.
func TestBashBuiltinIgnoresModelTimeout(t *testing.T) {
	input, err := json.Marshal(map[string]interface{}{
		"command": `python3 -c 'import time; time.sleep(0.05); print("builtin-ok", end="")'`,
		"timeout": 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	output, err := handleBashBuiltin(string(input))
	if err != nil {
		t.Fatalf("bash builtin execution failed: %v; output=%s", err, output)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("bash builtin output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "builtin-ok" {
		t.Fatalf("stdout = %q; want builtin-ok", stdout)
	}
	if interrupted, _ := parsed["interrupted"].(bool); interrupted {
		t.Fatalf("bash builtin should not be interrupted by model timeout: %s", output)
	}
}

// TestToolExecutorGrepSearchAcceptsJSONWithoutGlob verifies grep_search JSON calls do not
// fall back to the legacy newline parser that required a glob argument.
func TestToolExecutorGrepSearchAcceptsJSONWithoutGlob(t *testing.T) {
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "demo.go")
	if err := os.WriteFile(path, []byte("package demo\n\nfunc Target() {}\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	exec := NewToolExecutor(baseDir)
	input := fmt.Sprintf(`{"pattern":"Target","path":%q,"-n":"true","type":"go"}`, baseDir)
	output, err := exec.Execute(context.Background(), "grep_search", input)
	if err != nil {
		t.Fatalf("grep_search failed: %v; output=%s", err, output)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("grep_search output is not JSON: %v; output=%s", err, output)
	}
	if got, _ := parsed["numMatches"].(float64); got != 1 {
		t.Fatalf("numMatches = %v, want 1; output=%s", parsed["numMatches"], output)
	}
	files, _ := parsed["filenames"].([]interface{})
	if len(files) != 1 {
		t.Fatalf("filenames = %#v, want one file; output=%s", parsed["filenames"], output)
	}
	gotFile, _ := files[0].(string)
	gotEval, _ := filepath.EvalSymlinks(gotFile)
	wantEval, _ := filepath.EvalSymlinks(path)
	if gotEval != wantEval {
		t.Fatalf("filenames = %#v, want %q; output=%s", parsed["filenames"], path, output)
	}
}

// TestToolExecutorEditFileCoercesStringReplaceAllAndGuidesStaleSnippet verifies common model
// serialization mistakes are tolerated and stale old_string errors carry recovery guidance.
func TestToolExecutorEditFileCoercesStringReplaceAllAndGuidesStaleSnippet(t *testing.T) {
	baseDir := t.TempDir()
	path := filepath.Join(baseDir, "demo.txt")
	if err := os.WriteFile(path, []byte("one one\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	exec := NewToolExecutor(baseDir)
	input := fmt.Sprintf(`{"path":%q,"old_string":"one","new_string":"two","replace_all":"true"}`, path)
	if _, err := exec.Execute(context.Background(), "edit_file", input); err != nil {
		t.Fatalf("edit_file replace_all string failed: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(content) != "two two\n" {
		t.Fatalf("content = %q, want both occurrences replaced", content)
	}

	_, err = exec.Execute(context.Background(), "edit_file", fmt.Sprintf(`{"path":%q,"old_string":"missing","new_string":"x"}`, path))
	if err == nil {
		t.Fatal("expected stale snippet error")
	}
	if !strings.Contains(err.Error(), "re-read the file") {
		t.Fatalf("error missing recovery guidance: %v", err)
	}
}

// TestToolExecutorDiffStatToolNamesAreNonFatal verifies models that accidentally emit diff
// stat fields as tool names get actionable guidance rather than unknown-tool diagnostics.
func TestToolExecutorDiffStatToolNamesAreNonFatal(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	for _, name := range []string{"insertions", "deletions"} {
		out, err := exec.Execute(context.Background(), name, `{}`)
		if err != nil {
			t.Fatalf("%s returned error: %v", name, err)
		}
		if !strings.Contains(out, "not executable tools") {
			t.Fatalf("%s guidance missing from output: %s", name, out)
		}
	}
}
