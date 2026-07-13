// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// --- ExecuteREPL integration tests (require real interpreters) ---

func TestExecuteREPL_executesPythonCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "print(1 + 1)",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL: %v", err)
	}
	if out.Language != "python" {
		t.Errorf("language = %q; want python", out.Language)
	}
	if out.ExitCode != 0 {
		t.Errorf("exitCode = %d; want 0", out.ExitCode)
	}
	if !strings.Contains(out.Stdout, "2") {
		t.Errorf("stdout = %q; expected to contain '2'", out.Stdout)
	}
	if out.DurationMs <= 0 {
		t.Errorf("durationMs = %d; want > 0", out.DurationMs)
	}
}

// TestExecuteREPL_executesPythonAlias verifies the behavior covered by execute rep executes
// python alias.
func TestExecuteREPL_executesPythonAlias(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "py",
		Code:     "print('hello')",
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL with 'py' alias: %v", err)
	}
	if !strings.Contains(out.Stdout, "hello") {
		t.Errorf("stdout = %q; expected to contain 'hello'", out.Stdout)
	}
}

// TestExecuteREPL_executesJavaScriptCode verifies the behavior covered by execute rep executes
// java script code.
func TestExecuteREPL_executesJavaScriptCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "javascript",
		Code:      "console.log(3 + 4)",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL (node): %v", err)
	}
	if out.ExitCode != 0 {
		t.Errorf("exitCode = %d; want 0", out.ExitCode)
	}
	if !strings.Contains(out.Stdout, "7") {
		t.Errorf("stdout = %q; expected to contain '7'", out.Stdout)
	}
}

// TestExecuteREPL_executesJavaScriptAlias verifies the behavior covered by execute rep
// executes java script alias.
func TestExecuteREPL_executesJavaScriptAlias(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "js",
		Code:     "console.log('ok')",
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL with 'js' alias: %v", err)
	}
	if !strings.Contains(out.Stdout, "ok") {
		t.Errorf("stdout = %q; expected to contain 'ok'", out.Stdout)
	}
}

// TestExecuteREPL_executesBashCode verifies the behavior covered by execute rep executes bash code.
func TestExecuteREPL_executesBashCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "bash",
		Code:      "echo hello_world",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL (bash): %v", err)
	}
	if out.ExitCode != 0 {
		t.Errorf("exitCode = %d; want 0", out.ExitCode)
	}
	if !strings.Contains(out.Stdout, "hello_world") {
		t.Errorf("stdout = %q; expected to contain 'hello_world'", out.Stdout)
	}
}

// TestExecuteREPL_executesShellAlias verifies the behavior covered by execute rep executes
// shell alias.
func TestExecuteREPL_executesShellAlias(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "sh",
		Code:     "echo shell_works",
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL with 'sh' alias: %v", err)
	}
	if !strings.Contains(out.Stdout, "shell_works") {
		t.Errorf("stdout = %q; expected to contain 'shell_works'", out.Stdout)
	}
}

// --- Error cases (no interpreter required) ---

func TestExecuteREPL_emptyCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "python",
		Code:     "   ", // whitespace only
	}
	ctx := context.Background()

	_, err := ExecuteREPL(ctx, input)
	if err == nil {
		t.Fatal("expected error for empty code; got nil")
	}
	got := err.Error()
	if !strings.Contains(got, "code must not be empty") {
		t.Errorf("error = %q; expected 'code must not be empty'", got)
	}
}

// TestExecuteREPL_unsupportedLanguage verifies the behavior covered by execute rep unsupported
// language.
func TestExecuteREPL_unsupportedLanguage(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "ruby",
		Code:     "puts 1",
	}
	ctx := context.Background()

	_, err := ExecuteREPL(ctx, input)
	if err == nil {
		t.Fatal("expected error for unsupported language; got nil")
	}
	got := err.Error()
	if !strings.Contains(got, "unsupported REPL language: ruby") {
		t.Errorf("error = %q; expected 'unsupported REPL language: ruby'", got)
	}
}

