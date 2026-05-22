package officeskills

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestListHandlerReturnsBoundedJSONResult(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 55; i++ {
		writeOfficeSkill(t, root, "skill-"+twoDigit(i), "Skill description", "Skill body")
	}

	result, err := listHandler(NewStore(root))(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"max_results": float64(99)}}})
	if err != nil {
		t.Fatalf("listHandler returned error: %v", err)
	}
	if result == nil || result.IsError {
		t.Fatalf("expected successful result, got %+v", result)
	}
	var payload struct {
		OK     bool           `json:"ok"`
		Skills []SkillSummary `json:"skills"`
	}
	decodeToolJSON(t, result, &payload)
	if !payload.OK {
		t.Fatalf("expected ok payload: %+v", payload)
	}
	if len(payload.Skills) != 50 {
		t.Fatalf("expected max_results to clamp to 50, got %d", len(payload.Skills))
	}
}

func TestLoadHandlerRedactsSecretLikeErrors(t *testing.T) {
	result, err := loadHandler(NewStore(t.TempDir()))(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Arguments: map[string]any{"name": `token="secret-token"`}}})
	if err != nil {
		t.Fatalf("loadHandler returned transport error: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("expected tool error result, got %+v", result)
	}
	text := toolText(t, result)
	if strings.Contains(text, "secret-token") || !strings.Contains(text, "[REDACTED]") {
		t.Fatalf("expected redacted tool error, got %q", text)
	}
}

func writeOfficeSkill(t *testing.T, root, name, description, body string) {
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

func twoDigit(value int) string {
	if value < 10 {
		return "0" + string(rune('0'+value))
	}
	return string(rune('0'+(value/10))) + string(rune('0'+(value%10)))
}

func decodeToolJSON(t *testing.T, result *mcp.CallToolResult, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(toolText(t, result)), target); err != nil {
		t.Fatalf("decode tool JSON: %v", err)
	}
}

func toolText(t *testing.T, result *mcp.CallToolResult) string {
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

func TestGuideMentionsRenamedDirectTool(t *testing.T) {
	root := t.TempDir()
	writeOfficeSkill(t, root, "documents", "Documents", "Document body")
	guide, err := NewStore(root).Guide()
	if err != nil {
		t.Fatalf("Guide returned error: %v", err)
	}
	if !strings.Contains(guide, "office_skill_tool") {
		t.Fatalf("guide should mention office_skill_tool, got %q", guide)
	}
}
