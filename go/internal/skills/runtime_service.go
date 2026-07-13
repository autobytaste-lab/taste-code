// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CatalogEntry is the normalized runtime/API representation of a skill.
type CatalogEntry struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source"`
	Origin      string `json:"origin,omitempty"`
	Format      string `json:"format"`
	Path        string `json:"path,omitempty"`
	Editable    bool   `json:"editable"`
	ReadOnly    bool   `json:"readOnly"`
	Warning     string `json:"warning,omitempty"`
}

// CatalogDetail includes Markdown for a selected skill.
type CatalogDetail struct {
	CatalogEntry
	Markdown string `json:"markdown"`
}

// CreateRequest creates a new TasteCode-native project skill.
type CreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Markdown    string `json:"markdown"`
}

// UpdateRequest updates Markdown for an editable TasteCode-native project skill.
type UpdateRequest struct {
	Markdown string `json:"markdown"`
}

// CopyRequest copies any resolvable skill into the TasteCode-native project root.
type CopyRequest struct {
	Name string `json:"name,omitempty"`
}

// Service exposes safe runtime skill catalog operations.
type Service struct {
	manager Manager
}

// NewService creates a runtime skill service for one workspace.
func NewService(cwd string) Service {
	return Service{manager: NewManager(cwd)}
}

