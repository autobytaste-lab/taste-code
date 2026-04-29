package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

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

func TestToolExecutorREPLTimeoutMatchesRustError(t *testing.T) {
	exec := NewToolExecutor(t.TempDir())

	_, err := exec.Execute(context.Background(), "REPL", `{"language":"python","code":"import time; time.sleep(1)","timeout_ms":10}`)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "REPL execution exceeded timeout of 10 ms") {
		t.Fatalf("timeout error = %q", err.Error())
	}
}
