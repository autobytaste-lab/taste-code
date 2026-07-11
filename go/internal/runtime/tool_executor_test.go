package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/autobytaste-lab/tastecode-go/internal/config"
	"github.com/autobytaste-lab/tastecode-go/internal/kvstore"
	mcppkg "github.com/autobytaste-lab/tastecode-go/internal/mcp"
	taskregistry "github.com/autobytaste-lab/tastecode-go/internal/registry"
	sessionpkg "github.com/autobytaste-lab/tastecode-go/internal/session"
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

	output, err := exec.Execute(context.Background(), "bash", `{"command":"read value; printf stdin:%s \"$value\"","stdin":"from-user\n","timeout":1000}`)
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

// TestToolExecutorTodoWritePersistsAndReturnsPreviousState verifies the behavior covered by
// tool executor todo write persists and returns previous state.
func TestToolExecutorTodoWritePersistsAndReturnsPreviousState(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	exec := NewToolExecutor(baseDir)

	first, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Add tool","activeForm":"Adding tool","status":"in_progress"},{"content":"Run tests","activeForm":"Running tests","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("first todo_write failed: %v", err)
	}

	var firstOutput map[string]interface{}
	if err := json.Unmarshal([]byte(first), &firstOutput); err != nil {
		t.Fatalf("first output is not JSON: %v; output=%s", err, first)
	}
	if oldTodos, _ := firstOutput["oldTodos"].([]interface{}); len(oldTodos) != 0 {
		t.Fatalf("oldTodos len = %d, want 0; output=%s", len(oldTodos), first)
	}
	if _, ok := firstOutput["old_todos"]; ok {
		t.Fatalf("todo_write should use Rust-compatible oldTodos key, got output=%s", first)
	}

	storePath := filepath.Join(baseDir, ".tastecode-todos.json")
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("legacy todo store should not be written when Badger is available; stat err=%v", err)
	}

	second, err := exec.Execute(context.Background(), "TodoWrite", `{"todos":[{"content":"Add tool","activeForm":"Adding tool","status":"completed"},{"content":"Run tests","activeForm":"Running tests","status":"completed"},{"content":"Verify","activeForm":"Verifying","status":"completed"}]}`)
	if err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	var secondOutput map[string]interface{}
	if err := json.Unmarshal([]byte(second), &secondOutput); err != nil {
		t.Fatalf("second output is not JSON: %v; output=%s", err, second)
	}
	if oldTodos, _ := secondOutput["oldTodos"].([]interface{}); len(oldTodos) != 2 {
		t.Fatalf("oldTodos len = %d, want 2; output=%s", len(oldTodos), second)
	}
	if newTodos, _ := secondOutput["newTodos"].([]interface{}); len(newTodos) != 3 {
		t.Fatalf("newTodos len = %d, want 3; output=%s", len(newTodos), second)
	}
	if _, ok := secondOutput["verificationNudgeNeeded"]; ok {
		t.Fatalf("verificationNudgeNeeded should be omitted when Verify is present; output=%s", second)
	}

	var persisted []todoItem
	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	data, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey(""))
	if err != nil || !found {
		t.Fatalf("read persisted todos from badger found=%v err=%v", found, err)
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted todo store is not JSON: %v; data=%s", err, data)
	}
	if len(persisted) != 3 {
		t.Fatalf("persisted todos len = %d, want 3; todos=%+v", len(persisted), persisted)
	}
}

// TestToolExecutorTodoWriteCanBeScopedToSession verifies the behavior covered by tool executor
// todo write can be scoped to session.
func TestToolExecutorTodoWriteCanBeScopedToSession(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerPathEnv, filepath.Join(t.TempDir(), "badger"))
	first := NewToolExecutor(baseDir).(*toolExecutor)
	second := NewToolExecutor(baseDir).(*toolExecutor)
	first.BindTodoSession(baseDir, "session-a", "")
	second.BindTodoSession(baseDir, "session-b", "")

	if _, err := first.Execute(context.Background(), "todo_write", `{"todos":[{"content":"First session task","activeForm":"Doing first","status":"in_progress"}]}`); err != nil {
		t.Fatalf("first todo_write failed: %v", err)
	}
	if _, err := second.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Second session task","activeForm":"Doing second","status":"in_progress"}]}`); err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	store, err := kvstore.Open(os.Getenv(runtimeBadgerPathEnv))
	if err != nil {
		t.Fatalf("open test kvstore: %v", err)
	}
	defer store.Close()
	firstData, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey("session-a"))
	if err != nil || !found {
		t.Fatalf("read first session todos from badger found=%v err=%v", found, err)
	}
	secondData, found, err := store.Get(kvstore.SessionTodosNamespace(baseDir), kvstore.SessionTodoKey("session-b"))
	if err != nil || !found {
		t.Fatalf("read second session todos from badger found=%v err=%v", found, err)
	}
	if strings.Contains(string(firstData), "Second session task") {
		t.Fatalf("first session store contains second session todo: %s", firstData)
	}
	if strings.Contains(string(secondData), "First session task") {
		t.Fatalf("second session store contains first session todo: %s", secondData)
	}
}