// Create writes a new project-local TasteCode skill under .tastecode/skills.
func (s Service) Create(req CreateRequest) (CatalogEntry, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return CatalogEntry{}, fmt.Errorf("skill name must not be empty")
	}
	slug := slugify(name)
	if slug == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\\`) {
		return CatalogEntry{}, fmt.Errorf("skill name %q cannot be converted to a safe skill name", name)
	}
	root := s.manager.TasteCodeProjectSkillsDir()
	targetDir := filepath.Join(root, slug)
	targetFile := filepath.Join(targetDir, "SKILL.md")
	if err := ensureManagedSkillPath(root, targetFile); err != nil {
		return CatalogEntry{}, err
	}
	if exists(targetDir) {
		return CatalogEntry{}, fmt.Errorf("skill %q already exists", slug)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return CatalogEntry{}, fmt.Errorf("create skill directory: %w", err)
	}
	markdown := strings.TrimSpace(req.Markdown)
	if markdown == "" {
		markdown = "# " + name + "\n\nDescribe when and how to use this skill."
	}
	content := skillMarkdownWithFrontmatter(name, req.Description, markdown)
	if err := os.WriteFile(targetFile, []byte(content), 0o644); err != nil {
		return CatalogEntry{}, fmt.Errorf("write skill file: %w", err)
	}
	return CatalogEntry{
		ID:          "project:" + slug,
		Name:        name,
		Slug:        slug,
		Description: strings.TrimSpace(req.Description),
		Source:      "project",
		Origin:      ".tastecode",
		Format:      "skill",
		Path:        targetFile,
		Editable:    true,
		ReadOnly:    false,
	}, nil
}

// List returns all discovered skills as normalized catalog entries.
func (s Service) List() ([]CatalogEntry, error) {
	items, err := s.manager.List()
	if err != nil {
		return nil, err
	}
	entries := make([]CatalogEntry, 0, len(items))
	for _, item := range items {
		entries = append(entries, s.entryFromSkill(item))
	}
	entries = append(entries, s.bundledSkillEntries()...)
	return dedupeCatalogEntries(entries), nil
}

// Get returns one skill and its Markdown content.
func (s Service) Get(id string) (CatalogDetail, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogDetail{}, err
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return CatalogDetail{}, fmt.Errorf("read skill file: %w", err)
	}
	return CatalogDetail{CatalogEntry: entry, Markdown: string(data)}, nil
}

// Update rewrites Markdown for an editable TasteCode-native project skill.
func (s Service) Update(id string, req UpdateRequest) (CatalogDetail, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogDetail{}, err
	}
	if !entry.Editable || !s.isTasteCodeProjectSkillPath(skill.Path) {
		return CatalogDetail{}, fmt.Errorf("skill %q is read-only", entry.Name)
	}
	markdown := strings.TrimSpace(req.Markdown)
	if markdown == "" {
		return CatalogDetail{}, fmt.Errorf("markdown must not be empty")
	}
	if err := os.WriteFile(skill.Path, []byte(markdown+"\n"), 0o644); err != nil {
		return CatalogDetail{}, fmt.Errorf("write skill file: %w", err)
	}
	return s.Get(entry.ID)
}

// Delete removes one editable TasteCode-native project skill directory.
func (s Service) Delete(id string) error {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return err
	}
	if !entry.Editable || !s.isTasteCodeProjectSkillPath(skill.Path) {
		return fmt.Errorf("skill %q is read-only", entry.Name)
	}
	root := s.manager.TasteCodeProjectSkillsDir()
	dir := filepath.Dir(skill.Path)
	if err := ensureManagedSkillPath(root, filepath.Join(dir, "SKILL.md")); err != nil {
		return err
	}
	if filepath.Clean(dir) == filepath.Clean(root) {
		return fmt.Errorf("refusing to remove skill root")
	}
	return removeManagedSkillDir(root, dir)
}

// Copy copies a resolved skill into .tastecode/skills with an editable slug.
func (s Service) Copy(id string, req CopyRequest) (CatalogEntry, error) {
	entry, skill, err := s.resolveCatalogEntry(id)
	if err != nil {
		return CatalogEntry{}, err
	}
	data, err := os.ReadFile(skill.Path)
	if err != nil {
		return CatalogEntry{}, fmt.Errorf("read source skill: %w", err)
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = entry.Name
	}
	return s.Create(CreateRequest{Name: name, Description: entry.Description, Markdown: string(data)})
}

// Service.resolveCatalogEntry implements the resolve catalog entry operation for the Service receiver.
func (s Service) resolveCatalogEntry(id string) (CatalogEntry, Skill, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return CatalogEntry{}, Skill{}, fmt.Errorf("skill id must not be empty")
	}
	items, err := s.allSkills()
	if err != nil {
		return CatalogEntry{}, Skill{}, err
	}
	for _, item := range items {
		entry := s.entryFromSkill(item)
		if entry.ID == id || item.Slug == id || item.Name == id {
			return entry, item, nil
		}
	}
	return CatalogEntry{}, Skill{}, fmt.Errorf("unknown skill: %s", id)
}

// Service.allSkills implements the all skills operation for the Service receiver.
func (s Service) allSkills() ([]Skill, error) {
	items, err := s.manager.List()
	if err != nil {
		return nil, err
	}
	items = append(items, s.bundledSkills()...)
	return items, nil
}

// Service.bundledSkills implements the bundled skills operation for the Service receiver.
func (s Service) bundledSkills() []Skill {
	var out []Skill
	for _, root := range s.bundledSkillRoots() {
		items, err := listRoot(root)
		if err != nil {
			continue
		}
		out = append(out, items...)
	}
	return out
}

// Service.bundledSkillRoots implements the bundled skill roots operation for the Service receiver.
func (s Service) bundledSkillRoots() []Root {
	var roots []Root
	seenBases := map[string]struct{}{}
	for _, base := range s.bundledSkillBaseDirs() {
		base = filepath.Clean(base)
		if _, ok := seenBases[base]; ok {
			continue
		}
		seenBases[base] = struct{}{}
		pushRoot(&roots, filepath.Join(base, "assets", "skills"), "bundled AutoByTaste", "skill", false)
		pluginsRoot := filepath.Join(base, "plugins")
		entries, err := os.ReadDir(pluginsRoot)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			pluginName := strings.TrimSpace(entry.Name())
			pushRoot(&roots, filepath.Join(pluginsRoot, pluginName, "assets", "skills"), "bundled "+pluginName, "skill", false)
		}
	}
	return roots
}

// Service.bundledSkillBaseDirs implements the bundled skill base dirs operation for the
// Service receiver.
func (s Service) bundledSkillBaseDirs() []string {
	candidates := []string{s.manager.cwd}
	if executable, err := os.Executable(); err == nil {
		dir := filepath.Dir(executable)
		candidates = append(candidates,
			dir,
			filepath.Join(dir, ".."),
			filepath.Join(dir, "..", "Resources"),
			filepath.Join(dir, "..", "Resources", "go"),
		)
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		// Source checkout layout: go/internal/skills/runtime_service.go.
		candidates = append(candidates, filepath.Join(filepath.Dir(file), "..", ".."))
	}
	if current, err := os.Getwd(); err == nil {
		candidates = append(candidates, current)
	}

	var bases []string
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		for _, base := range bundledSkillBaseVariants(candidate) {
			if _, ok := hasBundledSkillAssets(base); !ok {
				continue
			}
			clean := filepath.Clean(base)
			if _, ok := seen[clean]; ok {
				continue
			}
			seen[clean] = struct{}{}
			bases = append(bases, clean)
		}
	}
	return bases
}

// bundledSkillBaseVariants implements the bundled skill base variants operation.
func bundledSkillBaseVariants(candidate string) []string {
	if strings.TrimSpace(candidate) == "" {
		return nil
	}
	candidate = filepath.Clean(candidate)
	variants := []string{candidate}
	// Repository checkout layout keeps bundled skills under the go module.
	variants = append(variants, filepath.Join(candidate, "go"))
	for cursor := candidate; cursor != "." && cursor != string(os.PathSeparator); cursor = filepath.Dir(cursor) {
		variants = append(variants, filepath.Join(cursor, "go"))
		next := filepath.Dir(cursor)
		if next == cursor {
			break
		}
	}
	return variants
}

// hasBundledSkillAssets implements the has bundled skill assets operation.
func hasBundledSkillAssets(base string) (string, bool) {
	for _, path := range []string{
		filepath.Join(base, "assets", "skills"),
		filepath.Join(base, "plugins"),
	} {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			return filepath.Clean(base), true
		}
	}
	return "", false
}

// Service.bundledSkillEntries implements the bundled skill entries operation for the Service receiver.
func (s Service) bundledSkillEntries() []CatalogEntry {
	items := s.bundledSkills()
	entries := make([]CatalogEntry, 0, len(items))
	for _, item := range items {
		entry := s.entryFromSkill(item)
		entry.Source = "bundled"
		entry.Editable = false
		entry.ReadOnly = true
		entries = append(entries, entry)
	}
	return entries
}

// dedupeCatalogEntries implements the dedupe catalog entries operation.
func dedupeCatalogEntries(entries []CatalogEntry) []CatalogEntry {
	seen := map[string]struct{}{}
	out := make([]CatalogEntry, 0, len(entries))
	for _, entry := range entries {
		if _, ok := seen[entry.ID]; ok {
			continue
		}
		seen[entry.ID] = struct{}{}
		out = append(out, entry)
	}
	return out
}

// Service.entryFromSkill implements the entry from skill operation for the Service receiver.
func (s Service) entryFromSkill(item Skill) CatalogEntry {
	source := skillSource(item)
	editable := s.isTasteCodeProjectSkillPath(item.Path)
	readOnly := !editable
	id := source + ":" + item.Slug
	if source == "bundled" {
		id = "bundled:" + bundledSkillProvider(item) + ":" + item.Slug
	} else if source != "project" {
		id = source + ":" + item.Slug + ":" + shortPathID(item.Path)
	}
	return CatalogEntry{
		ID:          id,
		Name:        item.Name,
		Slug:        item.Slug,
		Description: item.Description,
		Source:      source,
		Origin:      item.Origin,
		Format:      item.Format,
		Path:        item.Path,
		Editable:    editable,
		ReadOnly:    readOnly,
	}
}

// skillSource implements the skill source operation.
func skillSource(item Skill) string {
	origin := strings.ToLower(strings.TrimSpace(item.Origin))
	path := filepath.ToSlash(item.Path)
	switch {
	case item.Project && strings.Contains(path, "/.tastecode/skills/"):
		return "project"
	case item.Project:
		return "compatibility"
	case strings.HasPrefix(origin, "bundled ") || strings.Contains(origin, "AutoByTaste") || strings.Contains(path, "/assets/skills/"):
		return "bundled"
	case strings.Contains(origin, "plugin"):
		return "plugin"
	default:
		return "user"
	}
}

// bundledSkillProvider implements the bundled skill provider operation.
func bundledSkillProvider(item Skill) string {
	origin := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(item.Origin), "bundled "))
	if origin != "" && origin != strings.ToLower(strings.TrimSpace(item.Origin)) {
		return slugify(origin)
	}
	parts := strings.Split(filepath.ToSlash(item.Path), "/plugins/")
	if len(parts) > 1 {
		pluginPart := strings.SplitN(parts[1], "/", 2)[0]
		if pluginPart != "" {
			return slugify(pluginPart)
		}
	}
	return "AutoByTaste"
}

// shortPathID implements the short path id operation.
func shortPathID(path string) string {
	clean := filepath.ToSlash(filepath.Clean(path))
	clean = strings.Trim(clean, "/")
	clean = strings.ReplaceAll(clean, "/", "-")
	clean = strings.ReplaceAll(clean, ".", "-")
	if len(clean) > 80 {
		return clean[len(clean)-80:]
	}
	return clean
}

// Service.isTasteCodeProjectSkillPath implements the is taste code project skill path
// operation for the Service receiver.
func (s Service) isTasteCodeProjectSkillPath(path string) bool {
	root := s.manager.TasteCodeProjectSkillsDir()
	if err := ensureManagedSkillPath(root, path); err != nil {
		return false
	}
	return filepath.Base(path) == "SKILL.md"
}

// skillMarkdownWithFrontmatter implements the skill markdown with frontmatter operation.
func skillMarkdownWithFrontmatter(name, description, markdown string) string {
	markdown = strings.TrimSpace(markdown)
	if strings.HasPrefix(markdown, "---\n") {
		return markdown + "\n"
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(name)
	b.WriteString("\n")
	if strings.TrimSpace(description) != "" {
		b.WriteString("description: ")
		b.WriteString(strings.TrimSpace(description))
		b.WriteString("\n")
	}
	b.WriteString("---\n\n")
	b.WriteString(markdown)
	b.WriteString("\n")
	return b.String()
}

// ensureManagedSkillPath implements the ensure managed skill path operation.
func ensureManagedSkillPath(root, path string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve skill root: %w", err)
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve skill path: %w", err)
	}
	rootEval, err := existingPhysicalPath(rootAbs)
	if err != nil {
		return fmt.Errorf("resolve skill root symlink: %w", err)
	}
	parentEval, err := existingPhysicalPath(filepath.Dir(pathAbs))
	if err != nil {
		return fmt.Errorf("resolve skill parent symlink: %w", err)
	}
	rootClean := filepath.Clean(rootEval)
	parentClean := filepath.Clean(parentEval)
	if parentClean != rootClean && !strings.HasPrefix(parentClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	pathClean, err := existingPhysicalPath(pathAbs)
	if err != nil {
		return fmt.Errorf("resolve skill path symlink: %w", err)
	}
	if pathClean != rootClean && !strings.HasPrefix(pathClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	return nil
}

// existingPhysicalPath implements the existing physical path operation.
func existingPhysicalPath(path string) (string, error) {
	path = filepath.Clean(path)
	eval, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Clean(eval), nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}

	missing := []string{}
	cursor := path
	for {
		eval, err := filepath.EvalSymlinks(cursor)
		if err == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				eval = filepath.Join(eval, missing[i])
			}
			return filepath.Clean(eval), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cursor)
		if parent == cursor {
			return filepath.Clean(path), nil
		}
		missing = append(missing, filepath.Base(cursor))
		cursor = parent
	}
}
