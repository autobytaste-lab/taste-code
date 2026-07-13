// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExecuteSkillUsesSharedProjectResolver verifies the behavior covered by execute skill
// uses shared project resolver.
func TestExecuteSkillUsesSharedProjectResolver(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("HOME", filepath.Join(workspace, "home"))
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(workspace, "config"))
	t.Setenv("CODEX_HOME", filepath.Join(workspace, "codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(workspace, "claude-config"))
	skillPath := filepath.Join(workspace, ".claude", "skills", "reviewer", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skillPath, []byte("---\nname: Reviewer\ndescription: Reviews code\n---\n\nReview the code.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	previous, _ := os.Getwd()
	if err := os.Chdir(workspace); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(previous)

	output, err := ExecuteSkill(SkillInput{Skill: "reviewer", Args: "phase 1"})
	if err != nil {
		t.Fatalf("execute skill: %v", err)
	}
	if output.Skill != "Reviewer" || output.Description != "Reviews code" || output.Args != "phase 1" || !strings.Contains(output.Prompt, "Review the code.") {
		t.Fatalf("unexpected skill output: %#v", output)
	}
}
