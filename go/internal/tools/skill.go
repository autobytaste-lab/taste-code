// SkillInput/SkillOutput with ExecuteSkill loads .claude/skills/*.md definitions from filesystem, parses YAML frontmatter metadata (name, description), returns structured skill output matching Rust's execute_skill().
package tools

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

// SkillInput represents the input to a skill load operation.
type SkillInput struct {
	Skill string `json:"skill"`
	Args  string `json:"args,omitempty"`
}

// SkillOutput represents the result of loading a skill definition.
type SkillOutput struct {
	Skill       string `json:"skill"`
	Path        string `json:"path"`
	Args        string `json:"args,omitempty"`
	Description string `json:"description,omitempty"`
	Prompt      string `json:"prompt"`
}

// ExecuteSkill loads a skill definition from the filesystem, parses YAML frontmatter,
// and returns structured skill output matching Rust's execute_skill().
func ExecuteSkill(input SkillInput) (SkillOutput, error) {
	skillPath, err := resolveSkillPath(input.Skill)
	if err != nil {
		return SkillOutput{}, err
	}

	prompt, err := os.ReadFile(skillPath)
	if err != nil {
		return SkillOutput{}, fmt.Errorf("failed to read skill file: %w", err)
	}

	description := parseSkillDescription(string(prompt))

	return SkillOutput{
		Skill:       input.Skill,
		Path:        skillPath,
		Args:        input.Args,
		Description: description,
		Prompt:      string(prompt),
	}, nil
}

// resolveSkillPath finds a skill by name across all known lookup roots.
func resolveSkillPath(skill string) (string, error) {
	requested := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(skill, "/"), "$"))
	if requested == "" {
		return "", fmt.Errorf("skill must not be empty")
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get current directory: %w", err)
	}

	// First try project-level skill resolution (like Rust's commands::resolve_skill_path)
	if path, ok := resolveSkillInProject(cwd, requested); ok {
		return path, nil
	}

	// Then try compat roots
	for _, root := range skillLookupRoots() {
		if path, ok := resolveSkillPathInRoot(&root.path, &root.origin, requested); ok {
			return path, nil
		}
	}

	return "", fmt.Errorf("unknown skill: %s", requested)
}

// resolveSkillInProject checks project-level directories for a skill.
func resolveSkillInProject(cwd string, requested string) (string, bool) {
	for ancestor := range ancestors(cwd) {
		for _, prefix := range []string{".omc", ".agents", ".tastecode", ".codex", ".claude"} {
			prefixPath := filepath.Join(ancestor, prefix)
		
			// Check skills subdirectory (SKILL.md format)
			skillsDir := filepath.Join(prefixPath, "skills")
			if path, ok := resolveSkillInSkillsDir(skillsDir, requested); ok {
				return path, true
			}
			// Check commands subdirectory (legacy format)
			cmdsDir := filepath.Join(prefixPath, "commands")
			if path, ok := resolveSkillInLegacyCommandsDir(cmdsDir, requested); ok {
				return path, true
			}
		}
	}
	return "", false
}

// ancestors yields all ancestor directories of cwd (including cwd itself).
func ancestors(cwd string) <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		for dir := cwd; dir != "/" && dir != ""; {
			ch <- dir
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
		}
	}()
	return ch
}

// skillLookupRoots returns the global lookup roots matching Rust's implementation.
type skillOrigin int

const (
	skillDirOrigin         skillOrigin = iota // skills/ directories (SKILL.md format)
	legacyCommandsDirOrigin                    // commands/ directories (legacy .md format)
)

type skillLookupRoot struct {
	path   string
	origin skillOrigin
}

func skillLookupRoots() []skillLookupRoot {
	var roots []skillLookupRoot

	// TASTECODE_CONFIG_HOME
	if v := os.Getenv("TASTECODE_CONFIG_HOME"); v != "" {
		pushPrefixedSkillRoots(&roots, v)
	}
	// CODEX_HOME
	if v := os.Getenv("CODEX_HOME"); v != "" {
		pushPrefixedSkillRoots(&roots, v)
	}
	// HOME / USERPROFILE
	homeDir := os.Getenv("HOME")
	if homeDir == "" {
		homeDir = os.Getenv("USERPROFILE")
	}
	if homeDir != "" {
		pushPrefixedSkillRoots(&roots, filepath.Join(homeDir, ".omc"))
		pushPrefixedSkillRoots(&roots, filepath.Join(homeDir, ".tastecode"))
		pushPrefixedSkillRoots(&roots, filepath.Join(homeDir, ".codex"))
		pushPrefixedSkillRoots(&roots, filepath.Join(homeDir, ".claude"))
		pushSkillRoot(&roots, filepath.Join(homeDir, ".agents", "skills"), skillDirOrigin)
		pushSkillRoot(&roots, filepath.Join(homeDir, ".config", "opencode", "skills"), skillDirOrigin)
		pushSkillRoot(&roots, filepath.Join(homeDir, ".claude", "skills", "omc-learned"), skillDirOrigin)
	}

	// CLAUDE_CONFIG_DIR
	if v := os.Getenv("CLAUDE_CONFIG_DIR"); v != "" {
		pushSkillRoot(&roots, filepath.Join(v, "skills"), skillDirOrigin)
		pushSkillRoot(&roots, filepath.Join(v, "skills", "omc-learned"), skillDirOrigin)
		pushSkillRoot(&roots, filepath.Join(v, "commands"), legacyCommandsDirOrigin)
	}

	// Hardcoded fallback roots (matching Rust)
	pushSkillRoot(&roots, "/home/bellman/.tastecode/skills", skillDirOrigin)
	pushSkillRoot(&roots, "/home/bellman/.codex/skills", skillDirOrigin)

	return roots
}

