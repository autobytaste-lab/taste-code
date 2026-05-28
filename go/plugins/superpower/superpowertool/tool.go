package superpowertool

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

const defaultSkillName = "tastecode-plugin-mcp-builder"

// Request is the JSON contract accepted by the Superpower plugin driver.
// It intentionally stays permissive so existing Python-era callers can keep
// sending action-specific fields while the Go implementation grows to full
// parity.
type Request struct {
	Action       string         `json:"action,omitempty"`
	Skill        string         `json:"skill,omitempty"`
	Name         string         `json:"name,omitempty"`
	Query        string         `json:"query,omitempty"`
	Prompt       string         `json:"prompt,omitempty"`
	Instruction  string         `json:"instruction,omitempty"`
	RepoURL      string         `json:"repo_url,omitempty"`
	OutputDir    string         `json:"output_dir,omitempty"`
	RunID        string         `json:"run_id,omitempty"`
	AnalysisPath string         `json:"analysis_path,omitempty"`
	PluginPath   string         `json:"plugin_path,omitempty"`
	Live         bool           `json:"live,omitempty"`
	Bundle       bool           `json:"bundle,omitempty"`
	Input        map[string]any `json:"input,omitempty"`
}

type response map[string]any

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Content     string `json:"content,omitempty"`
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
		action = "status"
	}
	switch action {
	case "status":
		return r.status()
	case "list":
		return r.list(false)
	case "load":
		name := firstNonEmpty(req.Skill, req.Name, defaultSkillName)
		return r.load(name)
	case "search":
		return r.search(req.Query)
	case "guide", "bootstrap", "transformer", "transform", "auto", "run":
		return r.workflow(action, req)
	case "plugin_mcp_status", "plugin_mcp_analyze_repo", "plugin_mcp_generate_bundle", "plugin_mcp_acceptance", "plugin_mcp_build":
		return response{
			"ok":    false,
			"error": "action " + action + " is not yet ported to the Go Superpower driver",
			"recovery": []string{
				"Keep using the Python superpower.py driver until the Plugin MCP Builder workflow is ported.",
				"This Go binary currently covers core Superpower mode actions only.",
			},
		}
	default:
		return response{"ok": false, "error": "unknown Superpower action: " + action}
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
		"actions":         []string{"status", "list", "load", "search", "guide", "bootstrap", "transformer", "transform", "auto", "run"},
		"builder_actions": []string{"plugin_mcp_status", "plugin_mcp_analyze_repo", "plugin_mcp_generate_bundle", "plugin_mcp_acceptance", "plugin_mcp_build"},
		"builder_state":   "pending_go_port",
	}
}

func (r Runner) list(includeContent bool) response {
	skills, err := r.skills(includeContent)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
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

func (r Runner) search(query string) response {
	query = strings.TrimSpace(strings.ToLower(query))
	if query == "" {
		return response{"ok": false, "error": "query is required for search"}
	}
	skills, err := r.skills(true)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	matches := make([]Skill, 0)
	for _, skill := range skills {
		haystack := strings.ToLower(skill.Name + "\n" + skill.Description + "\n" + skill.Content)
		if strings.Contains(haystack, query) {
			skill.Content = ""
			matches = append(matches, skill)
		}
	}
	return response{"ok": true, "query": query, "matches": matches, "count": len(matches)}
}

func (r Runner) workflow(action string, req Request) response {
	name := firstNonEmpty(req.Skill, req.Name, defaultSkillName)
	skill, err := r.loadSkill(name)
	if err != nil {
		return response{"ok": false, "error": err.Error()}
	}
	prompt := strings.TrimSpace(firstNonEmpty(req.Prompt, req.Instruction))
	if prompt == "" && req.Input != nil {
		if value, ok := req.Input["prompt"].(string); ok {
			prompt = strings.TrimSpace(value)
		}
	}
	payload := map[string]any{
		"mode":              action,
		"skill":             skill.Name,
		"description":       skill.Description,
		"workflow_guidance": skill.Content,
		"workspace":         r.Workspace,
	}
	if prompt != "" {
		payload["prompt"] = prompt
	}
	message := "Live Superpower mode is active using `" + skill.Name + "`. Apply the bundled skill guidance to the current task."
	return response{"ok": true, "action": action, "skill": skill.Name, "message": message, "workflow": payload}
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
		skill := parseSkill(entry.Name(), path, string(content))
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
			return Skill{}, fmt.Errorf("unknown bundled Superpower skill: %s", clean)
		}
		return Skill{}, fmt.Errorf("could not read skill %s: %w", clean, err)
	}
	return parseSkill(clean, path, string(content)), nil
}

func (r Runner) skillsDir() string {
	return filepath.Join(r.PluginRoot, "assets", "skills")
}

func parseSkill(fallbackName string, path string, content string) Skill {
	skill := Skill{Name: fallbackName, Path: path, Content: content}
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
			}
		case "description":
			skill.Description = value
		}
	}
	return skill
}

func safeSkillName(name string) (string, error) {
	name = strings.TrimSpace(name)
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
	wd := mustGetwd()
	candidates := []string{
		wd,
		filepath.Dir(wd),
		filepath.Dir(filepath.Dir(wd)),
		filepath.Join(wd, "go", "plugins", "superpower"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, "assets", "skills")); err == nil {
			return candidate
		}
	}
	return wd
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
