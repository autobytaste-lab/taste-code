// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package officeskills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	ServerName    = "office-skills-mcp"
	ServerCommand = "./bin/tastecode-office-skills-mcp"
)

var MCPToolNames = []string{
	"office_skill_guide",
	"office_skill_status",
	"office_skill_list",
	"office_skill_search",
	"office_skill_load",
	"office_skill_run",
}

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Content     string `json:"content,omitempty"`
}

type Store struct {
	Root string
}

func NewStore(root string) Store {
	if strings.TrimSpace(root) == "" {
		root = DiscoverPluginRoot()
	}
	return Store{Root: root}
}

func DiscoverPluginRoot() string {
	if root := strings.TrimSpace(os.Getenv("TASTECODE_PLUGIN_ROOT")); root != "" {
		return root
	}
	wd, _ := os.Getwd()
	candidates := []string{
		wd,
		filepath.Join(wd, "plugins", "officeskills"),
		filepath.Join(wd, "go", "plugins", "officeskills"),
	}
	for _, candidate := range candidates {
		if hasOfficeSkills(candidate) {
			return candidate
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, candidate := range []string{filepath.Dir(dir), filepath.Join(filepath.Dir(dir), "officeskills")} {
			if hasOfficeSkills(candidate) {
				return candidate
			}
		}
	}
	return wd
}

func hasOfficeSkills(root string) bool {
	if root == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(root, "assets", "skills"))
	return err == nil && info.IsDir()
}

func (s Store) skillsDir() string { return filepath.Join(s.Root, "assets", "skills") }

func (s Store) Guide() (string, error) {
	return "Office Skills MCP exposes bundled document, spreadsheet, presentation, Gmail, and inbox-triage skills. Use office_skill_tool for direct setup/status helpers, then list/search to discover skills, load to read one, and run to compose a task prompt with that skill.", nil
}

func (s Store) Status() (map[string]any, error) {
	skills, err := s.List(1000)
	state := "ready"
	if err != nil {
		state = "error"
	}
	res := map[string]any{
		"state":       state,
		"plugin_root": s.Root,
		"skills_dir":  s.skillsDir(),
		"skill_count": len(skills),
		"server":      ServerName,
		"command":     ServerCommand,
		"tools":       MCPToolNames,
	}
	if err != nil {
		res["error"] = err.Error()
	}
	return res, nil
}

func (s Store) List(max int) ([]Skill, error) {
	if max <= 0 {
		max = 20
	}
	entries, err := os.ReadDir(s.skillsDir())
	if err != nil {
		return nil, fmt.Errorf("read office skills directory %s: %w", s.skillsDir(), err)
	}
	skills := make([]Skill, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(s.skillsDir(), entry.Name(), "SKILL.md")
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		skills = append(skills, parseSkill(entry.Name(), path, string(content)))
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	if len(skills) > max {
		skills = skills[:max]
	}
	return skills, nil
}

func (s Store) Search(query string, max int) ([]Skill, error) {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return nil, fmt.Errorf("query is required")
	}
	skills, err := s.List(1000)
	if err != nil {
		return nil, err
	}
	matches := make([]Skill, 0)
	for _, skill := range skills {
		content, _ := os.ReadFile(skill.Path)
		haystack := strings.ToLower(skill.Name + "\n" + skill.Description + "\n" + string(content))
		if strings.Contains(haystack, query) {
			matches = append(matches, skill)
		}
	}
	if max <= 0 {
		max = 20
	}
	if len(matches) > max {
		matches = matches[:max]
	}
	return matches, nil
}

func (s Store) Load(name string) (Skill, error) {
	clean, err := safeName(name)
	if err != nil {
		return Skill{}, err
	}
	path := filepath.Join(s.skillsDir(), clean, "SKILL.md")
	content, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, fmt.Errorf("load office skill %s: %w", clean, err)
	}
	skill := parseSkill(clean, path, string(content))
	skill.Content = string(content)
	return skill, nil
}

func (s Store) Run(name, args string) (map[string]any, error) {
	skill, err := s.Load(name)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"skill":             skill.Name,
		"description":       skill.Description,
		"workflow_guidance": skill.Content,
		"args":              strings.TrimSpace(args),
		"prompt":            "Task/context:\n" + strings.TrimSpace(args),
		"message":           "Apply the bundled Office skill guidance to the requested task.",
	}, nil
}

func parseSkill(name, path, content string) Skill {
	desc := "Bundled Office skill."
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
		if line != "" && !strings.EqualFold(line, name) {
			desc = line
			break
		}
	}
	return Skill{Name: name, Description: desc, Path: path}
}

func safeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\\`) {
		return "", fmt.Errorf("invalid skill name: %s", name)
	}
	return name, nil
}