// pushPrefixedSkillRoots adds skills/ and commands/ subdirectories for a prefix.
func pushPrefixedSkillRoots(roots *[]skillLookupRoot, prefix string) {
	pushSkillRoot(roots, filepath.Join(prefix, "skills"), skillDirOrigin)
	pushSkillRoot(roots, filepath.Join(prefix, "commands"), legacyCommandsDirOrigin)
}

// pushSkillRoot adds a root if the directory exists and isn't already registered.
func pushSkillRoot(roots *[]skillLookupRoot, path string, origin skillOrigin) {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return
	}
	for _, existing := range *roots {
		if filepath.Clean(existing.path) == filepath.Clean(path) {
			return // deduplicate
		}
	}
	*roots = append(*roots, skillLookupRoot{path: path, origin: origin})
}

// resolveSkillPathInRoot resolves a skill within a single lookup root.
func resolveSkillPathInRoot(root *string, origin *skillOrigin, requested string) (string, bool) {
	switch *origin {
	case skillDirOrigin:
		return resolveSkillInSkillsDir(*root, requested)
	case legacyCommandsDirOrigin:
		return resolveSkillInLegacyCommandsDir(*root, requested)
	default:
		return "", false
	}
}

// resolveSkillInSkillsDir resolves a skill in a skills/ directory (SKILL.md format).
func resolveSkillInSkillsDir(root string, requested string) (string, bool) {
	// Direct path: root/<requested>/SKILL.md
	direct := filepath.Join(root, requested, "SKILL.md")
	if info, err := os.Stat(direct); err == nil && !info.IsDir() {
		return direct, true
	}

	// Scan directories for SKILL.md with matching name
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		skillPath := filepath.Join(root, entry.Name(), "SKILL.md")
		if info, err := os.Stat(skillPath); err != nil || info.IsDir() {
			continue
		}
		// Match by directory name (case-insensitive)
		if strings.EqualFold(entry.Name(), requested) {
			return skillPath, true
		}
		// Match by frontmatter "name:" field
		if content, err := os.ReadFile(skillPath); err == nil {
			if name := parseSkillName(string(content)); name != "" && strings.EqualFold(name, requested) {
				return skillPath, true
			}
		}
	}
	return "", false
}

// resolveSkillInLegacyCommandsDir resolves a skill in a commands/ directory (legacy .md format).
func resolveSkillInLegacyCommandsDir(root string, requested string) (string, bool) {
	// Direct: root/<requested>/SKILL.md
	direct := filepath.Join(root, requested, "SKILL.md")
	if info, err := os.Stat(direct); err == nil && !info.IsDir() {
		return direct, true
	}
	// Direct: root/<requested>.md
	directMd := filepath.Join(root, requested+".md")
	if info, err := os.Stat(directMd); err == nil && !info.IsDir() {
		return directMd, true
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		var candidatePath string

		if entry.IsDir() {
			skillPath := filepath.Join(path, "SKILL.md")
			if info, err := os.Stat(skillPath); err != nil || info.IsDir() {
				continue
			}
			candidatePath = skillPath
		} else {
			// Only .md files
			if !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
				continue
			}
			candidatePath = path
		}

		// Match by file stem (case-insensitive)
		stem := strings.TrimSuffix(filepath.Base(candidatePath), filepath.Ext(candidatePath))
		if strings.EqualFold(stem, requested) {
			return candidatePath, true
		}
		// Also match directory name without .md extension
		if !entry.IsDir() && strings.EqualFold(strings.TrimSuffix(entry.Name(), ".md"), requested) {
			return candidatePath, true
		}
		// Match by frontmatter "name:" field
		if content, err := os.ReadFile(candidatePath); err == nil {
			if name := parseSkillName(string(content)); name != "" && strings.EqualFold(name, requested) {
				return candidatePath, true
			}
		}
	}
	return "", false
}

// parseSkillName extracts the "name:" field from YAML frontmatter.
func parseSkillName(contents string) string {
	return parseSkillFrontmatterValue(contents, "name")
}

// parseSkillDescription extracts the "description:" field from YAML frontmatter.
func parseSkillDescription(contents string) string {
	return parseSkillFrontmatterValue(contents, "description")
}

// parseSkillFrontmatterValue parses a key:value pair from YAML frontmatter (--- delimited).
func parseSkillFrontmatterValue(contents, key string) string {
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
			value := strings.TrimPrefix(trimmed, prefix)
			value = strings.TrimSpace(value)
			// Strip surrounding quotes
			value = strings.Trim(value, `"'`)
			return value
		}
	}
	return ""
}

func init() {
	_ = user.Current // ensure import is used if needed later for home dir resolution
}