// TestToolExecutorTodoBindingPrefersSessionIDOverPath verifies the behavior covered by tool
// executor todo binding prefers session id over path.
func TestToolExecutorTodoBindingPrefersSessionIDOverPath(t *testing.T) {
	baseDir := t.TempDir()
	exec := NewToolExecutor(baseDir).(*toolExecutor)
	exec.BindTodoSession(baseDir, "session-id", filepath.Join(baseDir, ".tastecode", "sessions", "path-id.jsonl"))

	if exec.todoSessionPath != "" {
		t.Fatalf("todo session path = %q, want empty when logical session id exists", exec.todoSessionPath)
	}
	got, err := exec.todoStorePath()
	if err != nil {
		t.Fatalf("todoStorePath: %v", err)
	}
	want, err := sessionpkg.TodoStorePath(baseDir, "session-id", "")
	if err != nil {
		t.Fatalf("want path: %v", err)
	}
	if got != want {
		t.Fatalf("todo path = %q, want %q", got, want)
	}
}

// TestToolExecutorTodoWritePreservesOldIncompleteTodos verifies the behavior covered by tool
// executor todo write preserves old incomplete todos.
func TestToolExecutorTodoWritePreservesOldIncompleteTodos(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerDisableEnv, "1")
	exec := NewToolExecutor(baseDir)

	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Keep old","activeForm":"Keeping old","status":"in_progress"}]}`); err != nil {
		t.Fatalf("initial todo_write failed: %v", err)
	}
	output, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Add new","activeForm":"Adding new","status":"pending"}]}`)
	if err != nil {
		t.Fatalf("second todo_write failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("output is not JSON: %v; output=%s", err, output)
	}
	if oldTodos, _ := parsed["oldTodos"].([]interface{}); len(oldTodos) != 1 {
		t.Fatalf("oldTodos len = %d, want 1; output=%s", len(oldTodos), output)
	}
	if newTodos, _ := parsed["newTodos"].([]interface{}); len(newTodos) != 1 {
		t.Fatalf("newTodos len = %d, want 1; output=%s", len(newTodos), output)
	}

	var persisted []todoItem
	data, err := os.ReadFile(filepath.Join(baseDir, ".tastecode-todos.json"))
	if err != nil {
		t.Fatalf("read persisted todo store: %v", err)
	}
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted todo store is not JSON: %v; data=%s", err, data)
	}
	if len(persisted) != 2 {
		t.Fatalf("persisted todos len = %d, want 2; todos=%+v", len(persisted), persisted)
	}
	if persisted[0].Content != "Add new" || persisted[1].Content != "Keep old" {
		t.Fatalf("persisted merge order = %+v, want new todos followed by preserved old todos", persisted)
	}
}

// TestToolExecutorTodoWriteReplacesExistingTodoStatus verifies the behavior covered by tool
// executor todo write replaces existing todo status.
func TestToolExecutorTodoWriteReplacesExistingTodoStatus(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerDisableEnv, "1")
	exec := NewToolExecutor(baseDir)

	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"pending"}]}`); err != nil {
		t.Fatalf("initial todo_write failed: %v", err)
	}
	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"in_progress"}]}`); err != nil {
		t.Fatalf("in_progress todo_write failed: %v", err)
	}
	if _, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Update status","activeForm":"Updating status","status":"completed"}]}`); err != nil {
		t.Fatalf("completed todo_write failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(baseDir, ".tastecode-todos.json"))
	if err != nil {
		t.Fatalf("read persisted todo store: %v", err)
	}
	var persisted []todoItem
	if err := json.Unmarshal(data, &persisted); err != nil {
		t.Fatalf("persisted todo store is not JSON: %v; data=%s", err, data)
	}
	if len(persisted) != 1 {
		t.Fatalf("persisted todos len = %d, want 1; todos=%+v", len(persisted), persisted)
	}
	if persisted[0].Status != "completed" {
		t.Fatalf("persisted status = %q, want completed; todos=%+v", persisted[0].Status, persisted)
	}
}

// TestToolExecutorTodoWriteAcceptsSnakeCaseActiveForm verifies the behavior covered by tool
// executor todo write accepts snake case active form.
func TestToolExecutorTodoWriteAcceptsSnakeCaseActiveForm(t *testing.T) {
	baseDir := t.TempDir()
	t.Setenv(runtimeBadgerDisableEnv, "1")
	exec := NewToolExecutor(baseDir)

	output, err := exec.Execute(context.Background(), "todo_write", `{"todos":[{"content":"Port todos","active_form":"Porting todos","status":"in-progress"}]}`)
	if err != nil {
		t.Fatalf("todo_write with active_form failed: %v", err)
	}
	if !strings.Contains(output, `"activeForm":"Porting todos"`) || !strings.Contains(output, `"status":"in_progress"`) {
		t.Fatalf("output should normalize active_form and in-progress status: %s", output)
	}
	if _, err := os.Stat(filepath.Join(baseDir, ".tastecode-todos.json")); err != nil {
		t.Fatalf("expected persisted todo store: %v", err)
	}
}

