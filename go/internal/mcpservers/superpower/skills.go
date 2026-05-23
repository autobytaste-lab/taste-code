package superpower

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	ServerName    = "superpower-skills-mcp"
	ServerCommand = "./bin/tastecode-superpower-skills-mcp"
)

var GatedSkills = map[string]string{
	"brainstorming": "brainstorming_hard_gate",
}

var TransformerSkills = []string{
	"using-superpowers",
	"brainstorming",
	"writing-plans",
	"test-driven-development",
	"requesting-code-review",
	"receiving-code-review",
	"systematic-debugging",
	"verification-before-completion",
	"finishing-a-development-branch",
}

type SkillSummary struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Description  string `json:"description"`
	Content      string `json:"content,omitempty"`
	SourceType   string `json:"source_type"`
	RuntimeGated bool   `json:"runtime_gated"`
	Gate         string `json:"gate"`
	Preview      string `json:"preview,omitempty"`
	Prompt       string `json:"prompt,omitempty"`
}

type Store struct {
	Root   string
	Skills string
}

func NewStore(root string) Store {
	if root == "" {
		root = DiscoverPluginRoot()
	}
	root, _ = filepath.Abs(root)
	return Store{Root: root, Skills: filepath.Join(root, "assets", "skills")}
}

func DiscoverPluginRoot() string {
	if env := os.Getenv("TASTECODE_PLUGIN_ROOT"); env != "" {
		return env
	}
	wd, err := os.Getwd()
	if err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			candidate := filepath.Join(dir, "plugins", "superpower")
			if isDir(filepath.Join(candidate, "assets", "skills")) {
				return candidate
			}
			if filepath.Base(dir) == "superpower" && isDir(filepath.Join(dir, "assets", "skills")) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return filepath.Join("plugins", "superpower")
}

func CleanName(name string) (string, error) {
	clean := strings.TrimSpace(name)
	if strings.HasPrefix(clean, "superpowers:") {
		clean = strings.SplitN(clean, ":", 2)[1]
	}
	clean = strings.TrimSuffix(clean, ".md")
	clean = strings.ReplaceAll(clean, "\\", "/")
	if clean == "" || clean == "." || clean == ".." || strings.Contains(clean, "/") {
		return "", errors.New("skill name must be a simple skill directory name")
	}
	return clean, nil
}

