// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package skills provides shared discovery, loading, and management for
// project and user skill definitions.
package skills

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Skill describes one discovered skill definition.
type Skill struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
	Path        string `json:"path"`
	Root        string `json:"root"`
	Origin      string `json:"origin"`
	Format      string `json:"format"`
	Project     bool   `json:"project"`
}

// LoadInput describes a skill load operation.
type LoadInput struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

// LoadOutput is returned when a skill is loaded for an agent/tool call.
type LoadOutput struct {
	Skill       string `json:"skill"`
	Path        string `json:"path"`
	Args        string `json:"args,omitempty"`
	Description string `json:"description,omitempty"`
	Prompt      string `json:"prompt"`
}

// InstallOptions controls a skill install operation.
type InstallOptions struct {
	Name  string
	Force bool
}

// DoctorCheck is one readiness check for skills management.
type DoctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// DoctorResult summarizes skills management readiness.
type DoctorResult struct {
	CWD         string        `json:"cwd"`
	InstallRoot string        `json:"installRoot"`
	Roots       []Root        `json:"roots"`
	Checks      []DoctorCheck `json:"checks"`
	SkillCount  int           `json:"skillCount"`
}

// Root is one lookup root.
type Root struct {
	Path    string `json:"path"`
	Origin  string `json:"origin"`
	Format  string `json:"format"`
	Project bool   `json:"project"`
}

// Manager handles skill discovery relative to one workspace.
type Manager struct {
	cwd string
}

// NewManager creates a skill manager. An empty cwd means the current process cwd.
func NewManager(cwd string) Manager {
	if strings.TrimSpace(cwd) == "" {
		if current, err := os.Getwd(); err == nil {
			cwd = current
		}
	}
	if abs, err := filepath.Abs(cwd); err == nil {
		cwd = abs
	}
	return Manager{cwd: cwd}
}

// ProjectSkillsDir is the managed install root for project-local skills.
func (m Manager) ProjectSkillsDir() string {
	return filepath.Join(m.cwd, ".claude", "skills")
}

// TasteCodeProjectSkillsDir is the managed install root for TasteCode-native
// project skills. New runtime/API writes use this root; compatibility discovery
// and the legacy CLI install root remain unchanged.
func (m Manager) TasteCodeProjectSkillsDir() string {
	return filepath.Join(m.cwd, ".tastecode", "skills")
}

// Manager.resolveWorkspacePath implements the resolve workspace path operation for the Manager
// receiver.
func (m Manager) resolveWorkspacePath(path string) string {
	path = strings.TrimSpace(path)
	if filepath.IsAbs(path) || m.cwd == "" {
		return path
	}
	return filepath.Join(m.cwd, path)
}

// Roots returns existing lookup roots in priority order.
func (m Manager) Roots() []Root {
	var roots []Root
	home := ""
	if value := homeDir(); value != "" {
		if abs, err := filepath.Abs(value); err == nil {
			home = filepath.Clean(abs)
		}
	}
	for _, ancestor := range ancestors(m.cwd) {
		if home != "" && filepath.Clean(ancestor) == home {
			break
		}
		for _, prefix := range []string{".claude", ".tastecode", ".codex", ".agents", ".omc"} {
			project := true
			origin := "project " + prefix
			pushRoot(&roots, filepath.Join(ancestor, prefix, "skills"), origin, "skill", project)
			pushRoot(&roots, filepath.Join(ancestor, prefix, "commands"), origin, "legacy", project)
		}
		pushPluginSkillRoots(&roots, filepath.Join(ancestor, "go", "plugins"))
	}
	if value := os.Getenv("TASTECODE_CONFIG_HOME"); value != "" {
		pushPrefixedRoots(&roots, value, "TASTECODE_CONFIG_HOME", false)
	}
	if value := os.Getenv("CODEX_HOME"); value != "" {
		pushPrefixedRoots(&roots, value, "CODEX_HOME", false)
	}
	if home := homeDir(); home != "" {
		pushPrefixedRoots(&roots, filepath.Join(home, ".tastecode"), "~/.tastecode", false)
		pushPrefixedRoots(&roots, filepath.Join(home, ".codex"), "~/.codex", false)
		pushPrefixedRoots(&roots, filepath.Join(home, ".claude"), "~/.claude", false)
		pushPrefixedRoots(&roots, filepath.Join(home, ".omc"), "~/.omc", false)
		pushRoot(&roots, filepath.Join(home, ".agents", "skills"), "~/.agents", "skill", false)
		pushRoot(&roots, filepath.Join(home, ".config", "opencode", "skills"), "~/.config/opencode", "skill", false)
		pushRoot(&roots, filepath.Join(home, ".claude", "skills", "omc-learned"), "~/.claude omc-learned", "skill", false)
	}
	if value := os.Getenv("CLAUDE_CONFIG_DIR"); value != "" {
		pushRoot(&roots, filepath.Join(value, "skills"), "CLAUDE_CONFIG_DIR", "skill", false)
		pushRoot(&roots, filepath.Join(value, "skills", "omc-learned"), "CLAUDE_CONFIG_DIR omc-learned", "skill", false)
		pushRoot(&roots, filepath.Join(value, "commands"), "CLAUDE_CONFIG_DIR", "legacy", false)
	}
	return roots
}