// TestToolExecutorMcpUsesConfiguredManager verifies the behavior covered by tool executor mcp
// uses configured manager.
func TestToolExecutorMcpUsesConfiguredManager(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "github-mcp-server",
		Args:    []string{"stdio"},
	}}, 1, 1)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	listed, err := exec.Execute(context.Background(), "list_mcp_resources", `{}`)
	if err != nil {
		t.Fatalf("list_mcp_resources failed: %v", err)
	}
	if !strings.Contains(listed, `"github"`) || !strings.Contains(listed, `__list_tools`) {
		t.Fatalf("list_mcp_resources should expose configured server and discovery hint: %s", listed)
	}

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"github"}`)
	if err != nil {
		t.Fatalf("mcp_auth failed: %v", err)
	}
	if !strings.Contains(auth, `"status":"configured"`) {
		t.Fatalf("mcp_auth should report configured stdio auth: %s", auth)
	}

	authAlias, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"git"}`)
	if err != nil {
		t.Fatalf("mcp_auth git alias should resolve to github: %v", err)
	}
	if !strings.Contains(authAlias, `"server":"github"`) {
		t.Fatalf("mcp_auth git alias should report resolved github server: %s", authAlias)
	}
}

// TestToolExecutorMcpAuthReportsUnsupportedTransport verifies the behavior covered by tool
// executor mcp auth reports unsupported transport.
func TestToolExecutorMcpAuthReportsUnsupportedTransport(t *testing.T) {
	clientID := "client-123"
	callbackPort := uint16(8765)
	metadataURL := "https://auth.example.test/.well-known/oauth-authorization-server"
	manager := mcppkg.NewMcpServerManagerWithUnsupported(
		nil,
		[]mcppkg.UnsupportedMcpServer{{
			ServerName:   "remote",
			Transport:    "http",
			Reason:       "OAuth required before startup",
			AuthRequired: true,
			OAuth: &config.McpOAuthConfig{
				ClientID:              &clientID,
				CallbackPort:          &callbackPort,
				AuthServerMetadataURL: &metadataURL,
			},
		}},
		1,
		1,
	)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"remote"}`)
	if err != nil {
		t.Fatalf("mcp_auth unsupported transport failed: %v", err)
	}
	for _, want := range []string{`"server":"remote"`, `"status":"auth_required"`, `"transport":"http"`, `"auth_required":true`, "OAuth required", `"oauth"`, `"client_id":"client-123"`, `"redirect_uri":"http://localhost:8765/callback"`, `"auth_server_metadata_url":"https://auth.example.test/.well-known/oauth-authorization-server"`} {
		if !strings.Contains(auth, want) {
			t.Fatalf("mcp_auth unsupported output missing %q: %s", want, auth)
		}
	}
}

// TestToolExecutorMcpAuthReportsSupportedRemoteTransport verifies the behavior covered by tool
// executor mcp auth reports supported remote transport.
func TestToolExecutorMcpAuthReportsSupportedRemoteTransport(t *testing.T) {
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:      "remote",
		Transport: "http",
		URL:       "https://example.test/mcp",
	}}, 1, 1)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	auth, err := exec.Execute(context.Background(), "mcp_auth", `{"server":"remote"}`)
	if err != nil {
		t.Fatalf("mcp_auth supported remote transport failed: %v", err)
	}
	for _, want := range []string{`"server":"remote"`, `"status":"configured"`, `"transport":"http"`} {
		if !strings.Contains(auth, want) {
			t.Fatalf("mcp_auth supported remote output missing %q: %s", want, auth)
		}
	}
}

// TestToolExecutorMcpFallbackResolvesGitAlias verifies the behavior covered by tool executor
// mcp fallback resolves git alias.
func TestToolExecutorMcpFallbackResolvesGitAlias(t *testing.T) {
	defaultMcpRegistry = NewMcpToolRegistry()
	defaultMcpRegistry.RegisterServer(
		"github",
		McpConnected,
		[]McpToolInfo{{Name: "search_repositories"}},
		[]McpResourceInfo{{URI: "github://repo/example", Name: "Repo"}},
		nil,
	)
	exec := NewToolExecutor(t.TempDir())

	listed, err := exec.Execute(context.Background(), "list_mcp_resources", `{"server":"git"}`)
	if err != nil {
		t.Fatalf("list_mcp_resources should resolve git alias in fallback registry: %v", err)
	}
	if !strings.Contains(listed, `"server":"github"`) || !strings.Contains(listed, `"github://repo/example"`) {
		t.Fatalf("list_mcp_resources should report resolved github server: %s", listed)
	}
}

// TestToolExecutorMcpListToolsFailureUsesEmptyToolsAndStableFailedShape verifies the behavior
// covered by tool executor mcp list tools failure uses empty tools and stable failed shape.
func TestToolExecutorMcpListToolsFailureUsesEmptyToolsAndStableFailedShape(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "bad-mcp.py")
	if err := os.WriteFile(script, []byte(`#!/usr/bin/env python3
import sys
sys.stderr.write("github token missing\n")
sys.stderr.flush()
sys.exit(1)
`), 0755); err != nil {
		t.Fatalf("write bad mcp script: %v", err)
	}
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:    "github",
		Command: "python3",
		Args:    []string{script},
	}}, 1000, 1000)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"git","tool":"__list_tools"}`)
	if err != nil {
		t.Fatalf("mcp __list_tools should return degraded report, not error: %v", err)
	}
	if !strings.Contains(out, `"tools":[]`) {
		t.Fatalf("mcp __list_tools should render empty tools array, got: %s", out)
	}
	if !strings.Contains(out, `"server":"github"`) || !strings.Contains(out, `"phase":"initialize_handshake"`) || !strings.Contains(out, `"method":"initialize"`) {
		t.Fatalf("mcp __list_tools should render stable failed shape, got: %s", out)
	}
	if strings.Contains(out, `"tools":null`) || strings.Contains(out, `"ServerName"`) || strings.Contains(out, `"Error"`) || strings.Contains(out, `"Context"`) {
		t.Fatalf("mcp __list_tools should not expose null tools or Go field names, got: %s", out)
	}
}

