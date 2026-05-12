package skills

import (
	"fmt"
	"os"
	"path/filepath"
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

func ensureManagedSkillPath(root, path string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve skill root: %w", err)
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve skill path: %w", err)
	}
	rootEval, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		if os.IsNotExist(err) {
			rootEval = rootAbs
		} else {
			return fmt.Errorf("resolve skill root symlink: %w", err)
		}
	}
	parentEval, err := filepath.EvalSymlinks(filepath.Dir(pathAbs))
	if err != nil {
		if os.IsNotExist(err) {
			parentEval = filepath.Dir(pathAbs)
		} else {
			return fmt.Errorf("resolve skill parent symlink: %w", err)
		}
	}
	rootClean := filepath.Clean(rootEval)
	parentClean := filepath.Clean(parentEval)
	if parentClean != rootClean && !strings.HasPrefix(parentClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	pathClean := filepath.Clean(pathAbs)
	if pathClean != rootClean && !strings.HasPrefix(pathClean, rootClean+string(os.PathSeparator)) {
		return fmt.Errorf("skill path escapes managed .tastecode/skills root")
	}
	return nil
}
