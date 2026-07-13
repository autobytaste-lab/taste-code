// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package AutoByTastetool

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var gatedSkills = map[string]string{
	"brainstorming": "brainstorming_hard_gate",
}

var transformerSkills = []string{
	"using-AutoByTaste",
	"brainstorming",
	"writing-plans",
	"test-driven-development",
	"requesting-code-review",
	"receiving-code-review",
	"systematic-debugging",
	"verification-before-completion",
	"finishing-a-development-branch",
}

var guideSkills = []string{
	"using-AutoByTaste",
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

// Request is the JSON contract accepted by the AutoByTaste plugin driver.
// It intentionally stays permissive so existing Python-era callers can keep
// sending action-specific fields while the Go implementation grows to full
// parity.
type Request struct {
	Action       string         `json:"action,omitempty"`
	Skill        string         `json:"skill,omitempty"`
	Name         string         `json:"name,omitempty"`
	Query        string         `json:"query,omitempty"`
	Args         string         `json:"args,omitempty"`
	Objective    string         `json:"objective,omitempty"`
	Requirement  string         `json:"requirement,omitempty"`
	Prompt       string         `json:"prompt,omitempty"`
	Instruction  string         `json:"instruction,omitempty"`
	RepoURL      string         `json:"repo_url,omitempty"`
	OutputDir    string         `json:"output_dir,omitempty"`
	RunID        string         `json:"run_id,omitempty"`
	AnalysisPath string         `json:"analysis_path,omitempty"`
	PluginPath   string         `json:"plugin_path,omitempty"`
	Live         bool           `json:"live,omitempty"`
	Bundle       bool           `json:"bundle,omitempty"`
	MaxResults   int            `json:"max_results,omitempty"`
	Input        map[string]any `json:"input,omitempty"`
}

type response map[string]any

type Skill struct {
	Type         string `json:"type"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Path         string `json:"path"`
	SourceType   string `json:"source_type"`
	RuntimeGated bool   `json:"runtime_gated"`
	Gate         string `json:"gate"`
	Preview      string `json:"preview,omitempty"`
	Content      string `json:"content,omitempty"`
}

type Runner struct {
	Version    string
	PluginRoot string
	Workspace  string
	CWD        string
}

func NewRunner(version string) Runner {
	return Runner{
		Version:    version,
		PluginRoot: envFirst("TASTECODE_PLUGIN_ROOT", inferPluginRoot()),
		Workspace:  envFirst("TASTECODE_WORKSPACE", envFirst("TASTECODE_CWD", mustGetwd())),
		CWD:        envFirst("TASTECODE_CWD", mustGetwd()),
	}
}

func RunCLI(stdin io.Reader, stdout io.Writer, stderr io.Writer, version string) error {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return err
	}
	var req Request
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			return writeJSON(stdout, response{"ok": false, "error": "invalid JSON input: " + err.Error()})
		}
	}
	res := NewRunner(version).Handle(req)
	return writeJSON(stdout, res)
}

func (r Runner) Handle(req Request) response {
	action := strings.TrimSpace(req.Action)
	if action == "" {
		action = "guide"
	}
	switch action {
	case "status":
		return r.status()
	case "list":
		return r.list(false, req.maxResults())
	case "load":
		name := firstNonEmpty(req.Skill, req.Name)
		return r.load(name)
	case "search":
		return r.search(firstNonEmpty(req.Query, req.Args), req.maxResults())
	case "guide":
		return r.guide()
	case "bootstrap":
		return r.bootstrap(req)
	case "transformer", "transform", "auto":
		return r.transformer(req)
	case "run":
		return r.run(req)
	case "plugin_mcp_status", "plugin_mcp_analyze_repo", "plugin_mcp_generate_bundle", "plugin_mcp_acceptance", "plugin_mcp_build":
		return r.handleBuilder(action, req)
	default:
		return response{"ok": false, "error": "unknown AutoByTaste action: " + action}
	}
}

func (r Runner) status() response {
	skills, err := r.skills(false)
	if err != nil {
		return response{"ok": false, "error": err.Error(), "plugin_root": r.PluginRoot, "workspace": r.Workspace}
	}
	return response{
		"ok":              true,
		"state":           "ready",
		"version":         r.Version,
		"plugin_root":     r.PluginRoot,
		"workspace":       r.Workspace,
		"cwd":             r.CWD,
		"skills_dir":      r.skillsDir(),
		"skill_count":     len(skills),
		"status":          map[string]any{"source_type": "bundled", "skills_dir": r.skillsDir(), "gated_skills": gatedSkills},
		"actions":         []string{"status", "list", "load", "search", "guide", "bootstrap", "transformer", "transform", "auto", "run"},
		"builder_actions": []string{"plugin_mcp_status", "plugin_mcp_analyze_repo", "plugin_mcp_generate_bundle", "plugin_mcp_acceptance", "plugin_mcp_build"},
		"builder_state":   "ready",
	}
}

func (r Runner) list(includeContent bool, maxResults int) response {
	skills, err := r.skills(includeContent)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	if maxResults > 0 && len(skills) > maxResults {
		skills = skills[:maxResults]
	}
	return response{"ok": true, "skills": skills, "count": len(skills)}
}

func (r Runner) load(name string) response {
	skill, err := r.loadSkill(name)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	return response{"ok": true, "skill": skill, "content": skill.Content}
}

func (r Runner) search(query string, maxResults int) response {
	query = strings.TrimSpace(strings.ToLower(query))
	skills, err := r.skills(true)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	matches := make([]Skill, 0)
	terms := strings.Fields(query)
	for _, skill := range skills {
		haystack := strings.ToLower(skill.Name + "\n" + skill.Description + "\n" + skill.Content)
		if !containsAll(haystack, terms) {
			continue
		}
		if len(terms) > 0 {
			skill.Preview = previewForTerms(skill.Content, terms)
		}
		skill.Content = ""
		matches = append(matches, skill)
		if maxResults > 0 && len(matches) >= maxResults {
			break
		}
	}
	return response{"ok": true, "query": query, "matches": matches, "count": len(matches)}
}

func (r Runner) guide() response {
	bootstrap, err := r.loadSkill("using-AutoByTaste")
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	return response{"ok": true, "guide": guideText(), "bootstrap_skill": bootstrap}
}

func (r Runner) bootstrap(req Request) response {
	skill, err := r.runPrompt("using-AutoByTaste", promptFromRequest(req))
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	return response{"ok": true, "guide": guideText(), "skill": skill}
}

func (r Runner) run(req Request) response {
	name := firstNonEmpty(req.Skill, req.Name, "using-AutoByTaste")
	skill, err := r.runPrompt(name, promptFromRequest(req))
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	return response{"ok": true, "skill": skill}
}

func (r Runner) transformer(req Request) response {
	return response{"ok": true, "workflow": transformerWorkflow(promptFromRequest(req))}
}

func (r Runner) runPrompt(name string, prompt string) (map[string]any, error) {
	skill, err := r.loadSkill(name)
	if err != nil {
		return nil, err
	}
	task := strings.TrimSpace(prompt)
	composed := fmt.Sprintf("Use the AutoByTaste skill `%s` for this work.\n\nSkill source: `%s`\n\n%s\n", skill.Name, skill.Path, strings.TrimSpace(skill.Content))
	if task != "" {
		composed += "\n\nTask/context:\n" + task + "\n"
	}
	data := skillMap(skill)
	data["prompt"] = composed
	return data, nil
}

func promptFromRequest(req Request) string {
	prompt := strings.TrimSpace(firstNonEmpty(req.Prompt, req.Instruction, req.Requirement, req.Objective, req.Args))
	if prompt == "" && req.Input != nil {
		for _, key := range []string{"prompt", "requirement", "objective", "args"} {
			if value, ok := req.Input[key].(string); ok && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return prompt
}

func (r Runner) skills(includeContent bool) ([]Skill, error) {
	dir := r.skillsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("could not read bundled skills directory %s: %w", dir, err)
	}
	var result []Skill
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name(), "SKILL.md")
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		skill := parseSkill(entry.Name(), r.skillOutputPath(path), string(content))
		if !includeContent {
			skill.Content = ""
		}
		result = append(result, skill)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func (r Runner) loadSkill(name string) (Skill, error) {
	clean, err := safeSkillName(name)
	if err != nil {
		return Skill{}, err
	}
	path := filepath.Join(r.skillsDir(), clean, "SKILL.md")
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Skill{}, fmt.Errorf("unknown bundled AutoByTaste skill: %s", clean)
		}
		return Skill{}, fmt.Errorf("could not read skill %s: %w", clean, err)
	}
	return parseSkill(clean, r.skillOutputPath(path), string(content)), nil
}

func (r Runner) skillsDir() string {
	return filepath.Join(r.PluginRoot, "assets", "skills")
}

func (r Runner) skillOutputPath(path string) string {
	rel, err := filepath.Rel(r.PluginRoot, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return path
	}
	return filepath.ToSlash(rel)
}

func parseSkill(fallbackName string, path string, content string) Skill {
	name := fallbackName
	gate := gatedSkills[name]
	skill := Skill{Type: "skill", Name: name, Path: path, SourceType: "bundled", RuntimeGated: gate != "", Gate: gate, Content: content}
	trimmed := strings.TrimLeft(content, "\ufeff\n\r\t ")
	if !strings.HasPrefix(trimmed, "---") {
		return skill
	}
	parts := strings.SplitN(trimmed, "---", 3)
	if len(parts) < 3 {
		return skill
	}
	for _, line := range strings.Split(parts[1], "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(strings.ToLower(key))
		value = strings.Trim(strings.TrimSpace(value), "\"'")
		switch key {
		case "name":
			if value != "" {
				skill.Name = value
				if gate := gatedSkills[value]; gate != "" {
					skill.RuntimeGated = true
					skill.Gate = gate
				}
			}
		case "description":
			skill.Description = value
		}
	}
	return skill
}

func safeSkillName(name string) (string, error) {
	name = strings.TrimSpace(name)
	name = strings.TrimPrefix(name, "AutoByTaste:")
	name = strings.TrimSuffix(name, ".md")
	if name == "" {
		return "", fmt.Errorf("skill name is required")
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
		return "", fmt.Errorf("invalid skill name: %s", name)
	}
	for _, r := range name {
		if !(r == '-' || r == '_' || r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return "", fmt.Errorf("invalid skill name: %s", name)
		}
	}
	return name, nil
}

func writeJSON(w io.Writer, payload any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(payload)
}

func envFirst(key string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func inferPluginRoot() string {
	roots := make([]string, 0, 2)
	if exe, err := os.Executable(); err == nil && strings.TrimSpace(exe) != "" {
		roots = append(roots, filepath.Dir(exe))
	}
	roots = append(roots, mustGetwd())
	seen := map[string]bool{}
	for _, root := range roots {
		for dir := root; ; dir = filepath.Dir(dir) {
			if seen[dir] {
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				continue
			}
			seen[dir] = true
			candidates := []string{
				dir,
				filepath.Join(dir, "plugins", "AutoByTaste"),
				filepath.Join(dir, "plugins", "superpower"),
				filepath.Join(dir, "go", "plugins", "AutoByTaste"),
				filepath.Join(dir, "go", "plugins", "superpower"),
			}
			for _, candidate := range candidates {
				if _, err := os.Stat(filepath.Join(candidate, "assets", "skills")); err == nil {
					return candidate
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return mustGetwd()
}

func mustGetwd() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (req Request) maxResults() int {
	if req.MaxResults <= 0 {
		return 20
	}
	if req.MaxResults > 50 {
		return 50
	}
	return req.MaxResults
}

func containsAll(haystack string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func previewForTerms(content string, terms []string) string {
	for _, line := range strings.Split(content, "\n") {
		lower := strings.ToLower(line)
		for _, term := range terms {
			if strings.Contains(lower, term) {
				return strings.TrimSpace(line)
			}
		}
	}
	return ""
}

func guideText() string {
	lines := []string{"AutoByTaste mode", "", "Use `/AutoByTaste run <skill> [task]` to load a workflow skill.", "Suggested full-development flow:"}
	for i, name := range guideSkills {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, name))
	}
	return strings.Join(lines, "\n")
}

func transformerWorkflow(requirement string) map[string]any {
	requirement = strings.Join(strings.Fields(requirement), " ")
	displayRequirement := requirement
	if displayRequirement == "" {
		displayRequirement = "[missing requirement]"
	}
	prompt := strings.Join([]string{
		"Start AutoByTaste Transformer mode for this requirement.",
		"",
		"Requirement: " + displayRequirement,
		"",
		"Policy:",
		"- Do not use GSD, ROADMAP.md, /gsd, /automation, or /autonomous for this workflow.",
		"- Use bundled AutoByTaste skills in sequence: spec, plan, TDD implementation, review, debug if needed, verification, finish.",
		"- Ask the user only for clarification blockers, destructive actions, credentials, payments, deployment, or irreversible operations.",
		"- After the spec is written, committed, and self-reviewed, Transformer mode auto-clears the final spec-review gate.",
		"- Verification before completion is required.",
	}, "\n")
	return map[string]any{
		"type":                 "AutoByTaste_transformer",
		"requirement":          requirement,
		"mode":                 "transformer",
		"auto_clear_spec_gate": true,
		"skills":               transformerSkills,
		"policy": map[string]any{
			"use_gsd":                        false,
			"ask_user_for_final_spec_review": false,
			"ask_user_for_blockers_only":     true,
			"verification_required":          true,
		},
		"prompt": prompt,
	}
}

func skillMap(skill Skill) map[string]any {
	return map[string]any{
		"type":          skill.Type,
		"name":          skill.Name,
		"path":          skill.Path,
		"description":   skill.Description,
		"content":       skill.Content,
		"source_type":   skill.SourceType,
		"runtime_gated": skill.RuntimeGated,
		"gate":          skill.Gate,
	}
}