// TestToolExecutorMcpApprovalPolicyAlwaysSkipsPrompt verifies the behavior covered by tool
// executor mcp approval policy always skips prompt.
func TestToolExecutorMcpApprovalPolicyAlwaysSkipsPrompt(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalAlways,
	}}, 1000, 1000)
	prompter := &countingMCPApprovalPrompter{allow: false}
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, prompter)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err != nil {
		t.Fatalf("mcp call with always approval should not prompt or fail: %v", err)
	}
	if !strings.Contains(out, "echo:hi") {
		t.Fatalf("unexpected mcp output: %s", out)
	}
	if prompter.calls != 0 {
		t.Fatalf("approval prompt calls = %d, want 0", prompter.calls)
	}
	if *callCount != 1 {
		t.Fatalf("tools/call count = %d, want 1", *callCount)
	}
}

// TestToolExecutorMcpToolCallDoesNotDiscoverUnrelatedServers verifies specific tool calls do
// not refresh every configured MCP server before dispatching to the requested server.
func TestToolExecutorMcpToolCallDoesNotDiscoverUnrelatedServers(t *testing.T) {
	docs, callCount := newRuntimeMCPApprovalTestServer(t)
	defer docs.Close()
	unrelatedCalls := 0
	unrelated := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode unrelated MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if req.Method == "initialize" || req.Method == "tools/list" {
			unrelatedCalls++
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(mcppkg.JsonRpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"tools":           []map[string]interface{}{},
			},
		}); err != nil {
			t.Fatalf("encode unrelated MCP response: %v", err)
		}
	}))
	defer unrelated.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{
		{Name: "docs", Transport: "http", URL: docs.URL},
		{Name: "slow-unrelated", Transport: "http", URL: unrelated.URL},
	}, 1000, 1000)
	exec := NewToolExecutorWithMCP(t.TempDir(), manager)

	out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err != nil {
		t.Fatalf("mcp call failed: %v", err)
	}
	if !strings.Contains(out, "echo:hi") {
		t.Fatalf("unexpected mcp output: %s", out)
	}
	if *callCount != 1 {
		t.Fatalf("tools/call count = %d, want 1", *callCount)
	}
	if unrelatedCalls != 0 {
		t.Fatalf("specific MCP call discovered unrelated server %d times", unrelatedCalls)
	}
}

// TestToolExecutorMcpApprovalPolicyOnceRequiresPrompt verifies the behavior covered by tool
// executor mcp approval policy once requires prompt.
func TestToolExecutorMcpApprovalPolicyOnceRequiresPrompt(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalOnce,
	}}, 1000, 1000)
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, nil)

	_, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
	if err == nil || !strings.Contains(err.Error(), "requires approval") {
		t.Fatalf("expected approval error, got %v", err)
	}
	if *callCount != 0 {
		t.Fatalf("tools/call should not run before approval, got %d calls", *callCount)
	}
}

// TestToolExecutorMcpApprovalPolicyOnceCachesGrant verifies the behavior covered by tool
// executor mcp approval policy once caches grant.
func TestToolExecutorMcpApprovalPolicyOnceCachesGrant(t *testing.T) {
	server, callCount := newRuntimeMCPApprovalTestServer(t)
	defer server.Close()
	manager := mcppkg.NewMcpServerManager([]mcppkg.ServerConfig{{
		Name:           "docs",
		Transport:      "http",
		URL:            server.URL,
		ProviderID:     "mcp:docs",
		DisplayName:    "Docs",
		ApprovalPolicy: config.MCPProviderApprovalOnce,
	}}, 1000, 1000)
	prompter := &countingMCPApprovalPrompter{allow: true}
	exec := NewToolExecutorWithMCPApproval(t.TempDir(), manager, prompter)

	for i := 0; i < 2; i++ {
		out, err := exec.Execute(context.Background(), "mcp", `{"server":"docs","tool":"echo","arguments":{"text":"hi"}}`)
		if err != nil {
			t.Fatalf("mcp call %d failed: %v", i, err)
		}
		if !strings.Contains(out, "echo:hi") {
			t.Fatalf("unexpected mcp output %d: %s", i, out)
		}
	}
	if prompter.calls != 1 {
		t.Fatalf("approval prompt calls = %d, want 1", prompter.calls)
	}
	if *callCount != 2 {
		t.Fatalf("tools/call count = %d, want 2", *callCount)
	}
}

