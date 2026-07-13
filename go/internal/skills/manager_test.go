// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestManagerListResolveAndLoadProjectSkill verifies the behavior covered by manager list
// resolve and load project skill.
func TestManagerListResolveAndLoadProjectSkill(t *testing.T) {
	workspace := isolatedSkillWorkspace(t)
	writeSkill(t, filepath.Join(workspace, ".claude", "skills", "reviewer", "SKILL.md"), "Reviewer", "Reviews code", "Review instructions")

	manager := NewManager(workspace)
	items, err := manager.List()
	if err != nil {
		t.Fatalf("list skills: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("skills = %#v, want one project skill", items)
	}
	if items[0].Name != "Reviewer" || items[0].Slug != "reviewer" || !items[0].Project {
		t.Fatalf("unexpected skill metadata: %#v", items[0])
	}

	info, err := manager.Resolve("reviewer")
	if err != nil {
		t.Fatalf("resolve by slug: %v", err)
	}
	if info.Name != "Reviewer" {
		t.Fatalf("resolved skill = %#v", info)
	}

	loaded, err := manager.Load(LoadInput{Skill: "Reviewer", Args: "phase 1"})
	if err != nil {
		t.Fatalf("load by frontmatter name: %v", err)
	}
	if loaded.Skill != "Reviewer" || loaded.Description != "Reviews code" || loaded.Args != "phase 1" || !strings.Contains(loaded.Prompt, "Review instructions") {
		t.Fatalf("unexpected load output: %#v", loaded)
	}
}

// TestManagerListResolveAndLoadPluginSkill verifies plugin skill definitions under
// go/plugins are visible in the same catalog as project/user skills.
func TestManagerListResolveAndLoadPluginSkill(t *testing.T) {
	workspace := isolatedSkillWorkspace(t)
	writeSkill(t, filepath.Join(workspace, "go", "plugins", "codegraph-mcp", "skill.md"), "CodeGraph MCP", "Queries indexed repositories", "Use codegraph tools")

	manager := NewManager(workspace)
	items, err := manager.List()
	if err != nil {
		t.Fatalf("list skills: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("skills = %#v, want one plugin skill", items)
	}
	if items[0].Name != "CodeGraph MCP" || items[0].Slug != "codegraph-mcp" || !items[0].Project || items[0].Format != "plugin" || items[0].Origin != "plugin go/plugins" {
		t.Fatalf("unexpected plugin skill metadata: %#v", items[0])
	}

	info, err := manager.Resolve("codegraph-mcp")
	if err != nil {
		t.Fatalf("resolve plugin skill by slug: %v", err)
	}
	if filepath.Base(info.Path) != "skill.md" {
		t.Fatalf("resolved plugin skill path = %q", info.Path)
	}

	loaded, err := manager.Load(LoadInput{Skill: "CodeGraph MCP", Args: "repo query"})
	if err != nil {
		t.Fatalf("load plugin skill by frontmatter name: %v", err)
	}
	if loaded.Skill != "CodeGraph MCP" || loaded.Description != "Queries indexed repositories" || loaded.Args != "repo query" || !strings.Contains(loaded.Prompt, "Use codegraph tools") {
		t.Fatalf("unexpected plugin skill load output: %#v", loaded)
	}
}

// TestManagerDiscoversBundledPronunciationPluginSkill verifies the real bundled
// pronunciation plugin exposes a plugin-owned SKILL.md through skill discovery.
func TestManagerDiscoversBundledPronunciationPluginSkill(t *testing.T) {
	workspace := filepath.Clean(filepath.Join(repoRootFromTest(t), "workspace-placeholder"))
	manager := NewManager(workspace)
	info, err := manager.Resolve("pronunciation-mcp")
	if err != nil {
		t.Fatalf("resolve pronunciation-mcp plugin skill: %v", err)
	}
	if info.Name != "pronunciation-mcp" || info.Format != "plugin" || info.Origin != "plugin go/plugins" {
		t.Fatalf("unexpected pronunciation plugin skill metadata: %#v", info)
	}
	if filepath.Base(info.Path) != "SKILL.md" || !strings.Contains(info.Path, filepath.Join("go", "plugins", "pronunciation-mcp")) {
		t.Fatalf("unexpected pronunciation plugin skill path: %q", info.Path)
	}
}

func repoRootFromTest(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

// TestManagerInstallMarkdownAndRemoveProjectSkill verifies the behavior covered by manager
// install markdown and remove project skill.
func TestManagerInstallMarkdownAndRemoveProjectSkill(t *testing.T) {
	workspace := isolatedSkillWorkspace(t)
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "business.md")
	writeSkill(t, source, "Business Analysis", "Analyzes requirements", "Business instructions")

	manager := NewManager(workspace)
	installed, err := manager.Install(source, InstallOptions{})
	if err != nil {
		t.Fatalf("install markdown skill: %v", err)
	}
	if installed.Slug != "business-analysis" {
		t.Fatalf("installed slug = %q", installed.Slug)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".claude", "skills", "business-analysis", "SKILL.md")); err != nil {
		t.Fatalf("installed SKILL.md missing: %v", err)
	}

	if _, err := manager.Install(source, InstallOptions{}); err == nil {
		t.Fatal("second install without force should fail")
	}

	removed, err := manager.Remove("business-analysis")
	if err != nil {
		t.Fatalf("remove installed skill: %v", err)
	}
	if strings.TrimSpace(removed) == "" {
		t.Fatal("remove should return removed directory")
	}
	if _, err := os.Stat(removed); !os.IsNotExist(err) {
		t.Fatalf("removed directory still exists: %v", err)
	}
}

// TestExecuteCommandListShowLoadDoctor verifies the behavior covered by execute command list
// show load doctor.
func TestExecuteCommandListShowLoadDoctor(t *testing.T) {
	workspace := isolatedSkillWorkspace(t)
	writeSkill(t, filepath.Join(workspace, ".claude", "skills", "planner", "SKILL.md"), "Planner", "Plans work", "Plan instructions")

	list, err := ExecuteCommand("list", workspace)
	if err != nil {
		t.Fatalf("list command: %v", err)
	}
	if len(list.Skills) != 1 || !strings.Contains(RenderText(list), "Planner") {
		t.Fatalf("unexpected list output: %#v\n%s", list, RenderText(list))
	}

	show, err := ExecuteCommand("show planner", workspace)
	if err != nil {
		t.Fatalf("show command: %v", err)
	}
	if show.Skill == nil || show.Skill.Name != "Planner" || !strings.Contains(RenderText(show), "Plans work") {
		t.Fatalf("unexpected show output: %#v\n%s", show, RenderText(show))
	}

	load, err := ExecuteCommand("planner with args", workspace)
	if err != nil {
		t.Fatalf("implicit load command: %v", err)
	}
	if load.Load == nil || load.Load.Args != "with args" || !strings.Contains(RenderText(load), "Plan instructions") {
		t.Fatalf("unexpected load output: %#v\n%s", load, RenderText(load))
	}

	doctor, err := ExecuteCommand("doctor", workspace)
	if err != nil {
		t.Fatalf("doctor command: %v", err)
	}
	if doctor.Doctor == nil || doctor.Doctor.SkillCount != 1 {
		t.Fatalf("unexpected doctor output: %#v", doctor)
	}
}

// isolatedSkillWorkspace implements the isolated skill workspace operation.
func isolatedSkillWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", "")
	t.Setenv("TASTECODE_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("CODEX_HOME", filepath.Join(root, "codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, "claude-config"))
	return filepath.Join(home, "workspace")
}

// writeSkill implements the write skill operation.
func writeSkill(t *testing.T, path string, name string, description string, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir skill: %v", err)
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n\n" + body + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write skill: %v", err)
	}
}