// TestExecuteREPL_timeout verifies the behavior covered by execute rep timeout.
func TestExecuteREPL_timeout(t *testing.T) {
	t.Parallel()

	timeout := int64(10)
	input := ReplInput{
		Language:  "python",
		Code:      "import time; time.sleep(1)",
		TimeoutMs: &timeout,
	}
	ctx := context.Background()

	_, err := ExecuteREPL(ctx, input)
	if err == nil {
		t.Fatal("expected timeout error; got nil")
	}
	got := err.Error()
	if !strings.Contains(got, "REPL execution exceeded timeout of 10 ms") {
		t.Errorf("error = %q; expected 'REPL execution exceeded timeout of 10 ms'", got)
	}
}

// --- Non-zero exit code & stderr capture ---

func TestExecuteREPL_nonzeroExitCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "import sys; sys.exit(42)",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL: %v", err)
	}
	if out.ExitCode != 42 {
		t.Errorf("exitCode = %d; want 42", out.ExitCode)
	}
}

// TestExecuteREPL_capturesStderr verifies the behavior covered by execute rep captures stderr.
func TestExecuteREPL_capturesStderr(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "import sys; print('to stderr', file=sys.stderr)",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL: %v", err)
	}
	if !strings.Contains(out.Stderr, "to stderr") {
		t.Errorf("stderr = %q; expected to contain 'to stderr'", out.Stderr)
	}
	if strings.Contains(out.Stdout, "to stderr") {
		t.Errorf("stdout should NOT contain stderr output: stdout = %q", out.Stdout)
	}
}

// TestExecuteREPL_durationTracked verifies the behavior covered by execute rep duration tracked.
func TestExecuteREPL_durationTracked(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "import time; time.sleep(0.1); print('done')",
		TimeoutMs: ptrInt64(2000),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL: %v", err)
	}
	// Should be at least 100ms.
	if out.DurationMs < 90 {
		t.Errorf("durationMs = %d; expected >= 90 (code sleeps 100ms)", out.DurationMs)
	}
}

// TestExecuteREPL_noTimeout verifies the behavior covered by execute rep no timeout.
func TestExecuteREPL_noTimeout(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language: "python",
		Code:     "print('no timeout')",
		// TimeoutMs nil — no timeout.
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL: %v", err)
	}
	if !strings.Contains(out.Stdout, "no timeout") {
		t.Errorf("stdout = %q; expected to contain 'no timeout'", out.Stdout)
	}
}

// --- Language normalization (case-insensitive) ---

func TestExecuteREPL_caseInsensitiveLanguage(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"Python", "PYTHON", "Py", "pY"} {
		input := ReplInput{
			Language:  lang,
			Code:      "print('case-ok')",
			TimeoutMs: ptrInt64(500),
		}
		out, err := ExecuteREPL(context.Background(), input)
		if err != nil {
			t.Errorf("language %q failed: %v", lang, err)
			continue
		}
		if !strings.Contains(out.Stdout, "case-ok") {
			t.Errorf("language %q stdout = %q; expected 'case-ok'", lang, out.Stdout)
		}
	}
}

// TestExecuteREPL_whitespacePaddedLanguage verifies the behavior covered by execute rep
// whitespace padded language.
func TestExecuteREPL_whitespacePaddedLanguage(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "  python  ",
		Code:      "print('trimmed')",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL with padded language: %v", err)
	}
	if !strings.Contains(out.Stdout, "trimmed") {
		t.Errorf("stdout = %q; expected 'trimmed'", out.Stdout)
	}
}

// --- ReplOutput JSON serialization tests ---

func TestReplOutput_MarshalJSON(t *testing.T) {
	t.Parallel()

	out := &ReplOutput{
		Language:   "python",
		Stdout:     "hello\n",
		Stderr:     "warn: something\n",
		ExitCode:   0,
		DurationMs: 42,
	}

	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}

	got := string(raw)
	// Verify all keys use camelCase matching Rust serde.
	expectedKeys := []string{"language", "stdout", "stderr", "exitCode", "durationMs"}
	for _, k := range expectedKeys {
		if !strings.Contains(got, `"`+k+`":`) {
			t.Errorf("missing key %q in JSON: %s", k, got)
		}
	}

	// Verify values.
	var parsed map[string]interface{}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if parsed["language"] != "python" {
		t.Errorf("language = %v; want python", parsed["language"])
	}
	if parsed["exitCode"] != float64(0) { // JSON numbers are float64.
		t.Errorf("exitCode = %v; want 0", parsed["exitCode"])
	}
	if parsed["durationMs"] != float64(42) {
		t.Errorf("durationMs = %v; want 42", parsed["durationMs"])
	}
}