// newRuntimeMCPApprovalTestServer implements the new runtime mcp approval test server operation.
func newRuntimeMCPApprovalTestServer(t *testing.T) (*httptest.Server, *int) {
	t.Helper()
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req mcppkg.JsonRpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode MCP request: %v", err)
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		response := func(result interface{}) {
			if err := json.NewEncoder(w).Encode(mcppkg.JsonRpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}); err != nil {
				t.Fatalf("encode MCP response: %v", err)
			}
		}
		switch req.Method {
		case "initialize":
			response(map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]interface{}{"tools": map[string]interface{}{}},
				"serverInfo":      map[string]interface{}{"name": "docs", "version": "1.0.0"},
			})
		case "tools/list":
			response(map[string]interface{}{
				"tools": []map[string]interface{}{
					{"name": "echo", "description": "Echo text"},
				},
			})
		case "tools/call":
			callCount++
			response(map[string]interface{}{
				"content": []map[string]interface{}{{"type": "text", "text": "echo:hi"}},
				"isError": false,
			})
		default:
			t.Fatalf("unexpected MCP method: %s", req.Method)
		}
	}))
	return server, &callCount
}

type countingMCPApprovalPrompter struct {
	allow bool
	calls int
}

// countingMCPApprovalPrompter.Decide implements the decide operation for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) Decide(req *PermissionRequest) PermissionPromptDecision {
	p.calls++
	if p.allow {
		return PromptAllow
	}
	return PromptDeny
}

// countingMCPApprovalPrompter.GetDeniedReason returns denied reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) GetDeniedReason() string { return "denied" }

// countingMCPApprovalPrompter.FormatDenyReason formats deny reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatDenyReason(toolName, ruleRaw string) string {
	return "denied"
}

// countingMCPApprovalPrompter.FormatHookDenied formats hook denied for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatHookDenied(toolName string) string {
	return "denied"
}

// countingMCPApprovalPrompter.FormatHookAskReason formats hook ask reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatHookAskReason(toolName string) string {
	return "ask"
}

// countingMCPApprovalPrompter.FormatAskReason formats ask reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatAskReason(toolName, ruleRaw string) string {
	return "ask"
}

// countingMCPApprovalPrompter.FormatEscalationReason formats escalation reason for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatEscalationReason(toolName, currentMode, requiredMode string) string {
	return "approval required"
}

// countingMCPApprovalPrompter.FormatDefaultDenied formats default denied for the
// countingMCPApprovalPrompter receiver.
func (p *countingMCPApprovalPrompter) FormatDefaultDenied(toolName, requiredMode, currentMode string) string {
	return "denied"
}

// TestQualifyMcpToolNamePreservesQualifiedNames verifies the behavior covered by qualify mcp
// tool name preserves qualified names.
func TestQualifyMcpToolNamePreservesQualifiedNames(t *testing.T) {
	if got := qualifyMcpToolName("github", "search"); got != "github::search" {
		t.Fatalf("raw tool qualification = %q", got)
	}
	if got := qualifyMcpToolName("github", "github::search"); got != "github::search" {
		t.Fatalf("double-colon qualified tool should be preserved, got %q", got)
	}
	if got := qualifyMcpToolName("github", "github/search"); got != "github/search" {
		t.Fatalf("slash qualified tool should be preserved, got %q", got)
	}
}

// TestToolExecutorTeamLifecycleMatchesRustShape verifies the behavior covered by tool executor
// team lifecycle matches rust shape.
func TestToolExecutorTeamLifecycleMatchesRustShape(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installStubAgentRunner(t)
	defaultTaskRegistry = taskregistry.NewTaskRegistry()
	defaultTeamRegistry = NewTeamRegistry()
	exec := NewToolExecutor(t.TempDir())

	createdRaw, err := exec.Execute(context.Background(), "TeamCreate", `{"name":"ship","tasks":[{"task_id":"task-a"},{"task_id":"task-b"},{"prompt":"missing id"}]}`)
	if err != nil {
		t.Fatalf("team create failed: %v", err)
	}
	var created map[string]interface{}
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatalf("team create output is not JSON: %v; output=%s", err, createdRaw)
	}
	teamID, _ := created["team_id"].(string)
	if teamID == "" {
		t.Fatalf("team_id missing: %s", createdRaw)
	}
	if created["name"] != "ship" {
		t.Fatalf("name = %v; want ship", created["name"])
	}
	if created["task_count"] != float64(3) {
		t.Fatalf("task_count = %v; want 3; output=%s", created["task_count"], createdRaw)
	}
	if created["status"] != "running" {
		t.Fatalf("status = %v; want running", created["status"])
	}
	if created["agent_count"] != float64(1) {
		t.Fatalf("agent_count = %v; want 1; output=%s", created["agent_count"], createdRaw)
	}

	listRaw, err := exec.Execute(context.Background(), "TeamList", `{}`)
	if err != nil {
		t.Fatalf("team list failed: %v", err)
	}
	if !strings.Contains(listRaw, teamID) || !strings.Contains(listRaw, `"count":1`) {
		t.Fatalf("team list should include created team: %s", listRaw)
	}

	deletedRaw, err := exec.Execute(context.Background(), "TeamDelete", fmt.Sprintf(`{"team_id":%q}`, teamID))
	if err != nil {
		t.Fatalf("team delete failed: %v", err)
	}
	var deleted map[string]interface{}
	if err := json.Unmarshal([]byte(deletedRaw), &deleted); err != nil {
		t.Fatalf("team delete output is not JSON: %v; output=%s", err, deletedRaw)
	}
	if deleted["team_id"] != teamID || deleted["status"] != "deleted" || deleted["message"] != "Team deleted" {
		t.Fatalf("unexpected team delete output: %s", deletedRaw)
	}
}

