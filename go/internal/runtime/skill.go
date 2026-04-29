// SkillInput/SkillOutput with resolveSkillPath: loads .claude/skills/*.md definitions from filesystem, parses YAML frontmatter metadata (name, description), returns structured skill output matching Rust's execute_skill().
package runtime

import (

	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SkillInput represents the input for the Skill tool.
type SkillInput struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

// SkillOutput represents the output of loading a skill definition.
type SkillOutput struct {
	Skill       string  `json:"skill"`
	Path        string  `json:"path"`
	Args        *string `json:"args,omitempty"`
	Description *string `json:"description,omitempty"`
	Prompt      string  `json:"prompt"`
}

// ExecuteSkill loads a skill definition from the filesystem and returns its content.
func ExecuteSkill(input SkillInput) (SkillOutput, error) {
	skillPath, err := ResolveSkillPath(input.Skill)
	if err != nil {
		return SkillOutput{}, fmt.Errorf("skill resolution failed: %w", err)
	}

	prompt, err := os.ReadFile(skillPath)
	if err != nil {
		return SkillOutput{}, fmt.Errorf("failed to read skill file: %w", err)
	}

	description := parseSkillDescription(string(prompt))

	output := SkillOutput{
		Skill:  input.Skill,
		Path:   skillPath,
		Prompt: string(prompt),
	}
	if input.Args != "" {
		output.Args = &input.Args
	}
	if description != nil {
		output.Description = description
	}

	return output, nil
}

// ResolveSkillPath finds the skill file by searching project-local and global lookup roots.
func ResolveSkillPath(skill string) (string, error) {
	if path, err := resolveSkillPathProjectLocal(skill); err == nil {
		return path, nil
	}
	return resolveSkillPathFromCompatRoots(skill)
}

// resolveSkillPathProjectLocal searches for skills in project-local directories.
func resolveSkillPathProjectLocal(skill string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("cannot determine current directory: %w", err)
	}

	for ancestor := cwd; ancestor != "/" && ancestor != filepath.Dir(ancestor); ancestor = filepath.Dir(ancestor) {
		for _, prefix := range []string{".omc", ".agents", ".tastecode", ".codex", ".claude"} {
			path, found := resolveSkillInRoot(filepath.Join(ancestor, prefix), skill)
			if found {
				return path, nil
			}
		}
	}

	localPath := filepath.Join(cwd, ".tastecode", "skills")
	if path, found := resolveSkillInSkillsDir(localPath, skill); found {
		return path, nil
	}

	return "", fmt.Errorf("skill not found in project local paths")
}

// resolveSkillPathFromCompatRoots searches global compatibility roots for the skill.
func resolveSkillPathFromCompatRoots(skill string) (string, error) {
	requested := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(skill), "/"), "$")
	if requested == "" {
		return "", fmt.Errorf("skill must not be empty")
	}

	for _, root := range skillLookupRoots() {
		if path, found := resolveSkillInSkillsDir(root.path, requested); found {
			return path, nil
		}
	}

	return "", fmt.Errorf("unknown skill: %s", requested)
}

type skillLookupOrigin int

const (
	skillsDir skillLookupOrigin = iota
	legacyCommandsDir
)

type skillLookupRoot struct {
	path   string
	origin skillLookupOrigin
}

func skillLookupRoots() []skillLookupRoot {
	var roots []skillLookupRoot

	if cwd, _ := os.Getwd(); cwd != "" {
		pushPrefixedSkillLookupRoots(&roots, cwd)
	}

	if v := os.Getenv("TASTECODE_CONFIG_HOME"); v != "" {
		pushPrefixedSkillLookupRoots(&roots, v)
	}
	if v := os.Getenv("CODEX_HOME"); v != "" {
		pushPrefixedSkillLookupRoots(&roots, v)
	}
	if home := getHomeDir(); home != "" {
		pushHomeSkillLookupRoots(&roots, home)
	}

	if claudeConfigDir := os.Getenv("CLAUDE_CONFIG_DIR"); claudeConfigDir != "" {
		pushSkillLookupRoot(&roots, filepath.Join(claudeConfigDir, "skills"), skillsDir)
		pushSkillLookupRoot(&roots, filepath.Join(claudeConfigDir, "skills", "omc-learned"), skillsDir)
		pushSkillLookupRoot(&roots, filepath.Join(claudeConfigDir, "commands"), legacyCommandsDir)
	}

	return roots
}

func getHomeDir() string {
	if v := os.Getenv("HOME"); v != "" {
		return v
	}
	if v := os.Getenv("USERPROFILE"); v != "" {
		return v
	}
	return ""
}