// TestReplOutput_ToJSON verifies the behavior covered by repl output to json.
func TestReplOutput_ToJSON(t *testing.T) {
	t.Parallel()

	out := &ReplOutput{
		Language:   "js",
		Stdout:     "7\n",
		ExitCode:   0,
		DurationMs: 15,
	}

	s, err := out.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	var parsed ReplOutput
	if err := json.Unmarshal([]byte(s), &parsed); err != nil {
		t.Fatalf("round-trip unmarshal: %v", err)
	}
	if parsed.Language != "js" || parsed.ExitCode != 0 {
		t.Errorf("round-trip mismatch: %+v", parsed)
	}
}

// --- resolveREPLRuntime tests (no interpreter needed) ---

func TestResolveREPLRuntime_python(t *testing.T) {
	t.Parallel()

	rt, err := resolveREPLRuntime("python")
	if err != nil {
		t.Fatalf("resolveREPLRuntime(python): %v", err)
	}
	if len(rt.args) != 1 || rt.args[0] != "-c" {
		t.Errorf("args = %v; want ['-c']", rt.args)
	}
	// program should be python3 or python.
	if rt.program != "python3" && rt.program != "python" {
		t.Errorf("program = %q; want python3 or python", rt.program)
	}
}

// TestResolveREPLRuntime_javascript verifies the behavior covered by resolve repl runtime javascript.
func TestResolveREPLRuntime_javascript(t *testing.T) {
	t.Parallel()

	rt, err := resolveREPLRuntime("javascript")
	if err != nil {
		t.Fatalf("resolveREPLRuntime(javascript): %v", err)
	}
	if rt.program != "node" {
		t.Errorf("program = %q; want node", rt.program)
	}
	if len(rt.args) != 1 || rt.args[0] != "-e" {
		t.Errorf("args = %v; want ['-e']", rt.args)
	}
}

// TestResolveREPLRuntime_bash verifies the behavior covered by resolve repl runtime bash.
func TestResolveREPLRuntime_bash(t *testing.T) {
	t.Parallel()

	rt, err := resolveREPLRuntime("bash")
	if err != nil {
		t.Fatalf("resolveREPLRuntime(bash): %v", err)
	}
	if rt.program != "bash" && rt.program != "sh" {
		t.Errorf("program = %q; want bash or sh", rt.program)
	}
	if len(rt.args) != 1 || rt.args[0] != "-lc" {
		t.Errorf("args = %v; want ['-lc']", rt.args)
	}
}

// TestResolveREPLRuntime_unsupported verifies the behavior covered by resolve repl runtime
// unsupported.
func TestResolveREPLRuntime_unsupported(t *testing.T) {
	t.Parallel()

	_, err := resolveREPLRuntime("ruby")
	if err == nil {
		t.Fatal("expected error for ruby; got nil")
	}
	if !strings.Contains(err.Error(), "unsupported REPL language: ruby") {
		t.Errorf("error = %q", err.Error())
	}
}

// TestResolveREPLRuntime_caseInsensitive verifies the behavior covered by resolve repl runtime
// case insensitive.
func TestResolveREPLRuntime_caseInsensitive(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"Python", "PYTHON", "Py", "JAVASCRIPT", "JS", "Bash", "SHELL"} {
		rt, err := resolveREPLRuntime(lang)
		if err != nil {
			t.Errorf("resolveREPLRuntime(%q) failed: %v", lang, err)
			continue
		}
		if rt.program == "" {
			t.Errorf("resolveREPLRuntime(%q) returned empty program", lang)
		}
	}
}

// --- detectFirstCommand tests ---

func TestDetectFirstCommand_findsBash(t *testing.T) {
	t.Parallel()

	got := detectFirstCommand([]string{"bash", "sh"})
	if got == "" {
		t.Error("detectFirstCommand([bash, sh]) returned empty; bash or sh should be available")
	}
}

// TestDetectFirstCommand_notFound verifies the behavior covered by detect first command not found.
func TestDetectFirstCommand_notFound(t *testing.T) {
	t.Parallel()

	got := detectFirstCommand([]string{"nonexistent_command_xyz", "also_doesnt_exist"})
	if got != "" {
		t.Errorf("detectFirstCommand returned %q; expected empty string", got)
	}
}

// --- Edge cases ---