// List discovers all available skills.
func (m Manager) List() ([]Skill, error) {
	var out []Skill
	seen := make(map[string]struct{})
	for _, root := range m.Roots() {
		items, err := listRoot(root)
		if err != nil {
			continue
		}
		for _, item := range items {
			key := filepath.Clean(item.Path)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Project != out[j].Project {
			return out[i].Project
		}
		if !strings.EqualFold(out[i].Name, out[j].Name) {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// Resolve finds one skill by name, slug, frontmatter name, or explicit path.
func (m Manager) Resolve(skill string) (Skill, error) {
	raw := strings.TrimSpace(strings.TrimPrefix(skill, "$"))
	if raw == "" {
		return Skill{}, fmt.Errorf("skill must not be empty")
	}
	if isPathLike(raw) {
		path := m.resolveWorkspacePath(raw)
		if info, err := skillFromPath(path, Root{Path: filepath.Dir(path), Origin: "path", Format: "skill"}); err == nil {
			return info, nil
		}
	}
	requested := strings.TrimPrefix(raw, "/")
	for _, root := range m.Roots() {
		items, err := listRoot(root)
		if err != nil {
			continue
		}
		for _, item := range items {
			if skillMatches(item, requested) {
				return item, nil
			}
		}
	}
	return Skill{}, fmt.Errorf("unknown skill: %s", requested)
}

// Load resolves and reads a skill definition.
func (m Manager) Load(input LoadInput) (LoadOutput, error) {
	info, err := m.Resolve(input.Skill)
	if err != nil {
		return LoadOutput{}, err
	}
	data, err := os.ReadFile(info.Path)
	if err != nil {
		return LoadOutput{}, fmt.Errorf("failed to read skill file: %w", err)
	}
	return LoadOutput{
		Skill:       info.Name,
		Path:        info.Path,
		Args:        input.Args,
		Description: info.Description,
		Prompt:      string(data),
	}, nil
}

// Install copies a skill definition into the project-managed .claude/skills root.
func (m Manager) Install(source string, opts InstallOptions) (Skill, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return Skill{}, fmt.Errorf("install requires a source path")
	}
	sourceAbs, err := filepath.Abs(m.resolveWorkspacePath(source))
	if err != nil {
		return Skill{}, fmt.Errorf("resolve source: %w", err)
	}
	info, err := skillFromPath(sourceAbs, Root{Path: filepath.Dir(sourceAbs), Origin: "source", Format: "skill"})
	if err != nil {
		return Skill{}, err
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = info.Name
	}
	slug := slugify(name)
	if slug == "" {
		return Skill{}, fmt.Errorf("skill name %q cannot be converted to a safe directory name", name)
	}
	root := m.ProjectSkillsDir()
	target := filepath.Join(root, slug)
	if samePath(sourceAbs, target) || samePath(filepath.Dir(info.Path), target) {
		return Skill{}, fmt.Errorf("source is already installed at %s", target)
	}
	if exists(target) {
		if !opts.Force {
			return Skill{}, fmt.Errorf("skill %q already exists at %s; use --force to replace it", slug, target)
		}
		if err := removeManagedSkillDir(root, target); err != nil {
			return Skill{}, err
		}
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return Skill{}, fmt.Errorf("create skills root: %w", err)
	}
	if stat, err := os.Stat(sourceAbs); err == nil && stat.IsDir() {
		if err := copyDir(sourceAbs, target); err != nil {
			return Skill{}, err
		}
	} else {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return Skill{}, fmt.Errorf("create skill directory: %w", err)
		}
		if err := copyFile(info.Path, filepath.Join(target, "SKILL.md")); err != nil {
			return Skill{}, err
		}
	}
	return skillFromPath(target, Root{Path: root, Origin: "project .claude", Format: "skill", Project: true})
}

// Remove deletes a project-managed skill. It refuses to delete global roots.
func (m Manager) Remove(name string) (string, error) {
	root := m.ProjectSkillsDir()
	items, err := listRoot(Root{Path: root, Origin: "project .claude", Format: "skill", Project: true})
	if err != nil {
		return "", fmt.Errorf("no project skills found at %s", root)
	}
	for _, item := range items {
		if !skillMatches(item, strings.TrimPrefix(strings.TrimSpace(name), "$")) {
			continue
		}
		dir := filepath.Dir(item.Path)
		if err := removeManagedSkillDir(root, dir); err != nil {
			return "", err
		}
		return dir, nil
	}
	return "", fmt.Errorf("project skill %q not found", name)
}

// Doctor inspects skills setup health.
func (m Manager) Doctor() DoctorResult {
	result := DoctorResult{CWD: m.cwd, InstallRoot: m.ProjectSkillsDir(), Roots: m.Roots()}
	if strings.TrimSpace(m.cwd) == "" {
		result.Checks = append(result.Checks, DoctorCheck{Name: "cwd", Status: "failure", Message: "current working directory is unavailable"})
		return result
	}
	result.Checks = append(result.Checks, DoctorCheck{Name: "cwd", Status: "ok", Message: m.cwd})
	if info, err := os.Stat(result.InstallRoot); err == nil && info.IsDir() {
		result.Checks = append(result.Checks, DoctorCheck{Name: "install-root", Status: "ok", Message: result.InstallRoot})
	} else {
		result.Checks = append(result.Checks, DoctorCheck{Name: "install-root", Status: "warning", Message: "project skills root does not exist yet", Detail: result.InstallRoot})
	}
	items, err := m.List()
	if err != nil {
		result.Checks = append(result.Checks, DoctorCheck{Name: "list", Status: "failure", Message: "failed to list skills", Detail: err.Error()})
		return result
	}
	result.SkillCount = len(items)
	result.Checks = append(result.Checks, DoctorCheck{Name: "list", Status: "ok", Message: fmt.Sprintf("%d skills discovered", len(items))})
	seen := make(map[string]string)
	for _, item := range items {
		key := strings.ToLower(item.Name)
		if previous := seen[key]; previous != "" {
			result.Checks = append(result.Checks, DoctorCheck{Name: "duplicates", Status: "warning", Message: "duplicate skill name", Detail: item.Name + " at " + previous + " and " + item.Path})
			return result
		}
		seen[key] = item.Path
	}
	result.Checks = append(result.Checks, DoctorCheck{Name: "duplicates", Status: "ok", Message: "no duplicate skill names"})
	return result
}

// CommandOutput is the shared result for CLI and slash command rendering.
type CommandOutput struct {
	Kind      string        `json:"kind"`
	Action    string        `json:"action"`
	Message   string        `json:"message,omitempty"`
	Usage     string        `json:"usage,omitempty"`
	Skills    []Skill       `json:"skills,omitempty"`
	Skill     *Skill        `json:"skill,omitempty"`
	Load      *LoadOutput   `json:"load,omitempty"`
	Installed *Skill        `json:"installed,omitempty"`
	Removed   string        `json:"removed,omitempty"`
	Doctor    *DoctorResult `json:"doctor,omitempty"`
}

// ExecuteCommand runs a skills management command.
func ExecuteCommand(args string, cwd string) (CommandOutput, error) {
	manager := NewManager(cwd)
	tokens, err := splitArgs(args)
	if err != nil {
		return CommandOutput{}, err
	}
	action := "list"
	if len(tokens) > 0 {
		action = strings.ToLower(tokens[0])
	}
	switch action {
	case "", "list", "ls":
		filter := ""
		if len(tokens) > 1 {
			filter = strings.Join(tokens[1:], " ")
		}
		items, err := manager.List()
		if err != nil {
			return CommandOutput{}, err
		}
		items = filterSkillList(items, filter)
		return CommandOutput{Kind: "skills", Action: "list", Skills: items, Message: fmt.Sprintf("%d skills discovered", len(items))}, nil
	case "help", "-h", "--help":
		return CommandOutput{Kind: "skills", Action: "help", Usage: Usage()}, nil
	case "doctor", "check":
		doctor := manager.Doctor()
		return CommandOutput{Kind: "skills", Action: "doctor", Doctor: &doctor}, nil
	case "show", "info":
		if len(tokens) < 2 {
			return CommandOutput{}, fmt.Errorf("usage: skills show <skill>")
		}
		info, err := manager.Resolve(tokens[1])
		if err != nil {
			return CommandOutput{}, err
		}
		return CommandOutput{Kind: "skills", Action: "show", Skill: &info}, nil
	case "load", "invoke", "use", "run":
		if len(tokens) < 2 {
			return CommandOutput{}, fmt.Errorf("usage: skills load <skill> [args]")
		}
		output, err := manager.Load(LoadInput{Skill: tokens[1], Args: strings.Join(tokens[2:], " ")})
		if err != nil {
			return CommandOutput{}, err
		}
		return CommandOutput{Kind: "skills", Action: "load", Load: &output}, nil
	case "install", "add":
		source, opts, err := parseInstallArgs(tokens[1:])
		if err != nil {
			return CommandOutput{}, err
		}
		installed, err := manager.Install(source, opts)
		if err != nil {
			return CommandOutput{}, err
		}
		return CommandOutput{Kind: "skills", Action: "install", Installed: &installed, Message: "skill installed"}, nil
	case "remove", "rm", "uninstall", "delete":
		target, confirmed, err := parseRemoveArgs(tokens[1:])
		if err != nil {
			return CommandOutput{}, err
		}
		if !confirmed {
			return CommandOutput{}, fmt.Errorf("refusing to remove %q without --confirm", target)
		}
		removed, err := manager.Remove(target)
		if err != nil {
			return CommandOutput{}, err
		}
		return CommandOutput{Kind: "skills", Action: "remove", Removed: removed, Message: "skill removed"}, nil
	default:
		output, err := manager.Load(LoadInput{Skill: tokens[0], Args: strings.Join(tokens[1:], " ")})
		if err != nil {
			return CommandOutput{}, fmt.Errorf("unknown skills action or skill %q: %w", tokens[0], err)
		}
		return CommandOutput{Kind: "skills", Action: "load", Load: &output}, nil
	}
}

// Usage returns skills command help.
func Usage() string {
	return strings.TrimSpace(`Usage: skills [list|show <skill>|load <skill> [args]|install <path>|remove <skill> --confirm|doctor|help]

Actions:
  list [filter]             List discovered project and user skills.
  show <skill>              Show metadata and resolved path.
  load <skill> [args]       Print the skill instructions and pass through args metadata.
  install <path> [--name N] Install a skill directory or markdown file to .claude/skills.
  remove <skill> --confirm  Remove a project-local skill from .claude/skills.
  doctor                    Check lookup roots, install root, and duplicate names.

Skill lookup roots include project .claude/.tastecode/.codex/.agents/.omc skills and commands directories, then user/global compatibility roots.`)
}

// RenderText renders command output for terminal/TUI use.
func RenderText(out CommandOutput) string {
	switch out.Action {
	case "help":
		return out.Usage
	case "list":
		var sb strings.Builder
		sb.WriteString("Skills\n")
		if len(out.Skills) == 0 {
			sb.WriteString("  No skills discovered.\n")
			sb.WriteString("  Install root      .claude/skills\n")
			sb.WriteString("  Usage             /skills install <path>")
			return sb.String()
		}
		for _, skill := range out.Skills {
			desc := skill.Description
			if desc == "" {
				desc = "-"
			}
			fmt.Fprintf(&sb, "  %-22s %-13s %s\n", skill.Name, skill.Origin, desc)
			fmt.Fprintf(&sb, "      %s\n", skill.Path)
		}
		return strings.TrimRight(sb.String(), "\n")
	case "show":
		if out.Skill == nil {
			return "Skills\n  No skill selected"
		}
		var sb strings.Builder
		sb.WriteString("Skill\n")
		writeField(&sb, "Name", out.Skill.Name)
		writeField(&sb, "Slug", out.Skill.Slug)
		writeField(&sb, "Description", out.Skill.Description)
		writeField(&sb, "Origin", out.Skill.Origin)
		writeField(&sb, "Format", out.Skill.Format)
		writeField(&sb, "Path", out.Skill.Path)
		writeField(&sb, "Root", out.Skill.Root)
		return strings.TrimRight(sb.String(), "\n")
	case "load":
		if out.Load == nil {
			return "Skills\n  No skill loaded"
		}
		var sb strings.Builder
		sb.WriteString("Skill loaded\n")
		writeField(&sb, "Name", out.Load.Skill)
		writeField(&sb, "Description", out.Load.Description)
		writeField(&sb, "Path", out.Load.Path)
		writeField(&sb, "Args", out.Load.Args)
		sb.WriteString("\n")
		sb.WriteString(out.Load.Prompt)
		return strings.TrimRight(sb.String(), "\n")
	case "install":
		if out.Installed == nil {
			return "Skills\n  Install complete"
		}
		var sb strings.Builder
		sb.WriteString("Skill installed\n")
		writeField(&sb, "Name", out.Installed.Name)
		writeField(&sb, "Path", out.Installed.Path)
		return strings.TrimRight(sb.String(), "\n")
	case "remove":
		var sb strings.Builder
		sb.WriteString("Skill removed\n")
		writeField(&sb, "Path", out.Removed)
		return strings.TrimRight(sb.String(), "\n")
	case "doctor":
		if out.Doctor == nil {
			return "Skills doctor\n  No result"
		}
		var sb strings.Builder
		sb.WriteString("Skills doctor\n")
		writeField(&sb, "Workspace", out.Doctor.CWD)
		writeField(&sb, "Install root", out.Doctor.InstallRoot)
		fmt.Fprintf(&sb, "  %-16s %d\n", "Roots", len(out.Doctor.Roots))
		fmt.Fprintf(&sb, "  %-16s %d\n", "Skills", out.Doctor.SkillCount)
		sb.WriteString("  Checks\n")
		for _, check := range out.Doctor.Checks {
			fmt.Fprintf(&sb, "    %-8s %-14s %s\n", check.Status, check.Name, check.Message)
			if check.Detail != "" {
				fmt.Fprintf(&sb, "      %s\n", check.Detail)
			}
		}
		return strings.TrimRight(sb.String(), "\n")
	default:
		if out.Message != "" {
			return out.Message
		}
		return "Skills"
	}
}

// RenderJSON renders command output as JSON.
func RenderJSON(out CommandOutput) (string, error) {
	data, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// listRoot implements the list root operation.
func listRoot(root Root) ([]Skill, error) {
	info, err := os.Stat(root.Path)
	if err != nil || !info.IsDir() {
		return nil, err
	}
	switch root.Format {
	case "legacy":
		return listLegacyRoot(root)
	case "plugin":
		info, err := skillFromPath(root.Path, root)
		if err != nil {
			return nil, err
		}
		return []Skill{info}, nil
	default:
		return listSkillRoot(root)
	}
}

// listSkillRoot implements the list skill root operation.
func listSkillRoot(root Root) ([]Skill, error) {
	entries, err := os.ReadDir(root.Path)
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := skillFromPath(filepath.Join(root.Path, entry.Name()), root)
		if err == nil {
			out = append(out, info)
		}
	}
	return out, nil
}

// listLegacyRoot implements the list legacy root operation.
func listLegacyRoot(root Root) ([]Skill, error) {
	entries, err := os.ReadDir(root.Path)
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, entry := range entries {
		path := filepath.Join(root.Path, entry.Name())
		if entry.IsDir() {
			path = filepath.Join(path, "SKILL.md")
		}
		if !entry.IsDir() && strings.ToLower(filepath.Ext(entry.Name())) != ".md" {
			continue
		}
		info, err := skillFromPath(path, root)
		if err == nil {
			out = append(out, info)
		}
	}
	return out, nil
}

// skillFromPath implements the skill from path operation.
func skillFromPath(path string, root Root) (Skill, error) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	stat, err := os.Stat(path)
	if err != nil {
		return Skill{}, err
	}
	if stat.IsDir() {
		skillPath, err := skillFileInDir(path)
		if err != nil {
			return Skill{}, err
		}
		path = skillPath
		stat, err = os.Stat(path)
		if err != nil || stat.IsDir() {
			return Skill{}, fmt.Errorf("%s does not contain SKILL.md", filepath.Dir(path))
		}
	}
	if strings.ToLower(filepath.Ext(path)) != ".md" {
		return Skill{}, fmt.Errorf("%s is not a markdown skill file", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	name := parseFrontmatterValue(string(data), "name")
	slug := ""
	if isSkillFileName(filepath.Base(path)) {
		slug = filepath.Base(filepath.Dir(path))
	} else {
		slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if strings.TrimSpace(name) == "" {
		name = slug
	}
	format := root.Format
	if format == "" {
		format = "skill"
	}
	return Skill{
		Name:        name,
		Slug:        slug,
		Description: parseFrontmatterValue(string(data), "description"),
		Path:        path,
		Root:        root.Path,
		Origin:      root.Origin,
		Format:      format,
		Project:     root.Project,
	}, nil
}

// skillMatches implements the skill matches operation.
func skillMatches(info Skill, requested string) bool {
	requested = strings.TrimSpace(strings.TrimPrefix(requested, "$"))
	return strings.EqualFold(info.Name, requested) ||
		strings.EqualFold(info.Slug, requested) ||
		strings.EqualFold(strings.TrimPrefix(requested, "/"), info.Slug)
}

// pushPluginSkillRoots adds TasteCode plugin directories that contain a skill
// definition. This lets bundled plugins expose skills in the same discovery UI
// as project/user skills without copying them into .tastecode/skills.
func pushPluginSkillRoots(roots *[]Root, pluginsDir string) {
	info, err := os.Stat(pluginsDir)
	if err != nil || !info.IsDir() {
		return
	}
	entries, err := os.ReadDir(pluginsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pluginDir := filepath.Join(pluginsDir, entry.Name())
		if _, err := skillFileInDir(pluginDir); err != nil {
			continue
		}
		pushRoot(roots, pluginDir, "plugin go/plugins", "plugin", true)
	}
}

// skillFileInDir resolves a directory skill file using Claude's canonical
// SKILL.md name while accepting TasteCode plugin skill.md files.
func skillFileInDir(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, candidate := range []string{"SKILL.md", "skill.md"} {
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if entry.Name() == candidate {
				return filepath.Join(dir, entry.Name()), nil
			}
		}
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if isSkillFileName(entry.Name()) {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("%s does not contain SKILL.md", dir)
}

// isSkillFileName reports whether name is a canonical skill file name.
func isSkillFileName(name string) bool {
	return strings.EqualFold(name, "SKILL.md")
}

// pushPrefixedRoots implements the push prefixed roots operation.
func pushPrefixedRoots(roots *[]Root, prefix string, origin string, project bool) {
	pushRoot(roots, filepath.Join(prefix, "skills"), origin, "skill", project)
	pushRoot(roots, filepath.Join(prefix, "commands"), origin, "legacy", project)
}

// pushRoot implements the push root operation.
func pushRoot(roots *[]Root, path string, origin string, format string, project bool) {
	if path == "" {
		return
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return
	}
	clean := filepath.Clean(path)
	for _, root := range *roots {
		if filepath.Clean(root.Path) == clean {
			return
		}
	}
	*roots = append(*roots, Root{Path: path, Origin: origin, Format: format, Project: project})
}

// ancestors implements the ancestors operation.
func ancestors(cwd string) []string {
	if cwd == "" {
		return nil
	}
	var out []string
	for dir := cwd; dir != "" && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		out = append(out, dir)
	}
	return out
}

// homeDir implements the home dir operation.
func homeDir() string {
	if value := os.Getenv("HOME"); value != "" {
		return value
	}
	return os.Getenv("USERPROFILE")
}

// parseFrontmatterValue implements the parse frontmatter value operation.
func parseFrontmatterValue(contents string, key string) string {
	lines := strings.Split(contents, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	prefix := key + ":"
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" {
			break
		}
		if strings.HasPrefix(trimmed, prefix) {
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			value = strings.Trim(value, `"'`)
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// slugify implements the slugify operation.
func slugify(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	lastDash := false
	for _, ch := range name {
		ok := (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')
		if ok {
			b.WriteRune(ch)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// isPathLike implements the is path like operation.
func isPathLike(value string) bool {
	return strings.ContainsRune(value, os.PathSeparator) ||
		strings.HasPrefix(value, ".") ||
		strings.HasSuffix(strings.ToLower(value), ".md")
}

// exists implements the exists operation.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// samePath implements the same path operation.
func samePath(a string, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil {
		a = absA
	}
	if errB == nil {
		b = absB
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

// removeManagedSkillDir implements the remove managed skill dir operation.
func removeManagedSkillDir(root string, target string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return err
	}
	if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("refusing to remove unmanaged path %s", target)
	}
	return os.RemoveAll(targetAbs)
}

// copyDir implements the copy dir operation.
func copyDir(src string, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to copy symlink in skill: %s", path)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		return copyFile(path, target)
	})
}

// copyFile implements the copy file operation.
func copyFile(src string, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// filterSkillList implements the filter skill list operation.
func filterSkillList(items []Skill, filter string) []Skill {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return items
	}
	var out []Skill
	for _, item := range items {
		haystack := strings.ToLower(item.Name + " " + item.Slug + " " + item.Description + " " + item.Origin)
		if strings.Contains(haystack, filter) {
			out = append(out, item)
		}
	}
	return out
}

// parseInstallArgs implements the parse install args operation.
func parseInstallArgs(tokens []string) (string, InstallOptions, error) {
	var source string
	var opts InstallOptions
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		switch {
		case token == "--force" || token == "-f":
			opts.Force = true
		case token == "--name":
			if i+1 >= len(tokens) {
				return "", opts, fmt.Errorf("--name requires a value")
			}
			opts.Name = tokens[i+1]
			i++
		case strings.HasPrefix(token, "--name="):
			opts.Name = strings.TrimPrefix(token, "--name=")
		case strings.HasPrefix(token, "-"):
			return "", opts, fmt.Errorf("unknown install option %s", token)
		case source == "":
			source = token
		default:
			return "", opts, fmt.Errorf("unexpected install argument %s", token)
		}
	}
	if source == "" {
		return "", opts, fmt.Errorf("usage: skills install <path> [--name name] [--force]")
	}
	return source, opts, nil
}

// parseRemoveArgs implements the parse remove args operation.
func parseRemoveArgs(tokens []string) (string, bool, error) {
	var target string
	confirmed := false
	for _, token := range tokens {
		switch token {
		case "--confirm", "-y", "--yes":
			confirmed = true
		default:
			if strings.HasPrefix(token, "-") {
				return "", false, fmt.Errorf("unknown remove option %s", token)
			}
			if target == "" {
				target = token
				continue
			}
			return "", false, fmt.Errorf("unexpected remove argument %s", token)
		}
	}
	if target == "" {
		return "", false, fmt.Errorf("usage: skills remove <skill> --confirm")
	}
	return target, confirmed, nil
}

// splitArgs implements the split args operation.
func splitArgs(input string) ([]string, error) {
	var out []string
	var current strings.Builder
	var quote rune
	escaped := false
	for _, ch := range input {
		if escaped {
			current.WriteRune(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
				continue
			}
			current.WriteRune(ch)
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\n' {
			if current.Len() > 0 {
				out = append(out, current.String())
				current.Reset()
			}
			continue
		}
		current.WriteRune(ch)
	}
	if escaped {
		current.WriteRune('\\')
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote")
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out, nil
}

// writeField implements the write field operation.
func writeField(sb *strings.Builder, label string, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	fmt.Fprintf(sb, "  %-16s %s\n", label, value)
}