// TestToolExecutorCronLifecycleMatchesRustShape verifies the behavior covered by tool executor
// cron lifecycle matches rust shape.
func TestToolExecutorCronLifecycleMatchesRustShape(t *testing.T) {
	defaultCronRegistry = NewCronScheduleRegistry()
	exec := NewToolExecutor(t.TempDir())

	createdRaw, err := exec.Execute(context.Background(), "CronCreate", `{"schedule":"1h","prompt":"check status","description":"hourly check"}`)
	if err != nil {
		t.Fatalf("cron create failed: %v", err)
	}
	var created map[string]interface{}
	if err := json.Unmarshal([]byte(createdRaw), &created); err != nil {
		t.Fatalf("cron create output is not JSON: %v; output=%s", err, createdRaw)
	}
	cronID, _ := created["cron_id"].(string)
	if cronID == "" {
		t.Fatalf("cron_id missing: %s", createdRaw)
	}
	if created["schedule"] != "1h" || created["prompt"] != "check status" || created["enabled"] != true {
		t.Fatalf("unexpected cron create output: %s", createdRaw)
	}

	listRaw, err := exec.Execute(context.Background(), "CronList", `{}`)
	if err != nil {
		t.Fatalf("cron list failed: %v", err)
	}
	var list map[string]interface{}
	if err := json.Unmarshal([]byte(listRaw), &list); err != nil {
		t.Fatalf("cron list output is not JSON: %v; output=%s", err, listRaw)
	}
	if list["count"] != float64(1) {
		t.Fatalf("cron list count = %v; want 1; output=%s", list["count"], listRaw)
	}

	deletedRaw, err := exec.Execute(context.Background(), "CronDelete", fmt.Sprintf(`{"cron_id":%q}`, cronID))
	if err != nil {
		t.Fatalf("cron delete failed: %v", err)
	}
	var deleted map[string]interface{}
	if err := json.Unmarshal([]byte(deletedRaw), &deleted); err != nil {
		t.Fatalf("cron delete output is not JSON: %v; output=%s", err, deletedRaw)
	}
	if deleted["cron_id"] != cronID || deleted["status"] != "deleted" || deleted["message"] != "Cron entry removed" {
		t.Fatalf("unexpected cron delete output: %s", deletedRaw)
	}
}

// TestToolExecutorREPLUsesRustCompatibleSchema verifies the behavior covered by tool executor
// repl uses rust compatible schema.
func TestToolExecutorREPLUsesRustCompatibleSchema(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "REPL", `{"language":"python","code":"print(1 + 1)","timeout_ms":500}`)
	if err != nil {
		t.Fatalf("REPL tool execution failed: %v", err)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("REPL output is not JSON: %v", err)
	}

	for _, key := range []string{"language", "stdout", "stderr", "exitCode", "durationMs"} {
		if _, ok := parsed[key]; !ok {
			t.Fatalf("REPL output missing Rust-compatible key %q: %s", key, output)
		}
	}
	if _, ok := parsed["exit_code"]; ok {
		t.Fatalf("REPL output should not use snake_case exit_code: %s", output)
	}
	if _, ok := parsed["duration_ms"]; ok {
		t.Fatalf("REPL output should not use snake_case duration_ms: %s", output)
	}
	if parsed["exitCode"] != float64(0) {
		t.Fatalf("exitCode = %v; want 0", parsed["exitCode"])
	}
	if !strings.Contains(parsed["stdout"].(string), "2") {
		t.Fatalf("stdout = %q; want to contain 2", parsed["stdout"])
	}
}

// TestToolExecutorREPLIgnoresModelTimeout verifies the behavior covered by tool executor repl
// ignores model timeout.
func TestToolExecutorREPLIgnoresModelTimeout(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	output, err := exec.Execute(context.Background(), "REPL", `{"language":"python","code":"import time; time.sleep(0.05); print(\"repl-ok\", end=\"\")","timeout_ms":1}`)
	if err != nil {
		t.Fatalf("REPL tool execution should ignore model timeout: %v", err)
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("REPL output is not JSON: %v; output=%s", err, output)
	}
	if stdout, _ := parsed["stdout"].(string); stdout != "repl-ok" {
		t.Fatalf("stdout = %q; want repl-ok", stdout)
	}
}

// TestToolExecutorAskUserQuestionUsesInjectedHandler verifies the behavior covered by tool
// executor ask user question uses injected handler.
func TestToolExecutorAskUserQuestionUsesInjectedHandler(t *testing.T) {
	exec := NewToolExecutorWithAskUserQuestion(t.TempDir(), func(ctx context.Context, input string) (string, error) {
		if input != `{"question":"Pick","options":["a","b"]}` {
			t.Fatalf("input = %q", input)
		}
		return `{"question":"Pick","answer":"b","status":"answered"}`, nil
	})

	output, err := exec.Execute(context.Background(), "ask_user_question", `{"question":"Pick","options":["a","b"]}`)
	if err != nil {
		t.Fatalf("Execute ask_user_question: %v", err)
	}
	if !strings.Contains(output, `"answer":"b"`) {
		t.Fatalf("output = %q, want injected answer", output)
	}
}

