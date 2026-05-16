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
		ChangedFiles: []string{"README.md", "docs/spec.md", "internal/app.go", "assets/logo.png", "https://example.com/report", "README.md", ""},
	})

	for _, want := range []string{"Turn summary", "bash", "4 files", "README.md", "spec.md", "+1 more"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered summary should contain %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "No file edits") {
		t.Fatalf("injected changed files should replace no-edit text:\n%s", rendered)
	}
	if strings.Contains(rendered, "app.go") {
		t.Fatalf("code files should not be shown as turn summary artifacts:\n%s", rendered)
	}
}

func TestRenderTurnSummaryHidesCodeOnlyChangedFiles(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
			BlockType: "tool_use",
			Name:      "edit_file",
			Input:     `{"path":"go/internal/tui/turn_summary.go"}`,
		}}}},
		ChangedFiles: []string{"lib/main.dart", "go/internal/tui/turn_summary.go", "src/app.ts"},
	})

	if !strings.Contains(rendered, "No file edits") {
		t.Fatalf("code-only changed files should not be shown as artifacts:\n%s", rendered)
	}
	for _, hidden := range []string{"main.dart", "turn_summary.go", "app.ts"} {
		if strings.Contains(rendered, hidden) {
			t.Fatalf("code file %q should be hidden from artifact display:\n%s", hidden, rendered)
		}
	}
}

func TestTurnSummaryArtifactPathFilter(t *testing.T) {
	visible := []string{
		"README.md",
		"docs/spec.yaml",
		"Documentation/guide.html",
		"assets/logo.PNG?cache=1",
		"https://example.com/report",
		"notes.txt",
		"outputs/render.MP4?download=1",
		".tastecode/videos/clip.webm#preview",
	}
	for _, path := range visible {
		if !isTurnSummaryArtifactPath(path) {
			t.Fatalf("%q should be displayed as an artifact", path)
		}
	}

	hidden := []string{
		"internal/app.go",
		"lib/src/main.dart",
		"src/app.tsx",
		"package.json",
		"pubspec.yaml",
	}
	for _, path := range hidden {
		if isTurnSummaryArtifactPath(path) {
			t.Fatalf("%q should be hidden from artifact display", path)
		}
	}
}

func TestRenderTurnSummaryFallsBackToToolChangedFiles(t *testing.T) {
	rendered := RenderTurnSummary(&MessageTurnSummary{
		AssistantMessages: []AssistantMessage{{Blocks: []ContentBlock{{
			BlockType: "tool_use",
			Name:      "write_file",
			Input:     `{"filePath":"docs/guide.md"}`,
		}}}},
	})

	for _, want := range []string{"1 file", "guide.md"} {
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