func TestExecuteREPL_largeOutput(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "print('x' * 10000)", // ~10KB output.
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL large output: %v", err)
	}
	// Should contain ~10K 'x' chars.
	countX := strings.Count(out.Stdout, "x")
	if countX < 9500 {
		t.Errorf("large output truncated: got %d 'x'; expected ~10000", countX)
	}
}

// TestExecuteREPL_concurrentStdoutAndStderr verifies the behavior covered by execute rep
// concurrent stdout and stderr.
func TestExecuteREPL_concurrentStdoutAndStderr(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "import sys; print('stdout'); sys.stderr.write('stderr')",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL concurrent output: %v", err)
	}
	if !strings.Contains(out.Stdout, "stdout") {
		t.Errorf("missing stdout content: stdout = %q", out.Stdout)
	}
	if !strings.Contains(out.Stderr, "stderr") {
		t.Errorf("missing stderr content: stderr = %q", out.Stderr)
	}
}

// TestExecuteREPL_contextAlreadyCancelled verifies the behavior covered by execute rep context
// already cancelled.
func TestExecuteREPL_contextAlreadyCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel before calling.

	input := ReplInput{
		Language: "python",
		Code:     "print('should not run')",
	}

	_, err := ExecuteREPL(ctx, input)
	if err == nil {
		t.Fatal("expected error for cancelled context; got nil")
	}
}

// TestExecuteREPL_multilinePython verifies the behavior covered by execute rep multiline python.
func TestExecuteREPL_multilinePython(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "x = [1, 2, 3]\nprint(sum(x))",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL multiline: %v", err)
	}
	if !strings.Contains(out.Stdout, "6") {
		t.Errorf("stdout = %q; expected to contain '6'", out.Stdout)
	}
}

// TestExecuteREPL_multilineJavaScript verifies the behavior covered by execute rep multiline
// java script.
func TestExecuteREPL_multilineJavaScript(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "js",
		Code:      "const arr = [1, 2, 3];\nconsole.log(arr.reduce((a,b)=>a+b, 0));",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL multiline JS: %v", err)
	}
	if !strings.Contains(out.Stdout, "6") {
		t.Errorf("stdout = %q; expected to contain '6'", out.Stdout)
	}
}

// TestExecuteREPL_specialCharactersInCode verifies the behavior covered by execute rep special
// characters in code.
func TestExecuteREPL_specialCharactersInCode(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      `print("hello
world" + ' - "quotes"')`,
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL special chars: %v", err)
	}
	if !strings.Contains(out.Stdout, "hello") || !strings.Contains(out.Stdout, "world") {
		t.Errorf("stdout = %q; expected to contain 'hello' and 'world'", out.Stdout)
	}
}

// --- io.Copy path test ---

func TestExecuteREPL_ioCopyPath(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "python",
		Code:      "import sys; [sys.stdout.write(str(i)) for i in range(10)]",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL io.Copy path: %v", err)
	}
	// Output should be "0123456789".
	expected := "0123456789"
	if !strings.Contains(out.Stdout, expected) {
		t.Errorf("stdout = %q; expected to contain %q", out.Stdout, expected)
	}
}

// --- Helper ---

func ptrInt64(v int64) *int64 {
	return &v
}

// --- "node" language alias (gap fix) ---

func TestExecuteREPL_nodeAlias(t *testing.T) {
	t.Parallel()

	input := ReplInput{
		Language:  "node",
		Code:      "console.log('node-alias')",
		TimeoutMs: ptrInt64(500),
	}
	ctx := context.Background()

	out, err := ExecuteREPL(ctx, input)
	if err != nil {
		t.Fatalf("ExecuteREPL with 'node' alias: %v", err)
	}
	if !strings.Contains(out.Stdout, "node-alias") {
		t.Errorf("stdout = %q; expected to contain 'node-alias'", out.Stdout)
	}
}

// TestResolveREPLRuntime_nodeAlias verifies the behavior covered by resolve repl runtime node alias.
func TestResolveREPLRuntime_nodeAlias(t *testing.T) {
	t.Parallel()

	rt, err := resolveREPLRuntime("node")
	if err != nil {
		t.Fatalf("resolveREPLRuntime(node): %v", err)
	}
	if rt.program != "node" {
		t.Errorf("program = %q; want node", rt.program)
	}
	if len(rt.args) != 1 || rt.args[0] != "-e" {
		t.Errorf("args = %v; want ['-e']", rt.args)
	}
}