func ParseFrontMatter(content string) map[string]string {
	meta := map[string]string{}
	if !strings.HasPrefix(content, "---\n") {
		return meta
	}
	end := strings.Index(content[4:], "\n---\n")
	if end < 0 {
		return meta
	}
	raw := strings.TrimSpace(content[4 : 4+end])
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		meta[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return meta
}

func (s Store) skillPath(name string) (string, error) {
	clean, err := CleanName(name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(s.Skills, clean, "SKILL.md")
	rel, err := filepath.Rel(s.Skills, path)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("skill path escaped plugin assets")
	}
	if !isFile(path) {
		return "", fmt.Errorf("skill not found: %s", name)
	}
	return path, nil
}

func (s Store) Read(name string) (SkillSummary, error) {
	path, err := s.skillPath(name)
	if err != nil {
		return SkillSummary{}, err
	}
	contentBytes, err := os.ReadFile(path)
	if err != nil {
		return SkillSummary{}, err
	}
	content := string(contentBytes)
	meta := ParseFrontMatter(content)
	rel, err := filepath.Rel(s.Root, path)
	if err != nil {
		rel = path
	}
	return enrich(SkillSummary{
		Type:        "skill",
		Name:        filepath.Base(filepath.Dir(path)),
		Path:        filepath.ToSlash(rel),
		Description: meta["description"],
		Content:     content,
	}), nil
}

func enrich(summary SkillSummary) SkillSummary {
	summary.SourceType = "bundled"
	gate := GatedSkills[summary.Name]
	summary.RuntimeGated = gate != ""
	summary.Gate = gate
	return summary
}

func (s Store) List(maxResults int) ([]SkillSummary, error) {
	if !isDir(s.Skills) {
		return nil, errors.New("bundled Superpowers skills directory is missing")
	}
	matches, err := filepath.Glob(filepath.Join(s.Skills, "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	if maxResults > len(matches) {
		maxResults = len(matches)
	}
	result := make([]SkillSummary, 0, maxResults)
	for _, path := range matches[:maxResults] {
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		meta := ParseFrontMatter(string(contentBytes))
		rel, err := filepath.Rel(s.Root, path)
		if err != nil {
			rel = path
		}
		result = append(result, enrich(SkillSummary{
			Type:        "skill",
			Name:        filepath.Base(filepath.Dir(path)),
			Path:        filepath.ToSlash(rel),
			Description: meta["description"],
		}))
	}
	return result, nil
}

func (s Store) Search(query string, maxResults int) ([]SkillSummary, error) {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(terms) == 0 {
		return s.List(maxResults)
	}
	all, err := s.List(50)
	if err != nil {
		return nil, err
	}
	matches := []SkillSummary{}
	for _, summary := range all {
		path, err := s.skillPath(summary.Name)
		if err != nil {
			return nil, err
		}
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		content := string(contentBytes)
		haystack := strings.ToLower(summary.Name + "\n" + summary.Description + "\n" + content)
		matched := true
		for _, term := range terms {
			if !strings.Contains(haystack, term) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		for _, line := range strings.Split(content, "\n") {
			lineLower := strings.ToLower(line)
			for _, term := range terms {
				if strings.Contains(lineLower, term) {
					summary.Preview = strings.TrimSpace(line)
					break
				}
			}
			if summary.Preview != "" {
				break
			}
		}
		matches = append(matches, summary)
		if len(matches) >= maxResults {
			break
		}
	}
	return matches, nil
}

func (s Store) Run(name, args string) (SkillSummary, error) {
	skill, err := s.Read(name)
	if err != nil {
		return SkillSummary{}, err
	}
	prompt := fmt.Sprintf("Use the Superpowers skill `%s` for this work.\n\nSkill source: `%s`\n\n%s\n", skill.Name, skill.Path, strings.TrimSpace(skill.Content))
	if task := strings.TrimSpace(args); task != "" {
		prompt += "\n\nTask/context:\n" + task + "\n"
	}
	skill.Prompt = prompt
	return skill, nil
}

func TransformerWorkflow(args string) map[string]any {
	re := regexp.MustCompile(`\s+`)
	requirement := strings.TrimSpace(re.ReplaceAllString(args, " "))
	prompt := strings.Join([]string{
		"Start Superpower Transformer mode for this requirement.",
		"",
		fmt.Sprintf("Requirement: %s", missing(requirement)),
		"",
		"Policy:",
		"- Do not use GSD, ROADMAP.md, /gsd, /automation, or /autonomous for this workflow.",
		"- Use bundled Superpower skills in sequence: spec, plan, TDD implementation, review, debug if needed, verification, finish.",
		"- Ask the user only for clarification blockers, destructive actions, credentials, payments, deployment, or irreversible operations.",
		"- After the spec is written, committed, and self-reviewed, Transformer mode auto-clears the final spec-review gate.",
		"- Verification before completion is required.",
	}, "\n")
	return map[string]any{
		"type":                 "superpower_transformer",
		"requirement":          requirement,
		"mode":                 "transformer",
		"auto_clear_spec_gate": true,
		"skills":               TransformerSkills,
		"policy": map[string]any{
			"use_gsd":                        false,
			"ask_user_for_final_spec_review": false,
			"ask_user_for_blockers_only":     true,
			"verification_required":          true,
		},
		"prompt": prompt,
	}
}

func missing(requirement string) string {
	if requirement == "" {
		return "[missing requirement]"
	}
	return requirement
}

func Guide() string {
	names := []string{
		"using-superpowers",
		"brainstorming",
		"using-git-worktrees",
		"writing-plans",
		"subagent-driven-development",
		"executing-plans",
		"test-driven-development",
		"systematic-debugging",
		"requesting-code-review",
		"receiving-code-review",
		"verification-before-completion",
		"finishing-a-development-branch",
	}
	lines := []string{"Superpower mode", "", "Use `/superpower run <skill> [task]` to load a workflow skill.", "Suggested full-development flow:"}
	for i, name := range names {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, name))
	}
	return strings.Join(lines, "\n")
}

func (s Store) Status() map[string]any {
	return map[string]any{
		"source_type":  "bundled",
		"skills_dir":   s.Skills,
		"gated_skills": GatedSkills,
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