// nonExecutingProbeInput implements the non executing probe input operation.
func nonExecutingProbeInput(toolName string, roots ...string) string {
	root := ""
	if len(roots) > 0 {
		root = roots[0]
	}
	kgInput := func(fields string) string {
		if strings.TrimSpace(root) == "" {
			if strings.TrimSpace(fields) == "" {
				return `{}`
			}
			return "{" + fields + "}"
		}
		if strings.TrimSpace(fields) == "" {
			return fmt.Sprintf(`{"cwd":%q}`, root)
		}
		return fmt.Sprintf(`{"cwd":%q,%s}`, root, fields)
	}
	switch toolName {
	case "bash", "web_fetch":
		return ""
	case "read_file":
		return `{}`
	case "write_file":
		return `{}`
	case "edit_file":
		return `{}`
	case "glob_search":
		return `{}`
	case "grep_search":
		return `{}`
	case "rg":
		return `{}`
	case "web_search":
		return `{}`
	case "todo_write":
		return `{}`
	case "skill":
		return `{}`
	case "agent":
		return `{}`
	case "automation":
		return `{"action":"status","run_id":"probe"}`
	case "railway":
		return `{"action":"status"}`
	case "video":
		return `{"action":"status"}`
	case "tool_search":
		return `{}`
	case "codebase_explore":
		return kgInput(`"max_files":1`)
	case "knowledge_graph_build":
		return kgInput("")
	case "knowledge_graph_update":
		return kgInput("")
	case "knowledge_graph_status":
		return kgInput("")
	case "knowledge_graph_search":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_query":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_impact":
		return kgInput("")
	case "knowledge_graph_review_context":
		return kgInput("")
	case "knowledge_graph_related_context":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_architecture":
		return kgInput("")
	case "knowledge_graph_embed":
		return kgInput("")
	case "knowledge_graph_semantic_search":
		return kgInput(`"query":"probe"`)
	case "knowledge_graph_export":
		return kgInput("")
	case "knowledge_graph_multi_search":
		if strings.TrimSpace(root) == "" {
			return `{"roots":["."],"query":"probe"}`
		}
		return fmt.Sprintf(`{"roots":[%q],"query":"probe"}`, root)
	case "knowledge_graph_mcp_manifest":
		return kgInput("")
	case "notebook_edit":
		return `{}`
	case "sleep":
		return `{}`
	case "send_user_message":
		return `{}`
	case "config":
		return `{}`
	case "enter_plan_mode":
		return `{}`
	case "exit_plan_mode":
		return `{}`
	case "structured_output":
		return `{}`
	case "repl":
		return `{}`
	case "powershell":
		return `{}`
	case "cmd":
		return `{}`
	case "ask_user_question":
		return `{}`
	case "task_create":
		return ``
	case "run_task_packet":
		return `{}`
	case "task_get":
		return `{}`
	case "task_list":
		return `{}`
	case "task_stop":
		return `{}`
	case "task_update":
		return `{}`
	case "task_output":
		return `{}`
	case "worker_create":
		return `{}`
	case "worker_get":
		return `{}`
	case "worker_observe":
		return `{}`
	case "worker_resolve_trust":
		return `{}`
	case "worker_await_ready":
		return `{}`
	case "worker_send_prompt":
		return `{}`
	case "worker_restart":
		return `{}`
	case "worker_terminate":
		return `{}`
	case "worker_observe_completion":
		return `{}`
	case "team_create":
		return `{}`
	case "team_list":
		return `{}`
	case "team_get":
		return `{}`
	case "team_delete":
		return `{}`
	case "team_orchestrate":
		return `{}`
	case "team_cleanup":
		return `{}`
	case "cron_create":
		return `{}`
	case "cron_delete":
		return `{}`
	case "cron_list":
		return `{}`
	case "lsp":
		return `{}`
	case "list_mcp_resources":
		return `{}`
	case "read_mcp_resource":
		return `{}`
	case "mcp_auth":
		return `{}`
	case "remote_trigger":
		return `{}`
	case "mcp":
		return `{}`
	case "testing_permission":
		return `{}`
	default:
		return `{}`
	}
}

