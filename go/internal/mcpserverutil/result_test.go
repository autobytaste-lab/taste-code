package mcpserverutil

import (
	"errors"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestClampMaxResults(t *testing.T) {
	tests := []struct {
		name     string
		value    int
		fallback int
		want     int
	}{
		{name: "uses fallback for zero", value: 0, fallback: 12, want: 12},
		{name: "uses fallback for negative", value: -4, fallback: 7, want: 7},
		{name: "clamps invalid fallback to one", value: 0, fallback: 0, want: 1},
		{name: "keeps explicit value", value: 24, fallback: 10, want: 24},
		{name: "caps high values", value: 99, fallback: 10, want: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClampMaxResults(tt.value, tt.fallback); got != tt.want {
				t.Fatalf("ClampMaxResults(%d, %d) = %d, want %d", tt.value, tt.fallback, got, tt.want)
			}
		})
	}
}

func TestRedactSecrets(t *testing.T) {
	input := strings.Join([]string{
		`api_key="abc123"`,
		`token: ghp_secret`,
		`password = hunter2`,
		`{"clientSecret":"super-secret"}`,
	}, "\n")
	redacted := RedactSecrets(input)
	for _, leaked := range []string{"abc123", "ghp_secret", "hunter2", "super-secret"} {
		if strings.Contains(redacted, leaked) {
			t.Fatalf("RedactSecrets leaked %q in %q", leaked, redacted)
		}
	}
	if got := strings.Count(redacted, "[REDACTED]"); got != 4 {
		t.Fatalf("expected 4 redactions, got %d in %q", got, redacted)
	}
}

func TestJSONTextResultRedactsSecrets(t *testing.T) {
	result, err := JSONTextResult(map[string]any{
		"name":   "demo",
		"token":  "secret-token",
		"nested": map[string]any{"api_key": "nested-secret"},
	})
	if err != nil {
		t.Fatalf("JSONTextResult returned error: %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("expected successful result, got %+v", result)
	}
	text := firstTextContent(t, result)
	for _, leaked := range []string{"secret-token", "nested-secret"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("JSONTextResult leaked %q in %q", leaked, text)
		}
	}
	if !strings.Contains(text, `"name": "demo"`) || !strings.Contains(text, "[REDACTED]") {
		t.Fatalf("unexpected JSON result text: %q", text)
	}
}

func TestToolErrorResultRedactsSecrets(t *testing.T) {
	result, err := ToolErrorResult(errors.New(`request failed: token="secret-token"`))
	if err != nil {
		t.Fatalf("ToolErrorResult returned error: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("expected error result, got %+v", result)
	}
	text := firstTextContent(t, result)
	if strings.Contains(text, "secret-token") || !strings.Contains(text, "[REDACTED]") {
		t.Fatalf("unexpected redacted error text: %q", text)
	}
}

func firstTextContent(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) == 0 {
		t.Fatal("expected at least one content item")
	}
	text, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("expected text content, got %T", result.Content[0])
	}
	return text.Text
}
