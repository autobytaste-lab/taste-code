package tui

import (
	"strings"
	"testing"
)

func TestRenderTurnSummaryUsesInjectedChangedFiles(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
			BlockType: "tool_use",
			Name:      "bash",
			Input:     `{"command":"git commit"}`,
		}}}},
		ChangedFiles: []string{"README.md", "docs/spec.md", "README.md", ""},
	})

	for _, want := range []string{"Turn summary", "bash", "2 files", "README.md", "spec.md"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered summary should contain %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "No file edits") {
		t.Fatalf("injected changed files should replace no-edit text:\n%s", rendered)
	}
}

func TestRenderTurnSummaryFallsBackToToolChangedFiles(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
			BlockType: "tool_use",
			Name:      "write_file",
			Input:     `{"filePath":"internal/app.go"}`,
		}}}},
	})

	for _, want := range []string{"1 file", "app.go"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered summary should contain fallback changed file %q:\n%s", want, rendered)
		}
	}
}

func TestRenderTurnSummaryShowsTextOnlyAssistantSummary(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
			BlockType: "text",
			Text:      "Background task finished successfully.\n\nImplemented the worker changes and ran tests.",
		}}}},
	})

	for _, want := range []string{"Turn summary", "Assistant", "Background task finished successfully.", "No file edits", "Done"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered summary should contain %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "Tools") {
		t.Fatalf("text-only assistant summary should not render an empty tools row:\n%s", rendered)
	}
}

func TestRenderTurnSummaryIncludesAssistantSummaryWithTools(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{
			{BlockType: "text", Text: "I created a background task and will report back when it completes."},
			{BlockType: "tool_use", Name: "task_create", Input: `{"description":"run tests"}`},
		}}},
	})

	for _, want := range []string{"Assistant", "created a background task", "Tools", "task_create"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered summary should contain %q:\n%s", want, rendered)
		}
	}
}
