package officeskills

import (
	"errors"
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

type SkillEntry struct {
	Name string
	Path string
	Root string
}

type SkillSummary struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Description string `json:"description"`
	SourceType  string `json:"source_type"`
	SourceRoot  string `json:"source_root"`
	Content     string `json:"content,omitempty"`
	Preview     string `json:"preview,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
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
			candidate := filepath.Join(dir, "plugins", "officeskills")
			if isDir(filepath.Join(candidate, "assets", "skills")) {
				return candidate
			}
			if filepath.Base(dir) == "officeskills" && isDir(filepath.Join(dir, "assets", "skills")) {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	return filepath.Join("plugins", "officeskills")
}

func (s Store) Discover() ([]SkillEntry, error) {
	if !isDir(s.Skills) {
		return []SkillEntry{}, nil
	}
	matches, err := filepath.Glob(filepath.Join(s.Skills, "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	entries := make([]SkillEntry, 0, len(matches))
	for _, path := range matches {
		name, err := CleanName(filepath.Base(filepath.Dir(path)))
		if err != nil {
			return nil, err
		}
		entries = append(entries, SkillEntry{Name: name, Path: path, Root: s.Skills})
	}
	return entries, nil
}

func CleanName(name string) (string, error) {
	clean := strings.TrimSpace(name)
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

func (s Store) Summary(entry SkillEntry, includeContent bool) (SkillSummary, error) {
	content, err := os.ReadFile(entry.Path)
	if err != nil {
		return SkillSummary{}, err
	}
	meta := ParseFrontMatter(string(content))
	path, err := filepath.Rel(s.Root, entry.Path)
	if err != nil {
		path = entry.Path
	}
	sourceRoot, err := filepath.Rel(s.Root, s.Skills)
	if err != nil {
		sourceRoot = s.Skills
	}
	summary := SkillSummary{
		Type:        "skill",
		Name:        entry.Name,
		Path:        filepath.ToSlash(path),
		Description: meta["description"],
		SourceType:  "vendored",
		SourceRoot:  filepath.ToSlash(sourceRoot),
	}
	if includeContent {
		summary.Content = string(content)
	}
	return summary, nil
}

func (s Store) Find(name string) (SkillEntry, error) {
	clean, err := CleanName(name)
	if err != nil {
		return SkillEntry{}, err
	}
	entries, err := s.Discover()
	if err != nil {
		return SkillEntry{}, err
	}
	for _, entry := range entries {
		if entry.Name == clean {
			return entry, nil
		}
	}
	return SkillEntry{}, fmt.Errorf("office skill not found: %s", name)
}

func (s Store) List(maxResults int) ([]SkillSummary, error) {
	entries, err := s.Discover()
	if err != nil {
		return nil, err
	}
	if maxResults > len(entries) {
		maxResults = len(entries)
	}
	out := make([]SkillSummary, 0, maxResults)
	for _, entry := range entries[:maxResults] {
		summary, err := s.Summary(entry, false)
		if err != nil {
			return nil, err
		}
		out = append(out, summary)
	}
	return out, nil
}

func (s Store) Search(query string, maxResults int) ([]SkillSummary, error) {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(terms) == 0 {
		return s.List(maxResults)
	}
	entries, err := s.Discover()
	if err != nil {
		return nil, err
	}
	matches := []SkillSummary{}
	for _, entry := range entries {
		contentBytes, err := os.ReadFile(entry.Path)
		if err != nil {
			return nil, err
		}
		content := string(contentBytes)
		summary, err := s.Summary(entry, false)
		if err != nil {
			return nil, err
		}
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

func (s Store) Load(name string) (SkillSummary, error) {
	entry, err := s.Find(name)
	if err != nil {
		return SkillSummary{}, err
	}
	return s.Summary(entry, true)
}

func (s Store) Run(name, args string) (SkillSummary, error) {
	skill, err := s.Load(name)
	if err != nil {
		return SkillSummary{}, err
	}
	prompt := fmt.Sprintf("Use the vendored Office skill `%s` for this work.\n\nSkill source: `%s`\n\n%s\n", skill.Name, skill.Path, strings.TrimSpace(skill.Content))
	if task := strings.TrimSpace(args); task != "" {
		prompt += "\n\nTask/context:\n" + task + "\n"
	}
	skill.Prompt = prompt
	return skill, nil
}

func (s Store) Guide() (string, error) {
	entries, err := s.Discover()
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	lines := []string{
		"Office Skills",
		"",
		"Bundled skills directory: assets/skills",
		"This is an independent TasteCode plugin, not part of Superpower.",
		"Skills are vendored into the TasteCode codebase and no external skill discovery is used at runtime.",
		"The plugin declares an MCP stdio server so TasteCode can use Office skills through its MCP client.",
		"",
		"Use `office_skill_tool` with actions: mcp_setup, mcp_config, list, search, load, run, status.",
		fmt.Sprintf("Discover live MCP tools with server `%s` and tool `__list_tools`.", ServerName),
	}
	if len(names) > 0 {
		lines = append(lines, "", "Available skills:")
		for _, name := range names {
			lines = append(lines, "- "+name)
		}
	}
	return strings.Join(lines, "\n"), nil
}

func (s Store) Status() (map[string]any, error) {
	entries, err := s.Discover()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name)
	}
	serverPath := filepath.Join(s.Root, "bin", "tastecode-office-skills-mcp")
	ready := isDir(s.Skills) && isFile(serverPath)
	recovery := []string{}
	if !ready {
		if !isDir(s.Skills) {
			recovery = append(recovery, fmt.Sprintf("restore bundled Office skills under %s", s.Skills))
		}
		if !isFile(serverPath) {
			recovery = append(recovery, fmt.Sprintf("build MCP server binary at %s", serverPath))
		}
		recovery = append(recovery, "restart TasteCode after changing plugin files or MCP settings")
	}
	return map[string]any{
		"source_type":                   "vendored",
		"skills_dir":                    s.Skills,
		"skills_dir_exists":             isDir(s.Skills),
		"skill_count":                   len(entries),
		"skills":                        names,
		"independent_of_superpower":     true,
		"runtime_cache_discovery":       false,
		"mcp_client_primary":            true,
		"mcp_server_declared_by_plugin": true,
		"mcp_server":                    ServerName,
		"mcp_transport":                 "stdio",
		"mcp_command":                   ServerCommand,
		"mcp_command_exists":            isFile(serverPath),
		"mcp_tools":                     MCPToolNames,
		"ready_for_mcp_client":          ready,
		"recovery":                      recovery,
	}, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
