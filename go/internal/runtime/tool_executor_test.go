package runtime

import (
	"context"
	"fmt"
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