func pushPrefixedSkillLookupRoots(roots *[]skillLookupRoot, prefix string) {
	pushSkillLookupRoot(roots, filepath.Join(prefix, "skills"), skillsDir)
	pushSkillLookupRoot(roots, filepath.Join(prefix, "commands"), legacyCommandsDir)
}

func pushHomeSkillLookupRoots(roots *[]skillLookupRoot, home string) {
	pushPrefixedSkillLookupRoots(roots, filepath.Join(home, ".omc"))
	pushPrefixedSkillLookupRoots(roots, filepath.Join(home, ".tastecode"))
	pushPrefixedSkillLookupRoots(roots, filepath.Join(home, ".codex"))
	pushPrefixedSkillLookupRoots(roots, filepath.Join(home, ".claude"))
	pushSkillLookupRoot(roots, filepath.Join(home, ".agents", "skills"), skillsDir)
	pushSkillLookupRoot(roots, filepath.Join(home, ".config", "opencode", "skills"), skillsDir)
	pushSkillLookupRoot(roots, filepath.Join(home, ".claude", "skills", "omc-learned"), skillsDir)
}

func pushSkillLookupRoot(roots *[]skillLookupRoot, path string, origin skillLookupOrigin) {
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return
	}
	for _, existing := range *roots {
		if existing.path == path {
			return
		}
	}
	*roots = append(*roots, skillLookupRoot{path: path, origin: origin})
}

func resolveSkillInRoot(rootPath string, requested string) (string, bool) {
	if info, err := os.Stat(rootPath); err != nil || !info.IsDir() {
		return "", false
	}

	if path, found := resolveSkillInSkillsDir(filepath.Join(rootPath, "skills"), requested); found {
		return path, true
	}
	if path, found := resolveSkillInLegacyCommandsDir(filepath.Join(rootPath, "commands"), requested); found {
		return path, true
	}
	return "", false
}

func resolveSkillInSkillsDir(root string, requested string) (string, bool) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", false
	}

	directPath := filepath.Join(root, requested, "SKILL.md")
	if _, err := os.Stat(directPath); err == nil {
		return directPath, true
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := filepath.Join(root, entry.Name(), "SKILL.md")
		if _, err := os.Stat(skillPath); err != nil {
			continue
		}
		if strings.EqualFold(entry.Name(), requested) || skillFrontmatterNameMatches(skillPath, requested) {
			return skillPath, true
		}
	}

	return "", false
}

func resolveSkillInLegacyCommandsDir(root string, requested string) (string, bool) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", false
	}

	directPath := filepath.Join(root, requested, "SKILL.md")
	if _, err := os.Stat(directPath); err == nil {
		return directPath, true
	}

	directMarkdown := filepath.Join(root, requested+".md")
	if _, err := os.Stat(directMarkdown); err == nil {
		return directMarkdown, true
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}

	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		candidatePath := ""

		if info, err := os.Stat(path); err == nil && info.IsDir() {
			skillPath := filepath.Join(path, "SKILL.md")
			if _, err := os.Stat(skillPath); err != nil {
				continue
			}
			candidatePath = skillPath
		} else if strings.ToLower(filepath.Ext(entry.Name())) == ".md" {
			candidatePath = path
		} else {
			continue
		}

		matchesEntryName := (filepath.Base(candidatePath) != "SKILL.md" &&
			strings.EqualFold(filepath.Base(candidatePath), requested+".md")) ||
			strings.EqualFold(strings.TrimSuffix(entry.Name(), ".md"), requested)
		if matchesEntryName || skillFrontmatterNameMatches(candidatePath, requested) {
			return candidatePath, true
		}
	}

	return "", false
}

func skillFrontmatterNameMatches(path string, requested string) bool {
	name := parseSkillName(path)
	if name == nil {
		return false
	}
	return strings.EqualFold(*name, requested)
}

func parseSkillName(path string) *string {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseSkillFrontmatterValue(string(contents), "name")
}

func parseSkillDescription(contents string) *string {
	return parseSkillFrontmatterValue(contents, "description")
}

func parseSkillFrontmatterValue(contents string, key string) *string {
	lines := strings.Split(contents, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}

	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" {
			break
		}
		prefix := key + ":"
		if !strings.HasPrefix(trimmed, prefix) {
			continue
		}
		value := strings.TrimPrefix(trimmed, prefix)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"'")
		value = strings.TrimSpace(value)
		if value != "" {
			return &value
		}
	}

	return nil
}
