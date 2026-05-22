package superpower

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, name, description, body string) {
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

func TestStoreListLoadRunSearch(t *testing.T) {
	root := t.TempDir()
	writeSkill(t, root, "using-superpowers", "Bootstrap Superpowers", "Use superpowers for every task.")
	writeSkill(t, root, "brainstorming", "Generate options", "Explore alternatives before coding.")

	store := NewStore(root)
	list, err := store.List(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(list))
	}

	brainstorming, err := store.Read("superpowers:brainstorming.md")
	if err != nil {
		t.Fatal(err)
	}
	if !brainstorming.RuntimeGated || brainstorming.Gate != "brainstorming_hard_gate" {
		t.Fatalf("expected brainstorming to be runtime gated: %+v", brainstorming)
	}
	if !strings.Contains(brainstorming.Content, "Explore alternatives") {
		t.Fatalf("expected loaded content, got %q", brainstorming.Content)
	}

	matches, err := store.Search("alternatives", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0].Name != "brainstorming" || matches[0].Preview == "" {
		t.Fatalf("unexpected search matches: %+v", matches)
	}

	run, err := store.Run("using-superpowers", "ship a feature")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(run.Prompt, "Task/context:\nship a feature") {
		t.Fatalf("expected run prompt to include args: %q", run.Prompt)
	}
}

func TestCleanNameRejectsTraversal(t *testing.T) {
	bad := []string{"", ".", "..", "../secret", "nested/name", `nested\\name`}
	for _, name := range bad {
		if clean, err := CleanName(name); err == nil {
			t.Fatalf("CleanName(%q) = %q, nil; want error", name, clean)
		}
	}
}

func TestTransformerWorkflow(t *testing.T) {
	workflow := TransformerWorkflow("  build   reliable MCP plugins  ")
	if workflow["requirement"] != "build reliable MCP plugins" {
		t.Fatalf("unexpected requirement: %+v", workflow["requirement"])
	}
	prompt, _ := workflow["prompt"].(string)
	if !strings.Contains(prompt, "Do not use GSD") || !strings.Contains(prompt, "Verification before completion") {
		t.Fatalf("unexpected prompt: %q", prompt)
	}
}

func TestStatus(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	status := store.Status()
	if status["source_type"] != "bundled" {
		t.Fatalf("unexpected status: %+v", status)
	}
	if !strings.Contains(status["skills_dir"].(string), filepath.Join("assets", "skills")) {
		t.Fatalf("unexpected skills_dir: %+v", status["skills_dir"])
	}
}
