package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceCreateWritesTasteCodeSkill(t *testing.T) {
	root := t.TempDir()
	svc := NewService(root)

	entry, err := svc.Create(CreateRequest{
		Name:        "API Reviewer",
		Description: "Review API changes",
		Markdown:    "# API Reviewer\n\nCheck endpoints.",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}

	wantPath := filepath.Join(root, ".tastecode", "skills", "api-reviewer", "SKILL.md")
	if entry.Path != wantPath {
		t.Fatalf("entry path = %q, want %q", entry.Path, wantPath)
	}
	if !entry.Editable || entry.Source != "project" || entry.ReadOnly {
		t.Fatalf("entry mutability/source = editable %v readonly %v source %q", entry.Editable, entry.ReadOnly, entry.Source)
	}
	data, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read created file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "name: API Reviewer") || !strings.Contains(content, "# API Reviewer") {
		t.Fatalf("created content missing frontmatter/body:\n%s", content)
	}
}

func TestServiceCreateRejectsTraversalSlug(t *testing.T) {
	svc := NewService(t.TempDir())
	_, err := svc.Create(CreateRequest{Name: "../escape", Markdown: "# Escape"})
	if err == nil {
		t.Fatal("Create succeeded for traversal name")
	}
	if !strings.Contains(err.Error(), "safe skill name") {
		t.Fatalf("error = %v, want safe skill name", err)
	}
}