// rustToolNameAliases implements the rust tool name aliases operation.
func rustToolNameAliases() map[string]string {
	return map[string]string{
		"bash":                         "bash",
		"read_file":                    "read_file",
		"write_file":                   "write_file",
		"edit_file":                    "edit_file",
		"glob_search":                  "glob_search",
		"grep_search":                  "grep_search",
		"rg":                           "rg",
		"WebFetch":                     "web_fetch",
		"WebSearch":                    "web_search",
		"TodoWrite":                    "todo_write",
		"Skill":                        "skill",
		"Agent":                        "agent",
		"Railway":                      "railway",
		"Video":                        "video",
		"ToolSearch":                   "tool_search",
		"CodebaseExplore":              "codebase_explore",
		"ModelRegistryStatus":          "model_registry_status",
		"ModelRoutePreview":            "model_route_preview",
		"KnowledgeGraphBuild":          "knowledge_graph_build",
		"KnowledgeGraphUpdate":         "knowledge_graph_update",
		"KnowledgeGraphStatus":         "knowledge_graph_status",
		"KnowledgeGraphSearch":         "knowledge_graph_search",
		"KnowledgeGraphQuery":          "knowledge_graph_query",
		"KnowledgeGraphImpact":         "knowledge_graph_impact",
		"KnowledgeGraphReviewContext":  "knowledge_graph_review_context",
		"KnowledgeGraphRelatedContext": "knowledge_graph_related_context",
		"KnowledgeGraphArchitecture":   "knowledge_graph_architecture",
		"KnowledgeGraphEmbed":          "knowledge_graph_embed",
		"KnowledgeGraphSemanticSearch": "knowledge_graph_semantic_search",
		"KnowledgeGraphExport":         "knowledge_graph_export",
		"KnowledgeGraphMultiSearch":    "knowledge_graph_multi_search",
		"KnowledgeGraphMCPManifest":    "knowledge_graph_mcp_manifest",
		"NotebookEdit":                 "notebook_edit",
		"Sleep":                        "sleep",
		"SendUserMessage":              "send_user_message",
		"Brief":                        "send_user_message",
		"Config":                       "config",
		"EnterPlanMode":                "enter_plan_mode",
		"ExitPlanMode":                 "exit_plan_mode",
		"StructuredOutput":             "structured_output",
		"REPL":                         "repl",
		"PowerShell":                   "powershell",
		"CMD":                          "cmd",
		"AskUserQuestion":              "ask_user_question",
		"TaskCreate":                   "task_create",
		"RunTaskPacket":                "run_task_packet",
		"TaskGet":                      "task_get",
		"TaskList":                     "task_list",
		"TaskStop":                     "task_stop",
		"TaskUpdate":                   "task_update",
		"TaskOutput":                   "task_output",
		"WorkerCreate":                 "worker_create",
		"WorkerGet":                    "worker_get",
		"WorkerObserve":                "worker_observe",
		"WorkerResolveTrust":           "worker_resolve_trust",
		"WorkerAwaitReady":             "worker_await_ready",
		"WorkerSendPrompt":             "worker_send_prompt",
		"WorkerRestart":                "worker_restart",
		"WorkerTerminate":              "worker_terminate",
		"WorkerObserveCompletion":      "worker_observe_completion",
		"TeamCreate":                   "team_create",
		"TeamList":                     "team_list",
		"TeamGet":                      "team_get",
		"TeamStatus":                   "team_get",
		"TeamDelete":                   "team_delete",
		"TeamOrchestrate":              "team_orchestrate",
		"TeamCleanup":                  "team_cleanup",
		"CronCreate":                   "cron_create",
		"CronDelete":                   "cron_delete",
		"CronList":                     "cron_list",
		"LSP":                          "lsp",
		"ListMcpResources":             "list_mcp_resources",
		"ReadMcpResource":              "read_mcp_resource",
		"McpAuth":                      "mcp_auth",
		"RemoteTrigger":                "remote_trigger",
		"MCP":                          "mcp",
		"TestingPermission":            "testing_permission",
	}
}

// TestRailwayMCPConfigAction verifies the behavior covered by railway mcp config action.
func TestRailwayMCPConfigAction(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())
	output, err := exec.Execute(context.Background(), "railway", `{"action":"mcp_config","server_name":"railway"}`)
	if err != nil {
		t.Fatalf("railway mcp_config: %v", err)
	}
	var got struct {
		ServerName string                            `json:"server_name"`
		MCPServers map[string]map[string]interface{} `json:"mcpServers"`
		AuthModes  []string                          `json:"auth_modes"`
		NextSteps  []string                          `json:"next_steps"`
	}
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("decode output: %v\n%s", err, output)
	}
	if got.ServerName != "railway" {
		t.Fatalf("server_name = %q, want railway", got.ServerName)
	}
	server := got.MCPServers["railway"]
	if server == nil {
		t.Fatalf("missing railway server in %#v", got.MCPServers)
	}
	if server["type"] != "stdio" || server["command"] != "npx" {
		t.Fatalf("unexpected server config: %#v", server)
	}
	args, ok := server["args"].([]interface{})
	if !ok || len(args) != 2 || args[0] != "-y" || args[1] != "@railway/mcp-server" {
		t.Fatalf("args = %#v, want [-y @railway/mcp-server]", server["args"])
	}
	if len(got.AuthModes) == 0 || len(got.NextSteps) == 0 {
		t.Fatalf("expected auth guidance and next steps: %#v", got)
	}
}

// TestAutoByTasteGateBlocksImplementationTool verifies the behavior covered by AutoByTaste gate
// blocks implementation tool.
func TestAutoByTasteGateBlocksImplementationTool(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`)
	if !result.Blocked {
		t.Fatalf("write_file should be blocked")
	}
}

// TestAutoByTasteGateAllowsImplementationToolInDangerFullAccess verifies the behavior covered
// by AutoByTaste gate allows implementation tool in danger full access.
func TestAutoByTasteGateAllowsImplementationToolInDangerFullAccess(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"internal/runtime/foo.go","content":"package runtime"}`, PermissionDangerFull)
	if result.Blocked {
		t.Fatalf("write_file should be allowed in danger full access: %+v", result)
	}
}

// TestAutoByTasteGateAllowsSpecWrite verifies the behavior covered by AutoByTaste gate allows
// spec write.
func TestAutoByTasteGateAllowsSpecWrite(t *testing.T) {
	state := NewBundledBrainstormingAutoByTastetate()
	result := state.CheckToolAllowed("write_file", `{"path":"docs/AutoByTaste/specs/2026-05-08-demo-design.md","content":"# Demo"}`)
	if result.Blocked {
		t.Fatalf("spec write should be allowed: %+v", result)
	}
}
